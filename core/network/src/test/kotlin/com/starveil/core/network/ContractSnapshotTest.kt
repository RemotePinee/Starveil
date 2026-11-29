package com.starveil.core.network

import com.starveil.core.network.dto.AdCompleteDto
import com.starveil.core.network.dto.AdProgressDto
import com.starveil.core.network.dto.AdSessionDto
import com.starveil.core.network.dto.AvatarDto
import com.starveil.core.network.dto.BuyCardResultDto
import com.starveil.core.network.dto.CommentListDto
import com.starveil.core.network.dto.DanmuListDataDto
import com.starveil.core.network.dto.DeviceLoginDto
import com.starveil.core.network.dto.FavoriteDto
import com.starveil.core.network.dto.GoldTipDto
import com.starveil.core.network.dto.GroupUpgradeDto
import com.starveil.core.network.dto.HomeBannerListDto
import com.starveil.core.network.dto.HomeBlockListDto
import com.starveil.core.network.dto.HomeLinkListDto
import com.starveil.core.network.dto.HomePushDto
import com.starveil.core.network.dto.HomeSpotlightDto
import com.starveil.core.network.dto.LivePageDto
import com.starveil.core.network.dto.MemberGroupCatalogDto
import com.starveil.core.network.dto.MessageListDto
import com.starveil.core.network.dto.OrderDto
import com.starveil.core.network.dto.OrderStatusDto
import com.starveil.core.network.dto.PageDto
import com.starveil.core.network.dto.PayTipDto
import com.starveil.core.network.dto.PointsTaskListDto
import com.starveil.core.network.dto.RankBoardDto
import com.starveil.core.network.dto.RankCatalogDto
import com.starveil.core.network.dto.ScoreDto
import com.starveil.core.network.dto.ShareInfoDto
import com.starveil.core.network.dto.SignStateDto
import com.starveil.core.network.dto.StartupDto
import com.starveil.core.network.dto.TopicDetailDto
import com.starveil.core.network.dto.TopicDto
import com.starveil.core.network.dto.TrySeeDto
import com.starveil.core.network.dto.UserInfoDto
import com.starveil.core.network.dto.VersionDto
import com.starveil.core.network.dto.VideoProgressDto
import com.starveil.core.network.dto.VideoProgressListDto
import com.starveil.core.network.dto.VodDto
import com.starveil.core.network.dto.VodTypeListDto
import com.starveil.core.network.dto.WithdrawApplyResultDto
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 客户端 ↔ 后端契约快照。
 *
 * 快照在 `src/test/resources/contract/<接口路径>.json`，每份文件是一个接口真实下发的
 * `data` 部分。**唯一来源是 Go 侧** `starveil-server/internal/transport/dto/testdata/contract`，
 * 由那边的 `TestContract` 从 dto 包里的具名 struct 生成；本文件只消费，不手改
 * （要更新就跑 `starveil-server/scripts/sync-contract.sh`）。
 *
 * 两种断言缺一不可：
 * - 解析不抛异常——抓字段名拼错、类型变化（string vs Long、bool vs Int、数组 vs Map）；
 * - 关键字段等于样本里的非默认值——抓"能解析但读出来是 0/空"这类静默失败。
 *   客户端 DTO 每个字段都有默认值，只断言"解析成功"永远测不出漂移。
 *
 * Json 配置与 [ApiClient] 保持一致，否则测出来的行为不是线上行为。
 */

