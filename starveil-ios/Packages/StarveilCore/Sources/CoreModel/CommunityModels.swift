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

/// 弹幕条目（v1.danmu）。
public struct DanmuItem: Sendable, Equatable, Identifiable {
    public let id: Int
    public let timeSeconds: Double
    public let type: Int
    public let colorHex: String
    public let text: String
    public let userName: String

    public init(
        id: Int,
        timeSeconds: Double,
        type: Int = 0,
        colorHex: String = "#FFFFFF",
        text: String,
        userName: String = ""
    ) {
        self.id = id
        self.timeSeconds = timeSeconds
        self.type = type
        self.colorHex = colorHex
        self.text = text
        self.userName = userName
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
