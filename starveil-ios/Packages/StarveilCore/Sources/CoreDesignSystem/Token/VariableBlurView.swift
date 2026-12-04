import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// 渐进模糊方向（对齐 JellyGo 顶部/底部双方向柔焦）。
public enum VariableBlurDirection: Sendable {
    case bottomToTop
    case topToBottom
}

/// JellyGo `VariableBlurView` 1:1 复刻：`UIVisualEffectView` + `CAGradientLayer` 渐进模糊。
#if canImport(UIKit)
public struct VariableBlurView: UIViewRepresentable {
    public var startPoint: CGFloat
    public var endPoint: CGFloat
    public var style: UIBlurEffect.Style

    public init(
        startPoint: CGFloat = 0,
        endPoint: CGFloat = 0.5,
        style: UIBlurEffect.Style = .systemUltraThinMaterialDark
    ) {
        self.startPoint = startPoint
        self.endPoint = endPoint
        self.style = style
    }

    public init(maxBlurRadius: CGFloat, direction: VariableBlurDirection) {
        _ = maxBlurRadius
        if direction == .topToBottom {
            self.startPoint = 1
            self.endPoint = 0
        } else {
            self.startPoint = 0
            self.endPoint = 0.65
        }
        self.style = .systemUltraThinMaterialDark
    }

    public func makeUIView(context: Context) -> VariableBlurUIView {
        VariableBlurUIView(startPoint: startPoint, endPoint: endPoint, style: style)
    }

    public func updateUIView(_ uiView: VariableBlurUIView, context: Context) {
        uiView.updatePoints(start: startPoint, end: endPoint)
    }
}

public final class VariableBlurUIView: UIView {
    private let blurView: UIVisualEffectView
    private let maskLayer = CAGradientLayer()

    init(startPoint: CGFloat, endPoint: CGFloat, style: UIBlurEffect.Style) {
        blurView = UIVisualEffectView(effect: UIBlurEffect(style: style))
        super.init(frame: .zero)
        maskLayer.colors = [UIColor.clear.cgColor, UIColor.white.cgColor]
        maskLayer.startPoint = CGPoint(x: 0.5, y: startPoint)
        maskLayer.endPoint = CGPoint(x: 0.5, y: endPoint)
        blurView.layer.mask = maskLayer
        addSubview(blurView)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { nil }

    func updatePoints(start: CGFloat, end: CGFloat) {
        maskLayer.startPoint = CGPoint(x: 0.5, y: start)
        maskLayer.endPoint = CGPoint(x: 0.5, y: end)
    }

    public override func layoutSubviews() {
        super.layoutSubviews()
        blurView.frame = bounds
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        maskLayer.frame = bounds
        CATransaction.commit()
    }
}
#else
public struct VariableBlurView: View {
    public var startPoint: CGFloat
    public var endPoint: CGFloat

    public init(startPoint: CGFloat = 0, endPoint: CGFloat = 0.5) {
        self.startPoint = startPoint
        self.endPoint = endPoint
    }

    public init(maxBlurRadius: CGFloat, direction: VariableBlurDirection) {
        _ = maxBlurRadius
        self.startPoint = direction == .topToBottom ? 1 : 0
        self.endPoint = direction == .topToBottom ? 0 : 0.65
    }

    public var body: some View {
        Rectangle()
            .fill(.ultraThinMaterial)
            .mask(
                LinearGradient(
                    colors: startPoint > endPoint ? [.white, .clear] : [.clear, .white],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
    }
}
#endif
