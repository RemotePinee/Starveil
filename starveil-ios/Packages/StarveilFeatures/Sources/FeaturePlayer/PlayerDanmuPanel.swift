import CoreDesignSystem
import CoreModel
import SwiftUI

/// iOS 26 原生熏黑液态玻璃横屏弹幕悬浮面板：
/// 严格避让灵动岛与机身圆角、两行均衡排布绝不右侧溢出，深色熏黑液态玻璃保证在亮画面上依然高对比清晰可读。
struct PlayerDanmuPanel: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var prefs: DanmuPreferences
    @Binding var draft: String
    let isSending: Bool
    let onSend: (String, String, Int) -> Void
    let onClose: () -> Void

    @State private var selectedType = DanmuItem.typeScroll
    @State private var edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()

    private static let typeOptions: [(label: String, type: Int)] = [
        ("滚动", DanmuItem.typeScroll),
        ("顶部", DanmuItem.typeTop),
        ("底部", DanmuItem.typeBottom)
    ]

    var body: some View {
        ZStack(alignment: .bottom) {
            Color.clear
                .contentShape(Rectangle())
                .ignoresSafeArea()
                .onTapGesture(perform: onClose)

            let symmetricSide = max(edgeInsets.leading, edgeInsets.trailing)
            floatingGlassCard
                .padding(.horizontal, symmetricSide)
                .padding(.bottom, edgeInsets.bottom)
        }
        .ignoresSafeArea(edges: .horizontal)
        .onAppear { edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets() }
        #if os(iOS)
        .onReceive(NotificationCenter.default.publisher(for: UIDevice.orientationDidChangeNotification)) { _ in
            edgeInsets = StarveilOrientationController.shared.landscapeEdgeInsets()
        }
        #endif
    }

    private var floatingGlassCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            headerAndModeRow
            inputLine
            topSettingsRow
            bottomSettingsRow
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 14)
        .frame(maxWidth: 640)
        .starveilSmokedLiquidGlassRect(cornerRadius: 24)
        .shadow(color: theme.posterShadow, radius: 22, y: 8)
    }

    private var headerAndModeRow: some View {
        HStack(spacing: 10) {
            Text("发送弹幕")
                .font(.subheadline.weight(.bold))
                .foregroundStyle(theme.onImage)

            HStack(spacing: 4) {
                ForEach(Self.typeOptions, id: \.type) { opt in
                    modeChip(label: opt.label, selected: selectedType == opt.type) {
                        selectedType = opt.type
                    }
                }
            }
            .padding(.horizontal, 4)
            .padding(.vertical, 3)
            .background(theme.onImage.opacity(0.12), in: Capsule())

            Spacer()

            Button(action: onClose) {
                Image(systemName: "xmark")
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 30, height: 30)
                    .background(theme.onImage.opacity(0.14), in: Circle())
            }
            .buttonStyle(.plain)
        }
    }

    private var inputLine: some View {
        let canSend = !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !isSending
        return HStack(spacing: 10) {
            Circle()
                .fill(currentSwatchColor)
                .frame(width: 22, height: 22)
                .overlay(Circle().strokeBorder(theme.onImage.opacity(0.45), lineWidth: 1))

            TextField(
                "",
                text: $draft,
                prompt: Text("发个友善的弹幕见证当下").foregroundColor(theme.onImageSubtle)
            )
            .textFieldStyle(.plain)
            .font(.subheadline)
            .foregroundStyle(theme.onImage)
            .tint(theme.primary)
            .submitLabel(.send)
            .onSubmit { triggerSend() }
            .padding(.horizontal, 14)
            .frame(height: 36)
            .background(theme.onImage.opacity(0.14), in: Capsule())
            .overlay(Capsule().strokeBorder(theme.glassBorder, lineWidth: 0.6))

            Button(action: triggerSend) {
                Image(systemName: "paperplane.fill")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(canSend ? theme.ctaForeground : theme.onImageFaint)
                    .frame(width: 36, height: 36)
                    .background(
                        canSend ? theme.ctaBackground : theme.onImage.opacity(0.14),
                        in: Circle()
                    )
            }
            .buttonStyle(.plain)
            .disabled(!canSend)
        }
    }

    private var topSettingsRow: some View {
        HStack(spacing: 14) {
            settingGroup(title: "字号") {
                settingChip("默认", active: prefs.fontScale == DanmuSpec.defaultFontScale) {
                    prefs.fontScale = DanmuSpec.defaultFontScale
                }
                settingChip("较小", active: prefs.fontScale == DanmuSpec.smallFontScale) {
                    prefs.fontScale = DanmuSpec.smallFontScale
                }
            }
            settingGroup(title: "区域") {
                settingChip("半屏", active: !prefs.areaFull) { prefs.selectArea(full: false) }
                settingChip("全屏", active: prefs.areaFull) { prefs.selectArea(full: true) }
            }
            settingGroup(title: "透明") {
                ForEach(DanmuSpec.opacitySteps, id: \.self) { value in
                    settingChip("\(Int((value * 100).rounded()))%", active: prefs.opacity == value) {
                        prefs.opacity = value
                    }
                }
            }
            Spacer(minLength: 0)
        }
    }

    private var bottomSettingsRow: some View {
        HStack(spacing: 14) {
            settingGroup(title: "行数") {
                ForEach(DanmuSpec.laneSteps, id: \.self) { lanes in
                    settingChip("\(lanes)行", active: prefs.laneCount == lanes) {
                        prefs.selectLaneCount(lanes)
                    }
                }
            }
            HStack(spacing: 6) {
                Text("颜色")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImageSubtle)
                HStack(spacing: 5) {
                    ForEach(Array(theme.danmuColors.enumerated()), id: \.offset) { idx, color in
                        swatchDot(index: idx, color: color)
                    }
                }
            }
            Spacer(minLength: 0)
        }
    }
}

