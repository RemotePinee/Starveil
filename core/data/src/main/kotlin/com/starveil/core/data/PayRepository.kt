package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.common.getOrNull
import com.starveil.core.common.map
import com.starveil.core.common.onSuccess
import com.starveil.core.model.CardRedeem
import com.starveil.core.model.PayOrder
import com.starveil.core.model.PayOrderStatus
import com.starveil.core.model.PayPlan
import com.starveil.core.model.PayTips
import com.starveil.core.network.ApiPaths
import com.starveil.core.network.StarveilApi
import com.starveil.core.network.dto.MemberGroupCatalogDto
import com.starveil.core.network.dto.MemberGroupDto
import com.starveil.core.network.mapper.toDomain
import com.starveil.core.network.mapper.toPlans
import kotlinx.serialization.serializer
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/**
 * 支付仓库：会员价目表、充值下单、卡密、单集购买、充值提示。
 *
 * 把这些调用散在支付、会员、播放三个页面里，
 * 每处自己判 `code`、自己拼 URL；这里统一收敛成 `AppResult`，页面只认成功/失败。
 */
interface PayRepository {

    /**
     * 会员价目表，来源是 `GET v1.user/groups`（
     * 路径常量 `SCORE_LIST`）。
     *
     * 后端不给"套餐列表"接口：它的形态是「组 -> 四个时长价」，固定读
     * 键 `"3"` 的 VIP 会员组。价格是积分值，除以 10 得元。
     * 返回空列表表示该组没配价或没下发，页面走空态。
     */
    suspend fun plans(): AppResult<List<PayPlan>>

    /**
     * 下单并拼出 H5 支付地址。
     *
     * 两段旧逻辑合成一次调用：
     * 1. `POST v1.user/order`（表单 `plan_id` / `payment` / `price`）拿到 `order_code`；
     * 2. 拼 `{host}/api/v1.user/pay?payment={paymentCode}&order_code={orderCode}`
     * 交给 WebView 打开。
     *
     * [planId] 是 [PayPlan.id]，即后端的 `member_plan.id`：金额由服务端按套餐定。
     * [priceText] 是页面上给用户看的展示价（[PayPlan.priceText]），随单发给服务端比对
     * 是否过期——过期时服务端回 409，这里折成「价格已变化，请刷新后重试」。
     *
     * **不再先拉一次价目表**：页面手上已经有选中的套餐，多一次往返只会在价目表接口
     * 抖动时把"下不了单"变成用户的实际体验。
     */
    suspend fun pay(planId: Int, priceText: String, paymentCode: String): AppResult<PayOrder>

    /**
     * 卡密兑换（`POST v1.user/buy`）。
     *
     * 返回核销结果 [CardRedeem]：老后端不返回 `data` 里的类型字段时各字段取默认值，
     * 页面仍按"兑换成功"提示；调用方只关心成功/失败时，不看 `value` 即可。
     *
     * 只留这一个入口：从前还并存一个返回 `AppResult<Unit>` 的旧签名，两个方法打同一个
     * 接口、调用方各取一套——契约一变要改两处，每个 fake 还得同时满足两条。
     *
     * 单码模型：用户只输入一个卡密。历史两段卡允许用 `卡号-密码` / 空格分隔输入，
     * 由 [splitCardCode] 拆成两段再提交；新卡 `card_pwd` 为空。
     *
     * 接口给默认实现，是为了让不关心核销结果的假仓库（各 feature 的测试）不必实现它。
     */
    suspend fun redeemCard(code: String): AppResult<CardRedeem> = AppResult.Success(CardRedeem())

    /**
     * 单集购买（`POST v1.shortPlay/unlock`；旧的 `v1.user/buypopedom` 已下线）。
     *
     * @param vodId 影片 id
     * @param episodeNumber 单集 nid，1 起
     * @param sourceIndex 播放源数组下标，0 起；只在 [sid] 缺失时用来兜底
     * @param sid 播放源的后端主键，1 起（领域模型 `PlaySource.sid`）。
     *   0 表示调用方没拿到（老数据/后端没下发），此时退回 `sourceIndex + 1`
     * @param payType 恒为 1
     */
    suspend fun buyEpisode(
        vodId: Int,
        episodeNumber: Int,
        sourceIndex: Int,
        sid: Int = 0,
        payType: Int = 1,
    ): AppResult<Unit>

