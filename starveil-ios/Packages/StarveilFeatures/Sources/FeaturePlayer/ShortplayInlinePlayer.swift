import AVFoundation
import CoreDesignSystem
import CoreModel
import CoreNetwork
import StarveilData
import SwiftUI

/// 短剧视频地址解析辅助（兼容直链、`needParse` 解析线路与红果 CENC 本地回环实时解密）。
public enum ShortplayStreamResolver {
    public static func resolve(source: PlaySource, rawURL: String) async -> String? {
        let resolved: String?
        if let direct = ParseRules.normalizePlayURL(rawURL), !source.needParse {
            resolved = direct
        } else if source.needParse && !source.parseURL.isEmpty,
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
            resolved = probed ?? ParseRules.normalizePlayURL(rawURL)
        } else {
            resolved = ParseRules.normalizePlayURL(rawURL)
        }
        guard let finalURL = resolved else { return nil }
        if let proxied = await HongguoLoopbackProxy.shared.prepareProxyURL(
            relayURL: finalURL,
            hongguoEnabled: source.hongguoEnabled,
            hongguoMatch: source.hongguoMatch
        ) {
            return proxied
        }
        return finalURL
    }
}

/// 短剧信息流预览播放器控制器：生命周期与 View 解耦，避免父视图重绘误销毁 AVPlayer。
@MainActor
private final class ShortplayPreviewController: ObservableObject {
    let engine = AVPlayerEngine()
    @Published private(set) var hasVideoFrame = false
    @Published private(set) var isPaused = false
    @Published private(set) var currentSeconds: Double = 0

    private var loadedVodId: Int?
    private var timeObserver: Any?
    private var endObserver: NSObjectProtocol?
    private var onPositionChange: ((Double) -> Void)?

    init() {
        attachObservers()
    }

    func load(vodId: Int, vodRepository: VodFeedRepository, onPositionChange: @escaping (Double) -> Void) async {
        self.onPositionChange = onPositionChange
        if loadedVodId == vodId, engine.player.currentItem != nil {
            if !isPaused { engine.play() }
            return
        }
        loadedVodId = vodId
        hasVideoFrame = false
        isPaused = false
        currentSeconds = 0

        guard case let .success(detail) = await vodRepository.fetchDetail(vodId: vodId),
              let source = detail.sources.first,
              let ep = source.episodes.first,
              let url = await ShortplayStreamResolver.resolve(source: source, rawURL: ep.url),
              !Task.isCancelled,
              loadedVodId == vodId else {
            return
        }
        engine.load(stream: PlayStream(videoURL: url))
        engine.play()
    }

    func syncActive(_ active: Bool) {
        if active {
            if !isPaused, engine.player.currentItem != nil {
                engine.play()
            }
        } else {
            engine.pause()
        }
    }

    func togglePlayPause() {
        if isPaused {
            isPaused = false
            engine.play()
        } else {
            isPaused = true
            engine.pause()
        }
    }

    func stop() {
        if let timeObserver {
            engine.player.removeTimeObserver(timeObserver)
            self.timeObserver = nil
        }
        if let endObserver {
            NotificationCenter.default.removeObserver(endObserver)
            self.endObserver = nil
        }
        engine.stop()
        loadedVodId = nil
    }

    private func attachObservers() {
        let interval = CMTime(seconds: 0.4, preferredTimescale: 600)
        timeObserver = engine.player.addPeriodicTimeObserver(forInterval: interval, queue: .main) { [weak self] time in
            Task { @MainActor [weak self] in
                guard let self, time.seconds.isFinite else { return }
                self.currentSeconds = time.seconds
                self.onPositionChange?(time.seconds)
                if !self.hasVideoFrame,
                   self.engine.player.currentItem?.status == .readyToPlay,
                   time.seconds > 0.05 || self.engine.player.timeControlStatus == .playing {
                    self.hasVideoFrame = true
                }
            }
        }
        endObserver = NotificationCenter.default.addObserver(
            forName: .AVPlayerItemDidPlayToEndTime,
            object: nil,
            queue: .main
        ) { [weak self] note in
            let endedId = (note.object as AnyObject?).map(ObjectIdentifier.init)
            Task { @MainActor [weak self] in
                guard let self,
                      let current = self.engine.player.currentItem,
                      endedId == ObjectIdentifier(current),
                      !self.isPaused else { return }
                self.engine.seek(toSeconds: 0)
                self.engine.play()
            }
        }
    }
}

/// 短剧信息流单页预览自动播放器：出帧前透出底层模糊封面，出帧后自然显影，单击暂停/续播，完播循环预览。
public struct ShortplayInlinePlayer: View {
    @Environment(\.starveilTheme) private var theme
    let vodId: Int
    let isActive: Bool
    let vodRepository: VodFeedRepository
    let onPositionChange: (Double) -> Void

    @StateObject private var controller = ShortplayPreviewController()

    public init(
        vodId: Int,
        isActive: Bool = true,
        vodRepository: VodFeedRepository,
        onPositionChange: @escaping (Double) -> Void = { _ in }
    ) {
        self.vodId = vodId
        self.isActive = isActive
        self.vodRepository = vodRepository
        self.onPositionChange = onPositionChange
    }

    public var body: some View {
        ZStack {
            PlayerVideoLayerView(player: controller.engine.player)
                .opacity(controller.hasVideoFrame ? 1 : 0)
                .animation(.easeOut(duration: 0.22), value: controller.hasVideoFrame)

            if controller.isPaused {
                Image(systemName: "play.fill")
                    .font(.system(size: 30, weight: .semibold))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 68, height: 68)
                    .starveilGlassCircle()
                    .allowsHitTesting(false)
                    .transition(.scale(scale: 0.85).combined(with: .opacity))
            }
        }
        .contentShape(Rectangle())
        .onTapGesture {
            withAnimation(.easeOut(duration: 0.16)) {
                controller.togglePlayPause()
            }
        }
        .task(id: vodId) {
            guard isActive else { return }
            await controller.load(vodId: vodId, vodRepository: vodRepository, onPositionChange: onPositionChange)
        }
        .onChange(of: isActive) { active in
            controller.syncActive(active)
            if active {
                Task {
                    await controller.load(
                        vodId: vodId,
                        vodRepository: vodRepository,
                        onPositionChange: onPositionChange
                    )
                }
            }
        }
        .onDisappear {
            controller.stop()
        }
    }
}
