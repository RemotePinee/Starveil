import CoreHongguo
import Foundation
import Network

private final class PortContinuationBox: @unchecked Sendable {
    private let lock = NSLock()
    private var continuation: CheckedContinuation<UInt16?, Never>?

    init(_ continuation: CheckedContinuation<UInt16?, Never>) {
        self.continuation = continuation
    }

    func resumeOnce(with value: UInt16?) {
        lock.lock()
        let pending = continuation
        continuation = nil
        lock.unlock()
        pending?.resume(returning: value)
    }
}

private struct ParsedByteRange: Sendable {
    let start: UInt64
    let end: UInt64
    let isPartial: Bool
}

/// 红果 CENC 本地回环解密代理：仅监听 127.0.0.1 并校验随机会话 Token，按 HTTP Range 实时流式解密供 AVPlayer 播放。
public actor HongguoLoopbackProxy {
    public static let shared = HongguoLoopbackProxy()

    private let sessionToken: String
    private let store = HongguoStreamStore()
    private var listener: NWListener?
    private var activePort: UInt16?
    private var startingPortTask: Task<UInt16?, Never>?
    private let queue = DispatchQueue(label: "com.starveil.hongguo.proxy", qos: .userInitiated)

    public init(sessionToken: String = UUID().uuidString) {
        self.sessionToken = sessionToken
    }

    public func stop() {
        startingPortTask?.cancel()
        startingPortTask = nil
        listener?.cancel()
        listener = nil
        activePort = nil
        store.removeAll()
    }

    /// 若命中红果加密规则，拉取材料与 moov 头部并注册到 127.0.0.1 本地解密代理，返回可供 AVPlayer 直接播放的本地 URL。
    public func prepareProxyURL(
        relayURL: String,
        hongguoEnabled: Bool,
        hongguoMatch: String
    ) async -> String? {
        guard HongguoRelay.shouldDecrypt(url: relayURL, enabled: hongguoEnabled, match: hongguoMatch),
              let parsed = HongguoRelay.parse(relayURL) else {
            return nil
        }
        let cacheKey = "\(parsed.seriesId)_\(parsed.episode)"
        let streamStore = self.store
        if streamStore.freshStream(for: cacheKey) == nil {
            let task = streamStore.getOrCreateInFlight(key: cacheKey) {
                await HongguoHeadFetcher.prepareStream(relayURL: relayURL, cacheKey: cacheKey, store: streamStore)
            }
            guard await task.value != nil else { return nil }
        }
        guard let port = await ensureListeningPort(), port > 0 else { return nil }
        return loopbackURL(port: port, streamId: cacheKey).absoluteString
    }

    /// 仅预热几百字节红果材料（对齐安卓 `prefetchMaterial`，提前藏掉 500ms 跨境往返耗时）。
    public func prefetchMaterial(
        relayURL: String,
        hongguoEnabled: Bool,
        hongguoMatch: String
    ) async {
        guard HongguoRelay.shouldDecrypt(url: relayURL, enabled: hongguoEnabled, match: hongguoMatch),
              let parsed = HongguoRelay.parse(relayURL) else {
            return
        }
        let cacheKey = "\(parsed.seriesId)_\(parsed.episode)"
        _ = await HongguoHeadFetcher.resolveMaterial(relayURL: relayURL, cacheKey: cacheKey, store: store)
    }

    /// 对落入 CENC sample 区间的切片执行 AES-128-CTR 按需解密。
    public static func decryptSlice(
        bytes: [UInt8],
        rangeStart: UInt64,
        key: [UInt8],
        table: Mp4SampleTable
    ) -> [UInt8] {
        var output = bytes
        let rangeEnd = rangeStart + UInt64(bytes.count)
        let samples = table.overlappingSamples(rangeStart: rangeStart, rangeEnd: rangeEnd)
        for sample in samples {
            let hitStart = max(rangeStart, sample.fileOffset)
            let hitEnd = min(rangeEnd, sample.endOffset)
            let localStart = Int(hitStart - rangeStart)
            let localEnd = Int(hitEnd - rangeStart)
            let sampleRelOffset = Int(hitStart - sample.fileOffset)
            let start = CencSampleDecryptor.StartOffset(
                block: UInt64(sampleRelOffset / 16),
                skip: sampleRelOffset % 16
            )
            let decrypted = CencSampleDecryptor.decrypt(
                key: key,
                nonce: sample.iv,
                cipher: Array(output[localStart..<localEnd]),
                start: start
            )
            output.replaceSubrange(localStart..<localEnd, with: decrypted)
        }
        return output
    }
}