/** 快照文件名（不含 .json），按接口路径派生；同名路径的两种动词用 .get/.post/.delete 区分。 */
private val FIXTURE_NAMES = listOf(
    "v1.main.startup", "v1.main.version", "v1.main.banner", "v1.main.category", "v1.main.links",
    "v1.main.featured", "v1.main.hot", "v1.main.guess", "v1.main.push", "v1.main.messages",
    "v1.main.messageRead", "v1.vod", "v1.vod.detail", "v1.vod.types", "v1.vod.vodphb",
    "v1.vod.vodPhbAll", "v1.vod.videoProgress.get", "v1.vod.videoProgress.post",
    "v1.topic.topicList", "v1.topic.topicDetail", "v1.zhibo", "v1.zhibo.group",
    "v1.auth.login", "v1.auth.register", "v1.auth.deviceLogin", "v1.auth.registerSms",
    "v1.auth.findpasssms", "v1.auth.findpass", "v1.user.detail", "v1.user.index",
    "v1.user.sign.get", "v1.user.sign.post", "v1.user.task.get", "v1.user.task.post",
    "v1.user.shareScore", "v1.user.shareInfo", "v1.user.viewSeconds", "v1.user.favs",
    "v1.user.ulog.post", "v1.user.ulog.delete", "v1.user.videoProgressList",
    "v1.user.checkVodTrySee", "v1.user.groups", "v1.user.group", "v1.user.buy",
    "v1.user.order.post", "v1.user.order.get", "v1.user.pay", "v1.user.payTip",
    "v1.user.goldTip", "v1.user.goldWithdrawApply", "v1.user.buypopedom",
    "v1.upload.user", "v1.upload.withdraw", "v1.ad.session", "v1.ad.progress", "v1.ad.complete",
    "v1.comment.get", "v1.comment.post", "v1.gbook.get", "v1.gbook.post",
    "v1.danmu.list", "v1.danmu.add",
)

/** data 为 null 的接口：客户端都用 `ApiEnvelopeDto<Unit>` 或可空泛型接，null 就是合法响应。 */
private val NULL_DATA_FIXTURES = listOf(
    "v1.main.messageRead", "v1.vod.videoProgress.post", "v1.auth.registerSms",
    "v1.auth.findpasssms", "v1.user.index", "v1.user.ulog.post", "v1.user.ulog.delete",
    "v1.comment.post", "v1.danmu.add",
)

/** 域列表必须和 Go 侧 contractDomains 一致，否则一边找得到、一边找不到。 */
private val CONTRACT_DOMAINS = listOf(
    "v1.danmu",
    "v1.ad", "v1.auth", "v1.comment", "v1.gbook", "v1.main",
    "v1.topic", "v1.upload", "v1.user", "v1.vod", "v1.zhibo",
)

/** 把 v1.main.hot 拆成 (v1.main, hot)；裸域接口（v1.vod）用域名最后一段当 key。 */
private fun splitFixture(name: String): Pair<String, String> =
    CONTRACT_DOMAINS.firstOrNull { name == it || name.startsWith("$it.") }
        ?.let { domain ->
            val action = name.removePrefix(domain).removePrefix(".")
            domain to action.ifEmpty { domain.substringAfterLast('.') }
        }
        ?: (name to name)

/**
 * 读一个接口的快照。
 *
 * 文件按域聚合：一个域一个文件（`contract/v1.main.json` 里是
 * `{ "hot": {...}, "guess": {...} }`）。一接口一文件会把 git diff 炸成几十条，
 * 改个公共字段就要动六十多个文件。调用方仍然按接口名取，聚合细节只在这一层。
 */
private fun readFixture(name: String): String {
    val (domain, action) = splitFixture(name)
    val text = checkNotNull(
        ContractSnapshotTest::class.java.classLoader?.getResourceAsStream("contract/$domain.json"),
    ) {
        "缺少契约快照 contract/$domain.json：先跑 starveil-server/scripts/sync-contract.sh"
    }.bufferedReader().use { it.readText() }
    val root = ContractSnapshotTest.JSON.parseToJsonElement(text).jsonObject
    return root[action]?.toString()
        ?: error("快照 contract/$domain.json 里没有 $action 这一项")
}

private inline fun <reified T> fixture(name: String): T =
    ContractSnapshotTest.JSON.decodeFromString(readFixture(name))

private fun fixtureElement(name: String) = ContractSnapshotTest.JSON.parseToJsonElement(readFixture(name))

/**
 * 快照总闸门：每份文件都存在、都能解析、`data` 为 null 的接口确实出 null。
 *
 * 单独一个类而不是塞进下面某个域，是因为它守的是"文件本身"而不是某个接口的字段。
 */
