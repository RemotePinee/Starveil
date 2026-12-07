import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 短剧信息流整屏舞台入参（控制 init 参数 <= 5）。
public struct ShortplayFeedStageInput {
    public let items: [VodSummary]
    public let activeIndex: Int
    public let reloadToken: Int
    public let isPaused: Bool
    public let safeInsets: EdgeInsets

    public init(
        items: [VodSummary],
        activeIndex: Int,
        reloadToken: Int,
        isPaused: Bool,
        safeInsets: EdgeInsets
    ) {
        self.items = items
        self.activeIndex = activeIndex
        self.reloadToken = reloadToken
        self.isPaused = isPaused
        self.safeInsets = safeInsets
    }
}

/// 短剧信息流整屏舞台回调（控制 init 参数 <= 5）。
@MainActor
public struct ShortplayFeedStageActions {
    public let onPageSettled: (Int) -> Void
    public let onToggleExpand: (Bool) -> Void
    public let onOpenVip: () -> Void

    public init(
        onPageSettled: @escaping (Int) -> Void = { _ in },
        onToggleExpand: @escaping (Bool) -> Void = { _ in },
        onOpenVip: @escaping () -> Void = {}
    ) {
        self.onPageSettled = onPageSettled
        self.onToggleExpand = onToggleExpand
        self.onOpenVip = onOpenVip
    }
}

/// 隔离式视频位移桥：仅被常驻视频层观察，120Hz 拖动切剧/切集时不触发舞台与按钮层重绘。
@MainActor
final class ShortplayVideoOffsetBridge: ObservableObject {
    @Published var offsetY: CGFloat = 0
}

/// 播放同步键：用 `.task(id:)` 单源驱动，彻底消除 SwiftUI 1-arg `.onChange` 闭包捕获旧 `self` 把播放器切回上一部剧的竞态。
private struct ShortplayPlaybackSyncKey: Equatable {
    let reloadToken: Int
    let activeVodId: Int
    let isPaused: Bool
}

/// 整条短剧信息流唯一的常驻视频渲染宿主（红果短剧标准零裁切视口 + 1:1 对齐安卓 `VerticalVideoOutput`）：
/// - 保持 `.resizeAspect` 左右 0% 裁切；
/// - 将 9:16 视口贴合灵动岛下沿、底部余量自然留给 Dock/选集条，上下沿柔光黑羽化过渡，彻底消除顶部硬黑边与按钮骑线。
private struct ShortplayPermanentVideoHost: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var viewModel: ShortplayTheaterViewModel
    @ObservedObject var offsetBridge: ShortplayVideoOffsetBridge
    let safeTop: CGFloat

    var body: some View {
        GeometryReader { proxy in
            ZStack {
                ShortplayFeatheredVideoSurface(
                    player: viewModel.engine.player,
                    size: proxy.size,
                    safeTop: safeTop
                )

                if viewModel.isActiveCard && !viewModel.isPlaying && !viewModel.isPaywallBlocked
                    && viewModel.hasRevealedFrame && viewModel.errorMessage == nil {
                    Image(systemName: "play.fill")
                        .font(.system(size: 30, weight: .semibold))
                        .foregroundStyle(theme.onImage)
                        .frame(width: 68, height: 68)
                        .starveilGlassCircle()
                        .allowsHitTesting(false)
                }
            }
            .frame(width: proxy.size.width, height: proxy.size.height)
            .offset(y: offsetBridge.offsetY)
            .allowsHitTesting(false)
        }
        .ignoresSafeArea()
    }
}

