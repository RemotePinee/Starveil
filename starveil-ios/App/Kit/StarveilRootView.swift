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

private enum HomeNavRoute: Hashable {
    case detail(vodId: Int)
    case player(title: String, source: PlaySource, episode: EpisodeItem)
    case filter(typeId: Int)
    case assistant
    case topicDetail(topicId: String)
    case profile
    case pay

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
        case (.assistant, .assistant), (.profile, .profile), (.pay, .pay):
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
        case let .filter(typeId):
            hasher.combine(2)
            hasher.combine(typeId)
        case .assistant:
            hasher.combine(3)
        case let .topicDetail(topicId):
            hasher.combine(4)
            hasher.combine(topicId)
        case .profile:
            hasher.combine(5)
        case .pay:
            hasher.combine(6)
        }
    }
}

/// 应用根视图壳：固定 JellyGo 风格双 Dock（首页 + 短剧）与右下独立搜索钮 + 全局 401 登录宿主 + 首页直播全屏横屏。
public struct StarveilRootView: View {
    @State private var config = StartupConfig.fallback
    @State private var selectedTabId = "home"
    @State private var lastContentTabId = "home"
    @State private var searchKeyword = ""
    @State private var searchSubmitToken = 0
    @State private var homePath: [HomeNavRoute] = []
    @State private var profileBadge = HomeProfileBadge()
    @State private var directPlayToken: DirectPlayToken?
    @State private var loginPromptReason: StarveilLoginReason?
    @State private var pendingAfterLogin: StarveilLoginPrompt.Completion?
    @State private var showSplash = true
    @State private var isContentReady = true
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
        selectedTabId == "home" && !homePath.isEmpty
    }

    private var homeNavigationStack: some View {
        NavigationStack(path: $homePath) {
            HomeScreen(
                viewModel: repositories.map {
                    HomeViewModel(repository: $0.vod, discoveryRepository: $0.discovery)
                },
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
        ZStack {
            homeNavigationStack
                .opacity(selectedTabId == "home" ? 1 : 0)
                .allowsHitTesting(selectedTabId == "home")

            if selectedTabId == "shortplay" {
                shortplayDestination
                    .transition(.opacity)
            }

            if selectedTabId == "__search" {
                searchTabDestination
                    .transition(.opacity)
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
                    onExit: {
                        withAnimation(.spring(response: 0.3, dampingFraction: 0.86)) {
                            selectedTabId = lastContentTabId
                        }
                    },
                    onSubmit: { searchSubmitToken += 1 }
                )
            )
        }
        .onChange(of: selectedTabId) { newTab in
            if newTab != "__search" {
                lastContentTabId = newTab
            }
        }
    }

    var searchTabDestination: some View {
        NavigationStack {
            SearchScreen(
                keyword: $searchKeyword,
                submitToken: searchSubmitToken,
                hotKeywords: config.searchHot,
                repository: repositories?.discovery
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
                onOpenSearch: { selectedTabId = "__search" },
                playerSlot: repositories.map { repos in
                    { vodId in
                        AnyView(ShortplayInlinePlayer(vodId: vodId, vodRepository: repos.vod))
                    }
                }
            )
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
