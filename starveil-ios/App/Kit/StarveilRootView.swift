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

/// 应用根视图壳：固定 JellyGo 风格双 Dock（首页 + 短剧）与右下独立搜索钮 + 全局 401 登录宿主 + 首页直播全屏横屏。
public struct StarveilRootView: View {
    @State var config = StartupConfig.fallback
    @State var selectedTabId = "home"
    @State private var lastContentTabId = "home"
    @State private var hasMountedShortplay = false
    @State private var hasMountedSearch = false
    @State private var isHomeCoveredByTab = false
    @State private var searchKeyword = ""
    @State private var searchSubmitToken = 0
    @State var homePath: [HomeNavRoute] = []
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
                discoveryRepository: resolvedRepos?.discovery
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
        .onChange(of: homePath.count) { count in
            if count == 0 {
                Task { await refreshProfileAvatar() }
            }
        }
        .onChange(of: showSplash) { visible in
            guard !visible else { return }
            Task { @MainActor in
                try? await Task.sleep(for: .milliseconds(260))
                if !hasMountedShortplay {
                    hasMountedShortplay = true
                }
                try? await Task.sleep(for: .milliseconds(180))
                if !hasMountedSearch {
                    hasMountedSearch = true
                }
            }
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

    private func openVodDetail(_ vodId: Int) {
        selectedTabId = "home"
        homePath.append(.detail(vodId: vodId))
    }

    private var isDockHidden: Bool {
        (selectedTabId == "home" && !homePath.isEmpty)
            || (selectedTabId == "shortplay" && (!shortplayPath.isEmpty || isShortplayExpanded))
    }

    private var homeNavigationStack: some View {
        NavigationStack(path: $homePath) {
            HomeScreen(
                viewModel: homeViewModel,
                modules: config.homeModules,
                searchHot: config.searchHot,
                profile: profileBadge,
                actions: HomeNavigationActions(
                    onSelectVod: { homePath.append(.detail(vodId: $0)) },
                    onPlayVod: { directPlayToken = DirectPlayToken(id: $0) },
                    onOpenProfile: { homePath.append(.profile) },
                    onOpenFilter: { homePath.append(.filter(typeId: $0)) },
                    onOpenAssistant: { homePath.append(.assistant) }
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
                homePath.append(.pay)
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
            onSelectRecommend: { recId in homePath.append(.detail(vodId: recId)) },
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
                        onOpenVip: { homePath.append(.pay) }
                    )
                }
            )
            .environment(\.starveilTheme, activeTheme)
        )
    }
    var mainTabView: some View {
        let isSearchMode = selectedTabId == "__search"
        let showHomeLayer = selectedTabId == "home" || (isSearchMode && lastContentTabId == "home")
        let showShortplayLayer = selectedTabId == "shortplay" || (isSearchMode && lastContentTabId == "shortplay")
        return ZStack {
            ZStack {
                homeNavigationStack
                    .opacity(showHomeLayer ? 1 : 0)
                    .allowsHitTesting(selectedTabId == "home")

                if hasMountedShortplay {
                    shortplayDestination
                        .opacity(showShortplayLayer ? 1 : 0)
                        .allowsHitTesting(selectedTabId == "shortplay")
                }
            }
            .transaction { $0.animation = nil }

            if hasMountedSearch {
                searchTabDestination
                    .opacity(isSearchMode ? 1 : 0)
                    .allowsHitTesting(isSearchMode)
                    .animation(.easeOut(duration: 0.22), value: isSearchMode)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .overlay(alignment: .bottom) {
            StarveilFloatingDock(
                selectedTabId: $selectedTabId,
                searchKeyword: $searchKeyword,
                lastContentTabId: lastContentTabId,
                isHidden: isDockHidden,
                searchActions: StarveilDockSearchActions(
                    onExit: { selectedTabId = lastContentTabId },
                    onSubmit: { searchSubmitToken += 1 }
                )
            )
        }
        .onChange(of: selectedTabId) { newTab in
            handleTabChange(to: newTab)
        }
    }

    func handleTabChange(to newTab: String) {
        if newTab == "shortplay" && !hasMountedShortplay {
            hasMountedShortplay = true
        }
        if newTab == "__search" && !hasMountedSearch {
            hasMountedSearch = true
        }
        if newTab != "__search" {
            lastContentTabId = newTab
        }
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
        SearchScreen(
            keyword: $searchKeyword,
            submitToken: searchSubmitToken,
            hotKeywords: config.searchHot,
            repository: repositories?.discovery
        ) { vodId in
            openVodDetail(vodId)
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
            onOpenPay: { homePath.append(.pay) },
            onSelectVod: { homePath.append(.detail(vodId: $0)) }
        )
    }
}
