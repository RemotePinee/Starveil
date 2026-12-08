import CoreModel
import Foundation

/// 影片分类列表 DTO（v1.vod/types）。
public struct VodTypeListDto: Decodable, Sendable {
    public let list: [VodTypeDto]
}

public struct VodTypeDto: Decodable, Sendable {
    public let typeId: Int
    public let typeName: String
    public let typePid: Int?
    public let extend: VodTypeExtendDto?

    private enum CodingKeys: String, CodingKey {
        case typeId = "type_id"
        case typeName = "type_name"
        case typePid = "type_pid"
        case extend
    }

    public func toDomain() -> VodTypeItem {
        VodTypeItem(
            id: typeId,
            name: typeName,
            parentId: typePid ?? 0,
            extend: extend?.toDomain() ?? VodTypeExtend()
        )
    }
}

public struct VodTypeExtendDto: Decodable, Sendable {
    public let area: [String]?
    public let year: [String]?
    public let classes: [String]?
    public let lang: [String]?

    private enum CodingKeys: String, CodingKey {
        case area, year, lang
        case classes = "class"
    }

    public func toDomain() -> VodTypeExtend {
        VodTypeExtend(
            areas: (area ?? []).filter { !$0.isEmpty },
            years: (year ?? []).filter { !$0.isEmpty },
            classes: (classes ?? []).filter { !$0.isEmpty },
            langs: (lang ?? []).filter { !$0.isEmpty }
        )
    }
}

/// 影片分页 DTO（v1.vod）。
public struct VodPageDto: Decodable, Sendable {
    public let total: Int?
    public let page: Int?
    public let list: [VodSummaryDto]

    public func toDomain() -> VodPageResult {
        VodPageResult(total: total ?? 0, page: page ?? 1, list: list.map { $0.toDomain() })
    }
}

/// 快捷入口列表 DTO（v1.main/links）。
public struct QuickLinkListDto: Decodable, Sendable {
    public let list: [QuickLinkDto]
}

public struct QuickLinkDto: Decodable, Sendable {
    public let title: String?
    public let subtitle: String?
    public let bg: String?
    public let targetType: String?
    public let targetId: Int?
    public let url: String?

    private enum CodingKeys: String, CodingKey {
        case title, subtitle, bg, url
        case targetType = "target_type"
        case targetId = "target_id"
    }

    public func toDomain() -> QuickLinkItem {
        QuickLinkItem(
            title: title ?? "",
            subtitle: subtitle ?? "",
            iconURL: bg ?? "",
            targetType: targetType ?? "",
            targetId: targetId ?? 0,
            url: url ?? ""
        )
    }
}

/// 继续观看列表 DTO（v1.user/videoProgressList）。
public struct ContinueWatchingListDto: Decodable, Sendable {
    public let list: [ContinueWatchingDto]
}

public struct ContinueWatchingDto: Decodable, Sendable {
    public let vodId: Int
    public let vodName: String?
    public let vodPic: String?
    public let vodPicSlide: String?
    public let typeId: FlexibleInt?
    public let typeName: String?
    public let sourceIndex: Int?
    public let episodeIndex: Int?
    public let progressSec: Int?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case vodName = "vod_name"
        case vodPic = "vod_pic"
        case vodPicSlide = "vod_pic_slide"
        case typeId = "type_id"
        case typeName = "type_name"
        case sourceIndex = "source_index"
        case episodeIndex = "episode_index"
        case progressSec = "progress_sec"
    }

    public func toDomain() -> ContinueWatchingItem {
        ContinueWatchingItem(
            vodId: vodId,
            vodName: vodName ?? "",
            coverURL: vodPic ?? "",
            episodeIndex: episodeIndex ?? 0,
            progressSeconds: progressSec ?? 0,
            typeId: max(0, typeId?.value ?? 0),
            typeName: typeName ?? "",
            sourceIndex: sourceIndex ?? 0,
            backdropURL: vodPicSlide ?? ""
        )
    }
}
