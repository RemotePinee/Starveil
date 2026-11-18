package com.starveil.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 试看判定结果，来自 `v1.user/checkVodTrySee`（
 *
 * 外层已经是 `{code,msg,data}` 壳，`data` 里**还有一层自己的 code/msg**：
 * 后端 bean 自己声明了 code/msg，而播放页取的又是 `result.getData()`
 * 且旧样例是 `code:1` / `msg:"开启试看模式"`，
 * 说明内层 code 是播放页提示码，不是成功判定，别拿来判 `== 200`。
 *
 * - `trysee_seconds`：可看时长**秒数**。后端把影片级秒数与两个分钟配置按
 *   `vod.try_see_seconds` > `trysee_minutes` > `cdn_trysee_minutes` 的优先级换算成秒；
 *   `0` = 没有可看窗口（后台没配试看、或用户已解锁）。**CDN 没接通时照样发窗口**——
 *   那种部署靠客户端到点停播，没有服务端 403 兜底、抓包可绕过；
 *   "CDN 关就该发 0"不是约定，别当回归改回去；
 * - `trysee`：**已废弃**，服务端恒发 0，只为老客户端的键位兼容留着，这里不读它；
 * - `status`：单一开关，0 免费 / 1 需解锁（2 是历史取值，服务端不再下发）；
 * - `user_video`：剩余免费次数，> 0 时即使 status 是 1 也放行；
 * - `member_enabled` / `can_vip` / `can_points` / `can_ad` / `points_price`：
 * 服务端给播放器浮层的**按钮能力位**。会员关闭时 `can_vip=0`，客户端据此少渲染一个按钮，
 * 不再自己拿开关判断；`can_ad` 只表示广告总开关开着，广告位与素材由客户端按
 * `startup.ads.sdk_excitation` 自己判（服务端不回答"有没有料"）。
 *
 * 前三个数字后端 bean 都声明为 int，这里按 int 收；后端若改发字符串会走解析失败，
 * 而不是静默变成 0。新字段用可空类型，老后端不下发时由 mapper 回退旧行为。
 */
@Serializable
data class TrySeeDto(
    @SerialName("code") val code: Int = 0,
    @SerialName("msg") val msg: String? = null,
    /**
     * 已废弃：服务端恒发 0，分钟口径作废。时长一律读 [trySeeSeconds]，别让两条路并存。
     */
    @SerialName("trysee") val legacyTrySee: Int = 0,
    @SerialName("trysee_seconds") val trySeeSeconds: Int = 0,
    @SerialName("status") val status: Int = 0,
    @SerialName("user_video") val freeCount: Int = 0,
    @SerialName("member_enabled") val memberEnabled: Int? = null,
    @SerialName("can_vip") val canVip: Int? = null,
    @SerialName("can_points") val canPoints: Int? = null,
    @SerialName("can_ad") val canAd: Int? = null,
    @SerialName("points_price") val pointsPrice: Int = 0,
)
