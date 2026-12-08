import CoreDesignSystem
import CoreModel
import FeaturePlayer
import FeatureShortplay
import SwiftUI

extension StarveilRootView {
    var shortplayDestination: some View {
        NavigationStack(path: $shortplayPath) {
            ShortplayScreen(
                shortplayConfig: config.shortplay,
                repository: repositories?.discovery,
                playbackState: ShortplayFeedPlaybackState(
                    isPaused: selectedTabId != "shortplay" || !shortplayPath.isEmpty
                ),
                isSeriesExpanded: $isShortplayExpanded,
                actions: ShortplayFeedActions(
                    onOpenFilter: { shortplayPath.append(.filter) },
                    onPrefetch: { ids in
                        guard let vodRepo = repositories?.vod else { return }
                        Task { await ShortplayPrefetcher.shared.schedulePrefetch(vodIds: ids, vodRepository: vodRepo) }
                    },
                    feedStageSlot: repositories.map { repos in
                        { ctx in
                            AnyView(
                                ShortplayFeedStageView(
                                    input: ShortplayFeedStageInput(
                                        items: ctx.items,
                                        activeIndex: ctx.activeIndex,
                                        reloadToken: ctx.reloadToken,
                                        isPaused: ctx.viewport.isPaused,
                                        safeInsets: ctx.viewport.safeInsets
                                    ),
                                    isExpanded: ctx.viewport.isExpanded,
                                    repos: ShortplayTheaterRepos(
                                        vod: repos.vod,
                                        playback: repos.playback,
                                        comments: repos.comments,
                                        sharedPlayback: shortplayFeedPlayback
                                    ),
                                    actions: ShortplayFeedStageActions(
                                        onPageSettled: ctx.onPageSettled,
                                        onToggleExpand: { expanded in
                                            withAnimation(.spring(response: 0.34, dampingFraction: 0.88)) {
                                                isShortplayExpanded = expanded
                                            }
                                        },
                                        onOpenVip: {
                                            isShortplayExpanded = false
                                            shortplayPath.removeAll()
                                            selectedTabId = "home"
                                            openHomePay()
                                        }
                                    )
                                )
                            )
                        }
                    }
                )
            )
            .starveilTabBarHidden(!shortplayPath.isEmpty || isShortplayExpanded)
            .navigationDestination(for: ShortplayNavRoute.self) { route in
                shortplayRouteDestination(route)
            }
        }
    }

    @ViewBuilder
    private func shortplayRouteDestination(_ route: ShortplayNavRoute) -> some View {
        switch route {
        case .filter:
            ShortplayFilterScreen(
                shortplayConfig: config.shortplay,
                repository: repositories?.discovery
            ) { vod in
                let target = ShortplayTheaterTarget(
                    vodId: vod.id,
                    title: vod.name,
                    coverURL: vod.coverURL,
                    remarks: vod.typeName.isEmpty ? vod.remarks : vod.typeName,
                    blurb: vod.blurb
                )
                shortplayPath.append(.theater(target))
            }
        case let .theater(target):
            if let repos = repositories {
                ShortplayStandaloneTheaterHost(
                    target: target,
                    repos: ShortplayTheaterRepos(
                        vod: repos.vod,
                        playback: repos.playback,
                        comments: repos.comments,
                        sharedPlayback: nil
                    ),
                    onClose: {
                        if !shortplayPath.isEmpty { shortplayPath.removeLast() }
                    },
                    onOpenVip: {
                        shortplayPath.removeAll()
                        selectedTabId = "home"
                        openHomePay()
                    }
                )
            }
        }
    }
    @ViewBuilder
    func homeShortplayTheaterDestination(_ target: ShortplayTheaterTarget) -> some View {
        if let repos = repositories {
            ShortplayStandaloneTheaterHost(
                target: target,
                repos: ShortplayTheaterRepos(
                    vod: repos.vod,
                    playback: repos.playback,
                    comments: repos.comments,
                    sharedPlayback: nil
                ),
                onClose: { navContainer.homeNav.pop() },
                onOpenVip: { navContainer.homeNav.push(.pay()) }
            )
        }
    }

