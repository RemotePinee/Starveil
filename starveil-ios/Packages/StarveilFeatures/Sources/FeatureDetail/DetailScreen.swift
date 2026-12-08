import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 详情页全屏影院播放入参。
public struct DetailHeroContext: Sendable {
    public let detail: VodDetail
    public let source: PlaySource
    public let episode: EpisodeItem
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let resumeSeconds: Int
    public let onClose: @MainActor @Sendable () -> Void

    public init(
        detail: VodDetail,
        source: PlaySource,
        episode: EpisodeItem,
        sourceIndex: Int,
        episodeIndex: Int,
        resumeSeconds: Int,
        onClose: @escaping @MainActor @Sendable () -> Void = {}
    ) {
        self.detail = detail
        self.source = source
        self.episode = episode
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.resumeSeconds = resumeSeconds
        self.onClose = onClose
    }
}

/// 详情页模块显隐配置（来自后端 `v1.main/startup` 的 `detail_sections`）。
/// iOS 的详情页与播放器是分离的两层，进入详情不自动起播，因此不接后端 `app_detail_autoplay`。
public struct DetailPresentationConfig: Sendable, Equatable {
    public let sections: DetailSectionsConfig

    public init(sections: DetailSectionsConfig = .allEnabled) {
        self.sections = sections
    }
}

/// JellyGo `ItemDetailView` 1:1 复刻：80% 镜像延展海报 Hero + 氛围 MeshGradient + 进度内嵌白胶囊 + 简介弹层。
public struct DetailScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @StateObject private var viewModel: DetailViewModel
    @State private var showPlayer = false
    @State private var selectedSection = 0
    @State private var showOverviewPopup = false
    @State private var viewportHeight: CGFloat = 852
    @State private var ambientOwner = UUID()
    @State private var zoomSourceId: String?
    @Namespace private var sectionNamespace

    private let vodId: Int
    private let presentation: DetailPresentationConfig
    private let onSelectRecommend: (Int) -> Void
    private let heroBuilder: ((DetailHeroContext) -> AnyView)?

    public init(
        vodId: Int,
        repos: DetailRepositories? = nil,
        presentation: DetailPresentationConfig = DetailPresentationConfig(),
        onSelectRecommend: @escaping (Int) -> Void = { _ in },
        heroBuilder: ((DetailHeroContext) -> AnyView)? = nil
    ) {
        self.vodId = vodId
        let resolved = repos ?? DetailRepositories(vod: EmptyDetailRepository())
        _viewModel = StateObject(wrappedValue: DetailViewModel(vodId: vodId, repos: resolved))
        _zoomSourceId = State(initialValue: StarveilZoomContext.consumeSourceId(for: vodId))
        self.presentation = presentation
        self.onSelectRecommend = onSelectRecommend
        self.heroBuilder = heroBuilder
    }

    public var body: some View {
        ZStack {
            detailBody
            if showOverviewPopup, let detail = viewModel.detail {
                DetailOverviewPopup(detail: detail) {
                    withAnimation(.spring(response: 0.26, dampingFraction: 0.88)) { showOverviewPopup = false }
                }
                .transition(.opacity.combined(with: .scale(scale: 0.94)))
                .zIndex(20)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .ambientPage()
        .starveilZoomDestination(zoomSourceId)
        .starveilFloatingBackHeader {
            if presentation.sections.comment {
                detailSectionToggle
            }
        }
        .starveilLandscapeCover(isPresented: $showPlayer) { playerSheet }
        .onAppear { AmbientStore.shared.detailDidAppear() }
        .onDisappear {
            AmbientStore.shared.pop(owner: ambientOwner)
            AmbientStore.shared.detailDidDisappear()
        }
        .task { await viewModel.load() }
        .task(id: viewModel.detail?.coverURL) { await syncAmbientPalette() }
        .onChange(of: showPlayer) { presenting in
            if !presenting {
                Task { await viewModel.refreshUserState() }
            }
        }
    }

    private var detailSectionToggle: some View {
        let icon = selectedSection == 1
            ? "bubble.left.and.bubble.right.fill"
            : "bubble.left.and.bubble.right"
        return StarveilGlassCircleButton(
            systemName: icon,
            size: 40,
            tint: selectedSection == 1 ? theme.primary : theme.onImage
        ) {
            guard viewModel.detail != nil else { return }
            withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                selectedSection = selectedSection == 0 ? 1 : 0
            }
        }
        .accessibilityLabel(selectedSection == 1 ? "返回剧集" : "查看讨论")
    }

    @ViewBuilder
    private var detailBody: some View {
        if let detail = viewModel.detail {
            GeometryReader { geo in
                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: DesignSpacingToken.xl) {
                        DetailHeroBackdrop(
                            detail: detail,
                            viewportHeight: max(geo.size.height, viewportHeight),
                            resumeSeconds: viewModel.resumeSeconds,
                            episodeName: viewModel.activeEpisode?.name ?? "",
                            isFavorited: viewModel.isFavorited,
                            showScore: presentation.sections.score,
                            onPlay: { showPlayer = true },
                            onToggleFavorite: { Task { await handleFavoriteTap() } },
                            onOpenOverview: {
                                withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                                    showOverviewPopup = true
                                }
                            }
                        )
                        if presentation.sections.comment {
                            sectionSwitcher
                        }
                        if !presentation.sections.comment || selectedSection == 0 {
                            DetailVideoTabView(
                                viewModel: viewModel,
                                detail: detail,
                                showRecommend: presentation.sections.recommend,
                                onPlayEpisode: { showPlayer = true },
                                onSelectRecommend: onSelectRecommend
                            )
                        } else {
                            DetailCommentsView(viewModel: viewModel)
                        }
                    }
                    .padding(.bottom, DesignSpacingToken.xxl * 2)
                }
                .scrollDismissesKeyboard(.interactively)
                .ignoresSafeArea(edges: .top)
                .starveilHideTopScrollEdgeEffect()
                .onAppear {
                    if geo.size.height > geo.size.width { viewportHeight = geo.size.height }
                }
                .onChange(of: geo.size) { newSize in
                    if newSize.height > newSize.width { viewportHeight = newSize.height }
                }
            }
        } else if viewModel.isLoading {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let error = viewModel.errorMessage {
            StarveilStatusView(title: "详情加载失败", message: error, retryTitle: "重试") {
                Task { await viewModel.load() }
            }
        } else {
            StarveilStatusView(title: "暂无播放资源", message: "请稍后再试")
        }
    }

    private var sectionSwitcher: some View {
        HStack(spacing: DesignSpacingToken.xs) {
            sectionPill(title: "剧集与推荐", index: 0)
            let suffix = viewModel.commentTotal > 0 ? " \(viewModel.commentTotal)" : ""
            sectionPill(title: "讨论\(suffix)", index: 1)
            Spacer()
        }
        .padding(.horizontal, 20)
        .starveilSelectionHaptic(trigger: selectedSection)
    }

    private func sectionPill(title: String, index: Int) -> some View {
        let active = selectedSection == index
        return Button(title) {
            withAnimation(.spring(response: 0.28, dampingFraction: 0.82)) {
                selectedSection = index
            }
        }
        .font(.subheadline.weight(active ? .semibold : .medium))
        .foregroundStyle(active ? theme.ctaForeground : theme.onImageSubtle)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background {
            if active {
                Capsule()
                    .fill(theme.ctaBackground)
                    .matchedGeometryEffect(id: "detail.section.pill", in: sectionNamespace)
            } else {
                Capsule().fill(.ultraThinMaterial)
                    .overlay(Capsule().strokeBorder(theme.glassBorder, lineWidth: 0.5))
            }
        }
        .buttonStyle(.plain)
    }
}

