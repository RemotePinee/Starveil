import AVFoundation
import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 独立竖屏短剧剧场播放器入参（与横屏正剧播放器完全隔离）。
public struct ShortplayTheaterTarget: Identifiable, Sendable, Equatable, Hashable {
    public let id: Int
    public let title: String
    public let coverURL: String
    public let remarks: String
    public let blurb: String
    public let initialEpisodeIndex: Int?
    public let initialSeconds: Double

    public init(
        vodId: Int,
        title: String,
        coverURL: String,
        remarks: String = "",
        blurb: String = "",
        initialEpisodeIndex: Int? = nil,
        initialSeconds: Double = 0
    ) {
        self.id = vodId
        self.title = title
        self.coverURL = coverURL
        self.remarks = remarks
        self.blurb = blurb
        self.initialEpisodeIndex = initialEpisodeIndex
        self.initialSeconds = initialSeconds
    }
}

/// 独立竖屏短剧播放器状态机（1:1 对齐安卓 `VerticalPlayViewModel` + `VerticalFrameReveal` + `VerticalLoadingStatus`）：
/// - 共享单活解码器 + 所有权令牌保护；
/// - 6 阶段真实加载状态机（载入剧集 → 确认权限 → 连接视频 → 等待画面 → 缓冲 → 画面已就绪）；
/// - 80ms 延迟撤除遮挡（`hasRevealedFrame`），切集零黑闪、零旧帧残影。
@MainActor
public final class ShortplayTheaterViewModel: ObservableObject {
    @Published public internal(set) var activeVodId = 0
    @Published public internal(set) var isActiveCard = false
    @Published public var isSeriesExpanded = false
    @Published public var isOverlaySheetOpen = false
    @Published public internal(set) var detail: VodDetail?
    @Published public internal(set) var episodes: [EpisodeItem] = []
    @Published public internal(set) var currentIndex = 0
    @Published public internal(set) var preparedEpisodeIndex: Int?
    @Published public internal(set) var isLoading = false
    @Published public internal(set) var isBuffering = false
    @Published public internal(set) var loadingPhase: ShortplayLoadingPhase?
    @Published public internal(set) var isPlaying = false
    @Published public internal(set) var hasVideoFrame = false
    @Published public internal(set) var hasRevealedFrame = false
    @Published public internal(set) var playbackSpeed: Float = 1.0
    @Published public internal(set) var isFavorited = false
    @Published public internal(set) var trySeeGate: TrySeeGate?
    @Published public internal(set) var isPaywallBlocked = false
    @Published public internal(set) var isUnlocking = false
    @Published public var activeAdSession: AdRewardSession?
    @Published public internal(set) var errorMessage: String?
    @Published public internal(set) var toastMessage: String?

    public let clock = ShortplayPlaybackClock()
    public var currentSeconds: Double {
        get { clock.currentSeconds }
        set { clock.currentSeconds = newValue }
    }
    public var durationSeconds: Double {
        get { clock.durationSeconds }
        set { clock.durationSeconds = newValue }
    }

    public let playback: ShortplayFeedPlayback
    public var engine: AVPlayerEngine { playback.engine }
    let ownershipToken = UUID()
    let vodRepository: VodFeedRepository?
    let playbackRepository: VodPlaybackRepository?
    var activeTarget: ShortplayTheaterTarget?
    var activeSource: PlaySource?
    var loadGeneration = 0
    var isCardActive = false
    nonisolated(unsafe) var activeLoadTask: Task<Void, Never>?
    nonisolated(unsafe) var revealTask: Task<Void, Never>?
    nonisolated(unsafe) var readyHideTask: Task<Void, Never>?
    nonisolated(unsafe) var episodePrefetchTask: Task<Void, Never>?
    nonisolated(unsafe) var timeObserver: Any?
    nonisolated(unsafe) var statusObserver: NSKeyValueObservation?
    nonisolated(unsafe) var itemStatusObserver: NSKeyValueObservation?
    nonisolated(unsafe) var endObserver: NSObjectProtocol?
    nonisolated(unsafe) var failedEndObserver: NSObjectProtocol?
    var pendingSeekTarget: Double?
    var pendingSeekAt: Date?
    var pendingInitialSeek: Double?
    nonisolated(unsafe) var toastTask: Task<Void, Never>?

    private static let speeds: [Float] = [1.0, 1.25, 1.5, 2.0, 0.75]

