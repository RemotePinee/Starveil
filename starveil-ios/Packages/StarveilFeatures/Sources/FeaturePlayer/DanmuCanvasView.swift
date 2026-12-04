import CoreDesignSystem
import SwiftUI

/// 单条弹幕渲染模型。
public struct DanmuRenderItem: Identifiable, Sendable {
    public let id: String
    public let text: String
    public let colorIndex: Int
    public let normalizedY: CGFloat
    public let progress: CGFloat

    public init(id: String, text: String, colorIndex: Int, normalizedY: CGFloat, progress: CGFloat) {
        self.id = id
        self.text = text
        self.colorIndex = colorIndex
        self.normalizedY = normalizedY
        self.progress = progress
    }
}

/// 基于 SwiftUI Canvas 的轻量弹幕轨道视图（全部取自 DanmuSwatches 语义令牌）。
public struct DanmuCanvasView: View {
    @Environment(\.starveilTheme) private var theme
    private let items: [DanmuRenderItem]

    public init(items: [DanmuRenderItem]) {
        self.items = items
    }

    public var body: some View {
        Canvas { context, size in
            for item in items {
                let palette = theme.danmuColors
                let color = palette.isEmpty ? theme.danmuText : palette[abs(item.colorIndex) % palette.count]
                let xPos = size.width * (1 - item.progress)
                let yPos = max(DesignSpacingToken.md, size.height * item.normalizedY)
                let resolved = context.resolve(Text(item.text).font(.caption).foregroundColor(color))
                context.draw(resolved, at: CGPoint(x: xPos, y: yPos), anchor: .leading)
            }
        }
        .allowsHitTesting(false)
    }
}
