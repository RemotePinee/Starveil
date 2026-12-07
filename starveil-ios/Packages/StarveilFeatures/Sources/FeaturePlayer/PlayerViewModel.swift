import AVFoundation
import CoreCommon
import CoreModel
import CoreNetwork
import Foundation
import StarveilData

/// 发弹幕 / 单集解锁 / 激励广告通用交互结果（区分成功、401 弹登录、业务失败）。
public enum PlayerActionOutcome: Sendable, Equatable {
    case succeeded
    case unauthorized
    case failed(String)
}

/// 起播上下文参数（包含完整线路列表，支持横屏播放器内无缝切源与选集）。
public struct PlaybackTarget: Sendable, Equatable {
    public let vodId: Int
    public let vodName: String
    public let vodPic: String
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let source: PlaySource
    public let episode: EpisodeItem
    public let resumeSeconds: Int
    public let allSources: [PlaySource]

    public init(
        vodId: Int,
        vodName: String,
        vodPic: String,
        sourceIndex: Int,
        episodeIndex: Int,
        source: PlaySource,
        episode: EpisodeItem,
        resumeSeconds: Int = 0,
        allSources: [PlaySource] = []
    ) {
        self.vodId = vodId
        self.vodName = vodName
        self.vodPic = vodPic
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.source = source
        self.episode = episode
        self.resumeSeconds = resumeSeconds
        self.allSources = allSources.isEmpty ? [source] : allSources
    }
}

/// 影院播放器状态机：线路解析、试看倒计时/拦截、三能力位解锁、30s 时长上报、60fps 弹幕、倍速、云端断点与横屏选集。
@MainActor
public final class PlayerViewModel: ObservableObject {
    @Published public private(set) var activeTarget: PlaybackTarget?
    @Published public private(set) var isPlaying = false
    @Published public private(set) var isBuffering = false
    @Published public private(set) var currentSeconds: Double = 0
    @Published public private(set) var lastTickDate = Date()
    @Published public private(set) var durationSeconds: Double = 0
    @Published public private(set) var playbackSpeed: Float = 1.0
    @Published public var danmuEnabled = true
    @Published public private(set) var danmuList: [DanmuItem] = []
    @Published public private(set) var isSendingDanmu = false
    @Published public private(set) var activeStreamURL: String?
    @Published public private(set) var trySeeGate: TrySeeGate?
    @Published public private(set) var isPaywallBlocked = false
    @Published public private(set) var isUnlocking = false
    @Published public var activeAdSession: AdRewardSession?
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var toastMessage: String?

    public let engine = AVPlayerEngine()
    let repository: VodPlaybackRepository?
    nonisolated(unsafe) var timeObserver: Any?
    nonisolated(unsafe) var statusObserver: NSKeyValueObservation?
    nonisolated(unsafe) var itemStatusObserver: NSKeyValueObservation?
    nonisolated(unsafe) var endObserver: NSObjectProtocol?
    nonisolated(unsafe) var failedEndObserver: NSObjectProtocol?
    var lastReportedSecond = -1
    var pendingViewSeconds: Double = 0
    var lastWatchClock: Date?
    nonisolated(unsafe) var toastTask: Task<Void, Never>?
    private var pendingSeekTarget: Double?
    private var pendingSeekStartedAt: Date?
    private var seekGeneration = 0
    private var loadGeneration = 0

    private static let speeds: [Float] = [0.5, 1.0, 1.25, 1.5, 2.0]

    public init(repository: VodPlaybackRepository? = nil) {
        self.repository = repository
        attachObservers()
    }

    deinit {
        toastTask?.cancel()
        statusObserver?.invalidate()
        itemStatusObserver?.invalidate()
        if let endObserver { NotificationCenter.default.removeObserver(endObserver) }
        if let failedEndObserver { NotificationCenter.default.removeObserver(failedEndObserver) }
        if let observer = timeObserver {
            engine.player.removeTimeObserver(observer)
        }
    }

    public var trySeeRemainingSeconds: Int? {
        guard !isPaywallBlocked,
              let gate = trySeeGate,
              gate.access != .free,
              gate.trySeeSeconds > 0 else { return nil }
        return max(0, gate.trySeeSeconds - Int(currentSeconds))
    }

    public var hasNextEpisode: Bool {
        guard let target = activeTarget else { return false }
        return target.episodeIndex + 1 < target.source.episodes.count
    }

    public func retryCurrent() async {
        guard let target = activeTarget else { return }
        await load(target: target)
    }