class ContractSnapshotTest {

    /** 与 [ApiClient] 同一套宽松配置：老后端缺字段/多字段都不能让解析失败。 */
    internal companion object {
        internal val JSON = Json {
            ignoreUnknownKeys = true
            coerceInputValues = true
            explicitNulls = false
        }
    }

    @Test
    fun everyFixtureParses() {
        assertEquals(63, FIXTURE_NAMES.size)
        assertEquals(63, FIXTURE_NAMES.toSet().size)
        // 逐份解析成 JsonElement：文件缺失或不是合法 JSON 会在这里直接失败。
        FIXTURE_NAMES.forEach { name -> fixtureElement(name) }
    }

    @Test
    fun nullDataFixturesAreNull() {
        NULL_DATA_FIXTURES.forEach { name ->
            assertEquals("$name 的 data 应为 null", "null", fixtureElement(name).toString())
        }
    }

    @Test
    fun omittedOptionalFieldsStillParse() {
        // dto 的 struct 没有 omitempty，快照里字段总是全量；老后端缺字段是真实存在的，
        // 这里手动删掉几个可选键，确认客户端退回默认值而不是整包解析失败。
        val full = fixtureElement("v1.main.startup").jsonObject
        val trimmed = JsonObject(full - "push_enabled" - "ads" - "detail_sections" - "shortplay_categories")
        val startup = JSON.decodeFromString<StartupDto>(trimmed.toString())
        assertNull(startup.pushEnabled)
        assertNull(startup.ads)
        assertNull(startup.detailSections)
        assertEquals(0, startup.shortplayCategories.size)
        assertEquals("night", startup.themeUi)
    }
}

/** v1.main 域：启动配置、版本、轮播、专区、快捷入口、三个卡片位、每日推荐、消息中心。 */
class ContractSnapshotHomeTest {

    @Test
    fun startupParses() {
        val startup = fixture<StartupDto>("v1.main.startup")
        assertEquals("night", startup.themeUi)
        assertEquals("2", startup.homeData)
        assertEquals("25", startup.shortplayTypeId?.content)
        assertEquals(listOf("device", "password"), startup.loginModes)
        assertEquals(2, startup.shortplayCategories.first().children.size)
        assertEquals(2, startup.bottomTabs.size)
        assertTrue(startup.bottomTabs[0].visible)
        assertEquals("wxpay", startup.payments[1].code)
        // 未配置的广告位是 null 对象（不是缺键），配置过的位带真实秒数/间隔。
        assertNull(startup.ads?.startupHtml)
        assertEquals(5, startup.ads?.splash?.seconds)
        assertEquals(6, startup.ads?.feed?.interval)
        assertEquals("tp-9f3c", startup.ads?.tradPlus?.appId)
        // 启动配置里的片源标记：与 v1.ad/session 的 video_url 读同一组设置键
        // （ad_reward_video_upload / ad_reward_video）。服务端以前从不读这两个键，
        // 这个字段恒空串，客户端只能退回自有广告。
        assertEquals("https://cdn.example.com/ad/reward.mp4", startup.ads?.rewardVideoUrl)
        assertEquals(0, startup.detailSections?.comment)
    }

    @Test
    fun versionParses() {
        val version = fixture<VersionDto>("v1.main.version")
        assertEquals(128, version.code)
        assertEquals("1.2.8", version.name)
        assertTrue(version.force)
        assertEquals(64, version.sha256.length)
    }

    @Test
    fun bannerAndBlocksParse() {
        val banners = fixture<HomeBannerListDto>("v1.main.banner")
        assertEquals(2, banners.list.size)
        assertEquals(101, banners.list[1].vodId)
        assertEquals("1", banners.list[0].style)

        val blocks = fixture<HomeBlockListDto>("v1.main.category")
        assertEquals("grid", blocks.list[1].layout)
        assertEquals(2, blocks.list[0].vods.size)
        assertEquals("星幕短剧：先婚后爱", blocks.list[0].vods[0].name)
    }

