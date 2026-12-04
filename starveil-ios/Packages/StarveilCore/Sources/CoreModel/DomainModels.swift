import Foundation

/// 影片摘要领域模型。
public struct VodSummary: Sendable, Equatable, Codable, Identifiable {
    public let id: Int
    public let name: String
    public let coverURL: String
    public let backdropURL: String
    public let remarks: String
    public let score: String
    public let year: String
    public let blurb: String

    public init(
        id: Int,
        name: String,
        coverURL: String,
        remarks: String,
        score: String,
        backdropURL: String = "",
        year: String = "",
        blurb: String = ""
    ) {
        self.id = id
        self.name = name
        self.coverURL = coverURL
        self.backdropURL = backdropURL
        self.remarks = remarks
        self.score = score
        self.year = year
        self.blurb = blurb
    }
}

/// 订单状态领域模型。
public struct OrderStatus: Sendable, Equatable, Codable {
    public let orderId: Int
    public let orderCode: String
    public let status: Int
    public let priceText: String

    public var isPaid: Bool { status == 1 }

    public init(orderId: Int, orderCode: String, status: Int, priceText: String) {
        self.orderId = orderId
        self.orderCode = orderCode
        self.status = status
        self.priceText = priceText
    }
}

/// 登录用户领域模型。
public struct AuthUser: Sendable, Equatable, Codable {
    public let userId: Int
    public let userName: String
    public let nickName: String
    public let isVIP: Bool
    public let points: Int

    public init(userId: Int, userName: String, nickName: String, isVIP: Bool, points: Int) {
        self.userId = userId
        self.userName = userName
        self.nickName = nickName
        self.isVIP = isVIP
        self.points = points
    }
}
