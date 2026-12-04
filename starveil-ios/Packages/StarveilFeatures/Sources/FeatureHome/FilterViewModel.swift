import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 筛选行维度（与 Android FilterKind 顺序逐项一致）。
public enum FilterKind: String, Sendable, CaseIterable, Identifiable {
    case type
    case subtype
    case area
    case year
    case className
    case lang
    case order

    public var id: String { rawValue }
}

public struct FilterOption: Sendable, Equatable, Identifiable {
    public var id: String { "\(value)_\(label)" }
    public let label: String
    public let value: String
}

public struct FilterRow: Sendable, Equatable, Identifiable {
    public var id: FilterKind { kind }
    public let kind: FilterKind
    public let options: [FilterOption]
    public let selected: String
}

/// 片库 7 维筛选 ViewModel（一级分类、二级分类、地区、年份、题材、语言、排序 + 分页）。
@MainActor
public final class FilterViewModel: ObservableObject {
    @Published public private(set) var rows: [FilterRow] = []
    @Published public private(set) var items: [VodSummary] = []
    @Published public private(set) var isLoading = true
    @Published public private(set) var isLoadingMore = false
    @Published public private(set) var hasMore = true
    @Published public private(set) var errorMessage: String?

    private var types: [VodTypeItem] = []
    private var query: VodFilterQuery
    private let repository: VodDiscoveryRepository?

    public init(initialTypeId: Int = 0, repository: VodDiscoveryRepository?) {
        self.query = VodFilterQuery(typeId: max(0, initialTypeId), page: 1)
        self.repository = repository
        self.rows = Self.buildRows(types: [], query: query)
    }

    public func loadInitial() async {
        guard let repository else { return }
        if types.isEmpty {
            types = await repository.fetchTypes()
            rows = Self.buildRows(types: types, query: query)
        }
        await reload()
    }

    public func select(kind: FilterKind, value: String) async {
        var next = query
        switch kind {
        case .type, .subtype:
            next.typeId = Int(value) ?? 0
            next.facets = VodFilterFacets()
        case .area:
            next.facets.area = value
        case .year:
            next.facets.year = value
        case .className:
            next.facets.className = value
        case .lang:
            next.facets.lang = value
        case .order:
            next.order = value
        }
        guard next != query else { return }
        next.page = 1
        query = next
        rows = Self.buildRows(types: types, query: query)
        await reload()
    }

    public func reload() async {
        guard let repository else { return }
        isLoading = true
        errorMessage = nil
        query.page = 1
        hasMore = true
        let result = await repository.filter(query: query)
        isLoading = false
        switch result {
        case let .success(page):
            items = page.list
            hasMore = page.list.count >= 18
        case let .failure(error):
            items = []
            errorMessage = "\(error)"
        }
    }

    public func loadMoreIfNeeded(currentItem: VodSummary) async {
        guard let repository, !isLoading, !isLoadingMore, hasMore else { return }
        guard items.last?.id == currentItem.id else { return }
        isLoadingMore = true
        var nextQuery = query
        nextQuery.page = query.page + 1
        let result = await repository.filter(query: nextQuery)
        isLoadingMore = false
        if case let .success(page) = result {
            query.page = nextQuery.page
            let existingIds = Set(items.map(\.id))
            let uniqueNew = page.list.filter { !existingIds.contains($0.id) }
            items.append(contentsOf: uniqueNew)
            hasMore = page.list.count >= 18
        }
    }

    static func buildRows(types: [VodTypeItem], query: VodFilterQuery) -> [FilterRow] {
        let current = types.first { $0.id == query.typeId }
        let roots = types.filter { $0.parentId == 0 }
        let rootId: Int = {
            guard let current else { return 0 }
            return current.parentId > 0 ? current.parentId : current.id
        }()
        let subtypes = rootId > 0 ? types.filter { $0.parentId == rootId } : []
        let extend = (current ?? roots.first)?.extend ?? VodTypeExtend()

        var built: [FilterRow] = []
        if !roots.isEmpty {
            let rootOptions = [FilterOption(label: "全部", value: "0")]
                + roots.map { FilterOption(label: $0.name, value: String($0.id)) }
            built.append(FilterRow(kind: .type, options: rootOptions, selected: String(rootId)))
        }
        if !subtypes.isEmpty {
            let allVal = rootId > 0 ? String(rootId) : "0"
            let selVal = query.typeId == 0 ? allVal : String(query.typeId)
            let subOptions = [FilterOption(label: "全部", value: allVal)]
                + subtypes.map { FilterOption(label: $0.name, value: String($0.id)) }
            built.append(FilterRow(kind: .subtype, options: subOptions, selected: selVal))
        }
        appendFacetRow(to: &built, kind: .area, values: extend.areas, selected: query.facets.area)
        appendFacetRow(to: &built, kind: .year, values: extend.years, selected: query.facets.year)
        if rootId > 0 {
            appendFacetRow(to: &built, kind: .className, values: extend.classes, selected: query.facets.className)
        }
        appendFacetRow(to: &built, kind: .lang, values: extend.langs, selected: query.facets.lang)
        built.append(orderRow(selected: query.order))
        return built
    }

    private static func appendFacetRow(
        to rows: inout [FilterRow],
        kind: FilterKind,
        values: [String],
        selected: String
    ) {
        var seen = Set<String>()
        let unique = values.filter { seen.insert($0).inserted }
        guard !unique.isEmpty else { return }
        let options = [FilterOption(label: "全部", value: "")]
            + unique.map { FilterOption(label: $0, value: $0) }
        rows.append(FilterRow(kind: kind, options: options, selected: selected))
    }

    private static func orderRow(selected: String) -> FilterRow {
        FilterRow(
            kind: .order,
            options: [
                FilterOption(label: "全部", value: ""),
                FilterOption(label: "最热", value: "hits"),
                FilterOption(label: "评分", value: "score"),
                FilterOption(label: "月榜", value: "hits_month")
            ],
            selected: selected
        )
    }
}