private extension DetailScreen {
    func handleFavoriteTap() async {
        let outcome = await viewModel.toggleFavorite()
        if outcome == .unauthorized {
            loginPrompt.show(.favorite) {
                Task {
                    await viewModel.refreshUserState()
                    if !viewModel.isFavorited {
                        _ = await viewModel.toggleFavorite()
                    }
                }
            }
        }
    }

    func syncAmbientPalette() async {
        guard let url = viewModel.detail?.coverURL, !url.isEmpty else { return }
        if let palette = await StarveilArtworkAmbient.palette(for: url) {
            AmbientStore.shared.push(palette, owner: ambientOwner)
        }
    }

    @ViewBuilder
    var playerSheet: some View {
        if let detail = viewModel.detail,
           let source = viewModel.activeSource,
           let episode = viewModel.activeEpisode,
           let heroBuilder {
            heroBuilder(
                DetailHeroContext(
                    detail: detail,
                    source: source,
                    episode: episode,
                    sourceIndex: viewModel.selectedSourceIndex,
                    episodeIndex: viewModel.selectedEpisodeIndex,
                    resumeSeconds: viewModel.resumeSeconds,
                    onClose: { showPlayer = false }
                )
            )
        } else {
            StarveilStatusView(title: "暂无可播源", message: "请切换线路重试", retryTitle: "关闭") {
                showPlayer = false
            }
        }
    }
}

private final class EmptyDetailRepository: VodFeedRepository, Sendable {
    func cachedHomeFeed() async -> HomeFeedPayload { HomeFeedPayload() }
    func fetchHomeFeed(modules: [String], typeId: Int) async -> AppResult<HomeFeedPayload> {
        .success(HomeFeedPayload())
    }
    func fetchDetail(vodId: Int) async -> AppResult<VodDetail> {
        .failure(.unknown(message: "未配置仓储"))
    }
}
