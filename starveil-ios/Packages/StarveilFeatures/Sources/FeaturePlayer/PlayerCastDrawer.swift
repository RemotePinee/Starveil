import AVFoundation
import AVKit
import CoreDesignSystem
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 横屏影院右侧液态玻璃投屏抽屉：展示当前输出路由、全区域可点原生 AirPlay 选择器、投屏状态与流链接复制。
struct PlayerCastDrawer: View {
    @Environment(\.starveilTheme) private var theme
    let player: AVPlayer
    let title: String
    let subtitle: String
    let streamURL: String?
    let onClose: () -> Void

    @State private var routeName = PlayerCastRouteProbe.currentOutputName()
    @State private var isExternalActive = false
    @State private var copiedHint = false
    @State private var edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()

    var body: some View {
        ZStack(alignment: .trailing) {
            Color.clear
                .contentShape(Rectangle())
                .ignoresSafeArea()
                .onTapGesture(perform: onClose)
            drawerCard
                .padding(.top, edgeInsets.top)
                .padding(.bottom, edgeInsets.bottom)
                .padding(.trailing, edgeInsets.trailing)
        }
        .ignoresSafeArea(edges: .horizontal)
        .onAppear {
            refreshRoute()
            edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()
        }
        #if os(iOS)
        .onReceive(NotificationCenter.default.publisher(for: AVAudioSession.routeChangeNotification)) { _ in
            refreshRoute()
        }
        .onReceive(NotificationCenter.default.publisher(for: UIDevice.orientationDidChangeNotification)) { _ in
            edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()
        }
        #endif
    }

    private var drawerCard: some View {
        VStack(alignment: .leading, spacing: 14) {
            headerRow
            routeStatusCard
            airPlayActionRow
            if let url = streamURL, !url.isEmpty {
                copyURLButton(url)
            }
            Spacer(minLength: 0)
            tipFooter
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 16)
        .frame(width: 304)
        .frame(maxHeight: .infinity)
        .starveilSmokedLiquidGlassRect(cornerRadius: 24)
        .shadow(color: theme.posterShadow, radius: 22, y: 8)
    }

    private var headerRow: some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text("投屏播放")
                    .font(.headline.weight(.bold))
                    .foregroundStyle(theme.onImage)
                Text(subtitle.isEmpty ? title : "\(title) · \(subtitle)")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageSubtle)
                    .lineLimit(1)
            }
            Spacer()
            StarveilGlassCircleButton(systemName: "xmark", size: 32, action: onClose)
        }
    }

    private var routeStatusCard: some View {
        HStack(spacing: 12) {
            Image(systemName: isExternalActive ? "tv.fill" : "airplayvideo")
                .font(.title3.weight(.semibold))
                .foregroundStyle(isExternalActive ? theme.brandGold : theme.primary)
                .frame(width: 40, height: 40)
                .background(theme.chipBackground, in: Circle())
            VStack(alignment: .leading, spacing: 2) {
                Text(isExternalActive ? "正在 AirPlay 投屏" : "当前输出设备")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageSubtle)
                Text(routeName)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
            }
            Spacer()
            Button { refreshRoute() } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageSubtle)
                    .frame(width: 32, height: 32)
                    .background(theme.chipBackground, in: Circle())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .background(theme.onImage.opacity(0.12), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .strokeBorder(theme.glassBorder, lineWidth: 0.5)
        )
    }

    private var airPlayActionRow: some View {
        ZStack {
            HStack(spacing: 10) {
                Image(systemName: "airplayvideo")
                    .font(.subheadline.weight(.semibold))
                Text("选择 AirPlay 投屏设备")
                    .font(.subheadline.weight(.semibold))
                    .lineLimit(1)
                Spacer()
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
            }
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, 16)
            .frame(maxWidth: .infinity)
            .frame(height: 46)
            .background(theme.ctaBackground, in: Capsule())

            #if os(iOS)
            NativeAirPlayTriggerOverlay()
                .frame(maxWidth: .infinity)
                .frame(height: 46)
            #endif
        }
    }

    private func copyURLButton(_ url: String) -> some View {
        Button {
            #if os(iOS)
            UIPasteboard.general.string = url
            #endif
            withAnimation(.easeOut(duration: 0.16)) { copiedHint = true }
            Task {
                try? await Task.sleep(for: .seconds(2))
                await MainActor.run { copiedHint = false }
            }
        } label: {
            HStack(spacing: 8) {
                Image(systemName: copiedHint ? "checkmark.circle.fill" : "doc.on.doc")
                    .font(.caption.weight(.semibold))
                Text(copiedHint ? "已复制播放地址" : "复制播放链接（第三方投屏）")
                    .font(.caption.weight(.medium))
                Spacer()
            }
            .foregroundStyle(theme.onImage)
            .padding(.horizontal, 14)
            .frame(height: 40)
            .background(theme.onImage.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .strokeBorder(theme.glassBorder, lineWidth: 0.5)
            )
        }
        .buttonStyle(.plain)
    }

    private var tipFooter: some View {
        #if targetEnvironment(simulator)
        let tip = "当前为 Xcode 模拟器，系统不提供局域网 AirPlay 设备列表；真机连接同一 Wi-Fi 后点上方按钮即可直接投屏到 Apple TV / 支持隔空播放的电视。"
        #else
        let tip = "请确认手机与电视 / 投影仪连接同一 Wi-Fi 并已开启「隔空播放 / AirPlay」。"
        #endif
        return Text(tip)
            .font(.caption2)
            .foregroundStyle(theme.onImageFaint)
            .fixedSize(horizontal: false, vertical: true)
    }

    private func refreshRoute() {
        routeName = PlayerCastRouteProbe.currentOutputName()
        isExternalActive = player.isExternalPlaybackActive
    }
}

private enum PlayerCastRouteProbe {
    static func currentOutputName() -> String {
        #if os(iOS)
        let outputs = AVAudioSession.sharedInstance().currentRoute.outputs
        if let first = outputs.first, !first.portName.isEmpty {
            return first.portName
        }
        #endif
        return "本机扬声器"
    }
}

#if os(iOS)
/// 覆盖在主投屏胶囊上的全区域原生 `AVRoutePickerView`：无 `.glassEffect` 拦截，点击任意区域均可弹出系统 AirPlay 列表。
private struct NativeAirPlayTriggerOverlay: UIViewRepresentable {
    func makeUIView(context: Context) -> FullAreaRoutePickerContainer {
        FullAreaRoutePickerContainer()
    }

    func updateUIView(_ uiView: FullAreaRoutePickerContainer, context: Context) {}
}

private final class FullAreaRoutePickerContainer: UIView {
    private let picker = AVRoutePickerView()

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        picker.prioritizesVideoDevices = true
        picker.tintColor = .clear
        picker.activeTintColor = .clear
        picker.backgroundColor = .clear
        addSubview(picker)
        let tap = UITapGestureRecognizer(target: self, action: #selector(triggerPicker))
        addGestureRecognizer(tap)
    }

    required init?(coder: NSCoder) {
        nil
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        picker.frame = bounds
    }

    @objc private func triggerPicker() {
        for subview in picker.subviews {
            if let button = subview as? UIButton {
                button.sendActions(for: .touchUpInside)
                return
            }
        }
    }
}
#endif
