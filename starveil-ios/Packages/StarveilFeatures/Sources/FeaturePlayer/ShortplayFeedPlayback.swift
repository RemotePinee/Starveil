import CoreDesignSystem
import CoreModel
import Foundation
import StarveilData
import SwiftUI

/// 竖屏短剧播放器依赖仓储与共享播放器包（控制 init 参数 <= 5）。
public struct ShortplayTheaterRepos {
    public let vod: VodFeedRepository?
    public let playback: VodPlaybackRepository?
    public let comments: CommentRepository?
    public let sharedPlayback: ShortplayFeedPlayback?

    public init(
        vod: VodFeedRepository? = nil,
        playback: VodPlaybackRepository? = nil,
        comments: CommentRepository? = nil,
        sharedPlayback: ShortplayFeedPlayback? = nil
    ) {
        self.vod = vod
        self.playback = playback
        self.comments = comments
        self.sharedPlayback = sharedPlayback
    }
}

/// 竖屏短剧播放器呈现状态（控制 init 参数 <= 5，并透传真实安全区避免顶栏撞状态栏）。
public struct ShortplayTheaterPresentation: Equatable {
    public let isActive: Bool
    public let isExpanded: Bool
    public let safeInsets: EdgeInsets

    public init(isActive: Bool = true, isExpanded: Bool = true, safeInsets: EdgeInsets = EdgeInsets()) {
        self.isActive = isActive
        self.isExpanded = isExpanded
        self.safeInsets = safeInsets
    }
}

/// 竖屏短剧播放器交互回调（控制 init 参数 <= 5）。
@MainActor
public struct ShortplayTheaterActions {
    public let onToggleExpand: (Bool) -> Void
    public let onClose: () -> Void
    public let onOpenVip: () -> Void

    public init(
        onToggleExpand: @escaping (Bool) -> Void = { _ in },
        onClose: @escaping () -> Void = {},
        onOpenVip: @escaping () -> Void = {}
    ) {
        self.onToggleExpand = onToggleExpand
        self.onClose = onClose
        self.onOpenVip = onOpenVip
    }
}

/// 短剧信息流唯一共享播放器槽位（1:1 对齐安卓 `ShortPlayFeedPlayback` + `VerticalPlaybackController`）：
/// - 整条短剧 feed 只创建一台 `AVPlayerEngine`，滑 500 部剧也只有 1 个硬件解码器，杜绝内存暴涨与 RenderBox 耗尽；
/// - 通过所有权令牌（token）保证旧卡晚到的 deactivate 永远不会停掉新卡正在播放的画面。
@MainActor
public final class ShortplayFeedPlayback: ObservableObject {
    public let engine = AVPlayerEngine()
    private var ownerToken: UUID?

    public init() {}

    public func claim(_ token: UUID) {
        ownerToken = token
    }

    public func owns(_ token: UUID) -> Bool {
        ownerToken == token
    }

    public func stopIfOwned(by token: UUID) {
        guard ownerToken == token else { return }
        engine.stop()
        ownerToken = nil
    }

    public func releaseAll() {
        engine.stop()
        ownerToken = nil
    }
}

/// 高频播放进度时钟（独立 ObservableObject，仅由底部细线进度条观察，避免 4Hz 进度跳动触发整条短剧舞台与 3 张卡片重绘）。
@MainActor
public final class ShortplayPlaybackClock: ObservableObject {
    @Published public var currentSeconds: Double = 0
    @Published public var durationSeconds: Double = 0

    public init() {}

    public func reset() {
        currentSeconds = 0
        durationSeconds = 0
    }
}

/// 竖屏短剧真实加载阶段（1:1 对齐安卓 `VerticalLoadingPhase`）：只反映真实阶段，绝不伪造进度。
public enum ShortplayLoadingPhase: Equatable, Sendable {
    case details
    case access
    case connecting
    case waitingFrame
    case buffering
    case ready

    public var title: String {
        switch self {
        case .details: return "正在载入剧集"
        case .access: return "正在确认播放权限"
        case .connecting: return "正在连接视频"
        case .waitingFrame: return "正在等待画面"
        case .buffering: return "正在缓冲，稍后继续"
        case .ready: return "画面已就绪"
        }
    }

    public var showsSpinner: Bool {
        self != .ready
    }
}
