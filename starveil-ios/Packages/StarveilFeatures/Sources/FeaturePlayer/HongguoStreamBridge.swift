import CoreHongguo
import Foundation
import Network

/// 准备就绪的红果解密流上下文（内存缓存 key + sample 表 + 已剥离加密标记的头部字节）。
struct PreparedHongguoStream: Sendable {
    let mainURL: URL
    let key: [UInt8]
    let table: Mp4SampleTable
    let headBytes: [UInt8]
    let totalLength: UInt64
    let savedAt: Date
}

/// 缓存的红果材料（spade_a 派生密钥 + main_url，有效期 5 分钟，对齐安卓 `materialCache`）。
struct CachedHongguoMaterial: Sendable {
    let key: [UInt8]
    let mainURL: URL
    let savedAt: Date
}

/// 线程安全流缓存、材料缓存与单飞去重表：避免 HTTP 请求查询被长耗时 prepareStream 阻塞在 Actor 上。
final class HongguoStreamStore: @unchecked Sendable {
    private let lock = NSLock()
    private var streams: [String: PreparedHongguoStream] = [:]
    private var materials: [String: CachedHongguoMaterial] = [:]
    private var inFlight: [String: Task<PreparedHongguoStream?, Never>] = [:]

    func stream(for id: String) -> PreparedHongguoStream? {
        lock.lock()
        defer { lock.unlock() }
        return streams[id]
    }

    func freshStream(for id: String, ttl: TimeInterval = 240) -> PreparedHongguoStream? {
        lock.lock()
        defer { lock.unlock() }
        guard let cached = streams[id], Date().timeIntervalSince(cached.savedAt) < ttl else {
            return nil
        }
        return cached
    }

    func freshMaterial(for key: String, ttl: TimeInterval = 300) -> CachedHongguoMaterial? {
        lock.lock()
        defer { lock.unlock() }
        guard let cached = materials[key], Date().timeIntervalSince(cached.savedAt) < ttl else {
            materials.removeValue(forKey: key)
            return nil
        }
        return cached
    }

    func storeMaterial(_ material: CachedHongguoMaterial, for key: String) {
        lock.lock()
        if materials.count >= 64,
           let oldest = materials.min(by: { $0.value.savedAt < $1.value.savedAt })?.key {
            materials.removeValue(forKey: oldest)
        }
        materials[key] = material
        lock.unlock()
    }

    func getOrCreateInFlight(
        key: String,
        factory: @escaping @Sendable () async -> PreparedHongguoStream?
    ) -> Task<PreparedHongguoStream?, Never> {
        lock.lock()
        if let existing = inFlight[key] {
            lock.unlock()
            return existing
        }
        let task = Task<PreparedHongguoStream?, Never>(priority: .userInitiated) { [weak self] in
            let prepared = await factory()
            self?.finishInFlight(key: key, prepared: prepared)
            return prepared
        }
        inFlight[key] = task
        lock.unlock()
        return task
    }

    func removeAll() {
        lock.lock()
        let tasks = Array(inFlight.values)
        streams.removeAll()
        materials.removeAll()
        inFlight.removeAll()
        lock.unlock()
        for task in tasks {
            task.cancel()
        }
    }

    private func finishInFlight(key: String, prepared: PreparedHongguoStream?) {
        lock.lock()
        inFlight.removeValue(forKey: key)
        if let prepared {
            if streams.count >= 16,
               let oldest = streams.min(by: { $0.value.savedAt < $1.value.savedAt })?.key {
                streams.removeValue(forKey: oldest)
            }
            streams[key] = prepared
        }
        lock.unlock()
    }
}

/// 单个上游 Range 实时流式解密任务（自带 512KB 背压控制与断连即刻取消）。
private final class UpstreamRelayJob: @unchecked Sendable {
    private static let highWatermark = 512 * 1024
    private static let lowWatermark = 256 * 1024

    private let lock = NSLock()
    private let stream: PreparedHongguoStream
    let startOffset: UInt64
    private let endOffset: UInt64
    private let connection: NWConnection
    private weak var task: URLSessionDataTask?
    private var cursor: UInt64
    private var inFlightBytes = 0
    private var isSuspended = false
    private var isCancelled = false

    init(
        stream: PreparedHongguoStream,
        startOffset: UInt64,
        endOffset: UInt64,
        connection: NWConnection,
        task: URLSessionDataTask
    ) {
        self.stream = stream
        self.startOffset = startOffset
        self.cursor = startOffset
        self.endOffset = endOffset
        self.connection = connection
        self.task = task
    }

    func handleChunk(_ data: Data) {
        guard !data.isEmpty else { return }
        lock.lock()
        if isCancelled || cursor > endOffset {
            lock.unlock()
            return
        }
        let remaining = Int(min(UInt64(data.count), endOffset - cursor + 1))
        let sliceStart = cursor
        cursor += UInt64(remaining)
        inFlightBytes += remaining
        if inFlightBytes >= Self.highWatermark, !isSuspended {
            isSuspended = true
            task?.suspend()
        }
        lock.unlock()

        let rawBytes = remaining == data.count ? Array(data) : Array(data.prefix(remaining))
        let plain = HongguoLoopbackProxy.decryptSlice(
            bytes: rawBytes,
            rangeStart: sliceStart,
            key: stream.key,
            table: stream.table
        )
        connection.send(content: Data(plain), completion: .contentProcessed { [weak self] error in
            self?.didSend(byteCount: remaining, error: error)
        })
    }

