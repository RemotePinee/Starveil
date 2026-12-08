import Foundation

/// 专题摘要（v1.topic/topicList）。
public struct TopicItem: Sendable, Equatable, Codable, Identifiable {
    public let id: String
    public let name: String
    public let coverURL: String
    public let blurb: String
    public let content: String

    public init(id: String, name: String, coverURL: String, blurb: String, content: String) {
        self.id = id
        self.name = name
        self.coverURL = coverURL
        self.blurb = blurb
        self.content = content
    }
}

/// 专题详情（v1.topic/topicDetail）。
public struct TopicDetail: Sendable, Equatable {
    public let name: String
    public let coverURL: String
    public let blurb: String
    public let content: String
    public let tag: String
    public let vods: [VodSummary]

    public init(
        name: String,
        coverURL: String,
        blurb: String,
        content: String,
        tag: String,
        vods: [VodSummary]
    ) {
        self.name = name
        self.coverURL = coverURL
        self.blurb = blurb
        self.content = content
        self.tag = tag
        self.vods = vods
    }
}

/// 短剧分类树节点（对齐安卓 `ShortPlayType`：来自 `shortplay_tabs` / `shortplay_types` / `shortplay_categories`）。
public struct ShortplayCategoryNode: Sendable, Equatable, Codable, Identifiable {
    public let id: Int
    public let name: String
    public let children: [ShortplayCategoryNode]

    public init(id: Int, name: String, children: [ShortplayCategoryNode] = []) {
        self.id = id
        self.name = name
        self.children = children
    }
}

/// 后台下发的短剧分类配置集合（来自 `v1.main/startup`）。
public struct ShortplayConfig: Sendable, Equatable, Codable {
    public let typeId: Int
    public let searchTypeId: Int
    public let types: [ShortplayCategoryNode]
    public let tabs: [ShortplayCategoryNode]
    public let categories: [ShortplayCategoryNode]

    public init(
        typeId: Int = 0,
        searchTypeId: Int = 0,
        types: [ShortplayCategoryNode] = [],
        tabs: [ShortplayCategoryNode] = [],
        categories: [ShortplayCategoryNode] = []
    ) {
        self.typeId = typeId
        self.searchTypeId = searchTypeId
        self.types = types
        self.tabs = tabs
        self.categories = categories
    }

    public static let empty = ShortplayConfig()

    /// 后台配置的全部短剧分类 ID 集合（1:1 对齐安卓 `StartupConfig.shortplayTypeIds`：
    /// 收集 `shortplay_type_id` / `shortplay_types` / `shortplay_tabs` 及递归 `shortplay_categories` 的 ID）。
    public var allTypeIds: Set<Int> {
        var ids = Set<Int>()
        if typeId > 0 { ids.insert(typeId) }
        collectIds(from: types, into: &ids)
        collectIds(from: tabs, into: &ids)
        collectIds(from: categories, into: &ids)
        return ids
    }

    /// 1:1 对齐安卓短剧判定（`AppDestinations.openVod` + `Vod.isShortPlay`）：
    /// 只认后台配置的短剧分类 ID（`typeId in allTypeIds`）或分类名/父分类名明确含「短剧」，
    /// 绝不拿子分类名（如「剧情」「动作」「喜剧」）做字符串匹配，避免误伤同名正剧分类。
    public func isShortplay(
        typeId: Int = 0,
        typeName: String = "",
        typeParentName: String = ""
    ) -> Bool {
        if typeId > 0 && allTypeIds.contains(typeId) {
            return true
        }
        return typeName.contains("短剧") || typeParentName.contains("短剧")
    }

    /// 顶部横滑分类条数据源：优先后台配置的 `shortplay_tabs`，其次 `shortplay_types`；均未配置时只展示一个「推荐」。
    public var resolvedTopTabs: [ShortplayCategoryNode] {
        let configured = tabs.isEmpty ? types : tabs
        let valid = configured.filter { $0.id > 0 }
        if !valid.isEmpty {
            return valid.map { node in
                let trimmed = node.name.trimmingCharacters(in: .whitespacesAndNewlines)
                return ShortplayCategoryNode(
                    id: node.id,
                    name: trimmed.isEmpty ? "推荐" : trimmed,
                    children: node.children
                )
            }
        }
        return [ShortplayCategoryNode(id: max(0, typeId), name: "推荐")]
    }

    private func collectIds(from nodes: [ShortplayCategoryNode], into ids: inout Set<Int>) {
        for node in nodes {
            if node.id > 0 { ids.insert(node.id) }
            if !node.children.isEmpty {
                collectIds(from: node.children, into: &ids)
            }
        }
    }
}
