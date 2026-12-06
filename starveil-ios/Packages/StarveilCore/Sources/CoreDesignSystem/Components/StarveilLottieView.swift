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
    private let assetName: String
    private let loop: Bool
    private let speed: Double
    private let startFrameOffset: Double

    public init(
        assetName: String = "home_logo_ai",
        loop: Bool = true,
        speed: Double = 1.0,
        startFrameOffset: Double = 0
    ) {
        self.assetName = assetName
        self.loop = loop
        self.speed = speed
        self.startFrameOffset = startFrameOffset
        _composition = State(initialValue: LottieCompositionCache.cached(named: assetName))
        _startDate = State(initialValue: Date())
    }

    private var isPaused: Bool {
        scenePhase != .active || motion.isCovered || composition == nil
    }

    public var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 30.0, paused: isPaused)) { timeline in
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
            .drawingGroup()
        }
        .task(id: assetName) {
            if let hit = LottieCompositionCache.cached(named: assetName) {
                if composition == nil {
                    composition = hit
                    startDate = Date()
                }
                return
            }
            if let decoded = await LottieCompositionCache.loadAsync(named: assetName) {
                composition = decoded
                startDate = Date()
            }
        }
    }
}