    @Test
    fun linksParse() {
        val links = fixture<HomeLinkListDto>("v1.main.links")
        assertEquals(2, links.list.size)
        assertEquals("url", links.list[0].targetType)
        assertEquals(101, links.list[1].targetId)
        assertTrue(links.list[0].bg.endsWith("sign.png"))
    }

    @Test
    fun spotlightsParse() {
        val featured = fixture<HomeSpotlightDto>("v1.main.featured")
        assertEquals("编辑精选", featured.title)
        assertEquals(2, featured.vods.size)
        assertEquals("8.6", featured.vods[0].score)
        // 后端允许空标题：UI 按位置决定回退文案，DTO 不替它选。
        assertEquals("", fixture<HomeSpotlightDto>("v1.main.guess").title)
        assertEquals("热度榜", fixture<HomeSpotlightDto>("v1.main.hot").title)
    }

    @Test
    fun pushAndMessagesParse() {
        assertEquals(3, fixture<HomePushDto>("v1.main.push").count)
        val messages = fixture<MessageListDto>("v1.main.messages")
        assertEquals(2, messages.total)
        assertEquals(1, messages.unread)
        assertEquals(1763318400L, messages.list[0].createdAt)
        assertTrue(messages.list[0].force)
        // 第二条已读：与 fixture 的 unread=1 自洽（第一条未读 + 第二条已读）。
        assertTrue(messages.list[1].read)
        assertEquals("vod", messages.list[1].actionType)
    }
}

/** v1.vod 域：列表、详情、分类、两种榜单、播放进度读写。 */
class ContractSnapshotVodTest {

    @Test
    fun vodPageParses() {
        val page = fixture<PageDto<VodDto>>("v1.vod")
        assertEquals(128, page.total)
        assertEquals(2, page.list.size)
        assertEquals(101, page.list[0].id)
        assertEquals("8.6", page.list[0].score)
        assertEquals(25, page.list[0].typeId)
        assertEquals("短剧", page.list[0].typeParentName)
    }

    @Test
    fun vodDetailParses() {
        val detail = fixture<VodDto>("v1.vod.detail")
        // 多源同剧合并后是稠密 sid 0/1/2，最后一条是退役线路（urls 为空但保留行）
        assertEquals(3, detail.playSources.size)
        assertEquals(listOf(0, 1, 2), detail.playSources.map { it.sid })
        assertEquals(2, detail.playSources[0].urlCount)
        assertEquals(2, detail.playSources[0].urls.size)
        assertEquals("第2集", detail.playSources[0].urls[1].name)
        assertEquals("https://jiexi.example.com/?url=", detail.playSources[0].playerInfo.parse2)
        assertEquals(0, detail.playSources[2].urlCount)
        assertTrue(detail.playSources[2].urls.isEmpty())
    }

    @Test
    fun vodTypesParse() {
        val types = fixture<VodTypeListDto>("v1.vod.types")
        assertEquals(2, types.list.size)
        assertEquals("先婚后爱", types.list[0].name)
        assertEquals(20, types.list[0].parentId)
        assertEquals(2, types.list[0].extend?.area?.size)
        // 没配筛选维度的分类出 null，不能被当成"解析失败"。
        assertNull(types.list[1].extend)
    }

    @Test
    fun rankBoardsParse() {
        val board = fixture<RankBoardDto>("v1.vod.vodphb")
        assertEquals(2, board.list.size)
        assertEquals(102, board.list[1].id)

        val catalog = fixture<RankCatalogDto>("v1.vod.vodPhbAll")
        assertEquals(1, catalog.promoted.size)
        assertEquals(2, catalog.groups.size)
        assertEquals("逆袭", catalog.groups[1].typeName)
        assertTrue(catalog.groups[1].typeImage!!.endsWith("26.png"))
    }

    @Test
    fun videoProgressParses() {
        val progress = fixture<VideoProgressDto>("v1.vod.videoProgress.get")
        assertEquals(734, progress.progressSec)
        assertEquals(1763318400L, progress.updatedAt)
        assertEquals(2, progress.episodeIndex)
        assertEquals("甜宠,虐恋", progress.vodClass)
    }
}

