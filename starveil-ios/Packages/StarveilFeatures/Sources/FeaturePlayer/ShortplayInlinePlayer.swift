import AVFoundation
import CoreModel
import StarveilData
import SwiftUI

/// 短剧信息流单页自动播放器（通过 detail 取第 1 集播放地址并静音/正常起播）。
public struct ShortplayInlinePlayer: View {
    let vodId: Int
    let vodRepository: VodFeedRepository
    @State private var engine = AVPlayerEngine()
    @State private var isPaused = false

    public init(vodId: Int, vodRepository: VodFeedRepository) {
        self.vodId = vodId
        self.vodRepository = vodRepository
    }

    public var body: some View {
        PlayerVideoLayerView(player: engine.player)
            .contentShape(Rectangle())
            .onTapGesture {
                if isPaused {
                    engine.play()
                } else {
                    engine.pause()
                }
                isPaused.toggle()
            }
            .task(id: vodId) {
                guard case let .success(detail) = await vodRepository.fetchDetail(vodId: vodId),
                      let ep = detail.sources.first?.episodes.first,
                      let url = ParseRules.normalizePlayURL(ep.url) else {
                    return
                }
                engine.load(stream: PlayStream(videoURL: url))
                engine.play()
                isPaused = false
            }
            .onDisappear {
                engine.stop()
            }
    }
}
