import AVFoundation
import AVKit
import CoreDesignSystem
import SwiftUI

/// 红果短剧 9:16 零裁切视口定位：在 19.5:9 长屏上将画面上沿贴齐灵动岛下方，余量留给底部 Dock/选集条；短屏自动归零不压窄宽度。
func shortplayViewportLayout(size: CGSize, safeTop: CGFloat) -> (top: CGFloat, bottom: CGFloat) {
    guard size.width > 1, size.height > 1 else { return (0, 0) }
    let idealHeight = size.width * 16.0 / 9.0
    let excess = max(0, size.height - idealHeight)
    let topPad = min(max(safeTop - 6, 0), excess)
    let bottomPad = max(0, excess - topPad)
    return (topPad, bottomPad)
}

/// 红果短剧标准零裁切视频表面（左右 0% 裁切 + 上沿贴合灵动岛下沿 + 上下柔光黑羽化自然融入安全区）。
struct ShortplayFeatheredVideoSurface: View {
    @Environment(\.starveilTheme) private var theme
    let player: AVPlayer
    let size: CGSize
    let safeTop: CGFloat

    var body: some View {
        let layout = shortplayViewportLayout(size: size, safeTop: safeTop)
        PlayerVideoLayerView(player: player, videoGravity: .resizeAspect)
            .overlay(alignment: .top) {
                LinearGradient(
                    colors: [theme.onImageSurface, theme.onImageSurface.opacity(0.35), Color.clear],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .frame(height: 36)
            }
            .overlay(alignment: .bottom) {
                LinearGradient(
                    colors: [Color.clear, theme.onImageSurface.opacity(0.45), theme.onImageSurface],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .frame(height: 52)
            }
            .padding(.top, layout.top)
            .padding(.bottom, layout.bottom)
    }
}

#if os(iOS)
import UIKit

/// 原生 AVPlayerLayer 宿主视图（关闭系统自带控制器，由自定义 Chrome 接管）。
struct PlayerVideoLayerView: UIViewRepresentable {
    let player: AVPlayer
    var videoGravity: AVLayerVideoGravity = .resizeAspect

    func makeUIView(context: Context) -> PlayerLayerHostView {
        let view = PlayerLayerHostView()
        view.playerLayer.player = player
        view.playerLayer.videoGravity = videoGravity
        return view
    }

    func updateUIView(_ uiView: PlayerLayerHostView, context: Context) {
        if uiView.playerLayer.player !== player {
            uiView.playerLayer.player = player
        }
        if uiView.playerLayer.videoGravity != videoGravity {
            uiView.playerLayer.videoGravity = videoGravity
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
    var videoGravity: AVLayerVideoGravity = .resizeAspect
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
