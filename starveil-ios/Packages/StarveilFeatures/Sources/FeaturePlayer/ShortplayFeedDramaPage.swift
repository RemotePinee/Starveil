import CoreDesignSystem
import CoreModel
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 单页短剧交互回调包（控制 init 参数 <= 5）。
@MainActor
struct ShortplayFeedPageCallbacks {
    let onToggleExpand: (Bool) -> Void
    let onOpenEpisodes: () -> Void
    let onOpenComments: () -> Void
    let onFavorite: () -> Void
    let onRetry: () -> Void
}

/// 短剧信息流单页视图：
/// - 底层由外层 `ShortplayPermanentVideoHost` 唯一常驻视频层负责渲染，本页只负责常驻预模糊封面遮挡与前景 Chrome；
/// - 出帧后封面淡出透出底下的唯一常驻视频面，彻底杜绝多 `AVPlayerLayer` 抢表面导致切剧/切集无画面。
struct ShortplayFeedDramaPage: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var viewModel: ShortplayTheaterViewModel
    let videoOffset: ShortplayVideoOffsetBridge
    let vod: VodSummary
    let safeInsets: EdgeInsets
    let callbacks: ShortplayFeedPageCallbacks

    private var isBoundToActiveDrama: Bool {
        viewModel.isActiveCard && viewModel.activeVodId == vod.id
    }

    private var isDramaExpanded: Bool {
        isBoundToActiveDrama && viewModel.isSeriesExpanded
    }

    private var showDramaBackdrop: Bool {
        if isDramaExpanded { return false }
        return !(isBoundToActiveDrama && viewModel.hasRevealedFrame)
    }

    private var coverURL: String {
        if isBoundToActiveDrama, let loaded = viewModel.detail?.coverURL, !loaded.isEmpty {
            return loaded
        }
        return vod.coverURL
    }

    var body: some View {
        ZStack {
            backdropCoverLayer
            episodeInteractionLayer
            scrimLayer
            chromeLayer
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .clipped()
    }

    /// 预模糊封面遮挡层：未出首帧或非活跃页时完全不透明盖住底层视频；出首帧后淡出为透明，露出唯一常驻视频层。
    private var backdropCoverLayer: some View {
        ZStack {
            StarveilBlurredBackdrop(urlString: coverURL)
            theme.onImageSurface.opacity(0.32)
        }
        .opacity(showDramaBackdrop ? 1 : 0)
        .animation(.easeOut(duration: 0.16), value: showDramaBackdrop)
        .allowsHitTesting(false)
    }

    @ViewBuilder
    private var episodeInteractionLayer: some View {
        if isDramaExpanded && !viewModel.episodes.isEmpty {
            StarveilVerticalPager(
                config: StarveilVerticalPagerConfig(
                    pageCount: viewModel.episodes.count,
                    selectedPage: viewModel.currentIndex,
                    isScrollEnabled: !viewModel.isOverlaySheetOpen && !viewModel.isPaywallBlocked,
                    reloadToken: vod.id
                ),
                onMetricsChange: { metrics in
                    updateEpisodeVideoOffset(metrics)
                },
                onPageSettled: { epIndex in
                    videoOffset.offsetY = 0
                    viewModel.selectEpisode(at: epIndex)
                },
                pageContent: { epIndex in
                    ShortplayEpisodeCoverPage(
                        viewModel: viewModel,
                        vodId: vod.id,
                        pageIndex: epIndex,
                        coverURL: coverURL,
                        onTap: { viewModel.togglePlayPause() }
                    )
                }
            )
        } else {
            Color.clear
                .contentShape(Rectangle())
                .onTapGesture {
                    if isBoundToActiveDrama {
                        viewModel.togglePlayPause()
                    }
                }
        }
    }

    private var scrimLayer: some View {
        LinearGradient(
            stops: [
                .init(color: theme.onImageSurface.opacity(0.56), location: 0.0),
                .init(color: theme.onImageSurface.opacity(0.22), location: 0.13),
                .init(color: Color.clear, location: 0.24),
                .init(color: Color.clear, location: 0.56),
                .init(color: theme.onImageSurface.opacity(0.92), location: 1.0)
            ],
            startPoint: .top,
            endPoint: .bottom
        )
        .allowsHitTesting(false)
    }

    private var chromeLayer: some View {
        ZStack {
            if isDramaExpanded {
                expandedChrome.transition(.opacity)
            } else {
                previewChrome.transition(.opacity)
            }
        }
        .animation(.spring(response: 0.34, dampingFraction: 0.88), value: isDramaExpanded)
    }
}

