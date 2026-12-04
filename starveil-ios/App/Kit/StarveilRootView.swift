import CoreCommon
import CoreDesignSystem
import CoreModel
import CoreNetwork
import FeatureAssistant
import FeatureDetail
import FeatureHome
import FeatureLive
import FeaturePay
import FeaturePlayer
import FeatureRank
import FeatureShortplay
import FeatureTopic
import FeatureUser
import StarveilData
import SwiftUI

private enum HomeNavRoute: Hashable {
    case detail(vodId: Int)
    case player(title: String, source: PlaySource, episode: EpisodeItem)
    case search
    case filter(typeId: Int)
    case assistant
    case topicDetail(topicId: String)

    static func == (lhs: HomeNavRoute, rhs: HomeNavRoute) -> Bool {
        switch (lhs, rhs) {
        case let (.detail(a), .detail(b)):
            return a == b
        case let (.player(t1, s1, e1), .player(t2, s2, e2)):
            return t1 == t2 && s1.sid == s2.sid && e1.nid == e2.nid
        case let (.filter(a), .filter(b)):
            return a == b
        case let (.topicDetail(a), .topicDetail(b)):
            return a == b
        case (.search, .search), (.assistant, .assistant):
            return true
        default:
            return false
        }
    }

    func hash(into hasher: inout Hasher) {
        switch self {
        case let .detail(vodId):
            hasher.combine(0)
            hasher.combine(vodId)
        case let .player(title, source, episode):
            hasher.combine(1)
            hasher.combine(title)
            hasher.combine(source.sid)
            hasher.combine(episode.nid)
        case .search:
            hasher.combine(2)
        case let .filter(typeId):
            hasher.combine(3)
            hasher.combine(typeId)
        case .assistant:
            hasher.combine(4)
        case let .topicDetail(topicId):
            hasher.combine(5)
            hasher.combine(topicId)
        }
    }
}

/// 应用根视图壳：同步后端 startup 配置、管理 NavigationStack 主链路与 Deep Link。
public struct StarveilRootView: View {
    @State private var config = StartupConfig.fallback
    @State private var selectedTabId = "home"
    @State private var homePath: [HomeNavRoute] = []
    @State private var showSplash = true
    @State private var isContentReady = false
    private let repositories: AppRepositories?
    private let onDeepLink: ((StarveilDeepLink) -> Void)?

    public init(
        startupRepository: StartupRepository? = nil,
        vodRepository: VodFeedRepository? = nil,
        discoveryRepository: VodDiscoveryRepository? = nil,
        assistantRepository: AssistantRepository? = nil,
        onDeepLink: ((StarveilDeepLink) -> Void)? = nil
    ) {
        let defaults = AppRepositories.makeDefault()
        if let defaults {
            self.repositories = AppRepositories(
                startup: startupRepository ?? defaults.startup,
                vod: vodRepository ?? defaults.vod,
                discovery: discoveryRepository ?? defaults.discovery,
                assistant: assistantRepository ?? defaults.assistant,
                playback: defaults.playback,
                comments: defaults.comments,
                catalog: defaults.catalog,
                pay: defaults.pay,
                session: defaults.session,
                user: defaults.user
            )
        } else {
            self.repositories = nil
        }
        self.onDeepLink = onDeepLink
    }

    private var activeTheme: StarveilTheme {
        StarveilTheme.resolve(skinCode: config.themeCode, darkTheme: true)
    }

    public var body: some View {
        ZStack {
            activeTheme.background.ignoresSafeArea()
            if isContentReady {
                mainTabView
                    .tint(activeTheme.primary)
                    .preferredColorScheme(.dark)
                    .environment(\.starveilTheme, activeTheme)
                    .starveilZoomScope()
            }

            StarveilSplashOverlay(isVisible: $showSplash, isContentReady: $isContentReady)
                .environment(\.starveilTheme, activeTheme)
        }
        .preferredColorScheme(.dark)
        .task { await loadStartupConfig() }
        .onOpenURL { url in
            if let route = StarveilDeepLink.parse(url) {
                onDeepLink?(route)
            }
        }
    }

    private func loadStartupConfig() async {
        guard let startupRepository = repositories?.startup else {
            return
        }
        config = await startupRepository.cachedConfig()
        if case let .success(latest) = await startupRepository.fetchConfig() {
            config = latest
        }
    }

    @ViewBuilder
    private func tabDestination(for tab: BottomTabSpec) -> some View {
        switch tab.mode {
        case "shortplay":
            shortplayDestination
        case "rank":
            NavigationStack {
                RankScreen(repository: repositories?.catalog) { openVodDetail($0) }
            }
        case "topic":
            NavigationStack {
                TopicScreen(repository: repositories?.catalog) { topic in
                    selectedTabId = "home"
                    homePath.append(.topicDetail(topicId: topic.id))
                }
            }
        case "live":
            LiveScreen(repository: repositories?.catalog)
        case "vip":
            vipDestination
        case "user":
            userDestination
        case "home":
            homeNavigationStack
        default:
            TopicScreen(repository: repositories?.catalog)
        }
    }

    private func openVodDetail(_ vodId: Int) {
        selectedTabId = "home"
        homePath.append(.detail(vodId: vodId))
    }

