import Foundation

/// AI 助手片卡可播状态。
public enum AssistantCardAvailability: String, Sendable, Equatable, Codable {
    case playable
    case unlisted
}

/// 起播位置：`sid` 是线路 id，`episode` 是集号（1 起）。
public struct AssistantPlayTarget: Sendable, Equatable, Codable {
    public let sid: Int
    public let episode: Int

    public init(sid: Int = 0, episode: Int = 0) {
        self.sid = sid
        self.episode = episode
    }
}

/// AI 助手推荐片卡。
public struct AssistantCard: Sendable, Equatable, Codable, Identifiable {
    public var id: String { "\(vodId)_\(name)" }
    public let vodId: Int
    public let name: String
    public let poster: String
    public let backdrop: String
    public let year: String
    public let area: String
    public let typeName: String
    public let blurb: String
    public let score: String
    public let remarks: String
    public let urlCount: Int
    public let isShortPlay: Bool
    public let availability: AssistantCardAvailability
    public let playTarget: AssistantPlayTarget?
    public let reason: String

    public init(
        vodId: Int = 0,
        name: String = "",
        poster: String = "",
        backdrop: String = "",
        year: String = "",
        area: String = "",
        typeName: String = "",
        blurb: String = "",
        score: String = "",
        remarks: String = "",
        urlCount: Int = 0,
        isShortPlay: Bool = false,
        availability: AssistantCardAvailability = .unlisted,
        playTarget: AssistantPlayTarget? = nil,
        reason: String = ""
    ) {
        self.vodId = vodId
        self.name = name
        self.poster = poster
        self.backdrop = backdrop
        self.year = year
        self.area = area
        self.typeName = typeName
        self.blurb = blurb
        self.score = score
        self.remarks = remarks
        self.urlCount = urlCount
        self.isShortPlay = isShortPlay
        self.availability = availability
        self.playTarget = playTarget
        self.reason = reason
    }
}

/// AI 助手单轮历史记录。
public struct AssistantTurn: Sendable, Equatable, Identifiable {
    public let id: Int
    public let question: String
    public let answer: String
    public let cards: [AssistantCard]
    public let error: String?
    public let degradedReason: String?

    public init(
        id: Int,
        question: String,
        answer: String,
        cards: [AssistantCard] = [],
        error: String? = nil,
        degradedReason: String? = nil
    ) {
        self.id = id
        self.question = question
        self.answer = answer
        self.cards = cards
        self.error = error
        self.degradedReason = degradedReason
    }
}
