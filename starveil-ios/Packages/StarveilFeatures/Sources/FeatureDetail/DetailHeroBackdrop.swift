import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `ItemDetailView` 80% 镜像倒影 + 暗色柔焦模糊 + 居中信息层 + 进度条内嵌主按钮。
struct DetailHeroBackdrop: View {
    @Environment(\.starveilTheme) private var theme
    let detail: VodDetail
    let viewportHeight: CGFloat
    let resumeSeconds: Int
    let episodeName: String
    let isFavorited: Bool
    let showScore: Bool
    let onPlay: () -> Void
    let onToggleFavorite: () -> Void
    let onOpenOverview: () -> Void

    private var backdropHeight: CGFloat {
        min(680, max((viewportHeight * 0.80).rounded(), 480))
    }

    private var imageHeight: CGFloat {
        (backdropHeight * 520 / 680).rounded()
    }

    var body: some View {
        ZStack(alignment: .bottom) {
            mirroredArtwork
                .starveilBackgroundExtension()
            heroOverlayContent
        }
        .frame(height: backdropHeight)
    }

    private var mirroredArtwork: some View {
        ZStack(alignment: .top) {
            StarveilPosterImage(urlString: detail.coverURL, cornerRadius: 0)
                .frame(maxWidth: .infinity)
                .frame(height: imageHeight)
                .clipped()

            StarveilPosterImage(urlString: detail.coverURL, cornerRadius: 0)
                .frame(maxWidth: .infinity)
                .frame(height: imageHeight)
                .clipped()
                .scaleEffect(y: -1)
                .offset(y: imageHeight)
                .allowsHitTesting(false)
        }
        .frame(maxWidth: .infinity)
        .frame(height: backdropHeight, alignment: .top)
        .clipped()
        .overlay {
            Rectangle()
                .fill(.ultraThinMaterial)
                .environment(\.colorScheme, .dark)
                .mask(
                    LinearGradient(
                        stops: [
                            .init(color: Color.clear, location: 0.48),
                            .init(color: theme.onImage, location: 0.75)
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                )
                .allowsHitTesting(false)
        }
        .overlay {
            LinearGradient(
                stops: [
                    .init(color: theme.onImageSurface.opacity(0.60), location: 0.0),
                    .init(color: Color.clear, location: 0.22),
                    .init(color: Color.clear, location: 0.44),
                    .init(color: theme.onImageSurface.opacity(0.45), location: 0.68),
                    .init(color: theme.onImageSurface.opacity(0.65), location: 1.0)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            .allowsHitTesting(false)
        }
        .mask(
            LinearGradient(
                stops: [
                    .init(color: theme.onImage, location: 0.0),
                    .init(color: theme.onImage, location: 0.66),
                    .init(color: Color.clear, location: 1.0)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
        )
    }

    private var heroOverlayContent: some View {
        VStack(spacing: 12) {
            Text(detail.name)
                .font(.title.weight(.bold))
                .foregroundStyle(theme.onImage)
                .multilineTextAlignment(.center)
                .lineLimit(2)

            let scoreText = showScore && !detail.score.isEmpty
                && detail.score != "0" && detail.score != "0.0"
                ? "★ \(detail.score)"
                : ""
            let primaryMeta = [scoreText, detail.year, detail.typeName, detail.area, detail.remarks]
                .filter { !$0.isEmpty }
                .joined(separator: " · ")
            if !primaryMeta.isEmpty {
                Text(primaryMeta)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(theme.onImage.opacity(0.85))
                    .lineLimit(1)
            }

            actionButtons

            if !detail.blurb.isEmpty {
                overviewSnippet
            }
        }
        .padding(.horizontal, 24)
        .padding(.bottom, 16)
    }

    private var actionButtons: some View {
        HStack(spacing: 12) {
            Button(action: onPlay) {
                playButtonContent
            }
            .buttonStyle(StarveilButtonPressStyle())

            Button(action: onToggleFavorite) {
                Image(systemName: isFavorited ? "heart.fill" : "heart")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(isFavorited ? theme.badge : theme.onImage)
                    .starveilSymbolBounce(trigger: isFavorited)
                    .frame(width: 44, height: 44)
                    .contentShape(Circle())
                    .starveilGlassCircle()
            }
            .buttonStyle(.plain)
            .starveilImpactHaptic(trigger: isFavorited)
        }
        .padding(.top, 2)
    }

    @ViewBuilder
    private var playButtonContent: some View {
        if resumeSeconds > 0 {
            let mins = resumeSeconds / 60
            let secs = resumeSeconds % 60
            let ep = episodeName.isEmpty ? "" : "\(episodeName) "
            HStack(spacing: 10) {
                Image(systemName: "play.fill")
                    .font(.system(size: 15, weight: .semibold))
                VStack(alignment: .leading, spacing: 4) {
                    Text(String(format: "继续 %@%02d:%02d", ep, mins, secs))
                        .font(.caption.weight(.semibold))
                        .lineLimit(1)
                    ZStack(alignment: .leading) {
                        Capsule()
                            .fill(theme.ctaForeground.opacity(0.22))
                            .frame(width: 80, height: 9)
                        Capsule()
                            .fill(theme.ctaForeground)
                            .frame(width: 34, height: 9)
                    }
                }
            }
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, 24)
            .frame(height: 50)
            .background(theme.ctaBackground, in: Capsule())
        } else {
            HStack(spacing: 8) {
                Image(systemName: "play.fill")
                    .font(.body.weight(.semibold))
                Text("播放")
                    .font(.body.weight(.semibold))
            }
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, 48)
            .frame(height: 48)
            .background(theme.ctaBackground, in: Capsule())
        }
    }

    private var overviewSnippet: some View {
        Button(action: onOpenOverview) {
            ZStack(alignment: .bottomTrailing) {
                Text(detail.blurb)
                    .font(.footnote)
                    .foregroundStyle(theme.onImage.opacity(0.84))
                    .multilineTextAlignment(.center)
                    .lineLimit(2)
                    .frame(maxWidth: .infinity)
                    .padding(.trailing, 40)

                Text("更多")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 9)
                    .padding(.vertical, 3)
                    .background(.ultraThinMaterial, in: Capsule())
            }
        }
        .buttonStyle(.plain)
    }
}

/// JellyGo `overviewPopup` 居中深色简介弹窗。
struct DetailOverviewPopup: View {
    @Environment(\.starveilTheme) private var theme
    let detail: VodDetail
    let onDismiss: () -> Void

    var body: some View {
        ZStack {
            theme.onImageSurface.opacity(0.68)
                .ignoresSafeArea()
                .onTapGesture(perform: onDismiss)

            VStack(alignment: .leading, spacing: 14) {
                HStack(alignment: .top) {
                    Text(detail.name)
                        .font(.headline.weight(.bold))
                        .foregroundStyle(theme.textPrimary)
                    Spacer()
                    StarveilGlassCircleButton(systemName: "xmark", size: 32, action: onDismiss)
                }

                let meta = [detail.year, detail.area, detail.typeName, detail.remarks]
                    .filter { !$0.isEmpty }
                    .joined(separator: " · ")
                if !meta.isEmpty {
                    Text(meta)
                        .font(.caption)
                        .foregroundStyle(theme.textMuted)
                }

                ScrollView(showsIndicators: false) {
                    Text(detail.blurb)
                        .font(.subheadline)
                        .foregroundStyle(theme.textPrimary.opacity(0.9))
                        .lineSpacing(4)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .frame(maxHeight: 280)
            }
            .padding(DesignSpacingToken.lg)
            .background(theme.surfaceElevated, in: RoundedRectangle(cornerRadius: 22, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 22, style: .continuous)
                    .strokeBorder(theme.glassBorder, lineWidth: 0.5)
            )
            .padding(.horizontal, 24)
        }
    }
}