    public func load(target: PlaybackTarget) async {
        loadGeneration += 1
        let gen = loadGeneration
        attachObservers()
        activeTarget = target
        errorMessage = nil
        isPaywallBlocked = false
        isBuffering = true
        lastReportedSecond = -1
        lastWatchClock = nil
        pendingSeekTarget = nil
        pendingSeekStartedAt = nil

        async let gateRes = repository?.checkTrySee(vodId: target.vodId, nid: target.episode.nid)
        async let danmus = repository?.fetchDanmu(
            vodId: target.vodId,
            sid: target.source.sid,
            nid: target.episode.nid
        ) ?? []

        if let gateResult = await gateRes, case let .success(gate) = gateResult {
            guard gen == loadGeneration else { return }
            trySeeGate = gate
            if gate.access != .free && gate.trySeeSeconds <= 0 {
                isPaywallBlocked = true
                isBuffering = false
                engine.stop()
                return
            }
        }

        let fetchedDanmus = await danmus
        guard gen == loadGeneration else { return }
        danmuList = fetchedDanmus
        await repository?.reportPlay(vodId: target.vodId)
        guard gen == loadGeneration else { return }
        await startPlayback(target: target, generation: gen)
    }

    public func togglePlayPause() {
        guard !isPaywallBlocked else { return }
        if isPlaying {
            engine.pause()
            isPlaying = false
            flushWatchClock()
            Task { await persistProgressNow() }
        } else {
            engine.play()
            engine.player.rate = playbackSpeed
            lastTickDate = Date()
            lastWatchClock = Date()
            isPlaying = true
        }
    }

    public func seek(to seconds: Double) {
        let clamped = max(0, seconds)
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0,
           clamped >= Double(gate.trySeeSeconds) {
            triggerPaywallBlock()
            return
        }
        seekGeneration += 1
        let gen = seekGeneration
        pendingSeekTarget = clamped
        pendingSeekStartedAt = Date()
        currentSeconds = clamped
        lastTickDate = Date()
        engine.seek(toSeconds: clamped) { [weak self] _ in
            guard let self, self.seekGeneration == gen else { return }
            let actual = self.engine.player.currentTime().seconds
            if actual.isFinite, abs(actual - clamped) <= 1.5 {
                self.pendingSeekTarget = nil
                self.pendingSeekStartedAt = nil
                self.currentSeconds = actual
                self.lastTickDate = Date()
            }
        }
    }

    public func seekBy(deltaSeconds: Double) {
        seek(to: currentSeconds + deltaSeconds)
    }

    public func requestPaywallEarly() {
        triggerPaywallBlock()
    }

    public func cycleSpeed() {
        let idx = Self.speeds.firstIndex(of: playbackSpeed) ?? 1
        let next = Self.speeds[(idx + 1) % Self.speeds.count]
        playbackSpeed = next
        lastTickDate = Date()
        if isPlaying { engine.player.rate = next }
        showToast(String(format: "已切换 %.2g× 倍速", next))
    }

    public func switchEpisode(sourceIndex: Int, episodeIndex: Int) async {
        guard let current = activeTarget,
              current.allSources.indices.contains(sourceIndex) else { return }
        let source = current.allSources[sourceIndex]
        guard source.episodes.indices.contains(episodeIndex) else { return }
        await persistProgressNow()
        await flushViewSecondsNow()
        let next = PlaybackTarget(
            vodId: current.vodId,
            vodName: current.vodName,
            vodPic: current.vodPic,
            sourceIndex: sourceIndex,
            episodeIndex: episodeIndex,
            source: source,
            episode: source.episodes[episodeIndex],
            resumeSeconds: 0,
            allSources: current.allSources
        )
        await load(target: next)
    }

    public func playNextEpisode() async {
        guard let current = activeTarget, hasNextEpisode else { return }
        await switchEpisode(sourceIndex: current.sourceIndex, episodeIndex: current.episodeIndex + 1)
    }

    public func stop() {
        loadGeneration += 1
        toastTask?.cancel()
        flushWatchClock()
        Task {
            await persistProgressNow()
            await flushViewSecondsNow()
        }
        detachObservers()
        engine.stop()
        isPlaying = false
    }
}

