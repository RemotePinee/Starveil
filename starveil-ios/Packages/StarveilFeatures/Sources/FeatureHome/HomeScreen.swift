import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 首页右上角用户头像状态（未登录显示游客剪影，登录后显示默认/自定义头像）。
public struct HomeProfileBadge: Sendable, Equatable {
    public let isLoggedIn: Bool
    public let avatarURL: String

    public init(isLoggedIn: Bool = false, avatarURL: String = "") {
        self.isLoggedIn = isLoggedIn
        self.avatarURL = avatarURL
    }
}

/// 首页展示配置（聚合模块顺序、列数与直投广告，控制 `HomeScreen.init` 参数个数 <= 5）。
public struct HomePresentationConfig: Sendable, Equatable {
    public let modules: [String]
    public let columns: Int
    public let directAds: DirectAdsConfig

    public init(
        modules: [String] = [],
        columns: Int = 3,
        directAds: DirectAdsConfig = .empty
    ) {
        self.modules = modules
        self.columns = columns == 2 ? 2 : 3
        self.directAds = directAds
    }
}

/// 首页导航动作集合（控制 init 参数个数 <= 5）。
@MainActor
public struct HomeNavigationActions {
    public let onSelectVod: (Int) -> Void
    public let onPlayVod: (Int) -> Void
    public let onOpenProfile: () -> Void
    public let onOpenFilter: (Int) -> Void
    public let onOpenAssistant: () -> Void
    public var onSelectTopic: (String) -> Void = { _ in }
    public var onSelectContinue: ((ContinueWatchingItem) -> Void)?

    public init(
        onSelectVod: @escaping (Int) -> Void = { _ in },
        onPlayVod: @escaping (Int) -> Void = { _ in },
        onOpenProfile: @escaping () -> Void = {},
        onOpenFilter: @escaping (Int) -> Void = { _ in },
        onOpenAssistant: @escaping () -> Void = {}
    ) {
        self.onSelectVod = onSelectVod
        self.onPlayVod = onPlayVod
        self.onOpenProfile = onOpenProfile
        self.onOpenFilter = onOpenFilter
        self.onOpenAssistant = onOpenAssistant
    }

    public func withTopicSelection(_ handler: @escaping (String) -> Void) -> HomeNavigationActions {
        var copy = self
        copy.onSelectTopic = handler
        return copy
    }

    public func withContinueSelection(
        _ handler: @escaping (ContinueWatchingItem) -> Void
    ) -> HomeNavigationActions {
        var copy = self
        copy.onSelectContinue = handler
        return copy
    }
}