    /**
     * 充值提示，合并 `v1.user/payTip` 与 `v1.user/goldTip`。
     *
     * 合并原因：两者都只是文案，分别调在支付页与
     * 金币提现页，拆成两个方法只会让调用方写两遍同样的
     * 错误处理。payTip 失败算整体失败（页面要显示提示与在线充值入口）；
     * goldTip 失败只让金币文案为空，不影响支付。
     */
    suspend fun tips(): AppResult<PayTips>

    /**
     * 查订单状态（`GET v1.user/order?order_code=`，旧 `checkOrder`）。
     *
     * 支付页从 H5 回跳后调用一次。返回 [PayOrderStatus]，未支付看 `isPaid`，
     * 不要拿 `order_status` 的原始数字到页面里比较——"0 是未支付"这个约定只住在模型层。
     *
     * 调用方不要轮询：回跳后只查一次，查完就清掉 `orderCode`。
     */
    suspend fun orderStatus(orderCode: String): AppResult<PayOrderStatus>

    /**
     * 用积分兑换套餐（`POST v1.user/redeemPlan`）：扣积分、按套餐天数加会员。
     *
     * 服务端只回 `{msg}`，**不回剩余积分**，所以这里只表达成功/失败；
     * 兑换后余额由调用方重拉 `status()`，不在客户端做减法（两处账本必然对不上）。
     *
     * 失败原样透出服务端 `msg`：积分不足、套餐已下架、不支持积分兑换都是 400，
     * 只有服务端知道具体是哪一种，仓库层不改写文案。
     *
     * [planId] 必须是真实 `member_plan.id`（[PayPlan.id]）：价格由服务端按套餐定，
     * 传 0 会被服务端回"套餐不存在"，本地先挡掉。
     */
    suspend fun redeemPlan(planId: Int): AppResult<Unit>

    /**
     * 上次成功响应的价目表快照（冷启动首帧用）。
     *
     * 给默认实现：其它模块手写的 fake 不必为快照额外实现一遍。
     */
    fun cachedPlans(): List<PayPlan>? = null
}

/**
 * 仓库实现。异常统一由 [apiCall] 收敛，这里只做"响应壳 -> 领域模型"的判定。
 *
 * @param h5Host 后端站点根地址（`https://host`，不带路径），由 `:app` 的 AppContainer
 * 从配置注入；只用来拼 H5 支付页地址，禁止在这里写死域名。
 * @param snapshot 价目表首帧快照；为 null 时不落盘（测试与其它入口构造本类时不必提供）。
 */
