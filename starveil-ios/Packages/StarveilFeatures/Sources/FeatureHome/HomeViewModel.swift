import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 首页 ViewModel：SWR 首帧铺底 + 分频道内存/磁盘双层缓存 + 后台预热，确保切换频道 0 延迟。
@MainActor
public final class HomeViewModel: ObservableObject {
    @Published public private(set) var state = HomeUiState()
    private let repository: VodFeedRepository
    private let discoveryRepository: VodDiscoveryRepository?
    private let topicRepository: TopicRepository?
    private var modules: [String] = []
    private var feedCache: [Int: HomeFeedPayload] = [:]
    private var linksCache: [Int: [QuickLinkItem]] = [:]
    private nonisolated(unsafe) var switchTask: Task<Void, Never>?
    private nonisolated(unsafe) var prewarmTask: Task<Void, Never>?

    deinit {
        switchTask?.cancel()
        prewarmTask?.cancel()
    }

    public init(
        repository: VodFeedRepository? = nil,
        discoveryRepository: VodDiscoveryRepository? = nil,
        topicRepository: TopicRepository? = nil
    ) {
        self.repository = repository ?? EmptyVodFeedRepository()
        self.discoveryRepository = discoveryRepository
        self.topicRepository = topicRepository
    }

    public func load(modules: [String]) async {
        self.modules = modules
        let activeTypeId = state.selectedTypeId
        let cached = await repository.cachedHomeFeed(typeId: activeTypeId)
        guard activeTypeId == state.selectedTypeId else { return }
        if !cached.isEmpty {
            feedCache[activeTypeId] = cached
        }
        let initialPayload = state.payload.isEmpty ? cached : state.payload
        state = HomeUiState(
            payload: initialPayload,
            types: state.types,
            selectedTypeId: activeTypeId,
            quickLinks: state.quickLinks,
            continueWatching: state.continueWatching,
            topics: state.topics,
            isLoading: initialPayload.isEmpty
        )
        await refresh()
        schedulePrewarm()
    }

    /// 切换频道：优先读内存缓存 0ms 秒切，其次读磁盘快照，最后后台静默刷新。
    public func selectType(_ typeId: Int) {
        guard typeId != state.selectedTypeId else { return }
        switchTask?.cancel()

        let memFeed = feedCache[typeId]
        let memLinks = linksCache[typeId] ?? []
        state = HomeUiState(
            payload: memFeed ?? state.payload,
            types: state.types,
            selectedTypeId: typeId,
            quickLinks: memFeed != nil ? memLinks : state.quickLinks,
            continueWatching: state.continueWatching,
            topics: state.topics,
            isLoading: false,
            isSwitching: memFeed == nil
        )

        let fallback = memFeed ?? state.payload
        switchTask = Task { [weak self] in
            guard let self else { return }
            if memFeed == nil {
                let diskFeed = await repository.cachedHomeFeed(typeId: typeId)
                if !Task.isCancelled, typeId == state.selectedTypeId, !diskFeed.isEmpty {
                    feedCache[typeId] = diskFeed
                    state = HomeUiState(
                        payload: diskFeed,
                        types: state.types,
                        selectedTypeId: typeId,
                        quickLinks: state.quickLinks,
                        continueWatching: state.continueWatching,
                        topics: state.topics,
                        isLoading: false,
                        isSwitching: false
                    )
                }
            }
            await fetchForTypeSwitch(typeId: typeId, fallbackPayload: feedCache[typeId] ?? fallback)
        }
    }

    public func refresh() async {
        switchTask?.cancel()
        let current = state.payload
        if current.isEmpty {
            state = HomeUiState(
                payload: current,
                types: state.types,
                selectedTypeId: state.selectedTypeId,
                quickLinks: state.quickLinks,
                continueWatching: state.continueWatching,
                topics: state.topics,
                isLoading: true
            )
        }
        await fetchFull(typeId: state.selectedTypeId, fallbackPayload: current)
    }

    private func schedulePrewarm() {
        prewarmTask?.cancel()
        let targets = Array(state.types.prefix(4).map(\.id)).filter { feedCache[$0] == nil }
        let mods = modules
        let repo = repository
        let discovery = discoveryRepository
        prewarmTask = Task.detached(priority: .utility) { [weak self] in
            // 错开冷启动后首 2 秒交互黄金期，避免后台预热抢占主线程与网络带宽。
            try? await Task.sleep(for: .seconds(2))
            if let discovery, !Task.isCancelled {
                _ = await discovery.cachedTypes()
                let defaultFilter = VodFilterQuery(typeId: 0, page: 1)
                if await discovery.cachedFilter(query: defaultFilter).isEmpty {
                    _ = await discovery.filter(query: defaultFilter)
                }
            }
            for tid in targets where !Task.isCancelled {
                let disk = await repo.cachedHomeFeed(typeId: tid)
                if !disk.isEmpty {
                    await MainActor.run { [weak self] in self?.feedCache[tid] = disk }
                    continue
                }
                if case let .success(loaded) = await repo.fetchHomeFeed(modules: mods, typeId: tid),
                   !loaded.isEmpty {
                    await MainActor.run { [weak self] in self?.feedCache[tid] = loaded }
                }
            }
        }
    }

