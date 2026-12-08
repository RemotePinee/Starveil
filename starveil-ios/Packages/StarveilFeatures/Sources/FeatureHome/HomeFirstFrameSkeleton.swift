import CoreDesignSystem
import SwiftUI

/// 首页首帧骨架：开屏揭幕时首屏数据可能仍在路上，先把首页版式（Hero + 榜单三卡）铺出来，
/// 而不是在屏幕正中转一个菊花；数据一到原地换成真实内容。
struct HomeFirstFrameSkeleton: View {
    @Environment(\.starveilTheme) private var theme

    var body: some View {
        GeometryReader { geo in
            VStack(alignment: .leading, spacing: DesignSpacingToken.xxl) {
                hero(viewportHeight: geo.size.height)
                VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
                    sectionTitle
                    posterRow
                }
                .padding(.horizontal, DesignSpacingToken.lg)
            }
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    /// 与 `HomeHeroCarousel` 的 `heroHeight` 同一口径，骨架和真实 Hero 高度不能差一截。
    private func hero(viewportHeight: CGFloat) -> some View {
        RoundedRectangle(cornerRadius: AppShape.xl, style: .continuous)
            .fill(theme.surfaceElevated)
            .frame(height: viewportHeight > 0 ? min(680, max(viewportHeight * 0.70, 480)) : 590)
    }

    private var sectionTitle: some View {
        RoundedRectangle(cornerRadius: AppShape.xs, style: .continuous)
            .fill(theme.surfaceCard)
            .frame(width: DesignSpacingToken.xxl * 3, height: IconSize.md)
    }

    private var posterRow: some View {
        HStack(alignment: .top, spacing: DesignSpacingToken.sm) {
            ForEach(0..<3, id: \.self) { _ in
                RoundedRectangle(cornerRadius: AppShape.md, style: .continuous)
                    .fill(theme.surfaceCard)
                    .aspectRatio(3 / 4, contentMode: .fit)
            }
        }
    }
}
