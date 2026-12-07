import SwiftUI

@MainActor
private enum LottieCompositionCache {
    private static var storage: [String: LottieComposition] = [:]

    static func cached(named name: String) -> LottieComposition? {
        storage[name]
    }

    static func loadAsync(named name: String) async -> LottieComposition? {
        if let hit = storage[name] { return hit }
        let decoded = await Task.detached(priority: .userInitiated) {
            let url = Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Animations")
                ?? Bundle.module.url(forResource: name, withExtension: "json")
            guard let url, let data = try? Data(contentsOf: url) else { return nil as LottieComposition? }
            return try? JSONDecoder().decode(LottieComposition.self, from: data)
        }.value
        if let decoded {
            storage[name] = decoded
        }
        return decoded
    }
}

/// 原生矢量 Lottie 播放器：后台线程解码防主线程冷启动卡顿 + 30fps Metal 离屏合成 + 全屏覆盖自动暂停。
public struct StarveilLottieView: View {
    @Environment(\.scenePhase) private var scenePhase
    @ObservedObject private var motion = BackgroundMotion.shared
    @State private var composition: LottieComposition?
    @State private var startDate: Date
    @State private var hasFinished = false
    private let assetName: String
    private let loop: Bool
    private let speed: Double
    private let startFrameOffset: Double
    private let respectsBackgroundCover: Bool

    public init(
        assetName: String = "home_logo_ai",
        loop: Bool = true,
        speed: Double = 1.0,
        startFrameOffset: Double = 0,
        respectsBackgroundCover: Bool = true
    ) {
        self.assetName = assetName
        self.loop = loop
        self.speed = speed
        self.startFrameOffset = startFrameOffset
        self.respectsBackgroundCover = respectsBackgroundCover
        _composition = State(initialValue: LottieCompositionCache.cached(named: assetName))
        _startDate = State(initialValue: Date())
    }

    @MainActor
    public static func isPreloaded(named assetName: String) -> Bool {
        LottieCompositionCache.cached(named: assetName) != nil
    }

    @MainActor
    public static func preload(named assetName: String) async {
        _ = await LottieCompositionCache.loadAsync(named: assetName)
    }

    private var isPaused: Bool {
        scenePhase != .active || (respectsBackgroundCover && motion.isCovered) || composition == nil || hasFinished
    }

    public var body: some View {
        TimelineView(.animation(minimumInterval: loop ? (1.0 / 30.0) : nil, paused: isPaused)) { timeline in
            Canvas { context, size in
                guard let composition else { return }
                let elapsed = max(0, timeline.date.timeIntervalSince(startDate)) * speed
                let baseFrame = composition.ip + startFrameOffset
                let span = max(1, composition.op - composition.ip)
                let rawFrame = elapsed * composition.fr
                let currentFrame = loop
                    ? composition.ip + (rawFrame + startFrameOffset).truncatingRemainder(dividingBy: span)
                    : min(composition.op, baseFrame + rawFrame)
                LottieRenderer.draw(composition: composition, frame: currentFrame, in: &context, size: size)
            }
        }
        .task(id: assetName) {
            hasFinished = false
            if let hit = LottieCompositionCache.cached(named: assetName) {
                if composition == nil {
                    composition = hit
                    startDate = Date()
                }
            } else if let decoded = await LottieCompositionCache.loadAsync(named: assetName) {
                composition = decoded
                startDate = Date()
            }
            guard !loop, let comp = composition else { return }
            let remainingFrames = max(0, comp.op - (comp.ip + startFrameOffset))
            let durationSec = remainingFrames / max(1, comp.fr * max(speed, 0.1))
            try? await Task.sleep(for: .seconds(durationSec + 0.05))
            if !Task.isCancelled {
                hasFinished = true
            }
        }
    }
}
