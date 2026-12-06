import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 竖屏短剧底部信息区（剧名 + 分类/集数药丸 + 两行简介与展开入口，对齐安卓 `VerticalPlayMetadata`）。
struct ShortplayBottomMetadata: View {
    @Environment(\.starveilTheme) private var theme
    let title: String
    let categoryTag: String
    let blurb: String
    let onOpenEpisodes: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Button(action: onOpenEpisodes) {
                HStack(spacing: 4) {
                    Text(title.isEmpty ? "短剧" : title)
                        .font(.title3.weight(.bold))
                        .foregroundStyle(theme.onImage)
                        .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, y: 1)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                    Image(systemName: "chevron.right")
                        .font(.caption.weight(.bold))
                        .foregroundStyle(theme.onImageSubtle)
                }
            }
            .buttonStyle(.plain)

            if !categoryTag.isEmpty {
                Text(categoryTag)
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImageSubtle)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(theme.onImage.opacity(0.14), in: Capsule())
            }

            if !blurb.isEmpty {
                Button(action: onOpenEpisodes) {
                    HStack(alignment: .bottom, spacing: 4) {
                        Text(blurb)
                            .font(.footnote)
                            .foregroundStyle(theme.onImageSubtle)
                            .lineLimit(2)
                            .multilineTextAlignment(.leading)
                        Text("展开")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(theme.onImage)
                            .fixedSize()
                    }
                }
                .buttonStyle(.plain)
            }
        }
    }
}

/// 竖屏短剧右侧操作栏（对齐安卓 `VerticalSideRail`：收藏 / 评论 / 分享 / 倍速，无重复选集）。
struct ShortplaySideRail: View {
    @Environment(\.starveilTheme) private var theme
    let isFavorited: Bool
    let playbackSpeed: Float
    let onFavorite: () -> Void
    let onComment: () -> Void
    let onShare: () -> Void
    let onCycleSpeed: () -> Void

    var body: some View {
        VStack(spacing: 14) {
            railButton(
                icon: "heart.fill",
                label: isFavorited ? "已收藏" : "收藏",
                tint: isFavorited ? theme.brandGold : theme.onImage,
                action: onFavorite
            )
            railButton(
                icon: "bubble.left.and.bubble.right.fill",
                label: "评论",
                tint: theme.onImage,
                action: onComment
            )
            railButton(
                icon: "arrowshape.turn.up.right.fill",
                label: "分享",
                tint: theme.onImage,
                action: onShare
            )
            railButton(
                icon: "gauge.with.needle.fill",
                label: String(format: "%.2gx", playbackSpeed),
                tint: theme.onImage,
                action: onCycleSpeed
            )
        }
    }

    private func railButton(icon: String, label: String, tint: Color, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            VStack(spacing: 3) {
                Image(systemName: icon)
                    .font(.system(size: 21, weight: .semibold))
                    .foregroundStyle(tint)
                    .shadow(color: theme.onImageSurface.opacity(0.6), radius: 4, y: 2)
                    .frame(width: 42, height: 34)
                Text(label)
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .shadow(color: theme.onImageSurface.opacity(0.65), radius: 2, y: 1)
            }
        }
        .buttonStyle(.plain)
    }
}

/// 竖屏短剧极简细线进度条（独立观察 `ShortplayPlaybackClock`，仅本条 4Hz 刷新，绝不触发外层舞台重绘）。
struct ShortplayHairlineProgress: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var clock: ShortplayPlaybackClock
    let onSeek: (Double) -> Void

    @State private var isScrubbing = false
    @State private var scrubFraction: Double = 0

    var body: some View {
        let total = max(clock.durationSeconds, 1)
        let current = isScrubbing ? (scrubFraction * total) : clock.currentSeconds
        let progress = max(0, min(1, current / total))
        GeometryReader { proxy in
            let width = max(1, proxy.size.width)
            ZStack(alignment: .leading) {
                Capsule()
                    .fill(theme.onImage.opacity(0.24))
                    .frame(height: isScrubbing ? 4 : 2.5)
                Capsule()
                    .fill(theme.onImage)
                    .frame(width: width * progress, height: isScrubbing ? 4 : 2.5)
                if isScrubbing {
                    Circle()
                        .fill(theme.onImage)
                        .frame(width: 10, height: 10)
                        .offset(x: max(0, min(width - 10, width * progress - 5)))
                }
            }
            .frame(height: 18)
            .contentShape(Rectangle())
            .gesture(
                DragGesture(minimumDistance: 0)
                    .onChanged { value in
                        isScrubbing = true
                        scrubFraction = max(0, min(1, value.location.x / width))
                    }
                    .onEnded { value in
                        let ratio = max(0, min(1, value.location.x / width))
                        isScrubbing = false
                        onSeek(ratio * total)
                    }
            )
        }
        .frame(height: 18)
    }
}

