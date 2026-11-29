package com.starveil.core.model

/**
 * 弹幕，来自 `GET v1.danmu`（keyset 分页，按 `vod_id / sid / nid` 定位一集）。
 *
 * [atTimeMs] 是「播放位置（毫秒）」而不是发送时间：服务端下发 `danmaku_time`（秒，可带小数），
 * 映射层用 [danmuAtSecondsToMillis] 换算；发送时传的也是当时的播放位置（服务端字段 `at`，
 * 同样按秒收，用 [danmuAtMillisToSeconds] 换回去）。真正的发送时间是 [createdAt]（秒级时间戳）。
 *
 * [type] 是展示方式：0 滚动 / 1 顶部 / 2 底部。渲染层按它分行画，字段一路原样透传——
 * 在这里归一成 0 会让以后支持顶部/底部时历史数据已经丢了。
 *
 * [color] 可空且**不在这里归一**：契约里服务端下发的是 `#RRGGBB` / `#AARRGGBB`，
 * 解析与兜底只在渲染层（`parseArgbHexOrNull`）做一次，仓库层原样透传。
 */
data class Danmu(
    val id: Int,
    val content: String,
    /** 作者 id：服务端不下发，客户端也拿不到，恒为 0，仅占位；作者身份看 [userName]。 */
    val userId: Int,
    val atTimeMs: Long,
    val createdAt: Long,
    /** 1 = 已过审、0 = 待审，对应服务端的 `pending`（见 [STATUS_PENDING]）。 */
    val status: Int,
    val likeCount: Int,
    val color: String?,
    /** 0 滚动 / 1 顶部 / 2 底部（服务端字段 `danmaku_type`）。 */
    val type: Int = 0,
    /** 作者昵称（服务端 `user_name`）；官方弹幕没有这条信息，null 表示未知。 */
    val userName: String? = null,
) {

    companion object {
        /** 已过审：对所有人可见。 */
        const val STATUS_APPROVED = 1

        /** 待审：服务端只把这条回给作者本人（`pending == true`），别人看不到。 */
        const val STATUS_PENDING = 0
    }
}

/**
 * 秒 → 毫秒：服务端 `danmaku_time`（列表）与发送参数 `at` 都按秒收，可带小数。
 *
 * 换算口径只留这一处：仓库的映射、仓库的发送表单、官方弹幕的映射三处都调它，
 * 以后契约改成毫秒也只动这里。负数（脏数据）按 0 处理，弹幕只可能落在片头之后。
 */
fun danmuAtSecondsToMillis(atSeconds: Double): Long = (atSeconds * 1000).toLong().coerceAtLeast(0L)

/** 毫秒 → 秒：反向换算，仓库拼发送表单时用；负值同样按 0 处理。 */
fun danmuAtMillisToSeconds(atTimeMs: Long): Double = atTimeMs.coerceAtLeast(0L) / 1000.0

/**
 * 弹幕归属坐标，与 `v1.danmu` 的三个参数同义：影片 / 线路 id / 集下标。
 *
 * [sid] 是线路的后端 id（[com.starveil.core.model.PlaySource.sid]），**不是数组下标**：
 * 服务端按 `vod_sid` 精确匹配，混用下标会在多线路同剧时把弹幕画到别的线路上。
 * 过渡期服务端保证 sid 稠密且等于下标，两者恰好同值，但语义不能混。
 *
 * 单独成类型是为了让接口参数不超过 5 个（detekt LongParameterList），
 * 也避免三个 Int 在手写调用处张冠李戴。
 */
data class DanmuTarget(
    val vodId: Int,
    val sid: Int,
    val nid: Int,
)
