import Foundation

public extension ApiClient {
    /// 发起 JSON POST 并逐行读取 SSE 响应流。
    func streamSSE(
        path: String,
        jsonBody: Data
    ) -> AsyncStream<AssistantSSEEvent> {
        AsyncStream { continuation in
            let task = Task {
                await performSSEStream(path: path, jsonBody: jsonBody, continuation: continuation)
                continuation.finish()
            }
            continuation.onTermination = { _ in task.cancel() }
        }
    }

    private func performSSEStream(
        path: String,
        jsonBody: Data,
        continuation: AsyncStream<AssistantSSEEvent>.Continuation
    ) async {
        guard var req = await buildRequest(path: path, method: "POST", query: [], body: jsonBody) else {
            return
        }
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("text/event-stream", forHTTPHeaderField: "Accept")
        do {
            let (bytes, response) = try await session.bytes(for: req)
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                continuation.yield(sseErrorEvent(code: "http_error", message: "助手暂时不可用，请稍后再试"))
                return
            }
            for try await line in bytes.lines {
                if Task.isCancelled { break }
                if let event = AssistantSSEParser.parseLine(line) { continuation.yield(event) }
            }
        } catch {
            if !Task.isCancelled {
                continuation.yield(sseErrorEvent(code: "network", message: error.localizedDescription))
            }
        }
    }

    private func sseErrorEvent(code: String, message: String) -> AssistantSSEEvent {
        AssistantSSEEvent(
            type: "error",
            sessionId: nil,
            tier: nil,
            degraded: nil,
            degradedReason: nil,
            step: nil,
            text: nil,
            cards: nil,
            code: code,
            message: message
        )
    }
}