    /// 观看记录 / 个人中心「继续观看」点击分流（对齐安卓 `HistoryDestination.openContinueWatching`）：
    /// 依据后台短剧配置（`shortplay_type_id` / `shortplay_types` / `shortplay_tabs` / `shortplay_categories`）判定：
    /// - 短剧 → 直进竖屏短剧剧场并按保存的集号与秒数续播；
    /// - 正剧 → 进影片详情页。
    func openHistoryItem(_ item: UserHistoryItem) {
        let payload = HistoryResumePayload(
            vodId: item.vodId,
            title: item.vodName,
            coverURL: item.vodPic,
            typeId: item.typeId,
            typeName: item.typeName,
            episodeIndex: item.episodeIndex,
            progressSeconds: item.progressSec
        )
        routeHistoryPayload(payload)
    }

    /// 首页「继续观看」点击分流（对齐安卓 `openVod`）：短剧进竖屏短剧剧场续播，正剧进详情页由详情页断点续播。
    func openContinueItem(_ item: ContinueWatchingItem) {
        let payload = HistoryResumePayload(
            vodId: item.vodId,
            title: item.vodName,
            coverURL: item.coverURL,
            typeId: item.typeId,
            typeName: item.typeName,
            episodeIndex: item.episodeIndex,
            progressSeconds: item.progressSeconds
        )
        routeHistoryPayload(payload)
    }

    private func routeHistoryPayload(_ payload: HistoryResumePayload) {
        if config.shortplay.isShortplay(typeId: payload.typeId, typeName: payload.typeName) {
            pushShortplayResume(payload: payload, detail: nil)
            return
        }
        guard !isResolvingHistoryRoute else { return }
        isResolvingHistoryRoute = true
        Task {
            defer { isResolvingHistoryRoute = false }
            let detail = await fetchDetailForShortplayCheck(vodId: payload.vodId)
            let isShortplay = detail.map {
                config.shortplay.isShortplay(
                    typeId: $0.typeId,
                    typeName: $0.typeName,
                    typeParentName: $0.typeParentName
                )
            } ?? false
            if isShortplay, let detail {
                pushShortplayResume(payload: payload, detail: detail)
            } else {
                navContainer.homeNav.push(.detail(vodId: payload.vodId))
            }
        }
    }

    private func fetchDetailForShortplayCheck(vodId: Int) async -> VodDetail? {
        if let cached = await ShortplayPrefetcher.shared.cachedDetail(vodId: vodId) {
            return cached
        }
        guard let vodRepo = repositories?.vod else { return nil }
        if case let .success(detail) = await vodRepo.fetchDetail(vodId: vodId) {
            await ShortplayPrefetcher.shared.storeDetail(detail)
            return detail
        }
        return nil
    }

    private func pushShortplayResume(payload: HistoryResumePayload, detail: VodDetail?) {
        let title = payload.title.isEmpty ? (detail?.name ?? "") : payload.title
        let cover = payload.coverURL.isEmpty ? (detail?.coverURL ?? "") : payload.coverURL
        let remarks: String
        if let detail {
            remarks = detail.typeName.isEmpty ? detail.remarks : detail.typeName
        } else {
            remarks = payload.typeName
        }
        let target = ShortplayTheaterTarget(
            vodId: payload.vodId,
            title: title,
            coverURL: cover,
            remarks: remarks,
            blurb: detail?.blurb ?? "",
            initialEpisodeIndex: max(0, payload.episodeIndex),
            initialSeconds: Double(max(0, payload.progressSeconds))
        )
        navContainer.homeNav.push(.shortplayTheater(target))
    }
}

private struct HistoryResumePayload {
    let vodId: Int
    let title: String
    let coverURL: String
    let typeId: Int
    let typeName: String
    let episodeIndex: Int
    let progressSeconds: Int
}

struct ShortplayStandaloneTheaterHost: View {
    @State private var safeInsets = EdgeInsets()
    let target: ShortplayTheaterTarget
    let repos: ShortplayTheaterRepos
    let onClose: () -> Void
    let onOpenVip: () -> Void

    var body: some View {
        ZStack {
            Color.clear
                .background(
                    GeometryReader { proxy in
                        Color.clear
                            .onAppear { safeInsets = proxy.safeAreaInsets }
                            .onChange(of: proxy.safeAreaInsets) { safeInsets = $0 }
                    }
                )
                .allowsHitTesting(false)
            ShortplayTheaterScreen(
                target: target,
                repos: repos,
                presentation: ShortplayTheaterPresentation(isActive: true, isExpanded: true, safeInsets: safeInsets),
                actions: ShortplayTheaterActions(onToggleExpand: { _ in }, onClose: onClose, onOpenVip: onOpenVip)
            )
            .ignoresSafeArea()
        }
    }
}
