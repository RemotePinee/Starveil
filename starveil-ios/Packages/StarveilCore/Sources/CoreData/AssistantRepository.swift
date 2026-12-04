import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// AI 助手仓储契约（SSE 流式对话 + 未收录求片）。
public protocol AssistantRepository: Sendable {
    func chat(message: String) -> AsyncStream<AssistantSSEEvent>
    func recordWishlist(vodName: String, year: String, typeName: String) async -> Int
}

public actor LiveAssistantRepository: AssistantRepository {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public nonisolated func chat(message: String) -> AsyncStream<AssistantSSEEvent> {
        let body = (try? JSONEncoder().encode(AssistantChatRequestDto(message: message, platform: "ios"))) ?? Data()
        return apiClient.streamSSE(path: ApiPaths.assistantChat, jsonBody: body)
    }

    public func recordWishlist(vodName: String, year: String, typeName: String) async -> Int {
        let payload = AssistantWishlistRequestDto(vodName: vodName, vodYear: year, typeName: typeName)
        guard let body = try? JSONEncoder().encode(payload) else { return 1 }
        let res: AppResult<AssistantWishlistResponseDto> = await apiClient.request(
            path: ApiPaths.assistantWishlist,
            method: "POST",
            body: body,
            contentType: "application/json"
        )
        return res.valueOrNil?.hits ?? 1
    }
}