    private func fetchForTypeSwitch(typeId: Int, fallbackPayload: HomeFeedPayload) async {
        async let feedRes = repository.fetchHomeFeed(modules: modules, typeId: typeId)
        async let linksRes = loadQuickLinksIfEnabled(typeId: typeId)

        let (result, links) = await (feedRes, linksRes)
        guard !Task.isCancelled, typeId == state.selectedTypeId else { return }

        linksCache[typeId] = links
        let meta = FeedSideSnapshot(
            types: state.types,
            links: links,
            progress: state.continueWatching,
            topics: state.topics
        )
        applyFeedResult(result, typeId: typeId, meta: meta, fallbackPayload: fallbackPayload)
    }

    private func fetchFull(typeId: Int, fallbackPayload: HomeFeedPayload) async {
        async let feedRes = repository.fetchHomeFeed(modules: modules, typeId: typeId)
        async let typesRes = loadPrimaryTypesIfNeeded()
        async let linksRes = loadQuickLinksIfEnabled(typeId: typeId)
        async let continueItems = loadContinueIfEnabled()
        async let topicsRes = loadHomeTopicsIfNeeded(typeId: typeId)

        let (result, primaryTypes, links, progress, topics) = await (
            feedRes,
            typesRes,
            linksRes,
            continueItems,
            topicsRes
        )
        guard !Task.isCancelled, typeId == state.selectedTypeId else { return }

        linksCache[typeId] = links
        let meta = FeedSideSnapshot(types: primaryTypes, links: links, progress: progress, topics: topics)
        applyFeedResult(result, typeId: typeId, meta: meta, fallbackPayload: fallbackPayload)
    }

    private func applyFeedResult(
        _ result: AppResult<HomeFeedPayload>,
        typeId: Int,
        meta: FeedSideSnapshot,
        fallbackPayload: HomeFeedPayload
    ) {
        switch result {
        case let .success(latest):
            feedCache[typeId] = latest
            state = HomeUiState(
                payload: latest,
                types: meta.types,
                selectedTypeId: typeId,
                quickLinks: meta.links,
                continueWatching: meta.progress,
                topics: meta.topics,
                isLoading: false,
                isSwitching: false
            )
        case let .failure(error):
            state = HomeUiState(
                payload: fallbackPayload,
                types: meta.types,
                selectedTypeId: typeId,
                quickLinks: meta.links,
                continueWatching: meta.progress,
                topics: meta.topics,
                isLoading: false,
                isSwitching: false,
                errorMessage: fallbackPayload.isEmpty ? error.userMessage : nil
            )
        }
    }
}

private extension HomeViewModel {
    /// 仅当后台 `home_modules` 含 `links` 时请求金刚区（对齐安卓 `HomeLoaders`）。
    func loadQuickLinksIfEnabled(typeId: Int) async -> [QuickLinkItem] {
        guard HomeModuleOrder.resolve(modules).contains("links") else { return [] }
        return await discoveryRepository?.fetchQuickLinks(typeId: typeId) ?? []
    }

    /// 仅当后台 `home_modules` 含 `continue` 时请求继续观看（对齐安卓 `HomeLoaders`）。
    func loadContinueIfEnabled() async -> [ContinueWatchingItem] {
        guard HomeModuleOrder.resolve(modules).contains("continue") else { return [] }
        return await discoveryRepository?.fetchContinueWatching() ?? []
    }

    func loadPrimaryTypesIfNeeded() async -> [VodTypeItem] {
        if !state.types.isEmpty { return state.types }
        let allTypes = await discoveryRepository?.fetchTypes() ?? []
        return allTypes.filter { $0.parentId == 0 }
    }

    func loadHomeTopicsIfNeeded(typeId: Int) async -> [TopicItem] {
        guard typeId == 0, modules.contains("topic"), let topicRepository else { return state.topics }
        if case let .success(list) = await topicRepository.fetchTopics() {
            return list
        }
        return state.topics
    }
}

private struct FeedSideSnapshot {
    let types: [VodTypeItem]
    let links: [QuickLinkItem]
    let progress: [ContinueWatchingItem]
    let topics: [TopicItem]
}
