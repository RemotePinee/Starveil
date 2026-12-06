import Foundation

/// 影片评论条目（v1.comment）。
public struct CommentItem: Sendable, Equatable, Identifiable {
    public let id: Int
    public let content: String
    public let userName: String
    public let avatarURL: String
    public let createdAt: Int
    public let replyToName: String
    public let replyToContent: String
    public let upCount: Int

    public init(
        id: Int,
        content: String,
        userName: String,
        avatarURL: String,
        createdAt: Int,
        replyToName: String = "",
        replyToContent: String = "",
        upCount: Int = 0
    ) {
        self.id = id
        self.content = content
        self.userName = userName
        self.avatarURL = avatarURL
        self.createdAt = createdAt
        self.replyToName = replyToName
        self.replyToContent = replyToContent
        self.upCount = upCount
    }
}

/// 评论分页结果。
public struct CommentPage: Sendable, Equatable {
    public let total: Int
    public let page: Int
    public let list: [CommentItem]

    public init(total: Int = 0, page: Int = 1, list: [CommentItem] = []) {
        self.total = total
        self.page = page
        self.list = list
    }
}

/// 弹幕条目（v1.danmu，字段与展示方式严格对齐安卓端 `Danmu`）。
public struct DanmuItem: Sendable, Equatable, Identifiable {
    public static let typeScroll = 0
    public static let typeTop = 1
    public static let typeBottom = 2
    public static let priorityUser = 0
    public static let priorityOfficial = 1

    public let id: Int
    public let timeSeconds: Double
    public let type: Int
    public let colorHex: String
    public let text: String
    public let userName: String
    public let pending: Bool
    public let priority: Int

    public init(
        id: Int,
        timeSeconds: Double,
        type: Int = 0,
        colorHex: String = "#FFFFFF",
        text: String,
        userName: String = "",
        pending: Bool = false,
        priority: Int = 0
    ) {
        self.id = id
        self.timeSeconds = timeSeconds
        self.type = type
        self.colorHex = colorHex
        self.text = text
        self.userName = userName
        self.pending = pending
        self.priority = priority
    }
}

/// 云端播放断点（v1.vod/videoProgress）。
public struct VideoProgressSnapshot: Sendable, Equatable {
    public let vodId: Int
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let progressSeconds: Int

    public init(vodId: Int = 0, sourceIndex: Int = 0, episodeIndex: Int = 0, progressSeconds: Int = 0) {
        self.vodId = vodId
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.progressSeconds = progressSeconds
    }
}