private extension HongguoLoopbackProxy {
    func ensureListeningPort() async -> UInt16? {
        if let port = activePort, port > 0, listener != nil {
            return port
        }
        if let inflight = startingPortTask {
            return await inflight.value
        }
        let task = Task<UInt16?, Never> { await bindNewListener() }
        startingPortTask = task
        let port = await task.value
        startingPortTask = nil
        return port
    }

    func bindNewListener() async -> UInt16? {
        let params = NWParameters.tcp
        params.requiredLocalEndpoint = NWEndpoint.hostPort(host: "127.0.0.1", port: .any)
        guard let newListener = try? NWListener(using: params) else { return nil }
        let token = sessionToken
        let store = self.store
        let queue = self.queue
        newListener.newConnectionHandler = { connection in
            Self.acceptConnection(connection, token: token, store: store, queue: queue)
        }
        self.listener?.cancel()
        self.listener = newListener
        let boundPort: UInt16? = await withCheckedContinuation { continuation in
            let box = PortContinuationBox(continuation)
            newListener.stateUpdateHandler = { [weak self] state in
                switch state {
                case .ready:
                    box.resumeOnce(with: newListener.port?.rawValue)
                case .failed, .cancelled:
                    box.resumeOnce(with: nil)
                    Task { await self?.handleListenerTerminated(newListener) }
                default:
                    break
                }
            }
            newListener.start(queue: queue)
        }
        if let boundPort, boundPort > 0 {
            activePort = boundPort
            return boundPort
        }
        newListener.cancel()
        if listener === newListener { listener = nil }
        activePort = nil
        return nil
    }

    func handleListenerTerminated(_ terminated: NWListener) {
        guard listener === terminated else { return }
        listener = nil
        activePort = nil
    }

    func loopbackURL(port: UInt16, streamId: String?) -> URL {
        let base = "http://127.0.0.1:\(port)/stream.mp4?token=\(sessionToken)" // security-baseline-allow: 本地回环CENC解密代理
        let raw = streamId.map { "\(base)&id=\($0)" } ?? base
        return URL(string: raw) ?? URL(fileURLWithPath: "/")
    }

    static func acceptConnection(
        _ connection: NWConnection,
        token: String,
        store: HongguoStreamStore,
        queue: DispatchQueue
    ) {
        connection.start(queue: queue)
        receiveRequest(on: connection, buffer: Data()) { rawHeader in
            serveHTTP(rawHeader: rawHeader, token: token, store: store, connection: connection)
        }
    }

    static func receiveRequest(
        on connection: NWConnection,
        buffer: Data,
        completion: @escaping @Sendable (String) -> Void
    ) {
        connection.receive(minimumIncompleteLength: 1, maximumLength: 8192) { chunk, _, isComplete, error in
            var next = buffer
            if let chunk { next.append(chunk) }
            if let text = String(data: next, encoding: .utf8),
               let endRange = text.range(of: "\r\n\r\n") {
                completion(String(text[..<endRange.lowerBound]))
                return
            }
            if isComplete || error != nil || next.count > 16384 {
                connection.cancel()
                return
            }
            receiveRequest(on: connection, buffer: next, completion: completion)
        }
    }

    static func serveHTTP(
        rawHeader: String,
        token: String,
        store: HongguoStreamStore,
        connection: NWConnection
    ) {
        let lines = rawHeader.components(separatedBy: "\r\n")
        let firstParts = (lines.first ?? "").split(separator: " ")
        guard firstParts.count >= 2 else {
            sendSimple(status: "400 Bad Request", on: connection)
            return
        }
        let method = String(firstParts[0]).uppercased()
        let pathAndQuery = String(firstParts[1])
        let queryItems = URLComponents(string: "http://localhost\(pathAndQuery)")?.queryItems ?? [] // security-baseline-allow: 仅解析URL查询参数
        let reqToken = queryItems.first(where: { $0.name == "token" })?.value
        let streamId = queryItems.first(where: { $0.name == "id" })?.value
        guard reqToken == token, let streamId, let stream = store.stream(for: streamId) else {
            sendSimple(status: "403 Forbidden", on: connection)
            return
        }
        let rangeLine = lines.first { $0.lowercased().hasPrefix("range:") }
        sendStreamResponse(method: method, rangeLine: rangeLine, stream: stream, connection: connection)
    }

