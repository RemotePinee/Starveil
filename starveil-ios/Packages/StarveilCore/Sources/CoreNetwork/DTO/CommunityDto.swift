import CoreModel
import Foundation

/// 评论列表 DTO（v1.comment）。
public struct CommentPageDto: Decodable, Sendable {
    public let total: Int?
    public let page: Int?
    public let list: [CommentDto]?

    public func toDomain() -> CommentPage {
        CommentPage(
            total: total ?? 0,
            page: page ?? 1,
            list: (list ?? []).map { $0.toDomain() }
        )
    }
}

public struct CommentDto: Decodable, Sendable {
    public let commentId: Int?
    public let content: String?
    public let userNickName: String?
    public let userPortrait: String?
    public let createdAt: Int?
    public let replyToName: String?
    public let replyToContent: String?
    public let upCount: Int?

    private enum CodingKeys: String, CodingKey {
        case commentId = "comment_id"
        case content
        case userNickName = "user_nick_name"
        case userPortrait = "user_portrait"
        case createdAt = "created_at"
        case replyToName = "reply_to_name"
        case replyToContent = "reply_to_content"
        case upCount = "up_count"
    }

    public func toDomain() -> CommentItem {
        CommentItem(
            id: commentId ?? 0,
            content: content ?? "",
            userName: (userNickName ?? "").isEmpty ? "游客" : (userNickName ?? "游客"),
            avatarURL: userPortrait ?? "",
            createdAt: createdAt ?? 0,
            replyToName: replyToName ?? "",
            replyToContent: replyToContent ?? "",
            upCount: upCount ?? 0
        )
    }
}

/// 弹幕列表 DTO（v1.danmu）。
public struct DanmuListDataDto: Decodable, Sendable {
    public let total: Int?
    public let list: [DanmuDto]?
}

public struct DanmuDto: Decodable, Sendable {
    public let danmakuId: Int?
    public let danmakuTime: Double?
    public let danmakuType: Int?
    public let danmakuColor: String?
    public let danmakuText: String?
    public let userName: String?
    public let pending: Bool?
    public let status: Int?

    private enum CodingKeys: String, CodingKey {
        case danmakuId = "danmaku_id"
        case danmakuTime = "danmaku_time"
        case danmakuType = "danmaku_type"
        case danmakuColor = "danmaku_color"
        case danmakuText = "danmaku_text"
        case userName = "user_name"
        case pending
        case status
    }

    public func toDomain() -> DanmuItem {
        DanmuItem(
            id: danmakuId ?? 0,
            timeSeconds: danmakuTime ?? 0,
            type: danmakuType ?? DanmuItem.typeScroll,
            colorHex: danmakuColor ?? "#FFFFFF",
            text: danmakuText ?? "",
            userName: userName ?? "",
            pending: pending ?? (status == 0),
            priority: DanmuItem.priorityUser
        )
    }
}

/// 单片播放进度 DTO（v1.vod/videoProgress）。
public struct VideoProgressDto: Decodable, Sendable {
    public let vodId: Int?
    public let sourceIndex: Int?
    public let episodeIndex: Int?
    public let progressSec: Int?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case sourceIndex = "source_index"
        case episodeIndex = "episode_index"
        case progressSec = "progress_sec"
    }

    public func toDomain() -> VideoProgressSnapshot {
        VideoProgressSnapshot(
            vodId: vodId ?? 0,
            sourceIndex: sourceIndex ?? 0,
            episodeIndex: episodeIndex ?? 0,
            progressSeconds: progressSec ?? 0
        )
    }
}

/// 收藏列表 DTO（v1.user/favs）。
public struct FavoriteListDto: Decodable, Sendable {
    public let list: [FavoriteDto]?
}

public struct FavoriteDto: Decodable, Sendable {
    public let ulogRid: Int?

    private enum CodingKeys: String, CodingKey {
        case ulogRid = "ulog_rid"
    }
}
