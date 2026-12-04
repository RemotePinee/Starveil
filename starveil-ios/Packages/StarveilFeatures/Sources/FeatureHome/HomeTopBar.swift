import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `HomeView` 极简悬浮顶栏：左侧大号白色标题 + 右侧液态玻璃扩展菜单（AI / 筛选 / 频道切换），向下滚动自动淡出。
struct HomeTopBar: View {
    @Environment(\.starveilTheme) private var theme
    let types: [VodTypeItem]
    let selectedTypeId: Int
    let showOverlay: Bool
    let onOpenFilter: () -> Void
    let onOpenAssistant: () -> Void
    let onSelectType: (Int) -> Void

    var body: some View {
        HStack(spacing: 12) {
            Menu {
                Button { onSelectType(0) } label: {
                    if selectedTypeId == 0 {
                        Label("首页精选", systemImage: "checkmark")
                    } else {
                        Text("首页精选")
                    }
                }
                ForEach(types) { item in
                    Button { onSelectType(item.id) } label: {
                        if selectedTypeId == item.id {
                            Label(item.name, systemImage: "checkmark")
                        } else {
                            Text(item.name)
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Text(activeTitle)
                        .font(.largeTitle.bold())
                        .foregroundStyle(theme.onImage)
                        .shadow(color: theme.onImageSurface.opacity(0.6), radius: 3, x: 0, y: 1)
                    if !types.isEmpty {
                        Image(systemName: "chevron.down")
                            .font(.subheadline.weight(.bold))
                            .foregroundStyle(theme.onImageFaint)
                    }
                }
            }
            .buttonStyle(.plain)

            Spacer()

            HStack(spacing: 10) {
                Button(action: onOpenAssistant) {
                    StarveilLottieView(assetName: "home_logo_ai", loop: true, speed: 1.0)
                        .frame(width: 24, height: 24)
                        .frame(width: 42, height: 42)
                        .starveilGlassCircle()
                }
                .buttonStyle(.plain)
                .accessibilityLabel("AI 智能选片")

                StarveilGlassCircleButton(systemName: "slider.horizontal.3", size: 42, action: onOpenFilter)
                    .accessibilityLabel("片库筛选")
            }
        }
        .padding(.horizontal, 20)
        .padding(.top, 4)
        .frame(minHeight: 44)
        .opacity(showOverlay ? 1 : 0)
        .offset(y: showOverlay ? 0 : -20)
    }

    private var activeTitle: String {
        if selectedTypeId == 0 { return "首页" }
        return types.first(where: { $0.id == selectedTypeId })?.name ?? "首页"
    }
}
