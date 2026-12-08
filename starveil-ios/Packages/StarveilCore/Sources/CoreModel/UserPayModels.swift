import Foundation

/// 支付方式配置模型（来自 startup.payments）。
public struct PaymentOption: Sendable, Equatable, Codable, Hashable, Identifiable {
    public var id: String { payment }
    public let payment: String
    public let name: String
    public let status: Int

    public init(payment: String, name: String, status: Int) {
        self.payment = payment
        self.name = name
        self.status = status
    }
}

/// 会员套餐领域模型（来自 v1.user/groups）。
public struct PayPlanItem: Sendable, Equatable, Codable, Identifiable {
    public let id: Int
    public let title: String
    public let period: String
    public let days: Int
    public let priceYuan: Double
    public let pointsPrice: Int

    public var priceText: String {
        if priceYuan.rounded() == priceYuan {
            return String(format: "%.0f", priceYuan)
        }
        return String(format: "%.2f", priceYuan)
    }

    public var perDayPrice: Double {
        days > 0 ? priceYuan / Double(days) : priceYuan
    }

    public var perDayText: String {
        String(format: "¥%.2f/天", perDayPrice)
    }

    public var periodLabel: String {
        if !title.isEmpty { return title }
        switch period.lowercased() {
        case "day": return "日卡"
        case "week": return "周卡"
        case "month": return "月卡"
        case "year": return "年卡"
        default: return "\(days)天会员"
        }
    }

    public init(
        id: Int,
        title: String,
        period: String,
        days: Int,
        priceYuan: Double,
        pointsPrice: Int
    ) {
        self.id = id
        self.title = title
        self.period = period
        self.days = days
        self.priceYuan = priceYuan
        self.pointsPrice = pointsPrice
    }
}

/// 充值与提现提示文案。
public struct PayTips: Sendable, Equatable {
    public let payTipURL: String
    public let goldTipMsg: String
    public let goldTipInfo: String

    public init(payTipURL: String = "", goldTipMsg: String = "", goldTipInfo: String = "") {
        self.payTipURL = payTipURL
        self.goldTipMsg = goldTipMsg
        self.goldTipInfo = goldTipInfo
    }
}

/// 卡密兑换结果。
public struct CardRedeemResult: Sendable, Equatable {
    public let message: String
    public let cardType: String
    public let cardValue: Int
    public let membershipEnd: Int64

    public init(message: String, cardType: String = "", cardValue: Int = 0, membershipEnd: Int64 = 0) {
        self.message = message
        self.cardType = cardType
        self.cardValue = cardValue
        self.membershipEnd = membershipEnd
    }
}

/// 用户详细资料（来自 v1.user/detail）。
public struct UserDetail: Sendable, Equatable, Codable {
    public let userId: Int
    public let userName: String
    public let nickName: String
    public let avatarURL: String
    public let groupId: Int
    public let groupName: String
    public let userLevel: String
    public let points: Int
    public let gold: String
    public let viewSeconds: Int
    public let isVIP: Bool
    public let endTime: Int64
    public let viewCount: String

    public init(
        userId: Int,
        userName: String,
        nickName: String,
        avatarURL: String = "",
        groupId: Int = 0,
        groupName: String = "",
        userLevel: String = "",
        points: Int = 0,
        gold: String = "0",
        viewSeconds: Int = 0,
        isVIP: Bool = false,
        endTime: Int64 = 0,
        viewCount: String = "0"
    ) {
        self.userId = userId
        self.userName = userName
        self.nickName = nickName
        self.avatarURL = avatarURL
        self.groupId = groupId
        self.groupName = groupName
        self.userLevel = userLevel
        self.points = points
        self.gold = gold
        self.viewSeconds = viewSeconds
        self.isVIP = isVIP
        self.endTime = endTime
        self.viewCount = viewCount
    }

    private static let endTimeFormat = Date.VerbatimFormatStyle(
        format: "\(year: .padded(4))-\(month: .twoDigits)-\(day: .twoDigits)",
        timeZone: .current,
        calendar: .current
    )