/// 短剧信息流单 VM + 单常驻视频层满屏舞台（1:1 对齐安卓 `ShortPlayFeed` + `VerticalPlayViewModel`）：
/// - 整条信息流永远只有 1 个 `ShortplayTheaterViewModel` + 1 台 `AVPlayer` + 1 块常驻 `AVPlayerLayer`；
/// - 切剧必调 `viewModel.switchDrama(to:)`，展开态内层原生竖向分页器物理切集必调 `viewModel.selectEpisode(at:)`；
/// - 切剧与切集拖动期间常驻视频层按 `offsetBridge.offsetY` 120Hz 随手指平滑平移，相邻页封面常驻仅拨 alpha 零闪黑。
public struct ShortplayFeedStageView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @StateObject private var viewModel: ShortplayTheaterViewModel
    @StateObject private var videoOffset = ShortplayVideoOffsetBridge()
    @State private var showEpisodeSheet = false
    @State private var showCommentSheet = false

    private let input: ShortplayFeedStageInput
    private let isExpanded: Bool
    private let repos: ShortplayTheaterRepos
    private let actions: ShortplayFeedStageActions

    public init(
        input: ShortplayFeedStageInput,
        isExpanded: Bool,
        repos: ShortplayTheaterRepos,
        actions: ShortplayFeedStageActions
    ) {
        self.input = input
        self.isExpanded = isExpanded
        self.repos = repos
        self.actions = actions
        _viewModel = StateObject(
            wrappedValue: ShortplayTheaterViewModel(
                vodRepository: repos.vod,
                playbackRepository: repos.playback,
                sharedPlayback: repos.sharedPlayback
            )
        )
    }

    private var activeVod: VodSummary? {
        input.items.indices.contains(input.activeIndex) ? input.items[input.activeIndex] : nil
    }

    private var playbackSyncKey: ShortplayPlaybackSyncKey {
        ShortplayPlaybackSyncKey(
            reloadToken: input.reloadToken,
            activeVodId: activeVod?.id ?? 0,
            isPaused: input.isPaused
        )
    }

    private var safeInsetsVersion: Int {
        var hasher = Hasher()
        hasher.combine(Int(input.safeInsets.top.rounded()))
        hasher.combine(Int(input.safeInsets.bottom.rounded()))
        return hasher.finalize()
    }

    public var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            ShortplayPermanentVideoHost(
                viewModel: viewModel,
                offsetBridge: videoOffset,
                safeTop: input.safeInsets.top
            )
            StarveilVerticalPager(
                config: StarveilVerticalPagerConfig(
                    pageCount: input.items.count,
                    selectedPage: input.activeIndex,
                    isScrollEnabled: !isExpanded,
                    reloadToken: input.reloadToken,
                    layoutVersion: safeInsetsVersion
                ),
                onMetricsChange: { metrics in
                    updateDramaVideoOffset(metrics)
                },
                onPageSettled: { settled in
                    handleDramaSettled(settled)
                },
                pageContent: { index in
                    dramaPageCell(index: index)
                }
            )
            .ignoresSafeArea()

            if isExpanded && viewModel.isPaywallBlocked { paywallLayer }
            if showEpisodeSheet { episodeSheetOverlay }
            if showCommentSheet { commentSheetOverlay }
            if let toast = viewModel.toastMessage { toastBanner(toast) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(theme.onImageSurface.ignoresSafeArea())
        .preferredColorScheme(.dark)
        .task(id: playbackSyncKey) {
            syncPlaybackForCurrentState()
        }
        .onChange(of: input.reloadToken) { _ in
            showEpisodeSheet = false
            showCommentSheet = false
            viewModel.isOverlaySheetOpen = false
            videoOffset.offsetY = 0
        }
        .onChange(of: isExpanded) { expanded in
            viewModel.isSeriesExpanded = expanded
            videoOffset.offsetY = 0
        }
        .onChange(of: showEpisodeSheet) { open in
            viewModel.isOverlaySheetOpen = open || showCommentSheet
        }
        .onChange(of: showCommentSheet) { open in
            viewModel.isOverlaySheetOpen = open || showEpisodeSheet
        }
        .onDisappear { viewModel.deactivate() }
    }

    private func updateDramaVideoOffset(_ metrics: StarveilPagerMetrics) {
        guard !isExpanded, metrics.pageHeight > 1 else { return }
        if !metrics.isDragging {
            if videoOffset.offsetY != 0 { videoOffset.offsetY = 0 }
            return
        }
        let mediaPage = input.items.firstIndex(where: { $0.id == viewModel.activeVodId }) ?? metrics.settledPage
        let delta = CGFloat(mediaPage) - CGFloat(metrics.currentPage) - metrics.offsetFraction
        let next = delta * metrics.pageHeight
        if abs(videoOffset.offsetY - next) > 0.25 {
            videoOffset.offsetY = next
        }
    }

    private func handleDramaSettled(_ settled: Int) {
        guard input.items.indices.contains(settled) else { return }
        showEpisodeSheet = false
        showCommentSheet = false
        videoOffset.offsetY = 0
        actions.onPageSettled(settled)
        if !input.isPaused {
            viewModel.switchDrama(to: targetOf(input.items[settled]))
        }
    }

    private func syncPlaybackForCurrentState() {
        viewModel.isSeriesExpanded = isExpanded
        viewModel.isOverlaySheetOpen = showEpisodeSheet || showCommentSheet
        videoOffset.offsetY = 0
        guard !input.isPaused, let vod = activeVod else {
            viewModel.deactivate()
            return
        }
        viewModel.switchDrama(to: targetOf(vod))
    }

    private func targetOf(_ vod: VodSummary) -> ShortplayTheaterTarget {
        ShortplayTheaterTarget(
            vodId: vod.id,
            title: vod.name,
            coverURL: vod.coverURL,
            remarks: vod.typeName.isEmpty ? vod.remarks : vod.typeName,
            blurb: vod.blurb
        )
    }

    @ViewBuilder
    private func dramaPageCell(index: Int) -> some View {
        if input.items.indices.contains(index) {
            let vod = input.items[index]
            ShortplayFeedDramaPage(
                viewModel: viewModel,
                videoOffset: videoOffset,
                vod: vod,
                safeInsets: input.safeInsets,
                callbacks: ShortplayFeedPageCallbacks(
                    onToggleExpand: actions.onToggleExpand,
                    onOpenEpisodes: {
                        withAnimation(.easeOut(duration: 0.2)) {
                            showCommentSheet = false
                            showEpisodeSheet = true
                        }
                    },
                    onOpenComments: {
                        withAnimation(.easeOut(duration: 0.2)) {
                            showEpisodeSheet = false
                            showCommentSheet = true
                        }
                    },
                    onFavorite: { handleFavoriteTap() },
                    onRetry: { viewModel.switchDrama(to: targetOf(vod)) }
                )
            )
        }
    }
}

