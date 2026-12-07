import CoreCommon
import CoreDesignSystem
import CoreModel
import CoreNetwork
import FeatureAssistant
import FeatureDetail
import FeatureHome
import FeaturePay
import FeaturePlayer
import FeatureShortplay
import FeatureTopic
import FeatureUser
import StarveilData
import SwiftUI

/// 应用根视图壳：iOS 26 原生液态玻璃 `TabView` + `Tab(role: .search)` + 下滑自动收小 + 全局 401 登录宿主 + 全屏横屏播放。
public struct StarveilRootView: View {
    @State var config = StartupConfig.fallback
    @State var selectedTabId = "home"
    @State private var isHomeCoveredByTab = false
    @StateObject private var navContainer = RootNavContainer()
    @State var shortplayPath: [ShortplayNavRoute] = []
    @State var isShortplayExpanded = false
    @StateObject var shortplayFeedPlayback = ShortplayFeedPlayback()
    @StateObject private var homeViewModel: HomeViewModel
    @State private var profileBadge = HomeProfileBadge()
    @State private var directPlayToken: DirectPlayToken?
    @State private var loginPromptReason: StarveilLoginReason?
    @State private var pendingAfterLogin: StarveilLoginPrompt.Completion?
    @State private var showSplash = true
    @State private var isContentReady = false
    let repositories: AppRepositories?
    private let onDeepLink: ((StarveilDeepLink) -> Void)?

    public init(
        startupRepository: StartupRepository? = nil,
        vodRepository: VodFeedRepository? = nil,
        discoveryRepository: VodDiscoveryRepository? = nil,
        assistantRepository: AssistantRepository? = nil,
        onDeepLink: ((StarveilDeepLink) -> Void)? = nil
    ) {
        let defaults = AppRepositories.makeDefault()
        let resolvedRepos: AppRepositories?
        if let defaults {
            resolvedRepos = AppRepositories(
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
            resolvedRepos = nil
        }
        self.repositories = resolvedRepos
        self.onDeepLink = onDeepLink
        _homeViewModel = StateObject(
            wrappedValue: HomeViewModel(
                repository: resolvedRepos?.vod,
                discoveryRepository: resolvedRepos?.discovery,
                topicRepository: resolvedRepos?.catalog
            )
        )
    }

    /// iOS 固定使用方案 1 极简影院风主题（不跟随后台 app_theme_ui）。
    private var activeTheme: StarveilTheme { .cinema }

    private var globalLoginPrompt: StarveilLoginPrompt {
        StarveilLoginPrompt { reason, completion in
            loginPromptReason = reason
            pendingAfterLogin = completion
        }
    }

    public var body: some View {
        ZStack {
            activeTheme.background.ignoresSafeArea()
            if isContentReady {
                mainTabView
                    .tint(activeTheme.primary)
                    .preferredColorScheme(.dark)
                    .environment(\.starveilTheme, activeTheme)
                    .environment(\.starveilLoginPrompt, globalLoginPrompt)
                    .starveilZoomScope()
            }

            StarveilSplashOverlay(isVisible: $showSplash, isContentReady: $isContentReady)
                .environment(\.starveilTheme, activeTheme)
        }
        .preferredColorScheme(.dark)
        .sheet(item: $loginPromptReason) { reason in
            if let userRepo = repositories?.user {
                UserAuthSheet(repository: userRepo, subtitle: reason.subtitle) { detail in
                    profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
                    let resume = pendingAfterLogin
                    pendingAfterLogin = nil
                    resume?()
                }
                .environment(\.starveilTheme, activeTheme)
            }
        }
        .starveilLandscapeCover(item: $directPlayToken) { token in
            directPlayCover(vodId: token.id)
        }
        .task {
            #if os(iOS)
            if directPlayToken == nil, StarveilOrientationController.shared.isCurrentlyLandscape {
                StarveilOrientationController.shared.lockPortrait()
            }
            #endif
            await loadStartupConfig()
            await refreshProfileAvatar()
        }
        .onOpenURL { url in
            if let route = StarveilDeepLink.parse(url) {
                onDeepLink?(route)
            }
        }
    }

    private func loadStartupConfig() async {
        guard let startupRepository = repositories?.startup else { return }
        config = await startupRepository.cachedConfig()
        if case let .success(latest) = await startupRepository.fetchConfig() {
            config = latest
        }
    }

    private func refreshProfileAvatar() async {
        if let cached = await repositories?.session.cachedUser() {
            profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: cached.avatarURL)
        } else {
            profileBadge = HomeProfileBadge()
        }
    }

    func openHomePay() {
        navContainer.homeNav.path.append(.pay)
    }

    private func openVodDetail(_ vodId: Int) {
        selectedTabId = "home"
        navContainer.homeNav.path.append(.detail(vodId: vodId))
    }

    private var homeNavigationStack: some View {
        HomeIsolatedNavStack(
            homeNav: navContainer.homeNav,
            onReturnToRoot: { Task { await refreshProfileAvatar() } },
            root: {
                HomeScreen(
                    viewModel: homeViewModel,
                    modules: config.homeModules,
                    searchHot: config.searchHot,
                    profile: profileBadge,
                    actions: HomeNavigationActions(
                        onSelectVod: { navContainer.homeNav.path.append(.detail(vodId: $0)) },
                        onPlayVod: { directPlayToken = DirectPlayToken(id: $0) },
                        onOpenProfile: { navContainer.homeNav.path.append(.profile) },
                        onOpenFilter: { navContainer.homeNav.path.append(.filter(typeId: $0)) },
                        onOpenAssistant: { navContainer.homeNav.path.append(.assistant) }
                    ).withTopicSelection { navContainer.homeNav.path.append(.topicDetail(topicId: $0)) }
                )
            },
            destination: { route in
                homeDestination(route)
            }
        )
    }