/** v1.auth 与用户资料域：登录注册、设备登录、验证码、找回密码、改昵称。 */
class ContractSnapshotAccountTest {

    @Test
    fun loginParses() {
        val user = fixture<UserInfoDto>("v1.auth.login")
        assertEquals(10086, user.userId)
        assertEquals("星幕用户", user.nickName)
        assertEquals(1200, user.points)
        assertEquals("880", user.gold)
        // 这两个字段客户端声明为 Long：后端出字符串会让整包解析失败。
        assertEquals(1763318400L, user.endTime)
        assertEquals(45210L, user.viewSeconds)
        assertEquals("true", user.isVip?.jsonPrimitive?.content)
        assertEquals(3, user.group?.groupId)
    }

    @Test
    fun registerParses() {
        val user = fixture<UserInfoDto>("v1.auth.register")
        assertEquals(10087, user.userId)
        // 刚注册未开通会员：group 是 null、到期时间是 0（0 = 没有到期时间）。
        assertNull(user.group)
        assertEquals(0L, user.endTime)
        assertEquals("false", user.isVip?.jsonPrimitive?.content)
    }

    @Test
    fun deviceLoginParses() {
        val dto = fixture<DeviceLoginDto>("v1.auth.deviceLogin")
        assertEquals(64, dto.token.length)
        assertTrue(dto.token.startsWith("8f14e45f"))
    }

    @Test
    fun findpassReturnsEmptyString() {
        // 这个接口的 data 是空串而不是 null，客户端按 String 收。
        assertEquals("", fixture<String>("v1.auth.findpass"))
    }

    @Test
    fun userDetailParses() {
        val user = fixture<UserInfoDto>("v1.user.detail")
        assertEquals("年度会员", user.group?.groupName)
        assertEquals(1800, user.group?.pointsPerYear)
        assertEquals(",1,3,7,", user.group?.type)
        assertEquals(50, user.pointsFrozen)
    }
}

/** v1.user 活动域：签到、任务、分享、观看时长、收藏、继续观看、试看判定。 */
class ContractSnapshotUserTest {

    @Test
    fun signParses() {
        val state = fixture<SignStateDto>("v1.user.sign.get")
        assertEquals(1, state.signed)
        assertEquals(1200, state.points)
        assertEquals(20, state.signPoints)
        // POST 签到回 String 型 score，不是对象。
        assertEquals("20", fixture<ScoreDto>("v1.user.sign.post").score)
    }

    @Test
    fun taskParses() {
        val tasks = fixture<PointsTaskListDto>("v1.user.task.get")
        assertEquals(2, tasks.list.size)
        assertEquals("watch", tasks.list[0].key)
        assertEquals(1, tasks.list[0].done)
        assertEquals(1, tasks.list[0].target)
        assertEquals(0, tasks.list[0].claimed)
        assertEquals(1, tasks.list[1].claimed)
        assertEquals("10", fixture<ScoreDto>("v1.user.task.post").score)
    }

    @Test
    fun shareAndWatchScoreParse() {
        assertEquals("5", fixture<ScoreDto>("v1.user.shareScore").score)
        assertEquals("10", fixture<ScoreDto>("v1.user.viewSeconds").score)
        val share = fixture<ShareInfoDto>("v1.user.shareInfo")
        assertTrue(share.url.endsWith("uid=10086"))
        assertEquals("", share.logo)
    }

    @Test
    fun favoritesParse() {
        val page = fixture<PageDto<FavoriteDto>>("v1.user.favs")
        assertEquals(2, page.list.size)
        assertEquals(101, page.list[0].vodId)
        assertEquals("星幕短剧：先婚后爱", page.list[0].title)
        assertEquals(1763318400L, page.list[0].createdAt)
    }

    @Test
    fun recentProgressParses() {
        val list = fixture<VideoProgressListDto>("v1.user.videoProgressList")
        assertEquals(2, list.list.size)
        assertEquals(102, list.list[1].vodId)
        assertEquals(95, list.list[1].progressSec)
        assertEquals(1763232000L, list.list[1].updatedAt)
    }