/// 底部贴底入口条：预览态「观看完整短剧 · 全 N 集 >」，全集态原地切换为「选集 · 全 N 集 ^」。
struct ShortplayBottomActionStrip: View {
    @Environment(\.starveilTheme) private var theme
    let isExpanded: Bool
    let totalCount: Int
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            HStack(spacing: 8) {
                if !isExpanded {
                    Image(systemName: "play.circle.fill")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                }
                Text(labelText)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                if !isExpanded {
                    Spacer(minLength: 0)
                    Image(systemName: "chevron.right")
                        .font(.caption.weight(.bold))
                        .foregroundStyle(theme.onImageSubtle)
                } else {
                    Image(systemName: "chevron.up")
                        .font(.caption.weight(.bold))
                        .foregroundStyle(theme.onImageSubtle)
                }
            }
            .frame(maxWidth: .infinity)
            .padding(.horizontal, 18)
            .frame(height: 44)
            .background(theme.onImageSurface.opacity(0.55), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .strokeBorder(theme.onImage.opacity(0.1), lineWidth: 0.6)
            )
            .padding(.horizontal, 14)
        }
        .buttonStyle(.plain)
    }

    private var labelText: String {
        if isExpanded {
            return totalCount > 0 ? "选集 · 全 \(totalCount) 集" : "选集"
        }
        return totalCount > 0 ? "观看完整短剧 · 全 \(totalCount) 集" : "观看完整短剧"
    }
}

/// 竖屏短剧付费墙拦截浮层。
struct ShortplayPaywallOverlay: View {
    @Environment(\.starveilTheme) private var theme
    let gate: TrySeeGate?
    let isExpanded: Bool
    let onUpgradeVip: () -> Void
    let onUnlockPoints: () -> Void
    let onBack: () -> Void

    var body: some View {
        ZStack {
            theme.onImageSurface.opacity(0.84).ignoresSafeArea()
            VStack(spacing: 14) {
                Text(gate?.access == .needVIP ? "本集为 VIP 专享短剧" : "试看已结束，解锁观看全集")
                    .font(.headline.weight(.bold))
                    .foregroundStyle(theme.onImage)
                if gate?.canUpgrade ?? true {
                    Button(action: onUpgradeVip) {
                        Text("开通会员看全集")
                            .font(.subheadline.weight(.bold))
                            .foregroundStyle(theme.ctaForeground)
                            .padding(.horizontal, 28)
                            .padding(.vertical, 12)
                            .background(theme.brandGold, in: Capsule())
                    }
                    .buttonStyle(.plain)
                }
                if let gate, gate.canRedeemPoints {
                    Button(action: onUnlockPoints) {
                        Text(gate.pointsPrice > 0 ? "\(gate.pointsPrice) 积分解锁本集" : "积分解锁本集")
                            .font(.subheadline.weight(.semibold))
                            .foregroundStyle(theme.onImage)
                            .padding(.horizontal, 24)
                            .padding(.vertical, 10)
                            .starveilGlassCapsule(clear: false)
                    }
                    .buttonStyle(.plain)
                }
                if isExpanded {
                    Button("返回短剧剧场", action: onBack)
                        .font(.footnote)
                        .foregroundStyle(theme.onImageSubtle)
                }
            }
            .padding(DesignSpacingToken.xl)
        }
    }
}

/// 内联失败提示行（1:1 对齐安卓 `PlaybackStatusError`）：单行紧凑提示 + 白色胶囊重试按钮，不遮挡整屏或阻挡切剧。
struct ShortplayInlineErrorRow: View {
    @Environment(\.starveilTheme) private var theme
    let message: String
    let onRetry: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "exclamationmark.circle")
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.onImage)
            Text(message)
                .font(.caption.weight(.medium))
                .foregroundStyle(theme.onImage)
                .lineLimit(1)
            Button(action: onRetry) {
                HStack(spacing: 4) {
                    Image(systemName: "arrow.clockwise")
                        .font(.caption2.weight(.bold))
                    Text("重试")
                        .font(.caption2.weight(.bold))
                }
                .foregroundStyle(theme.ctaForeground)
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .background(theme.ctaBackground, in: Capsule())
            }
            .buttonStyle(.plain)
        }
        .padding(.vertical, 2)
    }
}

/// 选集内层分页的常驻模糊封面页（1:1 对齐安卓 `VerticalEpisodePage`）：
/// 直接观察共享 `viewModel`，节点常驻只拨 alpha，彻底杜绝静态 bool 锁死封面导致切集无画面与黑闪。
struct ShortplayEpisodeCoverPage: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var viewModel: ShortplayTheaterViewModel
    let vodId: Int
    let pageIndex: Int
    let coverURL: String
    let onTap: () -> Void

    private var showCover: Bool {
        let isBound = viewModel.isActiveCard && viewModel.activeVodId == vodId
        return !(isBound && viewModel.preparedEpisodeIndex == pageIndex && viewModel.hasRevealedFrame)
    }

    var body: some View {
        ZStack {
            StarveilBlurredBackdrop(urlString: coverURL)
                .ignoresSafeArea()
            theme.onImageSurface.opacity(0.32)
                .ignoresSafeArea()
        }
        .opacity(showCover ? 1 : 0)
        .animation(.easeOut(duration: 0.16), value: showCover)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .contentShape(Rectangle())
        .onTapGesture(perform: onTap)
    }
}