    func finishStream(hasError: Bool) {
        lock.lock()
        let cancelled = isCancelled
        isCancelled = true
        lock.unlock()
        guard !cancelled else { return }
        if hasError {
            connection.cancel()
        } else {
            connection.send(content: nil, isComplete: true, completion: .contentProcessed { [connection] _ in
                connection.cancel()
            })
        }
    }

    func cancel() {
        lock.lock()
        let already = isCancelled
        isCancelled = true
        let activeTask = task
        task = nil
        lock.unlock()
        if !already {
            activeTask?.cancel()
        }
    }

    private func didSend(byteCount: Int, error: NWError?) {
        if error != nil {
            cancel()
            connection.cancel()
            return
        }
        lock.lock()
        inFlightBytes = max(0, inFlightBytes - byteCount)
        if isSuspended, inFlightBytes <= Self.lowWatermark, !isCancelled {
            isSuspended = false
            task?.resume()
        }
        lock.unlock()
    }
}

/// 复用型上游流式拉取泵：使用 URLSessionDataDelegate 按原生 TCP 包实时解密推送，杜绝逐字节循环与整段缓冲卡顿。
final class HongguoUpstreamPump: NSObject, URLSessionDataDelegate, @unchecked Sendable {
    static let shared = HongguoUpstreamPump()

    private let lock = NSLock()
    private var jobs: [Int: UpstreamRelayJob] = [:]
    private let delegateQueue: OperationQueue
    private var session: URLSession?

    override private init() {
        let queue = OperationQueue()
        queue.name = "com.starveil.hongguo.upstream"
        queue.qualityOfService = .userInitiated
        // URLSessionDataDelegate 必须串行回调以保证分片顺序与 EOF 不抢跑。
        queue.maxConcurrentOperationCount = 1
        self.delegateQueue = queue
        super.init()
        let config = URLSessionConfiguration.ephemeral
        config.httpMaximumConnectionsPerHost = 12
        config.timeoutIntervalForRequest = 15
        config.timeoutIntervalForResource = 120
        config.waitsForConnectivity = false
        config.urlCache = nil
        self.session = URLSession(configuration: config, delegate: self, delegateQueue: queue)
    }

    func stream(
        stream: PreparedHongguoStream,
        start: UInt64,
        end: UInt64,
        connection: NWConnection
    ) {
        var req = URLRequest(url: stream.mainURL)
        req.setValue("bytes=\(start)-\(end)", forHTTPHeaderField: "Range")
        req.timeoutInterval = 15

        guard let task = session?.dataTask(with: req) else {
            connection.cancel()
            return
        }
        let job = UpstreamRelayJob(
            stream: stream,
            startOffset: start,
            endOffset: end,
            connection: connection,
            task: task
        )
        lock.lock()
        jobs[task.taskIdentifier] = job
        lock.unlock()

        connection.stateUpdateHandler = { [weak self] state in
            if case .failed = state {
                self?.cancelJob(taskId: task.taskIdentifier)
            } else if case .cancelled = state {
                self?.cancelJob(taskId: task.taskIdentifier)
            }
        }
        task.resume()
    }

    func urlSession(
        _ session: URLSession,
        dataTask: URLSessionDataTask,
        didReceive response: URLResponse,
        completionHandler: @escaping (URLSession.ResponseDisposition) -> Void
    ) {
        let job = lookupJob(taskId: dataTask.taskIdentifier)
        let statusCode = (response as? HTTPURLResponse)?.statusCode ?? 0
        let validStatus = statusCode == 206 || (statusCode == 200 && (job?.startOffset ?? 1) == 0)
        if validStatus {
            completionHandler(.allow)
        } else {
            completionHandler(.cancel)
            finishJob(taskId: dataTask.taskIdentifier, hasError: true)
        }
    }

    func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive data: Data) {
        lookupJob(taskId: dataTask.taskIdentifier)?.handleChunk(data)
    }

    func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
        finishJob(taskId: task.taskIdentifier, hasError: error != nil)
    }

    private func lookupJob(taskId: Int) -> UpstreamRelayJob? {
        lock.lock()
        defer { lock.unlock() }
        return jobs[taskId]
    }

    private func cancelJob(taskId: Int) {
        lock.lock()
        let job = jobs.removeValue(forKey: taskId)
        lock.unlock()
        job?.cancel()
    }

    private func finishJob(taskId: Int, hasError: Bool) {
        lock.lock()
        let job = jobs.removeValue(forKey: taskId)
        lock.unlock()
        job?.finishStream(hasError: hasError)
    }
}
