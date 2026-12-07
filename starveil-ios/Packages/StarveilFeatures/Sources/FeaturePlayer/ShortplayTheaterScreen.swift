import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 独立竖屏短剧剧场（1:1 对齐安卓 `VerticalPlayScreen` + `VerticalVideoPager`）：
/// - 预览态零内层滚动容器，纵向手势 100% 交给外层短剧分页；
/// - 展开态启用原生竖向分页器，单活视频面逐帧随手指平移、相邻集常驻模糊封面仅拨 alpha，彻底杜绝原地切集与黑闪；
/// - 真实 6 阶段滚屏加载状态紧贴左下角分类/标题上方，绝不遮挡画面中央。
public struct ShortplayTheaterScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @StateObject private var viewModel: ShortplayTheaterViewModel
    @State private var showEpisodeSheet = false
    @State private var showCommentSheet = false
    @State private var episodeMetrics = StarveilPagerMetrics()

    private let target: ShortplayTheaterTarget
    private let repos: ShortplayTheaterRepos
    private let presentation: ShortplayTheaterPresentation
    private let actions: ShortplayTheaterActions

    private var isActive: Bool { presentation.isActive }
    private var isExpanded: Bool { presentation.isExpanded }

    public init(
        target: ShortplayTheaterTarget,
        repos: ShortplayTheaterRepos,
        presentation: ShortplayTheaterPresentation = ShortplayTheaterPresentation(),
        actions: ShortplayTheaterActions = ShortplayTheaterActions()
    ) {
        self.target = target
        self.repos = repos
        self.presentation = presentation
        self.actions = actions
        _viewModel = StateObject(
            wrappedValue: ShortplayTheaterViewModel(
                vodRepository: repos.vod,
                playbackRepository: repos.playback,
                sharedPlayback: repos.sharedPlayback
            )
        )
    }

    public var body: some View {
        ZStack {
            theme.onImageSurface.ignoresSafeArea()
            videoOutputLayer
            backdropLayer
            episodePagerLayer
            scrimLayer
            chromeLayer
            if viewModel.isPaywallBlocked { paywallLayer }
            if showEpisodeSheet { episodeSheetOverlay }
            if showCommentSheet { commentSheetOverlay }
            if let toast = viewModel.toastMessage { toastBanner(toast) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(theme.onImageSurface.ignoresSafeArea())
        .preferredColorScheme(.dark)
        #if os(iOS)
        .toolbar(.hidden, for: .navigationBar)
        #endif
        .onAppear { syncActivation() }
        .onChange(of: isActive) { _ in syncActivation() }
        .onChange(of: target.id) { _ in syncActivation() }
        .onDisappear { viewModel.deactivate() }
    }

    private func syncActivation() {
        if isActive {
            viewModel.activate(target: target)
        } else {
            viewModel.deactivate()
        }
    }

    private var backdropLayer: some View {
        ZStack {
            StarveilBlurredBackdrop(urlString: resolvedCoverURL)
                .ignoresSafeArea()
            theme.onImageSurface.opacity(0.32).ignoresSafeArea()
        }
        .opacity(isExpanded ? 0 : (isActive && viewModel.hasRevealedFrame ? 0 : 1))
        .animation(.easeOut(duration: 0.16), value: viewModel.hasRevealedFrame)
        .allowsHitTesting(false)
    }

    private var videoOutputLayer: some View {
        GeometryReader { proxy in
            ZStack {
                if isActive {
                    ShortplayFeatheredVideoSurface(
                        player: viewModel.engine.player,
                        size: proxy.size,
                        safeTop: presentation.safeInsets.top
                    )
                }
                if isActive && !viewModel.isPlaying && !viewModel.isPaywallBlocked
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
            .offset(y: videoTranslationY)
            .allowsHitTesting(false)
        }
        .ignoresSafeArea()
    }

    @ViewBuilder
    private var episodePagerLayer: some View {
        if isExpanded && !viewModel.episodes.isEmpty {
            StarveilVerticalPager(
                config: StarveilVerticalPagerConfig(
                    pageCount: viewModel.episodes.count,
                    selectedPage: viewModel.currentIndex,
                    isScrollEnabled: !showEpisodeSheet && !showCommentSheet && !viewModel.isPaywallBlocked,
                    reloadToken: target.id
                ),
                onMetricsChange: { metrics in
                    episodeMetrics = metrics
                },
                onPageSettled: { page in
                    viewModel.selectEpisode(at: page)
                },
                pageContent: { page in
                    ShortplayEpisodeCoverPage(
                        viewModel: viewModel,
                        vodId: target.id,
                        pageIndex: page,
                        coverURL: resolvedCoverURL,
                        onTap: { handleStageTap() }
                    )
                }
            )
            .ignoresSafeArea()
        } else {
            Color.clear
                .contentShape(Rectangle())
                .onTapGesture { handleStageTap() }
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
        .ignoresSafeArea()
        .allowsHitTesting(false)
    }

    private var chromeLayer: some View {
        ZStack {
            if isExpanded {
                expandedChrome
                    .transition(.opacity)
            } else {
                previewChrome
                    .transition(.opacity)
            }
        }
        .animation(.spring(response: 0.34, dampingFraction: 0.88), value: isExpanded)
    }
}

private extension ShortplayTheaterScreen {
    var resolvedCoverURL: String {
        let loaded = viewModel.detail?.coverURL ?? ""
        return loaded.isEmpty ? target.coverURL : loaded
    }

    var videoTranslationY: CGFloat {
        guard isExpanded,
              let mediaPage = viewModel.preparedEpisodeIndex,
              episodeMetrics.pageHeight > 1 else {
            return 0
        }
        let delta = CGFloat(mediaPage) - CGFloat(episodeMetrics.currentPage) - episodeMetrics.offsetFraction
        return delta * episodeMetrics.pageHeight
    }

    @ViewBuilder
    var inlinePlaybackStatus: some View {
        if isActive, let error = viewModel.errorMessage {
            ShortplayInlineErrorRow(message: error) {
                viewModel.activate(target: target)
            }
        } else {
            let phase = isActive && !viewModel.isPaywallBlocked ? viewModel.loadingPhase : nil
            StarveilRollingStatusTicker(
                statusText: phase?.title,
                transitionKey: "\(target.id)_\(viewModel.currentIndex)_\(phase?.title ?? "")",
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
                Text(resolvedTitle.isEmpty ? "短剧" : resolvedTitle)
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
                    actions.onToggleExpand(true)
                }
                .padding(.top, 2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.bottom, presentation.safeInsets.bottom + 72)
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
                        blurb: resolvedBlurb
                    ) {
                        withAnimation(.easeOut(duration: 0.2)) { showEpisodeSheet = true }
                    }
                }
                Spacer(minLength: 0)
                ShortplaySideRail(
                    isFavorited: viewModel.isFavorited,
                    playbackSpeed: viewModel.playbackSpeed,
                    onFavorite: { handleFavoriteTap() },
                    onComment: {
                        withAnimation(.easeOut(duration: 0.2)) {
                            showEpisodeSheet = false
                            showCommentSheet = true
                        }
                    },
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
                totalCount: viewModel.episodes.count
            ) {
                withAnimation(.easeOut(duration: 0.2)) {
                    showCommentSheet = false
                    showEpisodeSheet = true
                }
            }
            .padding(.bottom, max(presentation.safeInsets.bottom, 12))
        }
    }

    var expandedTopBar: some View {
        HStack(spacing: 10) {
            StarveilGlassCircleButton(systemName: "chevron.left", size: 40) {
                actions.onClose()
            }
            Text("第 \(viewModel.currentIndex + 1) 集")
                .font(.headline.weight(.bold))
                .foregroundStyle(theme.onImage)
                .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, y: 1)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 16)
        .padding(.top, presentation.safeInsets.top + 6)
    }

    var resolvedTitle: String {
        let loaded = viewModel.detail?.name ?? ""
        return loaded.isEmpty ? target.title : loaded
    }

    var resolvedBlurb: String {
        let loaded = viewModel.detail?.blurb ?? ""
        return loaded.isEmpty ? target.blurb : loaded
    }

    var resolvedCategoryTag: String {
        if let typeName = viewModel.detail?.typeName, !typeName.isEmpty { return typeName }
        if let remarks = viewModel.detail?.remarks, !remarks.isEmpty { return remarks }
        return target.remarks
    }

    func handleStageTap() {
        if showEpisodeSheet || showCommentSheet {
            withAnimation(.easeOut(duration: 0.2)) {
                showEpisodeSheet = false
                showCommentSheet = false
            }
        } else {
            viewModel.togglePlayPause()
        }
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
                viewModel.stop()
                actions.onClose()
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
            onBack: actions.onClose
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
                vodId: target.id,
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
                .padding(.top, presentation.safeInsets.top + 56)
            Spacer()
        }
        .allowsHitTesting(false)
    }
}
