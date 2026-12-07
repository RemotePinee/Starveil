import CoreDesignSystem
import CoreModel
import SwiftUI

/// 短剧剧场顶部分类横滑条：
/// - 分类少时（如 1~3 个）自动整体居中且不加任何渐隐裁切；
/// - 仅当分类总宽度真实超出可视宽度时启用边缘 Alpha 透明渐隐并支持顺滑横滑；
/// - 选中态用加粗白字 + 平滑滑动短下划线，对齐安卓 `ShortPlayCategoryRow`。
struct ShortplayCategoryStrip: View {
    @Environment(\.starveilTheme) private var theme
    @Namespace private var underlineNamespace
    @State private var contentWidth: CGFloat = 0

    let categories: [ShortplayCategoryNode]
    let selectedId: Int
    let onSelect: (Int) -> Void

    var body: some View {
        GeometryReader { proxy in
            let overflows = contentWidth > proxy.size.width + 2
            ScrollViewReader { scrollProxy in
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 14) {
                        ForEach(categories) { item in
                            tabButton(item)
                                .id(item.id)
                        }
                    }
                    .padding(.horizontal, overflows ? 14 : 6)
                    .background(
                        GeometryReader { inner in
                            Color.clear.preference(key: StripContentWidthKey.self, value: inner.size.width)
                        }
                    )
                    .frame(minWidth: proxy.size.width, minHeight: proxy.size.height)
                }
                .mask(edgeFadeMask(enabled: overflows))
                .onPreferenceChange(StripContentWidthKey.self) { width in
                    if abs(width - contentWidth) > 1 {
                        contentWidth = width
                    }
                }
                .onChange(of: selectedId) { newId in
                    withAnimation(.easeInOut(duration: 0.24)) {
                        scrollProxy.scrollTo(newId, anchor: .center)
                    }
                }
            }
        }
        .frame(height: 44)
        .starveilSelectionHaptic(trigger: selectedId)
    }

    private func tabButton(_ item: ShortplayCategoryNode) -> some View {
        let selected = item.id == selectedId
        let label = item.name.trimmingCharacters(in: .whitespacesAndNewlines)
        return Button {
            guard selectedId != item.id else { return }
            withAnimation(.spring(response: 0.28, dampingFraction: 0.86)) {
                onSelect(item.id)
            }
        } label: {
            Text(label.isEmpty ? "推荐" : label)
                .font(.system(size: selected ? 17 : 16, weight: selected ? .bold : .medium))
                .foregroundStyle(selected ? theme.onImage : theme.onImageSubtle)
                .shadow(color: theme.onImageSurface.opacity(0.75), radius: 4, y: 1)
                .lineLimit(1)
                .fixedSize()
                .overlay(alignment: .bottom) {
                    if selected {
                        Capsule()
                            .fill(theme.onImage)
                            .frame(width: 18, height: 2.5)
                            .shadow(color: theme.onImageSurface.opacity(0.55), radius: 2, y: 1)
                            .matchedGeometryEffect(id: "shortplay.tab.indicator", in: underlineNamespace)
                            .offset(y: 6)
                    }
                }
                .padding(.vertical, 8)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
    }

    private func edgeFadeMask(enabled: Bool) -> some View {
        let fadeFraction: CGFloat = enabled ? 0.06 : 0.0
        return LinearGradient(
            stops: [
                .init(color: enabled ? Color.clear : theme.onImage, location: 0),
                .init(color: theme.onImage, location: fadeFraction),
                .init(color: theme.onImage, location: 1 - fadeFraction),
                .init(color: enabled ? Color.clear : theme.onImage, location: 1)
            ],
            startPoint: .leading,
            endPoint: .trailing
        )
    }
}

private struct StripContentWidthKey: PreferenceKey {
    static let defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = nextValue()
    }
}
