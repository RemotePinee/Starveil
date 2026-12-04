import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 首页导航动作集合（控制参数个数 <= 5）。
public struct HomeNavigationActions: Sendable {
    public let onSelectVod: @Sendable (Int) -> Void
    public let onOpenSearch: @Sendable () -> Void
    public let onOpenFilter: @Sendable (Int) -> Void
    public let onOpenAssistant: @Sendable () -> Void
    public let onOpenLink: @Sendable (QuickLinkItem) -> Void

    public init(
        onSelectVod: @escaping @Sendable (Int) -> Void = { _ in },
        onOpenSearch: @escaping @Sendable () -> Void = {},
        onOpenFilter: @escaping @Sendable (Int) -> Void = { _ in },
        onOpenAssistant: @escaping @Sendable () -> Void = {},
        onOpenLink: @escaping @Sendable (QuickLinkItem) -> Void = { _ in }
    ) {
        self.onSelectVod = onSelectVod
        self.onOpenSearch = onOpenSearch
        self.onOpenFilter = onOpenFilter
        self.onOpenAssistant = onOpenAssistant
        self.onOpenLink = onOpenLink
    }
}

/// JellyGo `HomeView` 1:1 复刻：动态海报氛围光 + 70% 屏高双层视差 Hero + 滚动自动隐藏顶栏 + 32pt 宽松呼吸间距。
public struct HomeScreen: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var viewModel: HomeViewModel
    @State private var heroPullDown: CGFloat = 0
    @State private var heroScrollOffset: CGFloat = 0
    @State private var viewportSize: CGSize = .zero
    @State private var showOverlay = true

    private let modules: [String]
    private let searchHot: [String]
    private let actions: HomeNavigationActions

    private let threeColumns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    public init(
        viewModel: HomeViewModel? = nil,
        modules: [String] = [],
        searchHot: [String] = [],
        actions: HomeNavigationActions = HomeNavigationActions()
    ) {
        _viewModel = StateObject(wrappedValue: viewModel ?? HomeViewModel(repository: EmptyVodFeedRepository()))
        self.modules = modules
        self.searchHot = searchHot
        self.actions = actions
    }

    public var body: some View {
        contentBody
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .ambientPage()
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
            #endif
            .overlay(alignment: .top) {
                HomeTopBar(
                    types: viewModel.state.types,
                    selectedTypeId: viewModel.state.selectedTypeId,
                    showOverlay: showOverlay,
                    onOpenFilter: { actions.onOpenFilter(viewModel.state.selectedTypeId) },
                    onOpenAssistant: actions.onOpenAssistant,
                    onSelectType: { typeId in
                        Task { await viewModel.selectType(typeId) }
                    }
                )
            }
            .task(id: modules) { await viewModel.load(modules: modules) }
    }

    @ViewBuilder
    private var contentBody: some View {
        if viewModel.state.isLoading && viewModel.state.payload.isEmpty {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let error = viewModel.state.errorMessage, viewModel.state.payload.isEmpty {
            StarveilStatusView(title: "加载失败", message: error, retryTitle: "重试") {
                Task { await viewModel.refresh() }
            }
        } else if viewModel.state.isSwitching {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if viewModel.state.payload.isEmpty {
            StarveilStatusView(title: "该分类暂无内容", message: "切换上方频道或下拉刷新", retryTitle: "刷新") {
                Task { await viewModel.refresh() }
            }
        } else {
            feedScrollView
        }
    }

    private var feedScrollView: some View {
        let hasBanners = !viewModel.state.payload.banners.isEmpty
        return ScrollView(showsIndicators: false) {
            LazyVStack(alignment: .leading, spacing: 0) {
                if hasBanners {
                    HomeHeroCarousel(
                        banners: viewModel.state.payload.banners,
                        pullDown: heroPullDown,
                        scrollOffset: heroScrollOffset,
                        viewportSize: viewportSize
                    ) { banner in
                        if banner.vodId > 0 { actions.onSelectVod(banner.vodId) }
                    }
                } else {
                    Color.clear.frame(height: 68)
                }

                VStack(alignment: .leading, spacing: 32) {
                    HomeLinksRow(links: viewModel.state.quickLinks) { link in
                        if link.targetId > 0 {
                            actions.onSelectVod(link.targetId)
                        } else {
                            actions.onOpenLink(link)
                        }
                    }

                    HomeContinueRail(items: viewModel.state.continueWatching) { vodId in
                        actions.onSelectVod(vodId)
                    }

                    ForEach(viewModel.state.payload.sections) { section in
                        sectionView(section)
                    }
                }
                .padding(.top, 24)
                .padding(.bottom, 60)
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

    private func sectionView(_ section: HomeSection) -> some View {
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

    @ViewBuilder
    private func sectionContent(_ section: HomeSection) -> some View {
        switch section.kind {
        case "featured":
            HomeEditorialRow(vods: section.vods, onSelectVod: actions.onSelectVod)
        case "hot":
            HomeRankRow(vods: section.vods, onSelectVod: actions.onSelectVod)
        case "block" where section.layout == "row":
            horizontalPosterRow(section.vods)
        default:
            LazyVGrid(columns: threeColumns, spacing: 16) {
                ForEach(section.vods) { vod in
                    HomePosterCard(vod: vod) { actions.onSelectVod(vod.id) }
                }
            }
            .padding(.horizontal, 20)
        }
    }

    private func horizontalPosterRow(_ vods: [VodSummary]) -> some View {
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
                    if newSize.width > 0, newSize.height > 0,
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
