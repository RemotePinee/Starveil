import Foundation

/// 首页轮播条目。
public struct BannerItem: Sendable, Equatable, Codable, Identifiable {
    public let id: Int
    public let title: String
    public let subtitle: String
    public let imageURL: String
    public let vodId: Int
    public let url: String

    public init(
        id: Int,
        title: String,
        subtitle: String,
        imageURL: String,
        vodId: Int,
        url: String = ""
    ) {
        self.id = id
        self.title = title
        self.subtitle = subtitle
        self.imageURL = imageURL
        self.vodId = vodId
        self.url = url
    }
}

/// 首页分区列表（featured / hot / guess / blocks）。
public struct HomeSection: Sendable, Equatable, Codable, Identifiable {
    public let id: String
    public let title: String
    public let subtitle: String
    public let layout: String
    public let kind: String
    public let vods: [VodSummary]

    public init(
        id: String,
        title: String,
        subtitle: String,
        vods: [VodSummary],
        layout: String = "grid3",
        kind: String = "block"
    ) {
        self.id = id
        self.title = title
        self.subtitle = subtitle
        self.layout = layout
        self.kind = kind
        self.vods = vods
    }
}

/// 首页完整聚合快照。
public struct HomeFeedPayload: Sendable, Equatable, Codable {
    public let banners: [BannerItem]
    public let sections: [HomeSection]

    public var isEmpty: Bool { banners.isEmpty && sections.isEmpty }

    public init(banners: [BannerItem] = [], sections: [HomeSection] = []) {
        self.banners = banners
        self.sections = sections
    }
}

/// 剧集条目。
public struct EpisodeItem: Sendable, Equatable, Codable, Identifiable {
    public var id: Int { nid }
    public let nid: Int
    public let name: String
    public let url: String

    public init(nid: Int, name: String, url: String) {
        self.nid = nid
        self.name = name
        self.url = url
    }
}

/// 播放线路。
public struct PlaySource: Sendable, Equatable, Codable, Identifiable {
    public var id: Int { sid }
    public let sid: Int
    public let from: String
    public let label: String
    public let needParse: Bool
    public let parseURL: String
    public let episodes: [EpisodeItem]
    public let hongguoEnabled: Bool
    public let hongguoMatch: String

    public init(
        sid: Int,
        from: String,
        label: String,
        needParse: Bool,
        parseURL: String,
        episodes: [EpisodeItem],
        hongguoEnabled: Bool = false,
        hongguoMatch: String = ""
    ) {
        self.sid = sid
        self.from = from
        self.label = label
        self.needParse = needParse
        self.parseURL = parseURL
        self.episodes = episodes
        self.hongguoEnabled = hongguoEnabled
        self.hongguoMatch = hongguoMatch
    }
}

/// 影片详情完整领域模型。
public struct VodDetail: Sendable, Equatable, Codable {
    public let id: Int
    public let name: String
    public let coverURL: String
    public let remarks: String
    public let year: String
    public let area: String
    public let score: String
    public let blurb: String
    public let typeId: Int
    public let typeName: String
    public let typeParentName: String
    public let sources: [PlaySource]

    public init(
        id: Int,
        name: String,
        coverURL: String,
        remarks: String,
        year: String,
        area: String,
        score: String,
        blurb: String,
        typeName: String,
        sources: [PlaySource],
        typeId: Int = 0,
        typeParentName: String = ""
    ) {
        self.id = id
        self.name = name
        self.coverURL = coverURL
        self.remarks = remarks
        self.year = year
        self.area = area
        self.score = score
        self.blurb = blurb
        self.typeId = typeId
        self.typeName = typeName
        self.typeParentName = typeParentName
        self.sources = sources
    }

    /// 默认可播线路（1:1 对齐安卓 `Vod.defaultSourceIndex()`）：
    /// 优先选有非空播放地址的线路，若全部因付费墙清空地址则退回第一条有剧集的线路，避开退役空线。
    public var defaultPlaySource: PlaySource? {
        let nonEmpty = sources.filter { !$0.episodes.isEmpty }
        guard !nonEmpty.isEmpty else { return nil }
        return nonEmpty.first(where: { src in
            src.episodes.contains { !$0.url.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
        }) ?? nonEmpty.first
    }
}