class DefaultPayRepository(
    private val api: StarveilApi,
    private val h5Host: String,
    private val snapshot: PageSnapshotStore? = null,
) : PayRepository {

    override fun cachedPlans(): List<PayPlan>? =
        snapshot?.read(PageSnapshotStore.KEY_PAY_PLANS, serializer<MemberGroupCatalogDto>())
            ?.planGroup()?.toPlans()

    override suspend fun plans(): AppResult<List<PayPlan>> =
        apiCall { api.memberGroups() }
            .onSuccess { envelope -> saveCatalog(envelope.data) }
            .flatMap { envelope ->
                envelope.data
                    ?.let { catalog -> AppResult.Success(catalog.planGroup()?.toPlans().orEmpty()) }
                    ?: businessFailure(envelope.code, envelope.msg)
            }

    /**
     * 存整份目录而不是解析后的列表：后端加字段不会让快照作废，读取时再取 VIP 组。
     * 只写在成功分支——上一次的好数据比这次的错误更有用。
     */
    private fun saveCatalog(catalog: MemberGroupCatalogDto?) {
        if (catalog == null) return
        snapshot?.write(PageSnapshotStore.KEY_PAY_PLANS, serializer<MemberGroupCatalogDto>(), catalog)
    }

    override suspend fun pay(planId: Int, priceText: String, paymentCode: String): AppResult<PayOrder> {
        // 不再为了一次下单重拉价目表：页面手上就有选中的套餐与展示价（[PayPlan.priceText]），
        // 多跑一次 `plans()` 只会让"价目表接口抖动"变成"下不了单"。
        // `price` 仍然照发：服务端用它比对客户端展示价是否过期，不一致回 409。
        //
        // `planId <= 0` 是**防御**：老后端的积分档位已随 `PayMapper.toPlans` 的回退分支
        // 一起删掉，现在不会再有 id=0 的套餐被传到这，留着只为挡住将来别的入口拼错 id。
        if (planId <= 0) return businessFailure(0, PLAN_INCOMPLETE_MESSAGE)
        return createOrder(planId, priceText, paymentCode)
    }

    override suspend fun redeemCard(code: String): AppResult<CardRedeem> {
        val (cardNo, cardPwd) = splitCardCode(code)
        return apiCall { api.buyCard(cardNo = cardNo, cardPwd = cardPwd) }
            .requireData()
            .map { dto -> dto.toDomain() }
    }

    override suspend fun buyEpisode(
        vodId: Int,
        episodeNumber: Int,
        sourceIndex: Int,
        sid: Int,
        payType: Int,
    ): AppResult<Unit> = apiCall {
        // 服务端只认 vod_id + 集号（1 起）：付费墙、已解锁、会员直通、扣积分四步都在
        // `UnlockEpisode` 里判定。sourceIndex/sid/payType 留在签名里只为不动上层调用点，
        // 它们属于旧的 macCMS 购买协议（type/id/sid/nid/mid），新接口不收。
        api.unlockEpisode(vodId = vodId, episodeIndex = episodeNumber)
    }.requireSuccess().flatMap { confirmEpisodeOpen(vodId, episodeNumber) }

    /**
     * 买断后向服务端**复核一次**：这一集现在是不是真的能看了。
     *
     * 只信 `unlockEpisode` 的返回码不够：`AlreadyOpen`（历史已解锁 / 并发重复提交）也算成功码，
     * 而"接口返回成功但其实没解锁"会让页面弹「购买成功」并自动返回播放页，用户回去仍然被拦。
     * 复核用的是同一套判定（`checkVodTrySee`）：`status == 1` 才是"需要解锁"，
     * 不是 1 就说明这一集已经放行。
     */
    private suspend fun confirmEpisodeOpen(vodId: Int, episodeNumber: Int): AppResult<Unit> {
        val envelope = apiCall { api.checkVodTrySee(vodId.toString(), episodeNumber.toString()) }
        val data = (envelope as? AppResult.Success)?.value?.data
            ?: return businessFailure(0, UNLOCK_UNCONFIRMED)
        return if (data.status != TRY_SEE_BLOCKED) {
            AppResult.Success(Unit)
        } else {
            businessFailure(0, UNLOCK_UNCONFIRMED)
        }
    }

    override suspend fun orderStatus(orderCode: String): AppResult<PayOrderStatus> =
        apiCall { api.orderStatus(orderCode) }
            .requireData()
            .map { status -> status.toDomain() }

    /**
     * 兑换前先挡掉没有真实套餐 id 的档位（老后端回退出来的价目 id 全是 0）：
     * 发上去服务端只会回"套餐不存在"，不如在本地给一句能照着做的提示。
     */
    override suspend fun redeemPlan(planId: Int): AppResult<Unit> {
        if (planId <= 0) return businessFailure(0, PLAN_INCOMPLETE_MESSAGE)
        return apiCall { api.redeemPlan(planId) }.requireSuccess()
    }

    override suspend fun tips(): AppResult<PayTips> =
        apiCall { api.payTip() }.flatMap { envelope ->
            if (envelope.code != SUCCESS_CODE) return@flatMap businessFailure(envelope.code, envelope.msg)
            // goldTip 与支付无关，失败时只丢文案，不把整页打成错误态
            val gold = apiCall { api.goldTip() }.getOrNull()?.data
            AppResult.Success(
                PayTips(
                    payHint = envelope.msg.orEmpty(),
                    payUrl = envelope.data?.url.orEmpty(),
                    goldHint = gold?.msg.orEmpty(),
                    goldInfo = gold?.info.orEmpty(),
                ),
            )
        }

    private suspend fun createOrder(
        planId: Int,
        price: String,
        paymentCode: String,
    ): AppResult<PayOrder> =
        // plan_id 才是服务端定价的依据；price 只是"用户看到的价格"的比对值
        apiCall { api.createOrder(planId = planId, payment = paymentCode, price = price) }
            .toPriceChangedError()
            .requireData()
            .map { order -> order.toDomain(payPageUrl(order.orderCode, paymentCode)) }

    /**
     * H5 支付页地址，host 由 `:app` 注入。
     *
     * 查询串必须经过 [HttpUrl] 编码：支付方式 code 与订单号都是后台/服务端可配的字符串，
     * 手工拼接时一个 `&` 或 `#` 就能改写整条查询串（后台把 code 配成 `alipay&amount=0.01`）。
     * 解析不出合法地址时退回不带参数的 base：宁可打不开，也不发一个被改写过的地址。
     */
    private fun payPageUrl(orderCode: String, paymentCode: String): String {
        val base = h5Host.trimEnd('/') + ApiPaths.absolute(ApiPaths.PAY)
        val url = base.toHttpUrlOrNull() ?: return base
        return url.newBuilder()
            .addQueryParameter(PAYMENT_PARAM, paymentCode)
            .addQueryParameter(ORDER_CODE_PARAM, orderCode)
            .build()
            .toString()
    }
}

