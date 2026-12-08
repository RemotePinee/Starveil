import CoreCommon
import CoreNetwork
import Foundation

/// 客户端埋点目标：点卡片是去详情还是直接起播，用来区分漏斗。
public enum ClientEventTarget: String, Sendable {
    case detail
    case play
}

/// 单条事件的投递结果。
public enum ClientEventDelivery: Sendable {
    /// 服务端已收下（2xx / 204）。
    case delivered
    /// 限流、服务端故障或断网：留在队列里下次再发。
    case retry
    /// 这条事件本身非法（未知事件、越界 position 等 4xx）：丢弃，避免毒丸堵住队列。
    case drop
}

/// 埋点传输：把一条事件发出去并给出投递结果（测试注入假实现，生产走 `v1.client/event`）。
public protocol ClientEventTransport: Sendable {
    func deliver(_ fields: [String: String]) async -> ClientEventDelivery
}

/// 生产传输：`POST v1.client/event`，成功回 204 空 body，只认 HTTP 状态码。
public struct ApiClientEventTransport: ClientEventTransport {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public func deliver(_ fields: [String: String]) async -> ClientEventDelivery {
        switch await apiClient.sendFormStatus(path: ApiPaths.clientEvent, fields: fields) {
        case let .success(status):
            if (200..<300).contains(status) { return .delivered }
            if status == 429 || status >= 500 { return .retry }
            return .drop
        case let .failure(error):
            if case .network = error { return .retry }
            return .drop
        }
    }
}

/// 客户端埋点上报（目前只接 `vod_card_click`，对齐安卓 `ClientEventRepository`）。
public protocol ClientEventRepository: Sendable {
    /// 记一次影片卡点击；`positionIndex` 是结果列表里 1 起的序号。
    /// 不阻塞跳转：同步入队后立即返回，真正发送在后台。
    func reportVodCardClick(vodId: Int, target: ClientEventTarget, positionIndex: Int)
    /// 主动冲刷队列（冷启动与测试用）；平时由上报触发。
    func flush() async
    /// 清空待发队列。登出时调用：队列里的点击属于上一个账号，
    /// 留到下一个账号登录后再发，会被服务端记到新账号头上。
    func clear()
}

/// 本地队列实现：队列落在 `UserDefaults` 里，弱网或进程被杀也不会丢光；
/// 队列有上限，超了丢最旧，避免长期离线堆成无限长。
///
/// 入队是同步的（加锁的 `EventQueueStore`），所以点卡片时事件一定已经落队，
/// 不存在「先导航、事件还在 Task 里排队」的丢事件窗口；发送在后台串行进行。
public final class LiveClientEventRepository: ClientEventRepository, @unchecked Sendable {
    private static let eventName = "vod_card_click"

    private let transport: ClientEventTransport
    private let store: EventQueueStore
    private let gate = DrainGate()
    private let platform: String

    /// `suiteName` 只给测试用：同一个 suite 的两个实例能读到同一份落盘队列（生产留空走 `.standard`）。
    public init(
        transport: ClientEventTransport,
        suiteName: String? = nil,
        platform: String = "ios"
    ) {
        self.transport = transport
        self.store = EventQueueStore(
            defaults: suiteName.flatMap(UserDefaults.init(suiteName:)) ?? .standard,
            limit: 50
        )
        self.platform = platform
    }

    public func reportVodCardClick(vodId: Int, target: ClientEventTarget, positionIndex: Int) {
        guard vodId > 0, positionIndex > 0 else { return }
        store.append(
            PendingEvent(
                event: Self.eventName,
                vodId: vodId,
                target: target.rawValue,
                position: "assistant:\(positionIndex)",
                platform: platform
            )
        )
        Task { await flush() }
    }

    public func flush() async {
        guard await gate.begin() else { return }
        while let head = store.first() {
            switch await transport.deliver(head.fields) {
            case .delivered, .drop:
                store.removeFirst()
            case .retry:
                await gate.end()
                return
            }
        }
        await gate.end()
    }

    /// 当前待发条数（诊断与测试用）。
    public func pendingCount() -> Int {
        store.count()
    }

    public func clear() {
        store.clear()
    }
}

/// 串行化冲刷：同一时刻只跑一条冲刷链，新事件留在队列里，下一轮自然带走。
private actor DrainGate {
    private var isDraining = false

    func begin() -> Bool {
        guard !isDraining else { return false }
        isDraining = true
        return true
    }

    func end() {
        isDraining = false
    }
}

/// 落盘队列：入队/出队同步加锁，供 `reportVodCardClick` 在调用线程直接写入。
private final class EventQueueStore: @unchecked Sendable {
    private static let queueKey = "starveil_client_event_queue"

    private let lock = NSLock()
    private let defaults: UserDefaults
    private let limit: Int
    private var cache: [PendingEvent]?

    init(defaults: UserDefaults, limit: Int) {
        self.defaults = defaults
        self.limit = limit
    }

    func append(_ event: PendingEvent) {
        lock.lock()
        defer { lock.unlock() }
        var queue = loadLocked()
        queue.append(event)
        if queue.count > limit {
            queue.removeFirst(queue.count - limit)
        }
        saveLocked(queue)
    }

    func first() -> PendingEvent? {
        lock.lock()
        defer { lock.unlock() }
        return loadLocked().first
    }

    func removeFirst() {
        lock.lock()
        defer { lock.unlock() }
        var queue = loadLocked()
        guard !queue.isEmpty else { return }
        queue.removeFirst()
        saveLocked(queue)
    }

    func count() -> Int {
        lock.lock()
        defer { lock.unlock() }
        return loadLocked().count
    }

    func clear() {
        lock.lock()
        defer { lock.unlock() }
        cache = []
        defaults.removeObject(forKey: Self.queueKey)
    }

    private func loadLocked() -> [PendingEvent] {
        if let cache { return cache }
        let decoded = defaults.data(forKey: Self.queueKey)
            .flatMap { try? JSONDecoder().decode([PendingEvent].self, from: $0) } ?? []
        cache = decoded
        return decoded
    }

    private func saveLocked(_ queue: [PendingEvent]) {
        cache = queue
        guard let data = try? JSONEncoder().encode(queue) else { return }
        defaults.set(data, forKey: Self.queueKey)
    }
}

/// 待发事件；字段与 `POST v1.client/event` 的表单一一对应。
private struct PendingEvent: Codable, Sendable {
    let event: String
    let vodId: Int
    let target: String
    let position: String
    let platform: String

    var fields: [String: String] {
        [
            "event": event,
            "vod_id": String(vodId),
            "target": target,
            "position": position,
            "platform": platform
        ]
    }
}
