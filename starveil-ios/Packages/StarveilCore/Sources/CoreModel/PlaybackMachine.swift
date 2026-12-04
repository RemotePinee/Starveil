import Foundation

/// 播放器生命周期状态（纯领域状态机，不绑定 AVFoundation/KSPlayer）。
public enum PlaybackPhase: Sendable, Equatable {
    case idle
    case resolving
    case buffering(stream: PlayStream)
    case playing(stream: PlayStream, positionMs: Int64)
    case gated(TrySeeGate)
    case failed(message: String)
}

/// 播放器状态机事件。
public enum PlaybackIntent: Sendable, Equatable {
    case startResolve
    case resolved(PlayStream)
    case readyToPlay
    case progressUpdated(positionMs: Int64, trySeeGate: TrySeeGate?)
    case fail(message: String)
    case reset
}

/// 纯 Swift 播放器状态机。
public enum PlaybackMachine {
    public static func reduce(state: PlaybackPhase, intent: PlaybackIntent) -> PlaybackPhase {
        switch intent {
        case .startResolve:
            return .resolving
        case let .resolved(stream):
            return .buffering(stream: stream)
        case .readyToPlay:
            guard case let .buffering(stream) = state else {
                return state
            }
            return .playing(stream: stream, positionMs: 0)
        case let .progressUpdated(positionMs, trySeeGate):
            return handleProgress(state: state, positionMs: positionMs, gate: trySeeGate)
        case let .fail(message):
            return .failed(message: message)
        case .reset:
            return .idle
        }
    }

    private static func handleProgress(
        state: PlaybackPhase,
        positionMs: Int64,
        gate: TrySeeGate?
    ) -> PlaybackPhase {
        guard case let .playing(stream, _) = state else {
            return state
        }
        if let gate, gate.access != .free,
           TrySeeRules.isExceeded(positionMs: positionMs, trySeeSeconds: gate.trySeeSeconds) {
            return .gated(gate)
        }
        return .playing(stream: stream, positionMs: max(0, positionMs))
    }
}