/// JellyGo `HomeView` 1:1 复刻：动态海报氛围光 + 70% 屏高双层视差 Hero + 零延迟频道下拉 + 播放/详情分离。
public struct HomeScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL
    @ObservedObject private var viewModel: HomeViewModel
    @State private var heroPullDown: CGFloat = 0
    @State private var heroScrollOffset: CGFloat = 0
    @State private var viewportSize: CGSize = .zero
    @State private var showOverlay = true
    @State private var showCategoryDropdown = false

    private let presentation: HomePresentationConfig
    private let profile: HomeProfileBadge
    private let actions: HomeNavigationActions
    /// 首帧数据铺好时回调一次：根视图据此把开屏收掉，避免开屏之后先闪一下菊花。
    private let onFirstFrameReady: () -> Void

    /// 对齐安卓：`guess` 跟随后台 `ui_home_data`；编排区块按自身 `layout`（grid2 两列，其余三列）。
    private func gridColumns(for section: HomeSection) -> [GridItem] {
        let count: Int
        if section.kind == "block" {
            count = section.layout == "grid2" ? 2 : 3
        } else {
            count = presentation.columns
        }
        return Array(repeating: GridItem(.flexible(), spacing: 12), count: count)
    }

    public init(
        viewModel: HomeViewModel,
        presentation: HomePresentationConfig = HomePresentationConfig(),
        profile: HomeProfileBadge = HomeProfileBadge(),
        actions: HomeNavigationActions = HomeNavigationActions(),
        onFirstFrameReady: @escaping () -> Void = {}
    ) {
        self.viewModel = viewModel
        self.presentation = presentation
        self.profile = profile
        self.actions = actions
        self.onFirstFrameReady = onFirstFrameReady
    }

    public var body: some View {
        ZStack(alignment: .top) {
            contentBody
            if showCategoryDropdown {
                HomeCategoryDropdown(
                    types: viewModel.state.types,
                    selectedTypeId: viewModel.state.selectedTypeId,
                    onSelect: { viewModel.selectType($0) },
                    onDismiss: {
                        withAnimation(.easeOut(duration: 0.16)) { showCategoryDropdown = false }
                    }
                )
                .transition(.opacity.combined(with: .scale(scale: 0.96, anchor: .topLeading)))
                .zIndex(30)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .ambientPage()
        .starveilHiddenSystemNavBar()
        .overlay(alignment: .top) {
            HomeTopBar(
                props: HomeTopBarProps(
                    types: viewModel.state.types,
                    selectedTypeId: viewModel.state.selectedTypeId,
                    isSwitching: viewModel.state.isSwitching,
                    showOverlay: showOverlay,
                    profile: profile
                ),
                showCategoryDropdown: $showCategoryDropdown,
                onOpenFilter: { actions.onOpenFilter(viewModel.state.selectedTypeId) },
                onOpenAssistant: actions.onOpenAssistant,
                onOpenProfile: actions.onOpenProfile
            )
        }
        .task(id: presentation.modules) {
            await viewModel.load(modules: presentation.modules)
            if !viewModel.state.payload.isEmpty { onFirstFrameReady() }
        }
        .onChange(of: viewModel.state.payload.isEmpty) { empty in
            if !empty { onFirstFrameReady() }
        }
    }

    @ViewBuilder
    private var contentBody: some View {
        if viewModel.state.isLoading && viewModel.state.payload.isEmpty {
            HomeFirstFrameSkeleton()
        } else if let error = viewModel.state.errorMessage, viewModel.state.payload.isEmpty {
            StarveilStatusView(title: "加载失败", message: error, retryTitle: "重试") {
                Task { await viewModel.refresh() }
            }
        } else if viewModel.state.payload.isEmpty {
            StarveilStatusView(title: "该分类暂无内容", message: "切换上方频道或下拉刷新", retryTitle: "刷新") {
                Task { await viewModel.refresh() }
            }
        } else {
            feedScrollView
                .opacity(viewModel.state.isSwitching ? 0.65 : 1.0)
                .animation(.easeOut(duration: 0.16), value: viewModel.state.isSwitching)
        }
    }

    private var feedScrollView: some View {
        let resolved = HomeModuleOrder.resolve(presentation.modules)
        let feedKeys = HomeModuleOrder.feedKeys(resolved)
        let hasBanners = resolved.contains("banner") && !viewModel.state.payload.banners.isEmpty
        return ScrollView(showsIndicators: false) {
            LazyVStack(alignment: .leading, spacing: 0) {
                if hasBanners {
                    HomeHeroCarousel(
                        banners: viewModel.state.payload.banners,
                        pullDown: heroPullDown,
                        scrollOffset: heroScrollOffset,
                        viewportSize: viewportSize,
                        onPlayBanner: { banner in
                            if banner.vodId > 0 { actions.onPlayVod(banner.vodId) }
                        },
                        onInfoBanner: { banner in
                            if banner.vodId > 0 { actions.onSelectVod(banner.vodId) }
                        }
                    )
                } else {
                    Color.clear.frame(height: 68)
                }

                VStack(alignment: .leading, spacing: 32) {
                    ForEach(Array(feedKeys.enumerated()), id: \.element) { idx, key in
                        moduleSection(key)
                        if let feedAd = presentation.directAds.feed,
                           feedAd.interval > 0,
                           (idx + 1) % feedAd.interval == 0 {
                            StarveilDirectAdCard(slot: feedAd.homeCreative)
                                .padding(.horizontal, 20)
                        }
                    }
                    if let bannerAd = presentation.directAds.banner {
                        StarveilDirectAdCard(slot: bannerAd.homeCreative)
                            .padding(.horizontal, 20)
                    }
                }
                .padding(.top, 24)
                .padding(.bottom, 32)
            }
        }
        .ignoresSafeArea(edges: hasBanners ? .top : [])
        .starveilHideTopScrollEdgeEffect()
        .modifier(ScrollMetricsTracker(
            viewportSize: $viewportSize,
            pullDown: $heroPullDown,
            scrollOffset: $heroScrollOffset,
            showOverlay: $showOverlay
        ))
        .refreshable {
            await viewModel.refresh()
        }
    }
}

private extension HomeScreen {
    /// 按后台 `home_modules` 顺序渲染单个模块；无数据的模块整块不出现。
    @ViewBuilder
    func moduleSection(_ key: String) -> some View {
        switch key {
        case "links":
            if !viewModel.state.quickLinks.isEmpty {
                HomeLinksRow(links: viewModel.state.quickLinks) { link in
                    handleQuickLink(link)
                }
            }
        case "continue":
            if !viewModel.state.continueWatching.isEmpty {
                HomeContinueRail(items: viewModel.state.continueWatching) { item in
                    if let onSelectContinue = actions.onSelectContinue {
                        onSelectContinue(item)
                    } else {
                        actions.onSelectVod(item.vodId)
                    }
                }
            }
        default:
            ForEach(HomeModuleOrder.sections(for: key, in: viewModel.state.payload.sections)) { section in
                sectionView(section)
            }
        }
    }

    @ViewBuilder
    func sectionView(_ section: HomeSection) -> some View {
        if section.kind == "topic" {
            if viewModel.state.selectedTypeId == 0 && !viewModel.state.topics.isEmpty {
                VStack(alignment: .leading, spacing: 12) {
                    HomeSectionHeader(title: section.title, subtitle: section.subtitle, onMore: nil)
                    HomeTopicRow(topics: viewModel.state.topics, onSelectTopic: actions.onSelectTopic)
                }
            }
        } else {
            VStack(alignment: .leading, spacing: 12) {
                HomeSectionHeader(
                    title: section.title,
                    subtitle: section.subtitle,
                    onMore: section.kind == "guess" ? nil : {
                        actions.onOpenFilter(viewModel.state.selectedTypeId)
                    }
                )
                sectionContent(section)
            }
        }
    }

    @ViewBuilder
    func sectionContent(_ section: HomeSection) -> some View {
        switch section.kind {
        case "featured":
            HomeEditorialRow(vods: section.vods, onSelectVod: actions.onSelectVod)
        case "hot":
            HomeRankRow(vods: section.vods, onSelectVod: actions.onSelectVod)
        case "block" where section.layout == "row":
            horizontalPosterRow(section.vods)
        default:
            LazyVGrid(columns: gridColumns(for: section), spacing: 16) {
                ForEach(section.vods) { vod in
                    HomePosterCard(vod: vod) { actions.onSelectVod(vod.id) }
                }
            }
            .padding(.horizontal, 20)
        }
    }

    func handleQuickLink(_ link: QuickLinkItem) {
        switch link.targetType.lowercased() {
        case "topic":
            if link.targetId > 0 { actions.onSelectTopic(String(link.targetId)) }
        case "type", "filter", "category":
            actions.onOpenFilter(link.targetId)
        case "assistant", "ai":
            actions.onOpenAssistant()
        case "url", "web", "link":
            if let url = URL(string: link.url),
               let scheme = url.scheme?.lowercased(),
               scheme == "http" || scheme == "https" {
                openURL(url)
            }
        default:
            if link.targetId > 0 {
                actions.onSelectVod(link.targetId)
            } else if let url = URL(string: link.url),
                      let scheme = url.scheme?.lowercased(),
                      scheme == "http" || scheme == "https" {
                openURL(url)
            }
        }
    }

    func horizontalPosterRow(_ vods: [VodSummary]) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            LazyHStack(alignment: .top, spacing: 12) {
                ForEach(vods) { vod in
                    HomePosterCard(vod: vod, fixedWidth: 120) { actions.onSelectVod(vod.id) }
                }
            }
            .padding(.horizontal, 20)
        }
    }
}

