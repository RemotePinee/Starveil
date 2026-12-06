import AVFoundation
import AVKit
import CoreDesignSystem
import SwiftUI

#if os(iOS)
import UIKit

/// 原生 AVPlayerLayer 宿主视图（关闭系统自带控制器，由自定义 Chrome 接管）。
struct PlayerVideoLayerView: UIViewRepresentable {
    let player: AVPlayer

    func makeUIView(context: Context) -> PlayerLayerHostView {
        let view = PlayerLayerHostView()
        view.playerLayer.player = player
        view.playerLayer.videoGravity = .resizeAspect
        return view
    }

    func updateUIView(_ uiView: PlayerLayerHostView, context: Context) {
        if uiView.playerLayer.player !== player {
            uiView.playerLayer.player = player
        }
    }

    static func dismantleUIView(_ uiView: PlayerLayerHostView, coordinator: ()) {
        uiView.playerLayer.player = nil
    }
}

final class PlayerLayerHostView: UIView {
    override static var layerClass: AnyClass { AVPlayerLayer.self }

    var playerLayer: AVPlayerLayer {
        guard let playerLayer = layer as? AVPlayerLayer else {
            return AVPlayerLayer()
        }
        return playerLayer
    }
}

/// 系统 AirPlay 投屏路由选择器（显式设置图标白/主色，确保在暗底液态玻璃上清晰可点）。
struct AirPlayRoutePicker: UIViewRepresentable {
    let tintColor: Color
    let activeTintColor: Color

    init(tintColor: Color, activeTintColor: Color? = nil) {
        self.tintColor = tintColor
        self.activeTintColor = activeTintColor ?? tintColor
    }

    func makeUIView(context: Context) -> AVRoutePickerView {
        let picker = AVRoutePickerView()
        picker.prioritizesVideoDevices = true
        picker.tintColor = tintColor.uiKitColor
        picker.activeTintColor = activeTintColor.uiKitColor
        return picker
    }

    func updateUIView(_ uiView: AVRoutePickerView, context: Context) {
        uiView.tintColor = tintColor.uiKitColor
        uiView.activeTintColor = activeTintColor.uiKitColor
    }
}
#else
struct PlayerVideoLayerView: View {
    let player: AVPlayer
    var body: some View {
        VideoPlayer(player: player)
    }
}

struct AirPlayRoutePicker: View {
    let tintColor: Color
    let activeTintColor: Color

    init(tintColor: Color, activeTintColor: Color? = nil) {
        self.tintColor = tintColor
        self.activeTintColor = activeTintColor ?? tintColor
    }

    var body: some View {
        Image(systemName: "airplayvideo")
            .foregroundStyle(tintColor)
    }
}
#endif