    static func sendStreamResponse(
        method: String,
        rangeLine: String?,
        stream: PreparedHongguoStream,
        connection: NWConnection
    ) {
        let total = stream.totalLength
        guard total > 0 else {
            sendSimple(status: "404 Not Found", on: connection)
            return
        }
        if method == "HEAD" {
            let header = [
                "HTTP/1.1 200 OK",
                "Content-Type: video/mp4",
                "Accept-Ranges: bytes",
                "Content-Length: \(total)",
                "Connection: close",
                "", ""
            ].joined(separator: "\r\n")
            sendAndClose(Data(header.utf8), on: connection)
            return
        }
        guard let parsedRange = parseByteRange(rangeLine: rangeLine, total: total) else {
            sendSimple(status: "416 Range Not Satisfiable", on: connection)
            return
        }
        streamDecryptedRange(range: parsedRange, stream: stream, connection: connection)
    }

    static func streamDecryptedRange(
        range: ParsedByteRange,
        stream: PreparedHongguoStream,
        connection: NWConnection
    ) {
        let start = range.start
        let end = range.end
        let expectedLen = end >= start ? (end - start + 1) : 0
        let headerData = buildResponseHeader(range: range, total: stream.totalLength, length: expectedLen)
        connection.send(content: headerData, completion: .contentProcessed { error in
            if error != nil { connection.cancel() }
        })

        let headCount = UInt64(stream.headBytes.count)
        var cursor = start
        if cursor < headCount {
            let headEnd = min(end, headCount - 1)
            let slice = Array(stream.headBytes[Int(cursor)...Int(headEnd)])
            let plain = decryptSlice(bytes: slice, rangeStart: cursor, key: stream.key, table: stream.table)
            cursor = headEnd + 1
            if cursor > end {
                sendAndClose(Data(plain), on: connection)
                return
            }
            connection.send(content: Data(plain), completion: .contentProcessed { error in
                if error != nil { connection.cancel() }
            })
        }
        HongguoUpstreamPump.shared.stream(stream: stream, start: cursor, end: end, connection: connection)
    }

    static func buildResponseHeader(range: ParsedByteRange, total: UInt64, length: UInt64) -> Data {
        let statusLine = range.isPartial ? "HTTP/1.1 206 Partial Content" : "HTTP/1.1 200 OK"
        var headers = [
            statusLine,
            "Content-Type: video/mp4",
            "Accept-Ranges: bytes",
            "Content-Length: \(length)"
        ]
        if range.isPartial {
            headers.append("Content-Range: bytes \(range.start)-\(range.end)/\(total)")
        }
        headers.append("Connection: close")
        return Data((headers.joined(separator: "\r\n") + "\r\n\r\n").utf8)
    }

    static func parseByteRange(rangeLine: String?, total: UInt64) -> ParsedByteRange? {
        let maxChunk: UInt64 = 2 * 1024 * 1024 - 1
        guard let rangeLine,
              let eqIdx = rangeLine.firstIndex(of: "=") else {
            return ParsedByteRange(start: 0, end: total - 1, isPartial: false)
        }
        let spec = rangeLine[rangeLine.index(after: eqIdx)...]
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .components(separatedBy: ",").first ?? ""
        let parts = spec.components(separatedBy: "-")
        guard parts.count == 2 else {
            return ParsedByteRange(start: 0, end: min(total - 1, maxChunk), isPartial: true)
        }
        let startStr = parts[0].trimmingCharacters(in: .whitespaces)
        let endStr = parts[1].trimmingCharacters(in: .whitespaces)
        if startStr.isEmpty, let suffix = UInt64(endStr), suffix > 0 {
            let start = total > suffix ? (total - suffix) : 0
            return ParsedByteRange(start: start, end: total - 1, isPartial: true)
        }
        guard let start = UInt64(startStr), start < total else {
            return nil
        }
        if let explicitEnd = UInt64(endStr) {
            guard explicitEnd >= start else { return nil }
            return ParsedByteRange(start: start, end: min(explicitEnd, total - 1), isPartial: true)
        }
        return ParsedByteRange(start: start, end: min(total - 1, start + maxChunk), isPartial: true)
    }

    static func sendSimple(status: String, on connection: NWConnection) {
        let resp = "HTTP/1.1 \(status)\r\nContent-Length: 0\r\nConnection: close\r\n\r\n"
        sendAndClose(Data(resp.utf8), on: connection)
    }

    static func sendAndClose(_ data: Data, on connection: NWConnection) {
        connection.send(content: data, isComplete: true, completion: .contentProcessed { _ in
            connection.cancel()
        })
    }
}