    private var homeNavigationStack: some View {
        NavigationStack(path: $homePath) {
            HomeScreen(
                viewModel: repositories.map {
                    HomeViewModel(repository: $0.vod, discoveryRepository: $0.discovery)
                },
                modules: config.homeModules,
                searchHot: config.searchHot,
                actions: HomeNavigationActions(
                    onSelectVod: { vodId in Task { @MainActor in homePath.append(.detail(vodId: vodId)) } },
                    onOpenSearch: { Task { @MainActor in homePath.append(.search) } },
                    onOpenFilter: { typeId in Task { @MainActor in homePath.append(.filter(typeId: typeId)) } },
                    onOpenAssistant: { Task { @MainActor in homePath.append(.assistant) } }
                )
            )
            .navigationDestination(for: HomeNavRoute.self) { route in
                homeDestination(route)
            }
        }
    }

    @ViewBuilder
    private func homeDestination(_ route: HomeNavRoute) -> some View {
        switch route {
        case let .detail(vodId):
            makeDetailScreen(vodId: vodId)
        case let .player(title, source, episode):
            PlayerScreen(title: title, source: source, episode: episode)
        case .search:
            SearchScreen(hotKeywords: config.searchHot, repository: repositories?.discovery) { vodId in
                homePath.append(.detail(vodId: vodId))
            }
        case let .filter(typeId):
            FilterScreen(initialTypeId: typeId, repository: repositories?.discovery) { vodId in
                homePath.append(.detail(vodId: vodId))
            }
        case .assistant:
            AssistantScreen(repository: repositories?.assistant) { vodId in
                homePath.append(.detail(vodId: vodId))
            }
        case let .topicDetail(topicId):
            TopicDetailScreen(topicId: topicId, repository: repositories?.catalog) { vodId in
                homePath.append(.detail(vodId: vodId))
            }
        }
    }

    private func makeDetailScreen(vodId: Int) -> some View {
        let detailRepos = repositories.map {
            DetailRepositories(
                vod: $0.vod,
                playback: $0.playback,
                comments: $0.comments,
                discovery: $0.discovery
            )
        }
        return DetailScreen(
            vodId: vodId,
            repos: detailRepos,
            onSelectRecommend: { recId in homePath.append(.detail(vodId: recId)) },
            heroBuilder: { ctx in
                let target = PlaybackTarget(
                    vodId: ctx.detail.id,
                    vodName: ctx.detail.name,
                    vodPic: ctx.detail.coverURL,
                    sourceIndex: ctx.sourceIndex,
                    episodeIndex: ctx.episodeIndex,
                    source: ctx.source,
                    episode: ctx.episode,
                    resumeSeconds: ctx.resumeSeconds
                )
                return AnyView(
                    PlayerStageView(
                        target: target,
                        repository: repositories?.playback,
                        onBack: ctx.onClose,
                        onOpenVip: { selectedTabId = "vip" }
                    )
                )
            }
        )
    }
}

private extension StarveilRootView {
    @ViewBuilder
    var mainTabView: some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            TabView(selection: $selectedTabId) {
                ForEach(config.bottomTabs, id: \.id) { tab in
                    Tab(tab.title, systemImage: StarveilTabIcon.systemName(for: tab), value: tab.id) {
                        tabDestination(for: tab)
                    }
                }
                Tab("搜索", systemImage: "magnifyingglass", value: "__search", role: .search) {
                    searchTabDestination
                }
            }
            .tabViewSearchActivation(.searchTabSelection)
        } else {
            legacyTabView
        }
        #else
        legacyTabView
        #endif
    }

    var legacyTabView: some View {
        TabView(selection: $selectedTabId) {
            ForEach(config.bottomTabs, id: \.id) { tab in
                tabDestination(for: tab)
                    .tabItem { Label(tab.title, systemImage: StarveilTabIcon.systemName(for: tab)) }
                    .tag(tab.id)
            }
        }
    }

    var searchTabDestination: some View {
        NavigationStack {
            SearchScreen(
                hotKeywords: config.searchHot,
                repository: repositories?.discovery,
                isTab: true
            ) { vodId in
                openVodDetail(vodId)
            }
        }
    }

    var shortplayDestination: some View {
        NavigationStack {
            ShortplayScreen(
                repository: repositories?.discovery,
                onSelectVod: { openVodDetail($0) },
                onOpenSearch: {
                    selectedTabId = "home"
                    homePath.append(.search)
                },
                playerSlot: repositories.map { repos in
                    { vodId in
                        AnyView(ShortplayInlinePlayer(vodId: vodId, vodRepository: repos.vod))
                    }
                }
            )
        }
    }

    var vipDestination: some View {
        NavigationStack {
            PayScreen(
                viewModel: repositories.map {
                    PayViewModel(
                        repository: $0.pay,
                        userRepository: $0.user,
                        payments: config.payments
                    )
                }
            )
        }
    }

    var userDestination: some View {
        UserScreen(
            repository: repositories?.user,
            sessionRepository: repositories?.session,
            memberEnabled: config.memberEnabled,
            onOpenPay: {
                if let vipTab = config.bottomTabs.first(where: { $0.mode == "vip" }) {
                    selectedTabId = vipTab.id
                }
            },
            onSelectVod: { openVodDetail($0) }
        )
    }
}