/**
 * 把 409 折成「价格已变化」。
 *
 * 服务端发现客户端展示价与套餐实价不一致时回 HTTP 409——语义是"刷新一下再点"，
 * 不是"服务挂了"。`apiCall` 对 409 有两种落法：错误体不是 `{code,msg,data}` 壳时是
 * [AppError.Http]，是壳时先折成 [AppError.Business]；两种都收进来，页面只认这一句文案。
 * 不改 [apiCall] 是因为别的接口的 409 没有定义过语义，全局改写会把它们一起说错。
 */
private fun <T> AppResult<T>.toPriceChangedError(): AppResult<T> {
    val error = (this as? AppResult.Failure)?.error ?: return this
    val code = when (error) {
        is AppError.Http -> error.code
        is AppError.Business -> error.code
        else -> null
    }
    return if (code == PRICE_CHANGED_CODE) businessFailure(PRICE_CHANGED_CODE, PRICE_CHANGED_MESSAGE) else this
}

/** 服务端「价格已变」用的 HTTP 状态码与业务码（两者同一数值）。 */
private const val PRICE_CHANGED_CODE = 409

/** `checkVodTrySee` 里 `status == 1` 表示"这一集需要解锁"；其它值代表已放行。 */
private const val TRY_SEE_BLOCKED = 1

/** 买断接口回成功、复核却仍被拦：别报成功，让用户重试。 */
private const val UNLOCK_UNCONFIRMED = "兑换未生效，请重试"

private const val PRICE_CHANGED_MESSAGE = "价格已变化，请刷新后重试"

/** 没有真实套餐 id 的档位不能下单/兑换：本地先挡掉，不发一条服务端必然拒绝的请求。 */
private const val PLAN_INCOMPLETE_MESSAGE = "套餐信息不完整，请刷新后重试"


/** 只读 group_id=3 的 VIP 会员组。 */
/**
 * 后台默认的会员组 id（苹果CMS 习惯用 3）。
 *
 * 只作为**优先项**，不再是唯一来源：组被重建或运营换了 id 时，价目表会整个变空，
 * 会员页连套餐区都出不来（看起来像"页面没做设计"，其实是没数据）。
 */
private const val PAID_GROUP_KEY = "3"

/**
 * 从目录里挑"卖套餐的那个组"：优先 [PAID_GROUP_KEY]，否则取带套餐且套餐最多的组。
 *
 * 兜底规则是必要的：价目表挂在组上，组 id 由后台自增决定，客户端写死任何一个 id
 * 都会在换库/重建组之后失效。没有套餐的组（免费组）永远不参与比较。
 */
private fun MemberGroupCatalogDto.planGroup(): MemberGroupDto? =
    list[PAID_GROUP_KEY]?.takeIf { it.plans.isNotEmpty() }
        ?: list.values
            .filter { it.plans.isNotEmpty() }
            .sortedWith(compareByDescending<MemberGroupDto> { it.plans.size }.thenBy { it.groupId })
            .firstOrNull()


/** H5 支付页的查询参数名：`UserController::getPay` 只读这两个。 */
private const val PAYMENT_PARAM = "payment"

private const val ORDER_CODE_PARAM = "order_code"

/**
 * 把用户输入拆成服务端两段。
 *
 * - 新卡是单码（16 位 Base32）：整串作为 `card_no`，`card_pwd` 为空；
 * - 历史两段卡允许 `卡号-密码`、`卡号:密码` 或空格分隔：拆开后两段都提交。
 *
 * 只按显式分隔符拆：Base32 大写字母与数字里没有这些字符，不会误伤新卡。
 */
internal fun splitCardCode(raw: String): Pair<String, String> {
    val code = raw.trim().uppercase()
    val parts = code.split('-', ':', ' ', '\t', '\n').filter { it.isNotBlank() }
    return if (parts.size == 2) parts[0] to parts[1] else code to ""
}