    @Test
    fun trySeeParses() {
        val trySee = fixture<TrySeeDto>("v1.user.checkVodTrySee")
        assertEquals(360, trySee.trySeeSeconds)
        assertEquals(1, trySee.status)
        assertEquals(1, trySee.memberEnabled)
        assertEquals(0, trySee.canPoints)
        // 能力位为 null 表示老后端没下发，与"下发了 0"是两回事。
        assertNull(trySee.canAd)
        assertEquals(60, trySee.pointsPrice)
    }
}

/** 交易与广告域：价目表、会员升级、卡密、订单、支付提示、上传、激励视频。 */
class ContractSnapshotCommerceTest {

    @Test
    fun memberGroupsParse() {
        val catalog = fixture<MemberGroupCatalogDto>("v1.user.groups")
        // list 是对象（键是组 id）而不是数组：按数组解会整包失败。
        assertEquals(2, catalog.list.size)
        assertEquals("年度会员", catalog.list.getValue("3").groupName)
        assertEquals(1800, catalog.list.getValue("3").pointsYear)
        assertEquals("开通成功", fixture<GroupUpgradeDto>("v1.user.group").msg)
    }

    @Test
    fun buyCardParses() {
        val card = fixture<BuyCardResultDto>("v1.user.buy")
        assertEquals("group", card.cardType)
        assertEquals(30, card.cardValue)
        assertEquals(3, card.groupId)
        assertEquals(1763404800L, card.membershipEnd)
        assertTrue(card.msg.startsWith("充值成功"))
    }

    @Test
    fun ordersParse() {
        val created = fixture<OrderDto>("v1.user.order.post")
        assertEquals("SP202611160001", created.orderCode)
        assertEquals("30.00", created.orderPrice)
        assertEquals(1763318400L, created.orderTime)

        val status = fixture<OrderStatusDto>("v1.user.order.get")
        assertEquals(1, status.orderStatus)
        assertEquals("alipay", status.orderPayType)
        assertEquals(1763318520L, status.orderPayTime)
        assertEquals(300, status.orderPoints)
    }

    @Test
    fun payRedirectsToCashier() {
        // 客户端把本接口的 URL 直接交给系统浏览器，响应是 **302 跳收银台**，没有 JSON body。
        // 快照钉住"跳到哪里"：收银台脚本与订单号必须出现在 Location 里，
        // 参数名或拼接方式一改，这条就红。
        val pay = fixtureElement("v1.user.pay").jsonObject
        assertEquals("302", pay.getValue("status").jsonPrimitive.content)
        val location = pay.getValue("location").jsonPrimitive.content
        assertTrue(location.contains("submit.php"))
        assertTrue(location.contains("out_trade_no"))
    }

    @Test
    fun tipsParse() {
        assertEquals("https://pay.example.com/index", fixture<PayTipDto>("v1.user.payTip").url)
        val gold = fixture<GoldTipDto>("v1.user.goldTip")
        assertTrue(gold.msg!!.startsWith("最低提现"))
        assertTrue(gold.info!!.contains("金币"))
        assertEquals("提交成功", fixture<WithdrawApplyResultDto>("v1.user.goldWithdrawApply").info)
        assertEquals("开通成功", fixture<String>("v1.user.buypopedom"))
    }

    @Test
    fun uploadsParse() {
        val avatar = fixture<AvatarDto>("v1.upload.user")
        assertEquals("/upload/avatar/10086_1763318400.jpg", avatar.file)
        val qrcode = fixture<AvatarDto>("v1.upload.withdraw")
        assertTrue(qrcode.file.startsWith("/upload/withdraw/"))
    }

