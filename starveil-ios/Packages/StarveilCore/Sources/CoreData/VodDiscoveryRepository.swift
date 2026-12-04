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
}

/// 搜索、片库筛选、快捷入口与继续观看仓储。
public protocol VodDiscoveryRepository: Sendable {
    func fetchTypes() async -> [VodTypeItem]
    func fetchQuickLinks(typeId: Int) async -> [QuickLinkItem]
    func fetchContinueWatching() async -> [ContinueWatchingItem]
    func fetchUnreadPushCount() async -> Int
    func search(keyword: String, page: Int) async -> AppResult<VodPageResult>
    func filter(query: VodFilterQuery) async -> AppResult<VodPageResult>
}

public extension VodDiscoveryRepository {
    func fetchQuickLinks() async -> [QuickLinkItem] {
        await fetchQuickLinks(typeId: 0)
    }
}

public actor LiveVodDiscoveryRepository: VodDiscoveryRepository {
    private static let defaultPageSize = 18
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public func fetchTypes() async -> [VodTypeItem] {
        let res: AppResult<VodTypeListDto> = await apiClient.request(path: ApiPaths.vodTypes)
        return res.valueOrNil?.list.map { $0.toDomain() } ?? []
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

    public func fetchUnreadPushCount() async -> Int {
        let res: AppResult<PushCountDto> = await apiClient.request(path: ApiPaths.push)
        return res.valueOrNil?.count ?? 0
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
        return mapPageResult(res)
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
