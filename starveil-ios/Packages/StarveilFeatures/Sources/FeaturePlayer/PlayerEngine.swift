import AVFoundation
import CoreModel
import Foundation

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
        #if os(iOS)
        self.player.usesExternalPlaybackWhileExternalScreenIsActive = true
        #endif
        configureAudioSession()
    }

    public func load(stream: PlayStream) {
        guard let url = URL(string: stream.videoURL) else {
            return
        }
        var headers: [String: String] = [:]
        if let referer = stream.referer, !referer.isEmpty {
            headers["Referer"] = referer
        }
        let asset = AVURLAsset(url: url, options: headers.isEmpty ? nil : ["AVURLAssetHTTPHeaderFieldsKey": headers])
        player.replaceCurrentItem(with: AVPlayerItem(asset: asset))
    }

    public func play() {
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
        player.replaceCurrentItem(with: nil)
    }

    private func configureAudioSession() {
        #if os(iOS)
        try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .moviePlayback)
        try? AVAudioSession.sharedInstance().setActive(true)
        #endif
    }
}