    public init(
        vodRepository: VodFeedRepository?,
        playbackRepository: VodPlaybackRepository?,
        sharedPlayback: ShortplayFeedPlayback? = nil
    ) {
        self.vodRepository = vodRepository
        self.playbackRepository = playbackRepository
        self.playback = sharedPlayback ?? ShortplayFeedPlayback()
    }

    deinit {
        activeLoadTask?.cancel()
        revealTask?.cancel()
        readyHideTask?.cancel()
        episodePrefetchTask?.cancel()
        toastTask?.cancel()
        statusObserver?.invalidate()
        itemStatusObserver?.invalidate()
        if let endObserver { NotificationCenter.default.removeObserver(endObserver) }
        if let failedEndObserver { NotificationCenter.default.removeObserver(failedEndObserver) }
        if let observer = timeObserver {
            playback.engine.player.removeTimeObserver(observer)
        }
    }

    public var currentEpisode: EpisodeItem? {
        episodes.indices.contains(currentIndex) ? episodes[currentIndex] : nil
    }

    public var canGoNext: Bool { currentIndex + 1 < episodes.count }

    /// 卡片进入活跃态：夺回共享播放器所有权，命中缓存详情则直接起播，否则拉取详情。
    public func activate(target: ShortplayTheaterTarget) {
        playback.claim(ownershipToken)
        ensurePlayerObserversAttached()
        isCardActive = true
        isActiveCard = true
        activeVodId = target.id
        activeTarget = target
        activeLoadTask?.cancel()

        if detail?.id == target.id, !episodes.isEmpty {
            if preparedEpisodeIndex == currentIndex,
               engine.player.currentItem != nil,
               !isPaywallBlocked,
               errorMessage == nil {
                resumeIfPaused()
                return
            }
            let nearEnd = durationSeconds > 4 && currentSeconds >= durationSeconds - 2
            let resumeAt = nearEnd ? 0 : currentSeconds
            let idx = currentIndex
            activeLoadTask = Task { [weak self] in
                await self?.playEpisode(at: idx, resumeSeconds: resumeAt)
            }
            return
        }
        activeLoadTask = Task { [weak self] in
            await self?.load(target: target)
        }
    }

    /// 卡片离开活跃态：仅当仍持有共享播放器所有权时停播，绝不误伤已接管的新剧。
    public func deactivate() {
        isCardActive = false
        isActiveCard = false
        loadGeneration += 1
        activeLoadTask?.cancel()
        activeLoadTask = nil
        revealTask?.cancel()
        revealTask = nil
        readyHideTask?.cancel()
        readyHideTask = nil
        episodePrefetchTask?.cancel()
        episodePrefetchTask = nil
        toastTask?.cancel()
        toastTask = nil
        pendingInitialSeek = nil
        detachObservers()
        Task { await persistProgressNow() }
        playback.stopIfOwned(by: ownershipToken)
        preparedEpisodeIndex = nil
        isLoading = false
        isBuffering = false
        loadingPhase = nil
        isPlaying = false
        hasVideoFrame = false
        hasRevealedFrame = false
    }

    public func load(target: ShortplayTheaterTarget) async {
        let gen = nextGeneration()
        playback.claim(ownershipToken)
        ensurePlayerObserversAttached()
        isCardActive = true
        isActiveCard = true
        activeVodId = target.id
        activeTarget = target
        isLoading = true
        isBuffering = true
        loadingPhase = .details
        errorMessage = nil

        guard let vodRepository else {
            finishWithError("未初始化短剧仓储", generation: gen)
            return
        }

        async let favRes = playbackRepository?.isFavorited(vodId: target.id) ?? false
        async let progressRes = playbackRepository?.fetchProgress(vodId: target.id)
        let detailRes = await fetchDetailWithCache(vodId: target.id, repository: vodRepository)

        guard isCurrent(gen) else { return }
        isFavorited = await favRes
        guard isCurrent(gen) else { return }

        switch detailRes {
        case let .success(loaded):
            detail = loaded
            guard let source = loaded.defaultPlaySource, !source.episodes.isEmpty else {
                finishWithError("这部剧还没有可播放的剧集", generation: gen)
                return
            }
            activeSource = source
            episodes = source.episodes
            let saved = await progressRes
            guard isCurrent(gen) else { return }
            let initial = resolveInitialPlayback(target: target, saved: saved, count: source.episodes.count)
            isLoading = false
            await playEpisode(at: initial.index, resumeSeconds: initial.seconds)
        case let .failure(error):
            finishWithError(error.userMessage, generation: gen)
        }
    }
}

