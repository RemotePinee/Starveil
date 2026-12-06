import Foundation

/// 付费墙拦截状态。
public enum TrySeeAccess: Sendable, Equatable {
    case free
    case needVIP
    case needPay
}

/// 付费墙判定结果。
public struct TrySeeGate: Sendable, Equatable {
    public let access: TrySeeAccess
    public let trySeeSeconds: Int
    public let canUpgrade: Bool
    public let canRedeemPoints: Bool
    public let canWatchAd: Bool
    public let pointsPrice: Int

    public init(
        access: TrySeeAccess,
        trySeeSeconds: Int,
        canUpgrade: Bool? = nil,
        canRedeemPoints: Bool? = nil,
        canWatchAd: Bool = false,
        pointsPrice: Int = 0
    ) {
        self.access = access
        self.trySeeSeconds = trySeeSeconds
        self.canUpgrade = canUpgrade ?? (access == .needVIP)
        self.canRedeemPoints = canRedeemPoints ?? (access == .needPay)
        self.canWatchAd = canWatchAd
        self.pointsPrice = pointsPrice
    }
}

/// 单集积分买断解锁结果（来自 `POST v1.shortPlay/unlock`）。
public struct EpisodeUnlockResult: Sendable, Equatable {
    public let unlocked: Bool
    public let pointsBalance: Int
    public let pointsPrice: Int

    public init(unlocked: Bool, pointsBalance: Int = 0, pointsPrice: Int = 0) {
        self.unlocked = unlocked
        self.pointsBalance = pointsBalance
        self.pointsPrice = pointsPrice
    }
}

/// 直投激励视频会话（来自 `POST v1.ad/session`）。
public struct AdRewardSession: Sendable, Equatable {
    public let token: String
    public let seconds: Int
    public let videoURL: String

    public init(token: String, seconds: Int, videoURL: String) {
        self.token = token
        self.seconds = seconds
        self.videoURL = videoURL
    }
}

/// 付费墙统一文案。
public enum TrySeeCopy {
    public static let title = "需要解锁"
    public static let hint = "开通会员、积分兑换或看广告解锁后可看全集"
}

/// 试看与付费墙闸门规则。
public enum TrySeeRules {
    public static let statusFree = 0
    public static let statusNeedVIP = 1
    public static let statusNeedPay = 2
    private static let millisPerSecond: Int64 = 1_000

    public static func access(status: Int) -> TrySeeAccess {
        switch status {
        case statusFree:
            return .free
        case statusNeedVIP:
            return .needVIP
        case statusNeedPay:
            return .needPay
        default:
            return .free
        }
    }

    /// 播放进度（毫秒）是否已超过允许试看时长（秒）；<= 0 表示无试看窗口。
    public static func isExceeded(positionMs: Int64, trySeeSeconds: Int) -> Bool {
        trySeeSeconds <= 0 || positionMs > Int64(trySeeSeconds) * millisPerSecond
    }
}
