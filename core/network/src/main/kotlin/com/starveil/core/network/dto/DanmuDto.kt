package com.starveil.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * 弹幕列表（`GET v1.danmu` 的 `data` 部分），服务端 2026-11 新契约。
 *
 * 与旧的苹果CMS 兼容壳（`{code:1, info:{rows,total}}`）有两点不同，改代码时别按老习惯写：
 * 1. 分页是 **keyset**：客户端回传上一页最后一条的 `(danmaku_time, danmaku_id)`，没有 page 参数；
 *    `total` 只用于提前收手（取满即停），不是"还有几页"的换算依据。
 * 2. 成功码是全站的 `code == 200`（见 [ApiEnvelopeDto]），不是 1。
 *
 * `total` 给 0 表示服务端没统计，此时只能靠"返回条数 < limit"判断结束。
 */
@Serializable
data class DanmuListDataDto(
    @SerialName("total") val total: Int = 0,
    @SerialName("list") val list: List<DanmuItemDto> = emptyList(),
)

/**
 * 单条弹幕。字段全部给默认值：新契约还在加字段，缺一个就整包解析失败会让整集弹幕消失。
 *
 * `danmaku_time` 是**秒**（可带小数），客户端内部一律毫秒：
 * 换算统一用 `core:model` 的 `danmuAtSecondsToMillis`，不在各层各乘一次 1000。
 * `pending` 表示这是当前用户自己还没过审的弹幕——服务端只对本人回 true，可以照常上屏，
 * 映射成 `Danmu.status = 0`，绘制层据此画淡。
 */
@Serializable
data class DanmuItemDto(
    @SerialName("danmaku_id") val id: Int = 0,
    @SerialName("danmaku_time") val time: Double = 0.0,
    /** 0 滚动 / 1 顶部 / 2 底部。 */
    @SerialName("danmaku_type") val type: Int = 0,
    /** 服务端已归一成 `#RRGGBB` / `#AARRGGBB`；客户端原样透传，不补井号，解析兜底只在渲染层。 */
    @SerialName("danmaku_color") val color: String? = null,
    @SerialName("danmaku_text") val text: String = "",
    /** 作者昵称；空串在映射层折成 null（"没名字"和"名字是空"对 UI 是一回事）。 */
    @SerialName("user_name") val userName: String = "",
    @SerialName("danmaku_send_time") val sendTime: Long = 0,
    @SerialName("pending") val pending: Boolean = false,
)
