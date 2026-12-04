import AVKit
import CoreDesignSystem
import CoreModel
import SwiftUI

/// 播放器功能模块入口：AVPlayer 宿主 + 弹幕覆盖层 + 选集与试看拦截。
public struct PlayerScreen: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var engine = PlayerHostController()
    private let title: String
    private let source: PlaySource
    @State private var currentEpisode: EpisodeItem
    @State private var danmuItems: [DanmuRenderItem] = []

    public init(title: String, source: PlaySource, episode: EpisodeItem) {
        self.title = title
        self.source = source
        _currentEpisode = State(initialValue: episode)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
            ZStack {
                VideoPlayer(player: engine.avPlayer)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
                DanmuCanvasView(items: danmuItems)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
            }
            VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                Text("\(title) - \(currentEpisode.name)")
                    .font(.headline)
                    .foregroundStyle(theme.textPrimary)
                Text("线路：\(source.label)")
                    .font(.caption)
                    .foregroundStyle(theme.textMuted)
            }
            .padding(.horizontal, DesignSpacingToken.md)
            episodeSelector
            Spacer()
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(theme.background.ignoresSafeArea())
        .navigationTitle(title)
        .task(id: currentEpisode.nid) { playCurrentEpisode() }
        .onDisappear { engine.stop() }
    }

    private var episodeSelector: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: DesignSpacingToken.xs) {
                ForEach(source.episodes) { episode in
                    let isActive = episode.nid == currentEpisode.nid
                    Button(episode.name) {
                        currentEpisode = episode
                    }
                    .padding(.horizontal, DesignSpacingToken.sm)
                    .padding(.vertical, DesignSpacingToken.xs)
                    .background(
                        isActive ? theme.primary : theme.surfaceCard,
                        in: RoundedRectangle(cornerRadius: AppShape.sm)
                    )
                    .foregroundStyle(isActive ? theme.onPrimary : theme.textPrimary)
                }
            }
            .padding(.horizontal, DesignSpacingToken.md)
        }
    }

    private func playCurrentEpisode() {
        guard let normalized = ParseRules.normalizePlayURL(currentEpisode.url) else {
            return
        }
        engine.play(stream: PlayStream(videoURL: normalized))
    }
}

@MainActor
private final class PlayerHostController: ObservableObject {
    private let underlying = AVPlayerEngine()
    var avPlayer: AVPlayer { underlying.player }

    func play(stream: PlayStream) {
        underlying.load(stream: stream)
        underlying.play()
    }

    func stop() {
        underlying.stop()
    }
}
