import CoreModel
import Foundation

/// 首页轮播列表 DTO（v1.main/banner）。
public struct BannerListDto: Decodable, Sendable {
    public let list: [BannerItemDto]
}

public struct BannerItemDto: Decodable, Sendable {
    public let id: Int
    public let title: String?
    public let subtitle: String?
    public let pic: String?
    public let vodId: Int?
    public let url: String?

    private enum CodingKeys: String, CodingKey {
        case id, title, subtitle, pic, url
        case vodId = "vod_id"
    }

    public func toDomain() -> BannerItem {
        BannerItem(
            id: id,
            title: title ?? "",
            subtitle: subtitle ?? "",
            imageURL: pic ?? "",
            vodId: vodId ?? 0,
            url: url ?? ""
        )
    }
}

/// 首页分类分区列表 DTO（v1.main/category）。
public struct CategoryListDto: Decodable, Sendable {
    public let list: [CategorySectionDto]
}

public struct CategorySectionDto: Decodable, Sendable {
    public let id: Int
    public let title: String?
    public let subtitle: String?
    public let layout: String?
    public let vods: [VodSummaryDto]

    public func toDomain() -> HomeSection {
        HomeSection(
            id: "category_\(id)",
            title: title ?? "",
            subtitle: subtitle ?? "",
            vods: vods.map { $0.toDomain() },
            layout: layout ?? "row",
            kind: "block"
        )
    }
}

/// 影片详情 DTO（v1.vod/detail）。
public struct VodDetailDto: Decodable, Sendable {
    public let vodId: Int
    public let vodName: String
    public let vodPic: String?
    public let vodRemarks: String?
    public let vodYear: String?
    public let vodArea: String?
    public let vodScore: String?
    public let vodBlurb: String?
    public let typeId: FlexibleInt?
    public let typeName: String?
    public let typeParentName: String?
    public let vodPlayList: [PlaySourceDto]?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case vodName = "vod_name"
        case vodPic = "vod_pic"
        case vodRemarks = "vod_remarks"
        case vodYear = "vod_year"
        case vodArea = "vod_area"
        case vodScore = "vod_score"
        case vodBlurb = "vod_blurb"
        case typeId = "type_id"
        case typeName = "type_name"
        case typeParentName = "type_parent_name"
        case vodPlayList = "vod_play_list"
    }

    public func toDomain() -> VodDetail {
        VodDetail(
            id: vodId,
            name: vodName,
            coverURL: vodPic ?? "",
            remarks: vodRemarks ?? "",
            year: vodYear ?? "",
            area: vodArea ?? "",
            score: vodScore ?? "",
            blurb: vodBlurb ?? "",
            typeName: typeName ?? "",
            sources: (vodPlayList ?? []).map { $0.toDomain() },
            typeId: max(0, typeId?.value ?? 0),
            typeParentName: typeParentName ?? ""
        )
    }
}

public struct PlaySourcePlayerInfoDto: Decodable, Sendable {
    public let hongguo: String?
    public let hongguoMatch: String?

    private enum CodingKeys: String, CodingKey {
        case hongguo
        case hongguoMatch = "hongguo_match"
    }
}

public struct PlaySourceDto: Decodable, Sendable {
    public let sid: Int?
    public let from: String?
    public let show: String?
    public let needParse: Int?
    public let parseUrl: String?
    public let urls: [EpisodeDto]?
    public let playerInfo: PlaySourcePlayerInfoDto?

    private enum CodingKeys: String, CodingKey {
        case sid, from, show, urls
        case needParse = "need_parse"
        case parseUrl = "parse_url"
        case playerInfo = "player_info"
    }

    public func toDomain() -> PlaySource {
        let name = (show ?? "").isEmpty ? (from ?? "默认线路") : (show ?? "默认线路")
        let hgEnabled = (playerInfo?.hongguo ?? "").trimmingCharacters(in: .whitespacesAndNewlines) == "1"
        return PlaySource(
            sid: sid ?? 0,
            from: from ?? "",
            label: name,
            needParse: (needParse ?? 0) == 1,
            parseURL: parseUrl ?? "",
            episodes: (urls ?? []).map { $0.toDomain() },
            hongguoEnabled: hgEnabled,
            hongguoMatch: playerInfo?.hongguoMatch ?? ""
        )
    }
}

public struct EpisodeDto: Decodable, Sendable {
    public let nid: Int?
    public let name: String?
    public let url: String?

    public func toDomain() -> EpisodeItem {
        EpisodeItem(nid: nid ?? 0, name: name ?? "", url: url ?? "")
    }
}
