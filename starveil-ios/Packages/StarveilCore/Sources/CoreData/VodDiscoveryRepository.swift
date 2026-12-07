import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 影片扩展筛选条件（地区/年份/题材/语言）。
public struct VodFilterFacets: Sendable, Equatable {
    public var area: String
    public var year: String
    public var className: String
    public var lang: String

    public init(area: String = "", year: String = "", className: String = "", lang: String = "") {
        self.area = area
        self.year = year
        self.className = className
        self.lang = lang
    }
}

/// 片库筛选参数对象（与后端 `v1.vod` query 逐字对齐）。
public struct VodFilterQuery: Sendable, Equatable {
    public var typeId: Int
    public var typeIds: String
    public var order: String
    public var page: Int
    public var facets: VodFilterFacets

    public init(
        typeId: Int = 0,
        typeIds: String = "",
        order: String = "",
        page: Int = 1,
        facets: VodFilterFacets = VodFilterFacets()
    ) {
        self.typeId = typeId
        self.typeIds = typeIds
        self.order = order
        self.page = page
        self.facets = facets
    }

    public var snapshotKey: String {
        let resolvedOrder = order.isEmpty ? "time" : order
        return "vod_filter_v1_\(typeId)_\(typeIds)_\(resolvedOrder)_"
            + "\(facets.area)_\(facets.year)_\(facets.className)_\(facets.lang)"
    }
}

/// 搜索、片库筛选、快捷入口与继续观看仓储。
public protocol VodDiscoveryRepository: Sendable {
    func cachedTypesSync() -> [VodTypeItem]
    func cachedFilterSync(query: VodFilterQuery) -> [VodSummary]
    func cachedTypes() async -> [VodTypeItem]
    func cachedFilter(query: VodFilterQuery) async -> [VodSummary]
    func fetchTypes() async -> [VodTypeItem]
    func fetchQuickLinks(typeId: Int) async -> [QuickLinkItem]
    func fetchContinueWatching() async -> [ContinueWatchingItem]
    func search(keyword: String, page: Int) async -> AppResult<VodPageResult>
    func filter(query: VodFilterQuery) async -> AppResult<VodPageResult>
}

public extension VodDiscoveryRepository {
    func cachedTypesSync() -> [VodTypeItem] { [] }
    func cachedFilterSync(query: VodFilterQuery) -> [VodSummary] { [] }
    func cachedTypes() async -> [VodTypeItem] { [] }
    func cachedFilter(query: VodFilterQuery) async -> [VodSummary] { [] }

    func fetchQuickLinks() async -> [QuickLinkItem] {
        await fetchQuickLinks(typeId: 0)
    }
}

private final class DiscoveryMemoryCache: @unchecked Sendable {
    private let lock = NSLock()
    private var generation: UInt64 = 0
    private var typesStorage: [VodTypeItem] = []
    private var filterStorage: [String: [VodSummary]] = [:]

    func types(generation currentGen: UInt64) -> [VodTypeItem] {
        lock.withLock {
            syncLocked(to: currentGen)
            return typesStorage
        }
    }

    func storeTypes(_ items: [VodTypeItem], generation currentGen: UInt64) {
        guard !items.isEmpty else { return }
        lock.withLock {
            syncLocked(to: currentGen)
            typesStorage = items
        }
    }

    func filterItems(for key: String, generation currentGen: UInt64) -> [VodSummary] {
        lock.withLock {
            syncLocked(to: currentGen)
            return filterStorage[key] ?? []
        }
    }

    func storeFilterItems(_ items: [VodSummary], for key: String, generation currentGen: UInt64) {
        guard !items.isEmpty else { return }
        lock.withLock {
            syncLocked(to: currentGen)
            if filterStorage.count >= 40 {
                filterStorage.removeAll(keepingCapacity: true)
            }
            filterStorage[key] = items
        }
    }

    private func syncLocked(to currentGen: UInt64) {
        if generation != currentGen {
            generation = currentGen
            typesStorage = []
            filterStorage.removeAll(keepingCapacity: true)
        }
    }
}