private extension PlayerDanmuPanel {
    func swatchDot(index: Int, color: Color) -> some View {
        let selected = index == prefs.colorIndex
        return Button { prefs.colorIndex = index } label: {
            ZStack {
                if selected {
                    Circle()
                        .strokeBorder(theme.onImage, lineWidth: 2)
                        .frame(width: 24, height: 24)
                }
                Circle()
                    .fill(color)
                    .frame(width: 18, height: 18)
            }
            .frame(width: 24, height: 24)
        }
        .buttonStyle(.plain)
    }

    func settingGroup<Content: View>(title: String, @ViewBuilder content: () -> Content) -> some View {
        HStack(spacing: 6) {
            Text(title)
                .font(.caption.weight(.medium))
                .foregroundStyle(theme.onImageSubtle)
            HStack(spacing: 4) { content() }
        }
    }

    func modeChip(label: String, selected: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(label)
                .font(.caption.weight(selected ? .semibold : .medium))
                .foregroundStyle(selected ? theme.ctaForeground : theme.onImageSubtle)
                .padding(.horizontal, 10)
                .frame(height: 24)
                .background(selected ? theme.ctaBackground : Color.clear, in: Capsule())
        }
        .buttonStyle(.plain)
    }

    func settingChip(_ label: String, active: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(label)
                .font(.caption2.weight(active ? .semibold : .medium))
                .foregroundStyle(active ? theme.ctaForeground : theme.onImage)
                .padding(.horizontal, 9)
                .frame(height: 25)
                .background(
                    active ? theme.ctaBackground : theme.onImage.opacity(0.14),
                    in: Capsule()
                )
        }
        .buttonStyle(.plain)
    }

    var currentSwatchColor: Color {
        theme.danmuColors.indices.contains(prefs.colorIndex)
            ? theme.danmuColors[prefs.colorIndex]
            : theme.danmuText
    }

    func triggerSend() {
        let trimmed = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !isSending else { return }
        onSend(trimmed, prefs.activeColorHex, selectedType)
    }
}
