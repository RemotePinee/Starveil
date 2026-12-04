import CoreModel
import Foundation

/// AI 助手 SSE 事件模型（与 starveil-server app.Event 对齐）。
public struct AssistantSSEEvent: Decodable, Sendable, Equatable {
    public let type: String
    public let sessionId: String?
    public let tier: String?
    public let degraded: Bool?
    public let degradedReason: String?
    public let step: String?
    public let text: String?
    public let cards: [AssistantCardDto]?
    public let code: String?
    public let message: String?

    private enum CodingKeys: String, CodingKey {
        case type
        case sessionId = "session_id"
        case tier
        case degraded
        case degradedReason = "degraded_reason"
        case step
        case text
        case cards
        case code
        case message
    }

    public static func == (lhs: AssistantSSEEvent, rhs: AssistantSSEEvent) -> Bool {
        lhs.type == rhs.type
            && lhs.sessionId == rhs.sessionId
            && lhs.step == rhs.step
            && lhs.text == rhs.text
            && lhs.code == rhs.code
            && lhs.message == rhs.message
    }

    public var domainCards: [AssistantCard] {
        (cards ?? []).map { $0.toDomain() }
    }
}

/// 解析单行 SSE `data: {...}`。
public enum AssistantSSEParser {
    public static func parseLine(_ line: String) -> AssistantSSEEvent? {
        let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmed.hasPrefix("data:") else {
            return nil
        }
        let jsonText = trimmed.dropFirst(5).trimmingCharacters(in: .whitespaces)
        guard !jsonText.isEmpty, let data = jsonText.data(using: .utf8) else {
            return nil
        }
        return try? JSONDecoder().decode(AssistantSSEEvent.self, from: data)
    }
}
