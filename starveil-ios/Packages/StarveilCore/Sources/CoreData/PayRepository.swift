import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 支付下单与查单仓储契约（对接 POST/GET v1.user/order、GET v1.user/groups、v1.user/buy 等）。
public protocol PayOrderRepository: Sendable {
    func fetchPlans() async -> AppResult<[PayPlanItem]>
    func fetchPayChannels() async -> [PaymentOption]
    func fetchTips() async -> PayTips
    func createOrder(planId: Int, price: String, payment: String) async -> AppResult<String>
    func orderStatus(orderCode: String) async -> AppResult<OrderStatus>
    func redeemCard(code: String) async -> AppResult<CardRedeemResult>
    func redeemPlan(planId: Int) async -> AppResult<String>
    func buildCashierURL(orderCode: String) -> URL?
    func buildCashierURL(orderCode: String, payment: String) -> URL?
}

public extension PayOrderRepository {
    func fetchPlans() async -> AppResult<[PayPlanItem]> { .success([]) }
    func fetchPayChannels() async -> [PaymentOption] { [] }
    func fetchTips() async -> PayTips { PayTips() }
    func redeemCard(code: String) async -> AppResult<CardRedeemResult> {
        .success(CardRedeemResult(message: "兑换成功"))
    }
    func redeemPlan(planId: Int) async -> AppResult<String> { .success("兑换成功") }
    func buildCashierURL(orderCode: String, payment: String) -> URL? {
        buildCashierURL(orderCode: orderCode)
    }
}

public final class LivePayOrderRepository: PayOrderRepository, Sendable {
    private let baseURL: URL
    private let apiClient: ApiClient

    public init(baseURL: URL, apiClient: ApiClient) {
        self.baseURL = baseURL
        self.apiClient = apiClient
    }

    public func fetchPlans() async -> AppResult<[PayPlanItem]> {
        let res: AppResult<MemberGroupCatalogDto> = await apiClient.request(path: ApiPaths.groupScores)
        switch res {
        case let .success(dto): return .success(dto.toPlans())
        case let .failure(error): return .failure(error)
        }
    }

    public func fetchPayChannels() async -> [PaymentOption] {
        let res: AppResult<PayChannelListDto> = await apiClient.request(path: ApiPaths.payChannels)
        return (res.valueOrNil?.list ?? []).map { $0.toDomain() }
    }

    public func fetchTips() async -> PayTips {
        async let payTipRes: AppResult<PayTipDto> = apiClient.request(path: ApiPaths.payTip)
        async let goldTipRes: AppResult<GoldTipDto> = apiClient.request(path: ApiPaths.goldTip)
        let payTip = await payTipRes
        let goldTip = await goldTipRes
        return PayTips(
            payTipURL: payTip.valueOrNil?.url ?? "",
            goldTipMsg: goldTip.valueOrNil?.msg ?? "",
            goldTipInfo: goldTip.valueOrNil?.info ?? ""
        )
    }

    public func redeemCard(code: String) async -> AppResult<CardRedeemResult> {
        let trimmed = code.trimmingCharacters(in: .whitespacesAndNewlines)
        let parts = trimmed.split(whereSeparator: { $0 == "-" || $0 == " " }).map(String.init)
        let cardNo = parts.first ?? trimmed
        let cardPwd = parts.count > 1 ? parts.dropFirst().joined(separator: "-") : ""
        let res: AppResult<BuyCardDto> = await apiClient.sendForm(
            path: ApiPaths.buyCard,
            fields: ["card_no": cardNo, "card_pwd": cardPwd]
        )
        switch res {
        case let .success(dto): return .success(dto.toDomain())
        case let .failure(error): return .failure(error)
        }
    }

    public func redeemPlan(planId: Int) async -> AppResult<String> {
        let res = await apiClient.sendVoid(
            path: ApiPaths.redeemPlan,
            fields: ["plan_id": String(planId)]
        )
        switch res {
        case .success: return .success("积分兑换成功，会员已生效")
        case let .failure(error): return .failure(error)
        }
    }

    public func createOrder(planId: Int, price: String, payment: String) async -> AppResult<String> {
        let result: AppResult<CreateOrderDto> = await apiClient.sendForm(
            path: ApiPaths.order,
            fields: [
                "plan_id": String(planId),
                "price": price,
                "payment": payment
            ]
        )
        switch result {
        case let .success(dto):
            return .success(dto.orderCode)
        case let .failure(error):
            return .failure(error)
        }
    }

    public func orderStatus(orderCode: String) async -> AppResult<OrderStatus> {
        let query = [URLQueryItem(name: "order_code", value: orderCode)]
        let result: AppResult<OrderStatusDto> = await apiClient.request(
            path: ApiPaths.order,
            method: "GET",
            query: query
        )
        switch result {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func buildCashierURL(orderCode: String) -> URL? {
        buildCashierURL(orderCode: orderCode, payment: "")
    }

    public func buildCashierURL(orderCode: String, payment: String) -> URL? {
        let endpoint = baseURL.appendingPathComponent(ApiPaths.prefix + ApiPaths.pay)
        var components = URLComponents(url: endpoint, resolvingAgainstBaseURL: false)
        var items = [URLQueryItem(name: "order_code", value: orderCode)]
        if !payment.isEmpty {
            items.insert(URLQueryItem(name: "payment", value: payment), at: 0)
        }
        components?.queryItems = items
        guard let url = components?.url, ParseHostPolicy.permits(url.absoluteString) else {
            return nil
        }
        return url
    }
}
