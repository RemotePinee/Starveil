import AVFoundation
import CoreModel
import Foundation

#if os(iOS)
/// 进程级音频会话单次初始化器：放到后台串行队列执行，杜绝滚动切卡时在主线程同步阻塞 mediaserverd IPC。
private final class AudioSessionCoordinator: @unchecked Sendable {
    static let shared = AudioSessionCoordinator()

    private let queue = DispatchQueue(label: "com.starveil.audio.session", qos: .userInitiated)
    private let lock = NSLock()
    private var configured = false

    func ensureConfiguredAsync() {
        lock.lock()
        if configured {
            lock.unlock()
            return
        }
        configured = true
        lock.unlock()

        queue.async {
            let session = AVAudioSession.sharedInstance()
            try? session.setCategory(.playback, mode: .moviePlayback)
            try? session.setActive(true)
        }
    }
}
#endif

/// 统一播放器引擎协议：隔离 AVPlayer 与 FLV/双流适配器，UI 层禁止直接接触底层内核。
@MainActor
public protocol PlayerEngine: AnyObject {
    func load(stream: PlayStream)
    func play()
    func pause()
    func seek(toSeconds: Double)
    func stop()
}

/// 默认原生 AVFoundation 播放器引擎。
@MainActor
public final class AVPlayerEngine: PlayerEngine {
    public let player: AVPlayer

    public init(player: AVPlayer = AVPlayer()) {
        self.player = player
        self.player.allowsExternalPlayback = true
        self.player.automaticallyWaitsToMinimizeStalling = true
        #if os(iOS)
        self.player.usesExternalPlaybackWhileExternalScreenIsActive = true
        #endif
    }

    public func load(stream: PlayStream) {
        guard let url = URL(string: stream.videoURL) else {
            return
        }
        cancelCurrentItemLoading()
        var headers: [String: String] = [:]
        if let referer = stream.referer, !referer.isEmpty {
            headers["Referer"] = referer
        }
        let asset = AVURLAsset(url: url, options: headers.isEmpty ? nil : ["AVURLAssetHTTPHeaderFieldsKey": headers])
        let item = AVPlayerItem(asset: asset)
        // 短剧/点播秒开：只要求预缓冲 2 秒即可起播，避免默认长缓冲拖慢首帧。
        item.preferredForwardBufferDuration = 2.0
        player.replaceCurrentItem(with: item)
    }

    public func play() {
        #if os(iOS)
        AudioSessionCoordinator.shared.ensureConfiguredAsync()
        #endif
        player.play()
    }

    public func pause() {
        player.pause()
    }

    public func seek(toSeconds: Double) {
        seek(toSeconds: toSeconds, completion: nil)
    }

    public func seek(toSeconds: Double, completion: (@MainActor @Sendable (Bool) -> Void)?) {
        let time = CMTime(seconds: max(0, toSeconds), preferredTimescale: 600)
        player.seek(to: time, toleranceBefore: .zero, toleranceAfter: .zero) { finished in
            guard let completion else { return }
            Task { @MainActor in completion(finished) }
        }
    }

    public func stop() {
        player.pause()
        cancelCurrentItemLoading()
        player.replaceCurrentItem(with: nil)
    }

    private func cancelCurrentItemLoading() {
        guard let current = player.currentItem else { return }
        current.cancelPendingSeeks()
        current.asset.cancelLoading()
    }
}
