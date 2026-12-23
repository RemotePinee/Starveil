import SwiftUI
#if os(iOS)
import UIKit

/// 播放器底层手势承接面（UIKit 独立视图）：
/// 严格垫在控制层按钮之下，点击任意按钮或进度条时 UIKit hitTest 直接命中上层控件，
/// 彻底杜绝 SwiftUI `onLongPressGesture` 抢占按钮事件以及触屏瞬间误触发 2× 倍速。
struct PlayerGestureSurfaceView: UIViewRepresentable {
    let isEnabled: Bool
    let isSpeedBoostEnabled: Bool
    let onSingleTap: () -> Void
    let onDoubleTap: (_ isLeftHalf: Bool) -> Void
    let onSpeedBoostChanged: (_ active: Bool) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            onSingleTap: onSingleTap,
            onDoubleTap: onDoubleTap,
            onSpeedBoostChanged: onSpeedBoostChanged
        )
    }

    func makeUIView(context: Context) -> PlayerGestureHostView {
        let view = PlayerGestureHostView()
        context.coordinator.attach(to: view)
        updateUIView(view, context: context)
        return view
    }

    func updateUIView(_ uiView: PlayerGestureHostView, context: Context) {
        let coordinator = context.coordinator
        coordinator.onSingleTap = onSingleTap
        coordinator.onDoubleTap = onDoubleTap
        coordinator.onSpeedBoostChanged = onSpeedBoostChanged
        uiView.isUserInteractionEnabled = isEnabled
        coordinator.setSpeedBoostEnabled(isEnabled && isSpeedBoostEnabled)
    }

    static func dismantleUIView(_ uiView: PlayerGestureHostView, coordinator: Coordinator) {
        coordinator.cancelSpeedBoostIfNeeded(asyncNotify: true)
    }

    @MainActor
    final class Coordinator: NSObject {
        var onSingleTap: () -> Void
        var onDoubleTap: (_ isLeftHalf: Bool) -> Void
        var onSpeedBoostChanged: (_ active: Bool) -> Void

        private weak var longPressRecognizer: UILongPressGestureRecognizer?
        private var isBoosting = false

        init(
            onSingleTap: @escaping () -> Void,
            onDoubleTap: @escaping (_ isLeftHalf: Bool) -> Void,
            onSpeedBoostChanged: @escaping (_ active: Bool) -> Void
        ) {
            self.onSingleTap = onSingleTap
            self.onDoubleTap = onDoubleTap
            self.onSpeedBoostChanged = onSpeedBoostChanged
        }

        func attach(to view: UIView) {
            let singleTap = UITapGestureRecognizer(target: self, action: #selector(handleSingleTap))
            singleTap.numberOfTapsRequired = 1
            singleTap.cancelsTouchesInView = false

            let doubleTap = UITapGestureRecognizer(target: self, action: #selector(handleDoubleTap(_:)))
            doubleTap.numberOfTapsRequired = 2
            doubleTap.cancelsTouchesInView = false

            let longPress = UILongPressGestureRecognizer(target: self, action: #selector(handleLongPress(_:)))
            longPress.minimumPressDuration = 0.45
            longPress.allowableMovement = 24
            longPress.cancelsTouchesInView = false

            singleTap.require(toFail: doubleTap)

            view.addGestureRecognizer(singleTap)
            view.addGestureRecognizer(doubleTap)
            view.addGestureRecognizer(longPress)
            longPressRecognizer = longPress
        }

        func setSpeedBoostEnabled(_ enabled: Bool) {
            longPressRecognizer?.isEnabled = enabled
            if !enabled && isBoosting {
                isBoosting = false
                let notify = onSpeedBoostChanged
                Task { @MainActor in notify(false) }
            }
        }

        func cancelSpeedBoostIfNeeded(asyncNotify: Bool = false) {
            guard isBoosting else { return }
            isBoosting = false
            if asyncNotify {
                let notify = onSpeedBoostChanged
                Task { @MainActor in notify(false) }
            } else {
                onSpeedBoostChanged(false)
            }
        }

        @objc private func handleSingleTap() {
            onSingleTap()
        }

        @objc private func handleDoubleTap(_ gesture: UITapGestureRecognizer) {
            guard let view = gesture.view, view.bounds.width > 0 else { return }
            let isLeftHalf = gesture.location(in: view).x < view.bounds.width * 0.5
            onDoubleTap(isLeftHalf)
        }

        @objc private func handleLongPress(_ gesture: UILongPressGestureRecognizer) {
            switch gesture.state {
            case .began:
                guard !isBoosting else { return }
                isBoosting = true
                onSpeedBoostChanged(true)
            case .ended, .cancelled, .failed:
                cancelSpeedBoostIfNeeded()
            default:
                break
            }
        }
    }
}

final class PlayerGestureHostView: UIView {
    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        isOpaque = false
        isMultipleTouchEnabled = false
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
        nil
    }
}
#else
/// macOS 构建/单测占位手势承接面。
struct PlayerGestureSurfaceView: View {
    let isEnabled: Bool
    let isSpeedBoostEnabled: Bool
    let onSingleTap: () -> Void
    let onDoubleTap: (_ isLeftHalf: Bool) -> Void
    let onSpeedBoostChanged: (_ active: Bool) -> Void

    var body: some View {
        HStack(spacing: 0) {
            Color.clear
                .contentShape(Rectangle())
                .onTapGesture(count: 2) { onDoubleTap(true) }
                .onTapGesture { onSingleTap() }
            Color.clear
                .contentShape(Rectangle())
                .onTapGesture(count: 2) { onDoubleTap(false) }
                .onTapGesture { onSingleTap() }
        }
        .allowsHitTesting(isEnabled)
    }
}
#endif
