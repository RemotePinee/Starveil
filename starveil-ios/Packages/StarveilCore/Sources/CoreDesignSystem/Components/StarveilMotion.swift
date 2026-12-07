import SwiftUI

/// 海报/卡片按压微缩放反馈（对齐 Apple TV+ / App Store 卡片手感，纯 GPU 变换零主线程开销）。
public struct StarveilCardPressStyle: ButtonStyle {
    public init() {}

    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.965 : 1.0)
            .opacity(configuration.isPressed ? 0.92 : 1.0)
            .animation(.spring(response: 0.24, dampingFraction: 0.78), value: configuration.isPressed)
    }
}

/// 主操作按钮（播放 / 选集 CTA）按压微弹反馈。
public struct StarveilButtonPressStyle: ButtonStyle {
    public init() {}

    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .scaleEffect(configuration.isPressed ? 0.95 : 1.0)
            .opacity(configuration.isPressed ? 0.90 : 1.0)
            .animation(.spring(response: 0.22, dampingFraction: 0.76), value: configuration.isPressed)
    }
}

public extension View {
    /// iOS 17+ 原生选择触感反馈（筛选胶囊、频道切换、分段切换）。
    @ViewBuilder
    func starveilSelectionHaptic<T: Equatable>(trigger: T) -> some View {
        #if os(iOS)
        if #available(iOS 17.0, *) {
            self.sensoryFeedback(.selection, trigger: trigger)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 17+ 原生柔和敲击触感反馈（收藏、点赞等即时状态切换）。
    @ViewBuilder
    func starveilImpactHaptic<T: Equatable>(trigger: T) -> some View {
        #if os(iOS)
        if #available(iOS 17.0, *) {
            self.sensoryFeedback(.impact(flexibility: .soft), trigger: trigger)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 17+ 原生错误触感反馈（表单校验失败、认证拒绝）。
    @ViewBuilder
    func starveilErrorHaptic<T: Equatable>(trigger: T) -> some View {
        #if os(iOS)
        if #available(iOS 17.0, *) {
            self.sensoryFeedback(.error, trigger: trigger)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 17+ 原生成功触感反馈（登录/注册完成）。
    @ViewBuilder
    func starveilSuccessHaptic<T: Equatable>(trigger: T) -> some View {
        #if os(iOS)
        if #available(iOS 17.0, *) {
            self.sensoryFeedback(.success, trigger: trigger)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 17+ 原生 SF Symbol 弹跳与切换动效（如收藏爱心点亮）。
    @ViewBuilder
    func starveilSymbolBounce<T: Equatable>(trigger: T) -> some View {
        #if os(iOS)
        if #available(iOS 17.0, *) {
            self
                .contentTransition(.symbolEffect(.replace))
                .symbolEffect(.bounce, value: trigger)
        } else {
            self
        }
        #else
        self
        #endif
    }

    /// iOS 17+ 宽卡片横滑轨卡片磁吸对齐布局标记。
    @ViewBuilder
    func starveilScrollTargetLayout() -> some View {
        if #available(iOS 17.0, macOS 14.0, *) {
            self.scrollTargetLayout()
        } else {
            self
        }
    }

    /// iOS 17+ 宽卡片横滑轨自然惯性磁吸减速（对齐 Apple TV+ / App Store 横轨手感）。
    @ViewBuilder
    func starveilCardScrollSnapping() -> some View {
        if #available(iOS 17.0, macOS 14.0, *) {
            self.scrollTargetBehavior(.viewAligned(limitBehavior: .automatic))
        } else {
            self
        }
    }
}
