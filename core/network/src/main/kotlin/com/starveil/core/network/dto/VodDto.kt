package com.starveil.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 影片 DTO。字段名保持后端 snake_case，用 @SerialName 逐个显式标注，
 * 不依赖命名策略，避免后端换字段名时静默变成 null。
 *
 * 所有字段都有默认值：后端经常缺字段（例如 Vodad 少 sdkad、jiexi_key），
 * 缺字段必须能反序列化成功，由业务层决定降级。
 */
@Serializable
data class VodDto(
    @SerialName("vod_id") val id: Int = 0,
    @SerialName("vod_name") val name: String = "",
    @SerialName("vod_pic") val poster: String? = null,
    /** 横版海报。详情页 16:9 顶部图与继续观看的横卡优先用它，空则退回 poster。 */
    @SerialName("vod_pic_slide") val backdrop: String? = null,
    @SerialName("vod_remarks") val remarks: String? = null,
    @SerialName("vod_year") val year: String? = null,
    @SerialName("vod_area") val area: String? = null,
    @SerialName("vod_score") val score: String? = null,
    @SerialName("vod_blurb") val blurb: String? = null,
    /** 播放次数：榜单接口里是该时间窗内的热度，其它接口是累计值。 */
    @SerialName("vod_hits") val hits: Int = 0,
    /**
     * 后端 `type_id`，`VodBean.type_id` 的同名 int 字段。
     * 详情页用它拉「相关推荐」（旧 传 `mVodBean.type_id`）。
     */
    @SerialName("type_id") val typeId: Int = 0,
    /**
     * 后端新下发的分类名（`mac_type.type_name`），由插件按 type_id 批量查出来。
     * 后端没有这个字段，默认 null，UI 不得据 null 推断"无分类"以外的含义。
     */
    @SerialName("type_name") val typeName: String? = null,
    /**
     * 后端 `type_parent_name`，父分类名（`mac_type.type_pid` 那一级）。
     * 老后端不返回该字段，默认 null；父分类是根或已删时后端给空串。
     * 两者都当"没有父分类"，播放页只显示一个标签。
     */
    @SerialName("type_parent_name") val typeParentName: String? = null,
    @SerialName("vod_play_list") val playSources: List<PlaySourceDto> = emptyList(),

    /**
     * 付费墙判定降级（后端 `gate_degraded`），只可能在详情接口出现。
     *
     * 服务端判定失败（解锁记录查不到、判定条数与集数对不上）时置真，并把所有集按
     * "锁住 + url 清空"下发——这种响应和"真的没买"长得一模一样，已付费用户只会看到
     * 会员失效。客户端据此提示「播放信息获取失败，正在重试」并自动重拉一次详情。
     * 后端用 omitempty，判定正常时整个键不出现，所以缺省即 false。
     */
    @SerialName("gate_degraded") val gateDegraded: Boolean = false,
)

@Serializable
/*
 * 播放线路。
 *
 * `from` 是线路标识（vod_play_from 的标签，如 hema / ncat / youku），
 * `show` 是给人看的名字（后端 vodplayer.show_name），`needParse` 决定这条线路
 * 是直链播放还是要拼 `parseUrl` 走解析——三项都在后端「播放器」页维护。
 *
 * 老后端不返回后三项时：show 为空（UI 回落显示 from），needParse=0（按直链播）。
 */
data class PlaySourceDto(
    @SerialName("sid") val sid: Int = 0,
    @SerialName("from") val from: String = "",
    @SerialName("show") val show: String = "",
    @SerialName("need_parse") val needParse: Int = 0,
    /**
     * 这条线路在后台「播放器」页有配置。
     *
     * `need_parse=0` 与"没有配置"在下发值上一样，只有这个标记能区分：
     * 有配置就按配置播（ps=0 直链、ps=1 解析）；没有配置才沿用按 URL 正则猜的老逻辑。
     * 老后端不返回该字段时默认 false（继续走正则兜底）。
     */
    @SerialName("has_player") val hasPlayer: Boolean = false,
    /** 网页型解析地址；Web 端 iframe、App 端 WebView 嗅探。 */
    @SerialName("parse_url") val parseUrl: String = "",
    /** JSON 解析接口；App 优先用它（能拿音轨/官方弹幕），Web 端不支持。 */
    @SerialName("parse_json_url") val parseJsonUrl: String = "",
    @SerialName("tip") val tip: String = "",
    @SerialName("url_count") val urlCount: Int = 0,
    @SerialName("urls") val urls: List<PlayUrlDto> = emptyList(),
    @SerialName("player_info") val playerInfo: PlayerInfoDto = PlayerInfoDto(),
)

@Serializable
data class PlayUrlDto(
    @SerialName("nid") val nid: Int = 0,
    @SerialName("name") val name: String = "",
    /**
     * 播放地址。付费墙打开且这一集未解锁时是**空串**——
     * 服务端不再下发原始地址，试看窗口内的地址带签名且会到点 403。
     */
    @SerialName("url") val url: String = "",
    /**
     * 这一集是否被付费墙锁住。
     *
     * 与 `url` 为空不是一回事：有试看窗口时 `url` 有值、`locked` 仍为 true
     * （能播前 N 分钟）。播放页据此决定进"解锁/试看"面板而不是报解析失败。
     */
    @SerialName("locked") val locked: Boolean = false,
)

/**
 * 后端只透传字符串，语义由客户端约定，详见 PlayerInfo 领域模型的注释。
 */
@Serializable
data class PlayerInfoDto(
    @SerialName("parse2") val parse2: String? = null,
    @SerialName("features") val features: String? = null,
    @SerialName("issethead") val issetHead: String? = null,
    @SerialName("headers") val headers: String? = null,
    // 红果 CENC 解密：0=关（默认） 1=开；match 是逗号分隔的识别规则
    @SerialName("hongguo") val hongguo: String? = "0",
    @SerialName("hongguo_match") val hongguoMatch: String? = null,
    /**
     * 这条线路是否有集被付费墙锁住（"1"/"0"，与 [hongguo] 同一套字符串风格）。
     *
     * 用于在选集列表上直接标"锁"，不必逐集看 [PlayUrlDto.locked]。
     */
    @SerialName("play_locked") val playLocked: String? = null,
)
