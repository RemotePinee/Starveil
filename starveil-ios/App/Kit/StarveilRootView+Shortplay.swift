import CoreDesignSystem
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
}

private struct ShortplayStandaloneTheaterHost: View {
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
