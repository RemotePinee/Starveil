import AVFoundation
import AVKit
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

/// 系统 AirPlay 投屏路由选择器。
struct AirPlayRoutePicker: UIViewRepresentable {
    let tintColor: Color

    func makeUIView(context: Context) -> AVRoutePickerView {
        let picker = AVRoutePickerView()
        picker.prioritizesVideoDevices = true
        return picker
    }

    func updateUIView(_ uiView: AVRoutePickerView, context: Context) {}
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
    var body: some View {
        Image(systemName: "airplayvideo")
            .foregroundStyle(tintColor)
    }
}
#endif
