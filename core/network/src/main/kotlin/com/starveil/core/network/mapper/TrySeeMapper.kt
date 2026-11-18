package com.starveil.core.network.mapper

import com.starveil.core.model.TrySeeAccess
import com.starveil.core.model.TrySeeGate
import com.starveil.core.model.TrySeeRules
import com.starveil.core.network.dto.TrySeeDto

/**
 * 试看 DTO -> 领域模型，判定口径与旧播放页一致：
 * 直接调 [TrySeeRules.access]，不在映射层另写一套 if-else。
 *
 * 旧播放页还叠加过"用户是不是 VIP""本地还有没有免看次数"两条本地判断：
 * 前者由服务端算（status + 能力位），后者从未实现过（契约里那个字段已删），
 * 这一层不再猜任何一条。
 */
fun TrySeeDto.toDomain(): TrySeeGate {
    val access = TrySeeRules.access(status = status)
    return TrySeeGate(
        access = access,
        trySeeSeconds = trySeeSeconds,
        // 老后端没有能力位：退回"需会员只给会员按钮、需积分只给积分按钮"的旧行为
        canUpgrade = canVip?.let { it == 1 } ?: (access == TrySeeAccess.NEED_VIP),
        canRedeemPoints = canPoints?.let { it == 1 } ?: (access == TrySeeAccess.NEED_PAY),
        canWatchAd = canAd == 1,
        pointsPrice = pointsPrice,
    )
}
