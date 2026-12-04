import CoreModel
import Foundation

/// `POST v1.assistant/chat` 请求体。
public struct AssistantChatRequestDto: Encodable, Sendable {
    public let message: String
    public let platform: String

    public init(message: String, platform: String = "ios") {
        self.message = message
        self.platform = platform
    }
}

/// `POST v1.assistant/wishlist` 请求体与响应。
public struct AssistantWishlistRequestDto: Encodable, Sendable {
    public let vodName: String
    public let vodYear: String
    public let typeName: String

    private enum CodingKeys: String, CodingKey {
        case vodName = "vod_name"
        case vodYear = "vod_year"
        case typeName = "type_name"
    }

    public init(vodName: String, vodYear: String = "", typeName: String = "") {
        self.vodName = vodName
        self.vodYear = vodYear
        self.typeName = typeName
    }
}

public struct AssistantWishlistResponseDto: Decodable, Sendable {
    public let recorded: Bool?
    public let hits: Int?
}

public struct AssistantPlayTargetDto: Decodable, Sendable {
    public let sid: Int?
    public let episode: Int?

    public func toDomain() -> AssistantPlayTarget {
        AssistantPlayTarget(sid: sid ?? 0, episode: episode ?? 0)
    }
}

public struct AssistantCardDto: Decodable, Sendable {
    public let vodId: Int?
    public let name: String?
    public let poster: String?
    public let backdrop: String?
    public let year: String?
    public let area: String?
    public let typeName: String?
    public let blurb: String?
    public let score: String?
    public let remarks: String?
    public let urlCount: Int?
    public let isShortPlay: Bool?
    public let availability: String?
    public let playTarget: AssistantPlayTargetDto?
    public let reason: String?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case name = "vod_name"
        case poster = "vod_pic"
        case backdrop = "vod_pic_slide"
        case year = "vod_year"
        case area = "vod_area"
        case typeName = "type_name"
        case blurb = "vod_blurb"
        case score = "vod_score"
        case remarks = "vod_remarks"
        case urlCount = "url_count"
        case isShortPlay = "is_shortplay"
        case availability
        case playTarget = "play_target"
        case reason
    }

    public func toDomain() -> AssistantCard {
        let avail: AssistantCardAvailability =
            (availability ?? "") == "playable" ? .playable : .unlisted
        return AssistantCard(
            vodId: vodId ?? 0,
            name: name ?? "",
            poster: poster ?? "",
            backdrop: backdrop ?? "",
            year: year ?? "",
            area: area ?? "",
            typeName: typeName ?? "",
            blurb: blurb ?? "",
            score: score ?? "",
            remarks: remarks ?? "",
            urlCount: urlCount ?? 0,
            isShortPlay: isShortPlay ?? false,
            availability: avail,
            playTarget: playTarget?.toDomain(),
            reason: reason ?? ""
        )
    }
}