    @ViewBuilder
    private func homeDestination(_ route: HomeNavRoute) -> some View {
        switch route {
        case let .detail(vodId):
            makeDetailScreen(vodId: vodId)
        case let .player(title, source, episode):
            PlayerScreen(title: title, source: source, episode: episode)
        case let .filter(typeId):
            FilterScreen(initialTypeId: typeId, repository: repositories?.discovery) { vodId in
                navContainer.homeNav.path.append(.detail(vodId: vodId))
            }
        case .assistant:
            AssistantScreen(repository: repositories?.assistant) { vodId in
                navContainer.homeNav.path.append(.detail(vodId: vodId))
            }
        case let .topicDetail(topicId):
            TopicDetailScreen(topicId: topicId, repository: repositories?.catalog) { vodId in
                navContainer.homeNav.path.append(.detail(vodId: vodId))
            }
        case .profile:
            profileDestination
        case .pay:
            payDestination
        }
    }
}

private extension StarveilRootView {
    func directPlayCover(vodId: Int) -> some View {
        DirectPlayModalView(
            vodId: vodId,
            repositories: repositories,
            onClose: { directPlayToken = nil },
            onOpenVip: {
                directPlayToken = nil
                navContainer.homeNav.path.append(.pay)
            },
            onSignedIn: { detail in
                profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
            }
        )
        .environment(\.starveilTheme, activeTheme)
    }

    func makeDetailScreen(vodId: Int) -> some View {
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
            onSelectRecommend: { recId in navContainer.homeNav.path.append(.detail(vodId: recId)) },
            heroBuilder: { ctx in makeDetailPlayerView(ctx: ctx) }
        )
    }

    func makeDetailPlayerView(ctx: DetailHeroContext) -> AnyView {
        let target = PlaybackTarget(
            vodId: ctx.detail.id,
            vodName: ctx.detail.name,
            vodPic: ctx.detail.coverURL,
            sourceIndex: ctx.sourceIndex,
            episodeIndex: ctx.episodeIndex,
            source: ctx.source,
            episode: ctx.episode,
            resumeSeconds: ctx.resumeSeconds,
            allSources: ctx.detail.sources
        )
        return AnyView(
            StarveilModalLoginHost(
                userRepository: repositories?.user,
                onSignedIn: { detail in
                    profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
                },
                content: {
                    PlayerStageView(
                        target: target,
                        repository: repositories?.playback,
                        onBack: ctx.onClose,
                        onOpenVip: { navContainer.homeNav.path.append(.pay) }
                    )
                }
            )
            .environment(\.starveilTheme, activeTheme)
        )
    }
    @ViewBuilder
    var mainTabView: some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            TabView(selection: $selectedTabId) {
                Tab("首页", systemImage: "house.fill", value: "home") {
                    homeNavigationStack
                }
                Tab("短剧", systemImage: "film.stack", value: "shortplay") {
                    shortplayDestination
                }
                Tab("搜索", systemImage: "magnifyingglass", value: "__search", role: .search) {
                    searchTabDestination
                }
            }
            .tabViewSearchActivation(.searchTabSelection)
            .tabBarMinimizeBehavior(.onScrollDown)
            .onChange(of: selectedTabId) { newTab in
                handleTabChange(to: newTab)
            }
        } else {
            legacyTabView
                .onChange(of: selectedTabId) { newTab in
                    handleTabChange(to: newTab)
                }
        }
        #else
        legacyTabView
            .onChange(of: selectedTabId) { newTab in
                handleTabChange(to: newTab)
            }
        #endif
    }

    var legacyTabView: some View {
        TabView(selection: $selectedTabId) {
            homeNavigationStack
                .tabItem { Label("首页", systemImage: "house.fill") }
                .tag("home")
            shortplayDestination
                .tabItem { Label("短剧", systemImage: "film.stack") }
                .tag("shortplay")
            searchTabDestination
                .tabItem { Label("搜索", systemImage: "magnifyingglass") }
                .tag("__search")
        }
    }

    func handleTabChange(to newTab: String) {
        let shouldCoverHome = newTab != "home"
        if shouldCoverHome && !isHomeCoveredByTab {
            isHomeCoveredByTab = true
            BackgroundMotion.shared.cover()
        } else if !shouldCoverHome && isHomeCoveredByTab {
            isHomeCoveredByTab = false
            BackgroundMotion.shared.uncover()
        }
        if newTab != "shortplay" {
            Task { @MainActor in
                await ShortplayPrefetcher.shared.cancelPending()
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

    var payDestination: some View {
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

    var profileDestination: some View {
        UserScreen(
            repository: repositories?.user,
            sessionRepository: repositories?.session,
            memberEnabled: config.memberEnabled,
            onOpenPay: { navContainer.homeNav.path.append(.pay) },
            onSelectVod: { navContainer.homeNav.path.append(.detail(vodId: $0)) }
        )
    }
}
