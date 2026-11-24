package com.starveil.feature.pay

/**
 * 支付页路由，供 `:app` 的 NavHost 汇总注册（AGENTS.md 第 8 节：feature 只提供路由，
 * 不持有 NavController）。
 *
 * 支付曾是 ViewPager 两页（充值 / 会员），单集购买则藏在播放页的 `payPlay()` 里。
 * 新版合成一个目的地，用 [ARG_PAY_MODE] 区分会员与单集，避免两套支付 UI。
 */
const val PAY_ROUTE = "pay"

/** 会员/充值（`membership`）或单集购买（`episode`）。 */
const val ARG_PAY_MODE = "payMode"

/** 单集购买的影片 id。 */
const val ARG_VOD_ID = "vodId"

/** 影片名：兑换页要给用户看片名，不能把 id 摆上去。 */
const val ARG_VOD_NAME = "vodName"

/** 条目名：来源站原样给的「正片」「英语版」「第 5 集」…，兑换页第二行用它。 */
const val ARG_EPISODE_TITLE = "episodeTitle"

/** 单集购买的集数（后端 `nid`，1 起）。 */
const val ARG_EPISODE_NUMBER = "episodeNumber"

/** 播放源下标，0 起。 */
const val ARG_SOURCE_INDEX = "sourceIndex"

/** 播放源的后端主键（sid），1 起；0 = 没拿到，由仓库退回「下标 + 1」。 */
const val ARG_SOURCE_SID = "sourceSid"

const val PAY_MODE_MEMBERSHIP = "membership"
const val PAY_MODE_EPISODE = "episode"

/**
 * 单集买断成功后写回**上一页** `savedStateHandle` 的 key（支付页 → 播放页）。
 *
 * 放导航层而不是塞进某一页的业务状态：写的一方（支付路由）和读的一方（播放路由）
 * 都在 `:app`，这个字符串是两者之间的约定，两处必须用同一个常量。
 */
const val RESULT_EPISODE_UNLOCKED = "episode_unlocked"

/** NavHost 注册用的带占位符路由；参数全部可选，缺省即会员模式。 */
const val PAY_ROUTE_PATTERN: String =
    "$PAY_ROUTE?$ARG_PAY_MODE={$ARG_PAY_MODE}" +
        "&$ARG_VOD_ID={$ARG_VOD_ID}" +
        "&$ARG_VOD_NAME={$ARG_VOD_NAME}" +
        "&$ARG_EPISODE_TITLE={$ARG_EPISODE_TITLE}" +
        "&$ARG_EPISODE_NUMBER={$ARG_EPISODE_NUMBER}" +
        "&$ARG_SOURCE_INDEX={$ARG_SOURCE_INDEX}" +
        "&$ARG_SOURCE_SID={$ARG_SOURCE_SID}"

/**
 * 生成跳转地址。两个入口：
 * - [payRoute]()：会员/充值
 * - [payRoute] 带影片与集数：单集购买
 */
fun payRoute(
    mode: String = PAY_MODE_MEMBERSHIP,
    vodId: Int = 0,
    vodName: String = "",
    episodeTitle: String = "",
    episodeNumber: Int = 0,
    sourceIndex: Int = 0,
    sid: Int = 0,
): String = "$PAY_ROUTE?$ARG_PAY_MODE=$mode" +
    "&$ARG_VOD_ID=$vodId" +
    "&$ARG_VOD_NAME=${encodeArg(vodName)}" +
    "&$ARG_EPISODE_TITLE=${encodeArg(episodeTitle)}" +
    "&$ARG_EPISODE_NUMBER=$episodeNumber" +
    "&$ARG_SOURCE_INDEX=$sourceIndex" +
    "&$ARG_SOURCE_SID=$sid"

/** 片名/条目名可能带 `&`、空格、`=`，进 query 前必须编码，否则整条路由会被截断。 */
private fun encodeArg(value: String): String =
    java.net.URLEncoder.encode(value, java.nio.charset.StandardCharsets.UTF_8.name())

/** 从导航参数还原 [PayArgs]；缺参数时按会员模式处理。 */
fun payArgs(
    mode: String?,
    vodId: Int,
    episodeNumber: Int,
    sourceIndex: Int,
    // 老调用方（短剧竖屏入口）没有 sid，默认 0 时回退到下标推导
    sid: Int = 0,
    vodName: String? = null,
    episodeTitle: String? = null,
): PayArgs = PayArgs(
    mode = PayMode.fromRoute(mode),
    vodId = vodId,
    vodName = vodName.orEmpty(),
    episodeTitle = episodeTitle.orEmpty(),
    // 集号归一在这里：老路由（含系统恢复出来的旧参数）里电影是 0，
    // 直接透传会让兑换按钮永远置灰，后端也会按非法 nid 拒单
    episodeNumber = episodeNumber.coerceAtLeast(MIN_EPISODE_NUMBER),
    sourceIndex = sourceIndex,
    sid = sid,
)

/** 后端只认 nid ≥ 1；电影在来源站里没有集号，路由还原时统一按第 1 集处理。 */
private const val MIN_EPISODE_NUMBER = 1
