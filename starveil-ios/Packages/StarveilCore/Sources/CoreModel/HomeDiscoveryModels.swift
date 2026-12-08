import Foundation

/// 分类筛选扩展维度（地区、年份、剧情类型、语言）。
public struct VodTypeExtend: Sendable, Equatable, Codable {
    public let areas: [String]
    public let years: [String]
    public let classes: [String]
    public let langs: [String]

    public init(
        areas: [String] = [],
        years: [String] = [],
        classes: [String] = [],
        langs: [String] = []
    ) {
        self.areas = areas
        self.years = years
        self.classes = classes
        self.langs = langs
    }
}

/// 影片分类项（v1.vod/types）。
public struct VodTypeItem: Sendable, Equatable, Codable, Identifiable {
    public let id: Int
    public let name: String
    public let parentId: Int
    public let extend: VodTypeExtend

    public init(id: Int, name: String, parentId: Int, extend: VodTypeExtend = VodTypeExtend()) {
        self.id = id
        self.name = name
        self.parentId = parentId
        self.extend = extend
    }
}

/// 首页快捷金刚区入口（v1.main/links）。
public struct QuickLinkItem: Sendable, Equatable, Codable, Identifiable {
    public var id: String { "\(title)_\(targetType)_\(targetId)" }
    public let title: String
    public let subtitle: String
    public let iconURL: String
    public let targetType: String
    public let targetId: Int
    public let url: String

    public init(
        title: String,
        subtitle: String,
        iconURL: String,
        targetType: String,
        targetId: Int,
        url: String
    ) {
        self.title = title
        self.subtitle = subtitle
        self.iconURL = iconURL
        self.targetType = targetType
        self.targetId = targetId
        self.url = url
    }
}

/// 首页「继续观看」记录（v1.user/videoProgressList）。
public struct ContinueWatchingItem: Sendable, Equatable, Codable, Identifiable {
    public var id: Int { vodId }
    public let vodId: Int
    public let vodName: String
    public let coverURL: String
    public let episodeIndex: Int
    public let progressSeconds: Int
    public let typeId: Int
    public let typeName: String
    public let sourceIndex: Int
    public let backdropURL: String

    /// 横卡封面：优先横版海报（`vod_pic_slide`），没有时退回竖图。
    public var landscapeCoverURL: String {
        backdropURL.isEmpty ? coverURL : backdropURL
    }

    public init(
        vodId: Int,
        vodName: String,
        coverURL: String,
        episodeIndex: Int,
        progressSeconds: Int,
        typeId: Int = 0,
        typeName: String = "",
        sourceIndex: Int = 0,
        backdropURL: String = ""
    ) {
        self.vodId = vodId
        self.vodName = vodName
        self.coverURL = coverURL
        self.episodeIndex = episodeIndex
        self.progressSeconds = progressSeconds
        self.typeId = typeId
        self.typeName = typeName
        self.sourceIndex = sourceIndex
        self.backdropURL = backdropURL
    }
}

/// 影片分页结果（搜索/片库筛选共用）。
public struct VodPageResult: Sendable, Equatable {
    public let total: Int
    public let page: Int
    public let list: [VodSummary]

    public init(total: Int, page: Int, list: [VodSummary]) {
        self.total = total
        self.page = page
        self.list = list
    }
}