    @Test
    fun adRewardParses() {
        val session = fixture<AdSessionDto>("v1.ad.session")
        assertTrue(session.token.isNotBlank())
        assertEquals(15, session.seconds)
        // 片源以前恒空（handler 只填 token/seconds），这里钉住"会话真的带片源"：
        // 空串会让客户端退回自有素材，但配置了片源却不下发就是白配。
        assertTrue(session.videoUrl.endsWith(".mp4"))
        assertEquals(1, fixture<AdProgressDto>("v1.ad.progress").ok)
        assertEquals(1, fixture<AdCompleteDto>("v1.ad.complete").unlocked)
    }
}

/** 内容域：专题、直播、评论、留言、CMS 弹幕。 */
class ContractSnapshotContentTest {

    @Test
    fun topicsParse() {
        val page = fixture<PageDto<TopicDto>>("v1.topic.topicList")
        assertEquals(6, page.total)
        assertEquals(2, page.list.size)
        // topic_id 在客户端是 String（旧页面塞进 Intent 传下去），出数字会解析失败。
        assertEquals("11", page.list[0].id)
        val detail = fixture<TopicDetailDto>("v1.topic.topicDetail")
        assertEquals("甜宠", detail.tag)
        assertEquals(2, detail.vods.size)
    }

    @Test
    fun liveParses() {
        val live = fixture<LivePageDto>("v1.zhibo")
        assertEquals(42, live.total)
        assertEquals(2, live.groups.size)
        assertEquals(2, live.list.size)
        // 频道号超过 Int 范围，DTO 必须声明成 Long。
        assertEquals(6000000001L, live.list[0].id)
        assertEquals("央视频道", live.list[0].group)
        assertEquals(8, live.groups[1].count)
    }

    @Test
    fun liveGroupsParse() {
        // 客户端的分类栏已合并进 v1.zhibo，没有单独的 list 壳 DTO，只断言形状。
        val groups = fixtureElement("v1.zhibo.group").jsonObject.getValue("list").jsonArray
        assertEquals(2, groups.size)
        assertEquals("央视频道", groups[1].jsonObject.getValue("group").jsonPrimitive.content)
        assertEquals("8", groups[1].jsonObject.getValue("count").jsonPrimitive.content)
    }

    @Test
    fun commentsParse() {
        val list = fixture<CommentListDto>("v1.comment.get")
        assertEquals(37, list.total)
        assertEquals(2, list.list.size)
        assertEquals(9001, list.list[0].id)
        assertEquals(1763318400L, list.list[0].createdAt)
        assertEquals("游客", list.list[1].nickName)
    }

    @Test
    fun gbookParses() {
        // 留言板 GET 客户端还没接（只接了 POST），这里按字段形状守住服务端契约：
        // gbook_id 不是 comment_id，created_at 必须是数字时间戳。
        val rows = fixtureElement("v1.gbook.get").jsonObject.getValue("list").jsonArray
        assertEquals(2, rows.size)
        assertEquals("501", rows[0].jsonObject.getValue("gbook_id").jsonPrimitive.content)
        assertEquals("1763318400", rows[0].jsonObject.getValue("created_at").jsonPrimitive.content)
        assertEquals("留言已提交", fixture<String>("v1.gbook.post"))
    }

    @Test
    fun danmuParses() {
        // 快照是接口的 data 部分：分页线索是 list 最后一条的 (danmaku_time, danmaku_id)，没有 page。
        val data = fixture<DanmuListDataDto>("v1.danmu.list")
        assertEquals(1234, data.total)
        assertEquals(2, data.list.size)
        assertEquals(7001, data.list[0].id)
        assertEquals(12.5, data.list[0].time, 0.0)
        assertEquals(88.25, data.list[1].time, 0.0)
        assertEquals(1763318400L, data.list[0].sendTime)
        assertEquals("前方高能", data.list[1].text)
        // danmaku_type / pending 以前被丢弃，现在一路带到 Danmu.type 与"未过审也算本人可见"
        assertEquals(1, data.list[1].type)
        assertTrue(data.list[1].pending)
        // 发送成功 data 为 null，成功只看响应壳的 code（客户端用 ApiEnvelopeDto<Unit> 接）
        assertEquals("null", fixtureElement("v1.danmu.add").toString())
    }
}