extension PlayerViewModel {
    func showToast(_ text: String) {
        toastMessage = text
        toastTask?.cancel()
        toastTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(2))
            guard !Task.isCancelled else { return }
            self?.toastMessage = nil
        }
    }

    func appendLocalDanmu(_ item: DanmuItem) {
        danmuList.append(item)
    }

    func setSendingDanmu(_ sending: Bool) {
        isSendingDanmu = sending
    }

    func setUnlocking(_ unlocking: Bool) {
        isUnlocking = unlocking
    }

    func pauseForOverlay() {
        engine.pause()
        isPlaying = false
        flushWatchClock()
    }

    func setPlaybackFailure(_ message: String) {
        isBuffering = false
        isPlaying = false
        errorMessage = message
    }

    func updatePlaybackState(buffering: Bool, playing: Bool) {
        isBuffering = buffering
        isPlaying = playing
    }

    func handleItemFinished() async {
        isPlaying = false
        if hasNextEpisode { await playNextEpisode() }
    }

    func handlePeriodicTick(_ seconds: Double) {
        handleTick(seconds: seconds)
    }

    func applyRecheckedGate(_ gate: TrySeeGate, target: PlaybackTarget) async {
        trySeeGate = gate
        if gate.access == .free {
            isPaywallBlocked = false
            if engine.player.currentItem == nil {
                await startPlayback(target: target, generation: loadGeneration)
            } else {
                engine.play()
                engine.player.rate = playbackSpeed
                lastTickDate = Date()
                lastWatchClock = Date()
                isPlaying = true
            }
        }
    }
}

private extension PlayerViewModel {
    func startPlayback(target: PlaybackTarget, generation: Int) async {
        guard let streamURL = await resolveStreamURL(source: target.source, rawURL: target.episode.url) else {
            guard generation == loadGeneration else { return }
            activeStreamURL = nil
            isBuffering = false
            errorMessage = "暂无可播放地址"
            return
        }
        guard generation == loadGeneration else { return }
        activeStreamURL = streamURL
        engine.load(stream: PlayStream(videoURL: streamURL))
        observeCurrentItem()
        if target.resumeSeconds > 3 {
            let maxSeek = (trySeeGate?.access != .free && (trySeeGate?.trySeeSeconds ?? 0) > 0)
                ? max(0, (trySeeGate?.trySeeSeconds ?? 0) - 5)
                : target.resumeSeconds
            let clamped = min(target.resumeSeconds, maxSeek)
            if clamped > 3 { engine.seek(toSeconds: Double(clamped)) }
        }
        engine.play()
        engine.player.rate = playbackSpeed
        lastTickDate = Date()
        lastWatchClock = Date()
        isPlaying = true
    }

    func triggerPaywallBlock() {
        isPaywallBlocked = true
        engine.pause()
        isPlaying = false
        flushWatchClock()
    }

    func resolveStreamURL(source: PlaySource, rawURL: String) async -> String? {
        await ShortplayStreamResolver.resolve(source: source, rawURL: rawURL)
    }

    func handleTick(seconds: Double) {
        guard seconds.isFinite else { return }
        if let target = pendingSeekTarget {
            let expired = pendingSeekStartedAt.map { Date().timeIntervalSince($0) > 1.8 } ?? true
            if abs(seconds - target) <= 1.5 || expired {
                pendingSeekTarget = nil
                pendingSeekStartedAt = nil
            } else {
                return
            }
        }
        currentSeconds = seconds
        lastTickDate = Date()
        let playingNow = engine.player.timeControlStatus == .playing || engine.player.rate > 0
        isPlaying = playingNow
        if playingNow { accumulateWatchClock() } else { lastWatchClock = nil }

        if let total = engine.player.currentItem?.duration.seconds, total.isFinite, total > 0 {
            durationSeconds = total
        }
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0,
           seconds >= Double(gate.trySeeSeconds) {
            triggerPaywallBlock()
            return
        }
        let whole = Int(seconds)
        if whole > 0 && whole != lastReportedSecond && whole % 15 == 0 {
            lastReportedSecond = whole
            Task { await persistProgressNow() }
        }
    }

    func accumulateWatchClock() {
        let now = Date()
        if let prev = lastWatchClock {
            pendingViewSeconds += min(5, max(0, now.timeIntervalSince(prev)))
        }
        lastWatchClock = now
        if pendingViewSeconds >= 30 {
            Task { await flushViewSecondsNow() }
        }
    }

    func flushWatchClock() {
        if let prev = lastWatchClock {
            pendingViewSeconds += min(5, max(0, Date().timeIntervalSince(prev)))
        }
        lastWatchClock = nil
    }

    func flushViewSecondsNow() async {
        let whole = Int(pendingViewSeconds)
        guard whole > 0 else { return }
        pendingViewSeconds -= Double(whole)
        await repository?.reportViewSeconds(whole)
    }

    func persistProgressNow() async {
        guard let target = activeTarget, Int(currentSeconds) > 0 else { return }
        let payload = ProgressSavePayload(
            vodId: target.vodId,
            sourceIndex: target.sourceIndex,
            episodeIndex: target.episodeIndex,
            positionSeconds: Int(currentSeconds),
            vodName: target.vodName,
            vodPic: target.vodPic
        )
        await repository?.saveProgress(payload)
    }
}