public extension ShortplayTheaterViewModel {
    /// 原地切剧（1:1 对齐安卓 `VerticalPlayViewModel.load(vodId)`）：整条短剧流只用这一个 VM，换剧立刻重置状态并开播。
    func switchDrama(to target: ShortplayTheaterTarget) {
        if activeTarget?.id == target.id, isActiveCard, errorMessage == nil {
            if detail?.id == target.id, !episodes.isEmpty {
                activate(target: target)
            }
            return
        }
        resetStateForNewDrama(target: target)
        activeLoadTask = Task { [weak self] in
            await self?.load(target: target)
        }
    }

    private func resetStateForNewDrama(target: ShortplayTheaterTarget) {
        playback.claim(ownershipToken)
        ensurePlayerObserversAttached()
        loadGeneration += 1
        activeLoadTask?.cancel()
        revealTask?.cancel()
        readyHideTask?.cancel()
        episodePrefetchTask?.cancel()
        pendingInitialSeek = nil
        itemStatusObserver?.invalidate()
        itemStatusObserver = nil
        Task { await persistProgressNow() }
        engine.stop()

        isCardActive = true
        isActiveCard = true
        activeVodId = target.id
        activeTarget = target
        detail = nil
        activeSource = nil
        episodes = []
        currentIndex = 0
        preparedEpisodeIndex = nil
        trySeeGate = nil
        isPaywallBlocked = false
        errorMessage = nil
        hasVideoFrame = false
        hasRevealedFrame = false
        currentSeconds = 0
        durationSeconds = 0
        isPlaying = false
        isLoading = true
        isBuffering = true
        loadingPhase = .details
    }

    func selectEpisode(at index: Int) {
        guard episodes.indices.contains(index) else { return }
        if index == currentIndex, preparedEpisodeIndex == index, !isPaywallBlocked, errorMessage == nil {
            return
        }
        engine.stop()
        activeLoadTask?.cancel()
        activeLoadTask = Task { [weak self] in
            await self?.playEpisode(at: index, resumeSeconds: 0)
        }
    }

    func playNext() {
        guard canGoNext else {
            showToast("已经是最后一集了")
            return
        }
        selectEpisode(at: currentIndex + 1)
    }

    func shareText() -> String {
        let name = detail?.name ?? activeTarget?.title ?? "短剧"
        return "正在星幕追剧《\(name)》第 \(currentIndex + 1) 集"
    }

    func notifyToast(_ text: String) {
        showToast(text)
    }

    func togglePlayPause() {
        guard !isPaywallBlocked, playback.owns(ownershipToken) else { return }
        if isPlaying {
            engine.pause()
            isPlaying = false
            isBuffering = false
            if loadingPhase != .ready { loadingPhase = nil }
            Task { await persistProgressNow() }
        } else if engine.player.currentItem != nil {
            resumeIfPaused()
        } else if let target = activeTarget {
            activate(target: target)
        }
    }

    func seek(to seconds: Double) {
        guard !isPaywallBlocked, playback.owns(ownershipToken) else { return }
        let clamped = clampSeekForTrySee(max(0, min(seconds, max(durationSeconds, 1))))
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0,
           seconds >= Double(gate.trySeeSeconds) {
            blockByPaywall()
            return
        }
        pendingSeekTarget = clamped
        pendingSeekAt = Date()
        currentSeconds = clamped
        engine.seek(toSeconds: clamped) { [weak self] _ in
            guard let self else { return }
            self.pendingSeekTarget = nil
            self.pendingSeekAt = nil
        }
    }

    func clampSeekForTrySee(_ seconds: Double) -> Double {
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0 {
            return min(seconds, max(0, Double(gate.trySeeSeconds) - 2))
        }
        return seconds
    }

    func cycleSpeed() {
        let idx = Self.speeds.firstIndex(of: playbackSpeed) ?? 0
        playbackSpeed = Self.speeds[(idx + 1) % Self.speeds.count]
        if isPlaying, playback.owns(ownershipToken) { engine.player.rate = playbackSpeed }
        showToast(String(format: "倍速 %.2gx", playbackSpeed))
    }
}
