import Foundation

/// 排行榜时间维度（与后端 v1.vod/vodphb `order_by` 逐字对齐）。
public enum RankOrder: String, Sendable, CaseIterable, Identifiable {
    case day = "vod_hits_day desc"
    case week = "vod_hits_week desc"
    case month = "vod_hits_month desc"
    case all = "vod_hits desc"

    public var id: String { rawValue }

    public var title: String {
        switch self {
        case .day: return "日榜"
        case .week: return "周榜"
        case .month: return "月榜"
        case .all: return "总榜"
        }
    }

    public var hint: String {
        switch self {
        case .day: return "今日全站播放热度"
        case .week: return "本周全站播放热度"
        case .month: return "本月全站播放热度"
        case .all: return "全站累计播放总榜"
        }
    }
}

/// 专题摘要（v1.topic/topicList）。
public struct TopicItem: Sendable, Equatable, Identifiable {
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

/// 直播分组（v1.zhibo）。
public struct LiveGroup: Sendable, Equatable, Identifiable {
    public var id: String { name }
    public let name: String
    public let count: Int

    public init(name: String, count: Int) {
        self.name = name
        self.count = count
    }
}

/// 直播频道条目（v1.zhibo）。
public struct LiveChannel: Sendable, Equatable, Identifiable {
    public let id: Int
    public let name: String
    public let coverURL: String
    public let streamURL: String
    public let group: String

    public init(id: Int, name: String, coverURL: String, streamURL: String, group: String) {
        self.id = id
        self.name = name
        self.coverURL = coverURL
        self.streamURL = streamURL
        self.group = group
    }
}

/// 直播分页结果。
public struct LivePage: Sendable, Equatable {
    public let total: Int
    public let groups: [LiveGroup]
    public let items: [LiveChannel]
    public let hasMore: Bool

    public init(total: Int = 0, groups: [LiveGroup] = [], items: [LiveChannel] = [], hasMore: Bool = false) {
        self.total = total
        self.groups = groups
        self.items = items
        self.hasMore = hasMore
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
}