    public var formattedEndTime: String {
        guard isVIP, endTime > 0 else { return "未开通会员" }
        let date = Date(timeIntervalSince1970: TimeInterval(endTime))
        return "有效期至 \(date.formatted(Self.endTimeFormat))"
    }

    public var formattedViewDuration: String {
        let minutes = viewSeconds / 60
        if minutes >= 60 {
            return "\(minutes / 60)小时"
        }
        return "\(minutes)分钟"
    }
}

/// 签到状态。
public struct SignStatus: Sendable, Equatable {
    public let points: Int
    public let signed: Bool
    public let signPoints: Int

    public init(points: Int, signed: Bool, signPoints: Int) {
        self.points = points
        self.signed = signed
        self.signPoints = signPoints
    }
}

/// 每日任务项。
public struct UserTaskItem: Sendable, Equatable, Identifiable {
    public var id: String { key }
    public let key: String
    public let title: String
    public let points: Int
    public let done: Bool
    public let target: Int
    public let progress: Int
    public let claimed: Bool

    public init(
        key: String,
        title: String,
        points: Int,
        done: Bool,
        target: Int,
        progress: Int,
        claimed: Bool
    ) {
        self.key = key
        self.title = title
        self.points = points
        self.done = done
        self.target = target
        self.progress = progress
        self.claimed = claimed
    }
}

/// 收藏条目。
public struct UserFavoriteItem: Sendable, Equatable, Identifiable {
    public var id: Int { vodId }
    public let vodId: Int
    public let title: String
    public let posterURL: String
    public let createdAt: Int64

    public init(vodId: Int, title: String, posterURL: String, createdAt: Int64) {
        self.vodId = vodId
        self.title = title
        self.posterURL = posterURL
        self.createdAt = createdAt
    }
}

/// 观看历史条目。
public struct UserHistoryItem: Sendable, Equatable, Identifiable {
    public var id: Int { vodId }
    public let vodId: Int
    public let vodName: String
    public let vodPic: String
    public let vodPicSlide: String
    public let typeId: Int
    public let typeName: String
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let progressSec: Int
    public let updatedAt: Int64

    public var progressLabel: String {
        let min = progressSec / 60
        let sec = progressSec % 60
        return String(format: "第%d集 · %02d:%02d", max(1, episodeIndex + 1), min, sec)
    }

    /// 展示用进度估算比例（与安卓 25 分钟名义单集口径一致，仅用于视觉进度条）。
    public var estimatedProgressRatio: Double {
        guard progressSec > 0 else { return 0 }
        return min(max(Double(progressSec) / 1500.0, 0.06), 1.0)
    }

    public init(
        vodId: Int,
        vodName: String,
        vodPic: String,
        typeName: String,
        sourceIndex: Int,
        episodeIndex: Int,
        progressSec: Int,
        updatedAt: Int64,
        vodPicSlide: String = "",
        typeId: Int = 0
    ) {
        self.vodId = vodId
        self.vodName = vodName
        self.vodPic = vodPic
        self.vodPicSlide = vodPicSlide
        self.typeId = typeId
        self.typeName = typeName
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.progressSec = progressSec
        self.updatedAt = updatedAt
    }
}

/// 意见反馈条目。
public struct FeedbackItem: Sendable, Equatable, Identifiable {
    public let id: Int
    public let content: String
    public let nickName: String
    public let avatarURL: String
    public let createdAt: Int64

    public init(id: Int, content: String, nickName: String, avatarURL: String, createdAt: Int64) {
        self.id = id
        self.content = content
        self.nickName = nickName
        self.avatarURL = avatarURL
        self.createdAt = createdAt
    }
}

/// 站内消息条目。
public struct UserMessageItem: Sendable, Equatable, Identifiable {
    public let id: Int
    public let title: String
    public let content: String
    public let isRead: Bool
    public let createdAt: Int64

    public init(id: Int, title: String, content: String, isRead: Bool, createdAt: Int64) {
        self.id = id
        self.title = title
        self.content = content
        self.isRead = isRead
        self.createdAt = createdAt
    }
}
