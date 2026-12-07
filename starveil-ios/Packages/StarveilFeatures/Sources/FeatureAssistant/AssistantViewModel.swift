import CoreModel
import CoreNetwork
import Foundation
import StarveilData

/// AI 助手状态管理：支持多轮历史、实时 SSE step/delta/cards 流式渲染与未收录求片。
@MainActor
public final class AssistantViewModel: ObservableObject {
    @Published public var input = ""
    @Published public private(set) var question = ""
    @Published public private(set) var statusText: String?
    @Published public private(set) var answer = ""
    @Published public private(set) var cards: [AssistantCard] = []
    @Published public private(set) var isLoading = false
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var degradedReason: String?
    @Published public private(set) var history: [AssistantTurn] = []
    @Published public private(set) var wishlistHits: [String: Int] = [:]

    private let repository: AssistantRepository?
    private nonisolated(unsafe) var chatTask: Task<Void, Never>?
    private var lastPrompt: String?
    private var nextTurnId = 1

    public init(repository: AssistantRepository?) {
        self.repository = repository
    }

    deinit {
        chatTask?.cancel()
    }

    public var isEmptyState: Bool {
        let noCurrent = question.isEmpty && answer.isEmpty && cards.isEmpty
        let noStatus = !isLoading && errorMessage == nil && degradedReason == nil
        return history.isEmpty && noCurrent && noStatus
    }

    public func send() {
        let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !isLoading, repository != nil else { return }
        input = ""
        start(message: trimmed, archivePrevious: true)
    }

    public func ask(_ prompt: String) {
        let trimmed = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        start(message: trimmed, archivePrevious: true)
    }

    public func retry() {
        guard let lastPrompt else { return }
        start(message: lastPrompt, archivePrevious: false)
    }

    public func stop() {
        chatTask?.cancel()
        chatTask = nil
        isLoading = false
        statusText = nil
    }

    public func reset() {
        chatTask?.cancel()
        chatTask = nil
        lastPrompt = nil
        question = ""
        statusText = nil
        answer = ""
        cards = []
        isLoading = false
        errorMessage = nil
        degradedReason = nil
        history = []
    }

    public func requestWishlist(_ card: AssistantCard) {
        let name = card.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, wishlistHits[name] == nil, let repository else { return }
        Task {
            let hits = await repository.recordWishlist(vodName: name, year: card.year, typeName: card.typeName)
            wishlistHits[name] = hits
        }
    }

    private func start(message: String, archivePrevious: Bool) {
        guard !isLoading, let repository else { return }
        lastPrompt = message
        chatTask?.cancel()
        if archivePrevious && !question.isEmpty {
            history.append(AssistantTurn(
                id: nextTurnId,
                question: question,
                answer: answer,
                cards: cards,
                error: errorMessage,
                degradedReason: degradedReason
            ))
            nextTurnId += 1
        }
        question = message
        statusText = nil
        answer = ""
        cards = []
        isLoading = true
        errorMessage = nil
        degradedReason = nil

        chatTask = Task {
            for await event in repository.chat(message: message) {
                if Task.isCancelled { break }
                apply(event)
            }
            isLoading = false
            statusText = nil
        }
    }

    private func apply(_ event: AssistantSSEEvent) {
        switch event.type {
        case "meta":
            degradedReason = event.degradedReason
        case "step":
            statusText = event.step
        case "delta":
            if let text = event.text { answer += text }
        case "cards":
            cards.append(contentsOf: event.domainCards)
        case "done":
            isLoading = false
            statusText = nil
        case "error":
            errorMessage = event.message ?? "助手暂时不可用，请稍后再试"
            isLoading = false
        default:
            break
        }
    }
}
