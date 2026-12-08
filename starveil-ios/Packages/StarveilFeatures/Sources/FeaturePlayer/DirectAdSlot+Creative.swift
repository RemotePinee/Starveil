import CoreDesignSystem
import CoreModel

public extension DirectAdSlot {
    /// 领域广告位 → 设计系统展示素材（仅放行 http/https 跳转）。
    var creative: StarveilAdCreative {
        StarveilAdCreative(
            image: image,
            targetURL: safeTargetURL,
            title: title,
            subtitle: subtitle,
            displaySeconds: displaySeconds
        )
    }
}
