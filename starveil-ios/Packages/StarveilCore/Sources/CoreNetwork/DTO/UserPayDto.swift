import CoreModel
import Foundation

/// 下单响应 DTO（POST v1.user/order，仅含 order_code，不含 order_status）。
public struct CreateOrderDto: Decodable, Sendable {
    public let userId: Int
    public let orderCode: String
    public let orderPrice: String

    private enum CodingKeys: String, CodingKey {
        case userId = "user_id"
        case orderCode = "order_code"
        case orderPrice = "order_price"
    }
}

/// 订单状态 DTO（GET v1.user/order?order_code=）。
public struct OrderStatusDto: Decodable, Sendable {
    public let orderId: Int
    public let orderStatus: Int
    public let orderCode: String
    public let orderPrice: String

    private enum CodingKeys: String, CodingKey {
        case orderId = "order_id"
        case orderStatus = "order_status"
        case orderCode = "order_code"
        case orderPrice = "order_price"
    }

    public func toDomain() -> OrderStatus {
        OrderStatus(
            orderId: orderId,
            orderCode: orderCode,
            status: orderStatus,
            priceText: orderPrice
        )
    }
}

/// 易支付跳转响应 DTO。
public struct PayRedirectDto: Decodable, Sendable {
    public let status: Int
    public let location: String
}

/// 登录用户 DTO。
public struct AuthUserDto: Decodable, Sendable {
    public let userId: Int
    public let userName: String
    public let userNickName: String?
    public let isVip: Bool?
    public let points: Int?

    private enum CodingKeys: String, CodingKey {
        case userId = "user_id"
        case userName = "user_name"
        case userNickName = "user_nick_name"
        case isVip = "is_vip"
        case points
    }

    public func toDomain() -> AuthUser {
        AuthUser(
            userId: userId,
            userName: userName,
            nickName: userNickName ?? userName,
            isVIP: isVip ?? false,
            points: points ?? 0
        )
    }
}

/// 会员组目录 DTO（GET v1.user/groups，list 为字典，固定读 "3"）。
public struct MemberGroupCatalogDto: Decodable, Sendable {
    public let list: [String: MemberGroupDto]?

    public func toPlans() -> [PayPlanItem] {
        let group = list?["3"] ?? list?.values.first(where: { !($0.plans ?? []).isEmpty })
        return (group?.plans ?? []).compactMap { $0.toDomain() }
    }
}

/// 会员组 DTO。
public struct MemberGroupDto: Decodable, Sendable {
    public let groupId: Int?
    public let groupName: String?
    public let plans: [MemberPlanDto]?

    private enum CodingKeys: String, CodingKey {
        case groupId = "group_id"
        case groupName = "group_name"
        case plans
    }
}

/// 会员套餐 DTO。
public struct MemberPlanDto: Decodable, Sendable {
    public let planId: Int
    public let title: String?
    public let period: String?
    public let days: Int?
    public let priceYuan: Double?
    public let pointsPrice: Int?

    private enum CodingKeys: String, CodingKey {
        case planId = "plan_id"
        case title
        case period
        case days
        case priceYuan = "price_yuan"
        case pointsPrice = "points_price"
    }

    public func toDomain() -> PayPlanItem? {
        let yuan = priceYuan ?? 0
        let pts = pointsPrice ?? 0
        guard planId > 0, yuan > 0 || pts > 0 else { return nil }
        return PayPlanItem(
            id: planId,
            title: title ?? "",
            period: period ?? "",
            days: days ?? 0,
            priceYuan: yuan,
            pointsPrice: pts
        )
    }
}

/// 支付渠道列表 DTO（GET v1.user/payChannels）。
public struct PayChannelListDto: Decodable, Sendable {
    public let list: [PayChannelItemDto]?
}

public struct PayChannelItemDto: Decodable, Sendable {
    public let code: String
    public let name: String?

    public func toDomain() -> PaymentOption {
        PaymentOption(payment: code, name: (name?.isEmpty == false ? name : nil) ?? code, status: 1)
    }
}

/// 充值提示 DTO（GET v1.user/payTip）。
public struct PayTipDto: Decodable, Sendable {
    public let url: String?
}

/// 金币提示 DTO（GET v1.user/goldTip）。
public struct GoldTipDto: Decodable, Sendable {
    public let msg: String?
    public let info: String?
}

/// 卡密兑换结果 DTO（POST v1.user/buy）。
public struct BuyCardDto: Decodable, Sendable {
    public let msg: String?
    public let cardType: String?
    public let cardValue: Int?
    public let membershipEnd: Int64?

    private enum CodingKeys: String, CodingKey {
        case msg
        case cardType = "card_type"
        case cardValue = "card_value"
        case membershipEnd = "membership_end"
    }

    public func toDomain() -> CardRedeemResult {
        CardRedeemResult(
            message: msg ?? "兑换成功",
            cardType: cardType ?? "",
            cardValue: cardValue ?? 0,
            membershipEnd: membershipEnd ?? 0
        )
    }
}