private struct ScrollMetricsTracker: ViewModifier {
    @Binding var viewportSize: CGSize
    @Binding var pullDown: CGFloat
    @Binding var scrollOffset: CGFloat
    @Binding var showOverlay: Bool

    func body(content: Content) -> some View {
        if #available(iOS 18.0, macOS 15.0, *) {
            content
                .onGeometryChange(for: CGSize.self) {
                    CGSize(width: $0.size.width, height: $0.size.height + $0.safeAreaInsets.bottom)
                } action: { newSize in
                    if newSize.width > 0, newSize.height > newSize.width,
                       abs(newSize.width - viewportSize.width) > 1 || abs(newSize.height - viewportSize.height) > 1 {
                        viewportSize = newSize
                    }
                }
                .onScrollGeometryChange(for: CGFloat.self) { geo in
                    geo.contentOffset.y + geo.contentInsets.top
                } action: { old, offset in
                    pullDown = max(0, -offset)
                    scrollOffset = max(0, offset)
                    let delta = offset - old
                    if delta > 4 && offset > 50 {
                        withAnimation(.easeOut(duration: 0.25)) { showOverlay = false }
                    } else if delta < -4 || offset < 50 {
                        withAnimation(.easeOut(duration: 0.25)) { showOverlay = true }
                    }
                }
        } else {
            content
        }
    }
}
