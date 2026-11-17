package com.starveil.core.network.mapper

import com.starveil.core.model.Danmu
import com.starveil.core.model.danmuAtSecondsToMillis
import com.starveil.core.network.dto.OfficialDanmuListDto

/**
 * 官方弹幕（解析站 `danmu` 地址，qilin-danmu）→ 领域模型。
 *
 * 秒转毫秒走 [danmuAtSecondsToMillis]：换算全项目只有那一处，别在这里再乘一次 1000。
 * 并用下标补 id（服务端不给 id）：[Danmu.id] 只用于去重键。
 * `mode` 是 0 滚动 / 1 顶部 / 2 底部，原样带进 [Danmu.type]，渲染层按它分行画。
 *
 * 官方数据不带作者信息，[Danmu.userId] 留 0、[Danmu.userName] 留 null；
 * 这批是平台侧下发的，按已过审处理（`status = 1`）。
 * 本站用户弹幕走 `v1.danmu`，映射在 core:data 里。
 */
fun OfficialDanmuListDto.toDomain(): List<Danmu> = items.mapIndexed { index, item ->
    Danmu(
        id = index + 1,
        content = item.text,
        // 服务端不下发作者 id，仅占位
        userId = 0,
        atTimeMs = danmuAtSecondsToMillis(item.time),
        createdAt = 0,
        // 官方弹幕不需要审核，直接算已过审
        status = Danmu.STATUS_APPROVED,
        likeCount = 0,
        color = item.color,
        type = item.mode,
        // 官方数据没有昵称字段
        userName = null,
    )
}
