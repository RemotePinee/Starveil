import AVFoundation
import CoreCommon
import CoreModel
import CoreNetwork
import Foundation
import StarveilData

/// 起播上下文参数（控制参数个数 <= 5）。
public struct PlaybackTarget: Sendable, Equatable {
    public let vodId: Int
    public let vodName: String
    public let vodPic: String
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let source: PlaySource
    public let episode: EpisodeItem
    public let resumeSeconds: Int

    public init(
        vodId: Int,
        vodName: String,
        vodPic: String,
        sourceIndex: Int,
        episodeIndex: Int,
        source: PlaySource,
        episode: EpisodeItem,
        resumeSeconds: Int = 0
    ) {
        self.vodId = vodId
        self.vodName = vodName
        self.vodPic = vodPic
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.source = source
        self.episode = episode
        self.resumeSeconds = resumeSeconds
    }
}

/// 优酷式播放器状态机：支持线路解析、试看门禁、弹幕时间轴、倍速、云端断点同步。
@MainActor
public final class PlayerViewModel: ObservableObject {
    @Published public private(set) var isPlaying = false
    @Published public private(set) var isBuffering = false
    @Published public private(set) var currentSeconds: Double = 0
    @Published public private(set) var durationSeconds: Double = 0
    @Published public private(set) var playbackSpeed: Float = 1.0
    @Published public var danmuEnabled = true
    @Published public private(set) var danmuList: [DanmuItem] = []
    @Published public private(set) var trySeeGate: TrySeeGate?
    @Published public private(set) var isPaywallBlocked = false
    @Published public private(set) var errorMessage: String?

    public let engine = AVPlayerEngine()
    private let repository: VodPlaybackRepository?
    private var currentTarget: PlaybackTarget?
    private var timeObserver: Any?
    private var lastReportedSecond = -1

    private static let speeds: [Float] = [0.5, 1.0, 1.25, 1.5, 2.0]

    public init(repository: VodPlaybackRepository? = nil) {
        self.repository = repository
        attachTimeObserver()
    }

    public func activeDanmuItems(at seconds: Double) -> [DanmuRenderItem] {
        guard danmuEnabled else { return [] }
        let window = 6.0
        return danmuList.enumerated().compactMap { idx, item in
            let delta = seconds - item.timeSeconds
            guard delta >= 0 && delta <= window else { return nil }
            let lane = CGFloat(idx % 5) * 0.14 + 0.12
            return DanmuRenderItem(
                id: "\(item.id)_\(idx)",
                text: item.text,
                colorIndex: abs(item.colorHex.hashValue),
                normalizedY: lane,
                progress: CGFloat(delta / window)
            )
        }
    }

    public func load(target: PlaybackTarget) async {
        currentTarget = target
        errorMessage = nil
        isPaywallBlocked = false
        isBuffering = true
        lastReportedSecond = -1

        async let gateRes = repository?.checkTrySee(vodId: target.vodId, nid: target.episode.nid)
        async let danmus = repository?.fetchDanmu(
            vodId: target.vodId,
            sid: target.source.sid,
            nid: target.episode.nid
        ) ?? []

        if let gateResult = await gateRes, case let .success(gate) = gateResult {
            trySeeGate = gate
            if gate.access != .free && gate.trySeeSeconds <= 0 {
                isPaywallBlocked = true
                isBuffering = false
                engine.stop()
                return
            }
        }

        danmuList = await danmus
        await repository?.reportPlay(vodId: target.vodId)

        guard let streamURL = await resolveStreamURL(source: target.source, rawURL: target.episode.url) else {
            isBuffering = false
            errorMessage = "暂无可播放地址"
            return
        }
        engine.load(stream: PlayStream(videoURL: streamURL))
        if target.resumeSeconds > 3 {
            engine.seek(toSeconds: Double(target.resumeSeconds))
        }
        engine.play()
        engine.player.rate = playbackSpeed
        isPlaying = true
        isBuffering = false
    }

    public func togglePlayPause() {
        guard !isPaywallBlocked else { return }
        if isPlaying {
            engine.pause()
            isPlaying = false
            Task { await persistProgressNow() }
        } else {
            engine.play()
            engine.player.rate = playbackSpeed
            isPlaying = true
        }
    }

    public func seek(to seconds: Double) {
        let clamped = max(0, seconds)
        currentSeconds = clamped
        engine.seek(toSeconds: clamped)
    }

    public func seekBy(deltaSeconds: Double) {
        seek(to: currentSeconds + deltaSeconds)
    }

    public func cycleSpeed() {
        let idx = Self.speeds.firstIndex(of: playbackSpeed) ?? 1
        let next = Self.speeds[(idx + 1) % Self.speeds.count]
        playbackSpeed = next
        if isPlaying { engine.player.rate = next }
    }

    public func sendDanmu(text: String, colorHex: String) async {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let target = currentTarget else { return }
        let at = Int(currentSeconds)
        let localItem = DanmuItem(
            id: Int.random(in: 100_000...999_999),
            timeSeconds: currentSeconds,
            colorHex: colorHex,
            text: trimmed
        )
        danmuList.append(localItem)
        let payload = DanmuSendPayload(
            vodId: target.vodId,
            sid: target.source.sid,
            nid: target.episode.nid,
            text: trimmed,
            colorHex: colorHex,
            atSeconds: at
        )
        _ = await repository?.sendDanmu(payload)
    }

    public func stop() {
        Task { await persistProgressNow() }
        if let observer = timeObserver {
            engine.player.removeTimeObserver(observer)
            timeObserver = nil
        }
        engine.stop()
        isPlaying = false
    }

    private func resolveStreamURL(source: PlaySource, rawURL: String) async -> String? {
        if let direct = ParseRules.normalizePlayURL(rawURL), !source.needParse {
            return direct
        }
        if source.needParse && !source.parseURL.isEmpty,
           let encoded = rawURL.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed),
           let targetURL = URL(string: source.parseURL + encoded) {
            let probe = RestrictedWebProbe()
            let probed: String? = await probe.withSlot(urlString: targetURL.absoluteString) {
                guard let (data, _) = try? await URLSession.shared.data(from: targetURL),
                      let html = String(data: data, encoding: .utf8) else {
                    return nil
                }
                return ApiClient.sniffFirstURL(in: html)
            }
            if let probed { return probed }
        }
        return ParseRules.normalizePlayURL(rawURL)
    }

    private func attachTimeObserver() {
        let interval = CMTime(seconds: 0.5, preferredTimescale: 600)
        timeObserver = engine.player.addPeriodicTimeObserver(forInterval: interval, queue: .main) { [weak self] time in
            Task { @MainActor [weak self] in
                self?.handleTick(seconds: time.seconds)
            }
        }
    }

    private func handleTick(seconds: Double) {
        guard seconds.isFinite else { return }
        currentSeconds = seconds
        isPlaying = engine.player.timeControlStatus == .playing || engine.player.rate > 0
        if let total = engine.player.currentItem?.duration.seconds, total.isFinite, total > 0 {
            durationSeconds = total
        }
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0,
           seconds >= Double(gate.trySeeSeconds) {
            isPaywallBlocked = true
            engine.pause()
            isPlaying = false
            return
        }
        let whole = Int(seconds)
        if whole > 0 && whole != lastReportedSecond && whole % 15 == 0 {
            lastReportedSecond = whole
            Task { await persistProgressNow() }
        }
    }

    private func persistProgressNow() async {
        guard let target = currentTarget, Int(currentSeconds) > 0 else { return }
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
