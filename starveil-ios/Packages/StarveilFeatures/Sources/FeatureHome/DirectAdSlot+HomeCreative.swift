import CoreDesignSystem
import CoreModel

extension DirectAdSlot {
    /// 首页信息流 / 横幅广告位 → 设计系统展示素材（FeatureHome 内部使用，不与 FeaturePlayer 的公开映射冲突）。
    var homeCreative: StarveilAdCreative {
        StarveilAdCreative(
            image: image,
            targetURL: safeTargetURL,
            title: title,
            subtitle: subtitle,
            displaySeconds: displaySeconds
        )
    }
}