public actor LiveVodDiscoveryRepository: VodDiscoveryRepository {
    private static let defaultPageSize = 18
    private static let typesSnapshotKey = "vod_types_v1"

    private let apiClient: ApiClient
    private let snapshotStore: SnapshotStore
    private let memoryCache = DiscoveryMemoryCache()

    public init(apiClient: ApiClient, snapshotStore: SnapshotStore = SnapshotStore()) {
        self.apiClient = apiClient
        self.snapshotStore = snapshotStore
    }

    public nonisolated func cachedTypesSync() -> [VodTypeItem] {
        memoryCache.types(generation: snapshotStore.syncGeneration())
    }

    public nonisolated func cachedFilterSync(query: VodFilterQuery) -> [VodSummary] {
        memoryCache.filterItems(for: query.snapshotKey, generation: snapshotStore.syncGeneration())
    }

    public func cachedTypes() async -> [VodTypeItem] {
        let gen = snapshotStore.syncGeneration()
        let mem = memoryCache.types(generation: gen)
        if !mem.isEmpty { return mem }
        let disk = await snapshotStore.read(key: Self.typesSnapshotKey, as: [VodTypeItem].self) ?? []
        if !disk.isEmpty {
            memoryCache.storeTypes(disk, generation: snapshotStore.syncGeneration())
        }
        return disk
    }

    public func cachedFilter(query: VodFilterQuery) async -> [VodSummary] {
        let key = query.snapshotKey
        let gen = snapshotStore.syncGeneration()
        let mem = memoryCache.filterItems(for: key, generation: gen)
        if !mem.isEmpty { return mem }
        let disk = await snapshotStore.read(key: key, as: [VodSummary].self) ?? []
        if !disk.isEmpty {
            memoryCache.storeFilterItems(disk, for: key, generation: snapshotStore.syncGeneration())
        }
        return disk
    }

    public func fetchTypes() async -> [VodTypeItem] {
        let generation = await snapshotStore.currentGeneration()
        let res: AppResult<VodTypeListDto> = await apiClient.request(path: ApiPaths.vodTypes)
        let list = res.valueOrNil?.list.map { $0.toDomain() } ?? []
        if !list.isEmpty, generation == snapshotStore.syncGeneration() {
            memoryCache.storeTypes(list, generation: generation)
            await snapshotStore.write(key: Self.typesSnapshotKey, value: list, expectedGeneration: generation)
        }
        return list
    }

    public func fetchQuickLinks(typeId: Int) async -> [QuickLinkItem] {
        let query = [URLQueryItem(name: "type_id", value: String(typeId))]
        let res: AppResult<QuickLinkListDto> = await apiClient.request(path: ApiPaths.links, query: query)
        return res.valueOrNil?.list.map { $0.toDomain() } ?? []
    }

    public func fetchContinueWatching() async -> [ContinueWatchingItem] {
        let res: AppResult<ContinueWatchingListDto> = await apiClient.request(path: ApiPaths.videoProgressList)
        return res.valueOrNil?.list.map { $0.toDomain() } ?? []
    }

    public func search(keyword: String, page: Int) async -> AppResult<VodPageResult> {
        let query = [
            URLQueryItem(name: "wd", value: keyword),
            URLQueryItem(name: "page", value: String(page)),
            URLQueryItem(name: "limit", value: String(Self.defaultPageSize))
        ]
        let res: AppResult<VodPageDto> = await apiClient.request(path: ApiPaths.vodList, query: query)
        return mapPageResult(res)
    }

    public func filter(query: VodFilterQuery) async -> AppResult<VodPageResult> {
        let generation = await snapshotStore.currentGeneration()
        let resolvedOrder = query.order.isEmpty ? "time" : query.order
        var items = [
            URLQueryItem(name: "type", value: String(query.typeId)),
            URLQueryItem(name: "page", value: String(query.page)),
            URLQueryItem(name: "limit", value: String(Self.defaultPageSize)),
            URLQueryItem(name: "by", value: resolvedOrder)
        ]
        if !query.typeIds.isEmpty { items.append(URLQueryItem(name: "type_ids", value: query.typeIds)) }
        if !query.facets.area.isEmpty { items.append(URLQueryItem(name: "area", value: query.facets.area)) }
        if !query.facets.year.isEmpty { items.append(URLQueryItem(name: "year", value: query.facets.year)) }
        if !query.facets.className.isEmpty { items.append(URLQueryItem(name: "class", value: query.facets.className)) }
        if !query.facets.lang.isEmpty { items.append(URLQueryItem(name: "lang", value: query.facets.lang)) }
        let res: AppResult<VodPageDto> = await apiClient.request(path: ApiPaths.vodList, query: items)
        let mapped = mapPageResult(res)
        if case let .success(page) = mapped, query.page == 1, !page.list.isEmpty,
           generation == snapshotStore.syncGeneration() {
            let key = query.snapshotKey
            memoryCache.storeFilterItems(page.list, for: key, generation: generation)
            await snapshotStore.write(key: key, value: page.list, expectedGeneration: generation)
        }
        return mapped
    }

    private func mapPageResult(_ result: AppResult<VodPageDto>) -> AppResult<VodPageResult> {
        switch result {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }
}
