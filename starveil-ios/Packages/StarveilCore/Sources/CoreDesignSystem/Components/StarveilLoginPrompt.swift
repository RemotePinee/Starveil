import SwiftUI

/// 弹出登录层的原因（1:1 对齐安卓端 `LoginReason`，只决定副标题文案）。
public enum StarveilLoginReason: String, Sendable, Identifiable {
    case general
    case favorite
    case comment
    case play

    public var id: String { rawValue }

    public var subtitle: String {
        switch self {
        case .general:
            return "登录后同步收藏、观看记录与会员权益"
        case .favorite:
            return "登录后即可收藏，换设备也能找到"
        case .comment:
            return "登录后才能发布评论与弹幕"
        case .play:
            return "登录后开始观看完整内容"
        }
    }
}

/// 全局登录弹窗触发器（对齐安卓 `LocalLoginPrompt`，feature 页面不依赖 App 模块）。
public struct StarveilLoginPrompt: Sendable {
    public typealias Completion = @MainActor @Sendable () -> Void
    public typealias Handler = @MainActor @Sendable (StarveilLoginReason, Completion?) -> Void
    private let handler: Handler

    public init(handler: @escaping Handler = { _, _ in }) {
        self.handler = handler
    }

    @MainActor
    public func show(_ reason: StarveilLoginReason = .general, onSignedIn: Completion? = nil) {
        handler(reason, onSignedIn)
    }
}

/// 全局手动检查更新触发器（对齐安卓 `LocalCheckUpdate`，返回 nil 表示已弹出更新框，返回文案则提示用户）。
public struct StarveilCheckUpdateAction: Sendable {
    public typealias Handler = @MainActor @Sendable () async -> String?
    private let handler: Handler

    public init(handler: @escaping Handler = { nil }) {
        self.handler = handler
    }

    @MainActor
    public func check() async -> String? {
        await handler()
    }
}

private struct StarveilLoginPromptKey: EnvironmentKey {
    static let defaultValue = StarveilLoginPrompt()
}

private struct StarveilCheckUpdateKey: EnvironmentKey {
    static let defaultValue = StarveilCheckUpdateAction()
}

public extension EnvironmentValues {
    var starveilLoginPrompt: StarveilLoginPrompt {
        get { self[StarveilLoginPromptKey.self] }
        set { self[StarveilLoginPromptKey.self] = newValue }
    }

    var starveilCheckUpdate: StarveilCheckUpdateAction {
        get { self[StarveilCheckUpdateKey.self] }
        set { self[StarveilCheckUpdateKey.self] = newValue }
    }
}
