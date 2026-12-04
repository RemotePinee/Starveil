import SwiftUI

@MainActor
private enum LottieCompositionCache {
    private static var storage: [String: LottieComposition] = [:]

    static func load(named name: String) -> LottieComposition? {
        if let cached = storage[name] { return cached }
        let url = Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Animations")
            ?? Bundle.module.url(forResource: name, withExtension: "json")
        guard let url, let data = try? Data(contentsOf: url),
              let decoded = try? JSONDecoder().decode(LottieComposition.self, from: data) else {
            return nil
        }
        storage[name] = decoded
        return decoded
    }
}

/// 原生矢量 Lottie 播放器：内存缓存 + 异步 Metal 光栅化，60/120fps 丝滑驱动安卓同源 JSON。
public struct StarveilLottieView: View {
    @State private var composition: LottieComposition?
    @State private var startDate: Date
    private let assetName: String
    private let loop: Bool
    private let speed: Double

    public init(
        assetName: String = "home_logo_ai",
        loop: Bool = true,
        speed: Double = 1.0
    ) {
        self.assetName = assetName
        self.loop = loop
        self.speed = speed
        _composition = State(initialValue: LottieCompositionCache.load(named: assetName))
        _startDate = State(initialValue: Date())
    }

    public var body: some View {
        TimelineView(.animation(minimumInterval: 1.0 / 60.0)) { timeline in
            Canvas { context, size in
                guard let composition else { return }
                let elapsed = timeline.date.timeIntervalSince(startDate) * speed
                let span = max(1, composition.op - composition.ip)
                let rawFrame = elapsed * composition.fr
                let currentFrame = loop
                    ? composition.ip + rawFrame.truncatingRemainder(dividingBy: span)
                    : min(composition.op, composition.ip + rawFrame)
                LottieRenderer.draw(composition: composition, frame: currentFrame, in: &context, size: size)
            }
        }
        .onChange(of: assetName) { newName in
            startDate = Date()
            composition = LottieCompositionCache.load(named: newName)
        }
    }
}
