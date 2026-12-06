import CoreDesignSystem
import CoreModel
import SwiftUI

/// 首页顶栏配置（控制参数个数 <= 5）。
struct HomeTopBarProps {
    let types: [VodTypeItem]
    let selectedTypeId: Int
    let isSwitching: Bool
    let showOverlay: Bool
    let profile: HomeProfileBadge
}

/// 首页悬浮顶栏：28pt 适中字号即时下拉频道菜单（零 UIContextMenu 延迟）+ 放大 AI 动画 + 筛选 + 默认/远程圆形头像。
struct HomeTopBar: View {
    @Environment(\.starveilTheme) private var theme
    let props: HomeTopBarProps
    @Binding var showCategoryDropdown: Bool
    let onOpenFilter: () -> Void
    let onOpenAssistant: () -> Void
    let onOpenProfile: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            categoryTrigger
            if props.isSwitching {
                ProgressView()
                    .controlSize(.small)
                    .tint(theme.onImage)
            }
            Spacer(minLength: 0)
            rightActionCluster
        }
        .padding(.horizontal, 20)
        .padding(.top, 4)
        .frame(minHeight: 46)
        .opacity(props.showOverlay ? 1 : 0)
        .offset(y: props.showOverlay ? 0 : -20)
    }

    private var categoryTrigger: some View {
        Button {
            guard !props.types.isEmpty else { return }
            withAnimation(.spring(response: 0.22, dampingFraction: 0.86)) {
                showCategoryDropdown.toggle()
            }
        } label: {
            HStack(spacing: 6) {
                Text(activeTitle)
                    .font(.title.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, x: 0, y: 1)
                if !props.types.isEmpty {
                    Image(systemName: "chevron.down")
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(theme.onImageFaint)
                        .rotationEffect(.degrees(showCategoryDropdown ? 180 : 0))
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private var rightActionCluster: some View {
        HStack(spacing: 10) {
            Button(action: onOpenAssistant) {
                StarveilLottieView(assetName: "home_logo_ai", loop: true, speed: 1.0)
                    .frame(width: 34, height: 34)
                    .frame(width: 40, height: 40)
                    .starveilGlassCircle()
            }
            .buttonStyle(.plain)
            .accessibilityLabel("AI 智能选片")

            Button(action: onOpenFilter) {
                StarveilFunnelShape()
                    .stroke(
                        theme.onImage,
                        style: StrokeStyle(lineWidth: 1.75, lineCap: .round, lineJoin: .round)
                    )
                    .frame(width: 17, height: 16)
                    .frame(width: 40, height: 40)
                    .contentShape(Circle())
                    .starveilGlassCircle()
            }
            .buttonStyle(.plain)
            .accessibilityLabel("片库筛选")

            Button(action: onOpenProfile) {
                StarveilAvatarView(
                    urlString: props.profile.avatarURL,
                    isLoggedIn: props.profile.isLoggedIn,
                    size: 40
                )
                .shadow(color: theme.onImageSurface.opacity(0.35), radius: 4, y: 2)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("个人中心")
        }
    }

    private var activeTitle: String {
        if props.selectedTypeId == 0 { return "首页" }
        return props.types.first(where: { $0.id == props.selectedTypeId })?.name ?? "首页"
    }
}

/// 精绘极简圆角漏斗筛选图标（对齐 Phosphor / Linear 几何美学，替代常规三横线或滑块图标）。
private struct StarveilFunnelShape: Shape {
    func path(in rect: CGRect) -> Path {
        let w = rect.width
        let h = rect.height
        var path = Path()
        path.move(to: CGPoint(x: w * 0.06, y: h * 0.12))
        path.addLine(to: CGPoint(x: w * 0.94, y: h * 0.12))
        path.addLine(to: CGPoint(x: w * 0.60, y: h * 0.54))
        path.addLine(to: CGPoint(x: w * 0.60, y: h * 0.88))
        path.addLine(to: CGPoint(x: w * 0.40, y: h * 0.78))
        path.addLine(to: CGPoint(x: w * 0.40, y: h * 0.54))
        path.closeSubpath()
        return path
    }
}

/// 零延迟液态玻璃频道下拉面板（替代 UIKit UIContextMenuInteraction，首帧响应无卡顿）。
struct HomeCategoryDropdown: View {
    @Environment(\.starveilTheme) private var theme
    let types: [VodTypeItem]
    let selectedTypeId: Int
    let onSelect: (Int) -> Void
    let onDismiss: () -> Void

    var body: some View {
        GeometryReader { proxy in
            let maxMenuHeight = max(180, proxy.size.height - 140)
            let contentHeight = CGFloat(types.count + 1) * 42 + 16
            ZStack(alignment: .topLeading) {
                Color.clear
                    .contentShape(Rectangle())
                    .ignoresSafeArea()
                    .onTapGesture(perform: onDismiss)

                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 2) {
                        optionRow(id: 0, title: "首页精选")
                        ForEach(types) { item in
                            optionRow(id: item.id, title: item.name)
                        }
                    }
                    .padding(.vertical, 8)
                    .padding(.horizontal, 6)
                }
                .frame(width: 176, height: min(contentHeight, maxMenuHeight))
                .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
                .starveilLiquidGlassRect(cornerRadius: 22)
                .shadow(color: theme.posterShadow, radius: 18, y: 8)
                .padding(.leading, 20)
                .padding(.top, 54)
            }
        }
    }

    private func optionRow(id: Int, title: String) -> some View {
        let active = selectedTypeId == id
        return Button {
            onDismiss()
            onSelect(id)
        } label: {
            HStack {
                Text(title)
                    .font(.subheadline.weight(active ? .semibold : .medium))
                    .foregroundStyle(active ? theme.primary : theme.onImage)
                Spacer()
                if active {
                    Image(systemName: "checkmark")
                        .font(.caption.weight(.bold))
                        .foregroundStyle(theme.primary)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background {
                if active {
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .fill(theme.onImage.opacity(0.12))
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }
}