private extension ShortplayFeedDramaPage {
    func updateEpisodeVideoOffset(_ metrics: StarveilPagerMetrics) {
        guard isDramaExpanded,
              metrics.isDragging,
              let mediaPage = viewModel.preparedEpisodeIndex,
              metrics.pageHeight > 1 else {
            if videoOffset.offsetY != 0 { videoOffset.offsetY = 0 }
            return
        }
        let delta = CGFloat(mediaPage) - CGFloat(metrics.currentPage) - metrics.offsetFraction
        let next = delta * metrics.pageHeight
        if abs(videoOffset.offsetY - next) > 0.25 {
            videoOffset.offsetY = next
        }
    }

    var resolvedTitle: String {
        if isBoundToActiveDrama, let loaded = viewModel.detail?.name, !loaded.isEmpty {
            return loaded
        }
        return vod.name.isEmpty ? "短剧" : vod.name
    }

    var resolvedBlurb: String {
        if isBoundToActiveDrama, let loaded = viewModel.detail?.blurb, !loaded.isEmpty {
            return loaded
        }
        return vod.blurb
    }

    var resolvedCategoryTag: String {
        if isBoundToActiveDrama, let typeName = viewModel.detail?.typeName, !typeName.isEmpty {
            return typeName
        }
        if !vod.typeName.isEmpty { return vod.typeName }
        if isBoundToActiveDrama, let remarks = viewModel.detail?.remarks, !remarks.isEmpty {
            return remarks
        }
        return vod.remarks
    }

    @ViewBuilder
    var inlinePlaybackStatus: some View {
        if isBoundToActiveDrama, let error = viewModel.errorMessage {
            ShortplayInlineErrorRow(message: error, onRetry: callbacks.onRetry)
        } else {
            let phase = isBoundToActiveDrama && !viewModel.isPaywallBlocked ? viewModel.loadingPhase : nil
            StarveilRollingStatusTicker(
                statusText: phase?.title,
                transitionKey: "\(vod.id)_\(viewModel.currentIndex)_\(phase?.title ?? "")",
                showsSpinner: phase?.showsSpinner ?? true,
                alignment: .leading
            )
        }
    }

    var previewChrome: some View {
        VStack(alignment: .leading, spacing: 0) {
            Spacer(minLength: 0)
            VStack(alignment: .leading, spacing: 10) {
                inlinePlaybackStatus
                if !resolvedCategoryTag.isEmpty {
                    Text(resolvedCategoryTag)
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 5)
                        .starveilGlassCapsule(clear: true)
                }
                Text(resolvedTitle)
                    .font(.title2.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, y: 1)
                    .lineLimit(2)
                if !resolvedBlurb.isEmpty {
                    Text(resolvedBlurb)
                        .font(.footnote)
                        .foregroundStyle(theme.onImageSubtle)
                        .lineLimit(2)
                }
                StarveilCinemaCTAButton("看全集 · 选集", systemImage: "play.fill", horizontalPadding: 30) {
                    callbacks.onToggleExpand(true)
                }
                .padding(.top, 2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.bottom, safeInsets.bottom + 72)
        }
    }

    var expandedChrome: some View {
        VStack(spacing: 0) {
            expandedTopBar
            Spacer(minLength: 0)
            HStack(alignment: .bottom, spacing: 12) {
                VStack(alignment: .leading, spacing: 6) {
                    inlinePlaybackStatus
                    ShortplayBottomMetadata(
                        title: resolvedTitle,
                        categoryTag: resolvedCategoryTag,
                        blurb: resolvedBlurb,
                        onOpenEpisodes: callbacks.onOpenEpisodes
                    )
                }
                Spacer(minLength: 0)
                ShortplaySideRail(
                    isFavorited: viewModel.isFavorited,
                    playbackSpeed: viewModel.playbackSpeed,
                    onFavorite: callbacks.onFavorite,
                    onComment: callbacks.onOpenComments,
                    onShare: {
                        #if os(iOS)
                        UIPasteboard.general.string = viewModel.shareText()
                        #endif
                        viewModel.notifyToast("已复制剧集分享文案")
                    },
                    onCycleSpeed: { viewModel.cycleSpeed() }
                )
            }
            .padding(.horizontal, 16)
            .padding(.bottom, 10)

            ShortplayHairlineProgress(
                clock: viewModel.clock,
                onSeek: { viewModel.seek(to: $0) }
            )
            .padding(.horizontal, 16)
            .padding(.bottom, 6)

            ShortplayBottomActionStrip(
                isExpanded: true,
                totalCount: viewModel.episodes.count,
                onTap: callbacks.onOpenEpisodes
            )
            .padding(.bottom, max(safeInsets.bottom, 12))
        }
    }

    var expandedTopBar: some View {
        HStack(spacing: 10) {
            StarveilGlassCircleButton(systemName: "chevron.left", size: 40) {
                callbacks.onToggleExpand(false)
            }
            Text("第 \(viewModel.currentIndex + 1) 集")
                .font(.headline.weight(.bold))
                .foregroundStyle(theme.onImage)
                .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, y: 1)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .padding(.top, safeInsets.top + 6)
    }
}