private extension ShortplayFeedStageView {
    var resolvedTitle: String {
        let loaded = viewModel.detail?.name ?? ""
        return loaded.isEmpty ? (activeVod?.name ?? "短剧") : loaded
    }

    var resolvedCoverURL: String {
        let loaded = viewModel.detail?.coverURL ?? ""
        return loaded.isEmpty ? (activeVod?.coverURL ?? "") : loaded
    }

    var resolvedBlurb: String {
        let loaded = viewModel.detail?.blurb ?? ""
        return loaded.isEmpty ? (activeVod?.blurb ?? "") : loaded
    }

    func handleFavoriteTap() {
        Task {
            if case .unauthorized = await viewModel.toggleFavorite() {
                loginPrompt.show(.favorite) {
                    Task { _ = await viewModel.toggleFavorite() }
                }
            }
        }
    }

    var paywallLayer: some View {
        ShortplayPaywallOverlay(
            gate: viewModel.trySeeGate,
            isExpanded: isExpanded,
            onUpgradeVip: {
                viewModel.deactivate()
                actions.onToggleExpand(false)
                actions.onOpenVip()
            },
            onUnlockPoints: {
                Task {
                    if case .unauthorized = await viewModel.unlockWithPoints() {
                        loginPrompt.show(.play) {
                            Task { _ = await viewModel.unlockWithPoints() }
                        }
                    }
                }
            },
            onBack: { actions.onToggleExpand(false) }
        )
    }

    var episodeSheetOverlay: some View {
        ZStack(alignment: .bottom) {
            theme.onImageSurface.opacity(0.45)
                .ignoresSafeArea()
                .onTapGesture { withAnimation(.easeOut(duration: 0.2)) { showEpisodeSheet = false } }
            ShortplayEpisodeSheet(
                title: resolvedTitle,
                coverURL: resolvedCoverURL,
                blurb: resolvedBlurb,
                episodes: viewModel.episodes,
                currentIndex: viewModel.currentIndex,
                isPlaying: viewModel.isPlaying,
                onSelect: { idx in
                    viewModel.selectEpisode(at: idx)
                    if !isExpanded { actions.onToggleExpand(true) }
                    withAnimation(.easeOut(duration: 0.2)) { showEpisodeSheet = false }
                },
                onClose: { withAnimation(.easeOut(duration: 0.2)) { showEpisodeSheet = false } }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }

    var commentSheetOverlay: some View {
        ZStack(alignment: .bottom) {
            theme.onImageSurface.opacity(0.45)
                .ignoresSafeArea()
                .onTapGesture { withAnimation(.easeOut(duration: 0.2)) { showCommentSheet = false } }
            ShortplayCommentSheet(
                vodId: activeVod?.id ?? 0,
                title: resolvedTitle,
                repository: repos.comments,
                onClose: { withAnimation(.easeOut(duration: 0.2)) { showCommentSheet = false } }
            )
            .transition(.move(edge: .bottom).combined(with: .opacity))
        }
    }

    func toastBanner(_ text: String) -> some View {
        VStack {
            Text(text)
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .starveilSmokedLiquidGlassRect(cornerRadius: 16)
                .padding(.top, input.safeInsets.top + 56)
            Spacer()
        }
        .allowsHitTesting(false)
    }
}
