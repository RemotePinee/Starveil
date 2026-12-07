import CoreModel
import Foundation
import StarveilData

/// 支付状态协调器：加载套餐与支付渠道 -> 下单 -> ASWebAuthenticationSession -> 自动回跳/回前台核验终态。
@MainActor
public final class PayViewModel: ObservableObject {
    public static let payReturnNotification = Notification.Name("com.starveil.ios.payReturn")

    @Published public private(set) var state = PayUiState()
    @Published public var activeCashierURL: URL?
    @Published public var needsLogin = false

    private let repository: PayOrderRepository
    private let userRepository: UserCenterRepository?
    private let configuredPayments: [PaymentOption]
    private var initialOrderCode: String?

    public init(
        repository: PayOrderRepository,
        userRepository: UserCenterRepository? = nil,
        payments: [PaymentOption] = [],
        initialOrderCode: String? = nil
    ) {
        self.repository = repository
        self.userRepository = userRepository
        self.configuredPayments = payments
        self.initialOrderCode = initialOrderCode
        if !payments.isEmpty {
            self.state = PayUiState(
                payments: payments,
                selectedPaymentCode: payments.first?.payment
            )
        }
    }

    public func loadInitial() async {
        mutate { $0.isLoading = true }
        async let plansRes = repository.fetchPlans()
        async let channelsRes = repository.fetchPayChannels()
        async let tipsRes = repository.fetchTips()
        async let userRes = userRepository?.fetchDetail()

        let resolvedPlansRes = await plansRes
        let plans = resolvedPlansRes.valueOrNil ?? state.plans
        let fetchedChannels = await channelsRes
        let resolvedPayments = configuredPayments.isEmpty ? fetchedChannels : configuredPayments
        let tips = await tipsRes
        let detail = await userRes
        let userDetail = detail?.valueOrNil ?? state.userDetail

        mutate { next in
            next.plans = plans
            next.selectedPlanId = next.selectedPlanId ?? plans.first?.id
            if !resolvedPayments.isEmpty {
                next.payments = resolvedPayments
                next.selectedPaymentCode = next.selectedPaymentCode ?? resolvedPayments.first?.payment
            }
            next.tips = tips
            next.userDetail = userDetail
            if case let .failure(error) = resolvedPlansRes, plans.isEmpty {
                next.noticeMessage = "套餐加载失败：\(error.userMessage)"
            }
            next.isLoading = false
        }
        if let pending = initialOrderCode, !pending.isEmpty {
            initialOrderCode = nil
            await settleOrder(orderCode: pending)
        }
    }

    public func selectPlan(_ planId: Int) {
        mutate { $0.selectedPlanId = planId }
    }

    public func selectPayment(_ code: String) {
        mutate { $0.selectedPaymentCode = code }
    }

    public func updateCardCode(_ value: String) {
        mutate { $0.cardCode = value }
    }

    public func submitSelected() async {
        guard let plan = state.selectedPlan else {
            mutate { $0.noticeMessage = "暂无可购买的套餐" }
            return
        }
        guard let payment = state.selectedPaymentCode, !payment.isEmpty else {
            mutate { $0.noticeMessage = "暂无可用支付渠道，请使用下方卡密兑换" }
            return
        }
        await submitOrder(planId: plan.id, price: plan.priceText, payment: payment)
    }

    public func submitOrder(planId: Int, price: String, payment: String) async {
        mutate {
            $0.isSubmitting = true
            $0.noticeMessage = nil
        }
        switch await repository.createOrder(planId: planId, price: price, payment: payment) {
        case let .success(orderCode):
            guard let cashierURL = repository.buildCashierURL(orderCode: orderCode, payment: payment) else {
                mutate {
                    $0.isSubmitting = false
                    $0.noticeMessage = "收银台地址校验失败"
                }
                return
            }
            mutate {
                $0.isSubmitting = false
                $0.pendingOrderCode = orderCode
                $0.noticeMessage = "请在浏览器中完成支付"
            }
            activeCashierURL = cashierURL
        case let .failure(error):
            if error.isUnauthorized { needsLogin = true }
            mutate {
                $0.isSubmitting = false
                $0.noticeMessage = error.isUnauthorized ? "请先登录后再开通会员" : error.userMessage
            }
        }
    }

    public func redeemCard() async {
        let trimmed = state.cardCode.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else {
            mutate { $0.noticeMessage = "请输入卡密" }
            return
        }
        mutate {
            $0.isRedeemingCard = true
            $0.noticeMessage = nil
        }
        switch await repository.redeemCard(code: trimmed) {
        case let .success(result):
            let refreshed = await userRepository?.fetchDetail().valueOrNil
            mutate {
                if let refreshed { $0.userDetail = refreshed }
                $0.cardCode = ""
                $0.isRedeemingCard = false
                $0.noticeMessage = result.message
            }
        case let .failure(error):
            if error.isUnauthorized { needsLogin = true }
            mutate {
                $0.isRedeemingCard = false
                $0.noticeMessage = error.isUnauthorized ? "请先登录后再兑换卡密" : error.userMessage
            }
        }
    }

    public func redeemSelectedWithPoints() async {
        guard let plan = state.selectedPlan, plan.pointsPrice > 0 else { return }
        mutate {
            $0.isSubmitting = true
            $0.noticeMessage = nil
        }
        switch await repository.redeemPlan(planId: plan.id) {
        case let .success(msg):
            let refreshed = await userRepository?.fetchDetail().valueOrNil
            mutate {
                if let refreshed { $0.userDetail = refreshed }
                $0.isSubmitting = false
                $0.noticeMessage = msg
            }
        case let .failure(error):
            if error.isUnauthorized { needsLogin = true }
            mutate {
                $0.isSubmitting = false
                $0.noticeMessage = error.isUnauthorized ? "请先登录后再使用积分兑换" : error.userMessage
            }
        }
    }

    private func mutate(_ block: (inout PayUiState) -> Void) {
        var next = state
        block(&next)
        state = next
    }
}

public extension PayViewModel {
    func handleDeepLinkReturn(url: URL) async {
        activeCashierURL = nil
        let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        let code = items.first(where: { $0.name == "order_code" })?.value ?? state.pendingOrderCode
        if let code, !code.isEmpty {
            await settleOrder(orderCode: code)
        }
    }

    func checkPendingOrderIfNeeded() async {
        guard let code = state.pendingOrderCode, !state.isCheckingOrder else {
            return
        }
        await settleOrder(orderCode: code)
    }

    func settleOrder(orderCode: String) async {
        mutate {
            $0.isCheckingOrder = true
            $0.pendingOrderCode = orderCode
        }
        switch await repository.orderStatus(orderCode: orderCode) {
        case let .success(order):
            let msg = order.isPaid ? "支付成功，会员已生效" : "订单待支付，请稍后刷新"
            let refreshed = order.isPaid ? await userRepository?.fetchDetail().valueOrNil : nil
            mutate {
                if let refreshed { $0.userDetail = refreshed }
                $0.isCheckingOrder = false
                $0.pendingOrderCode = order.isPaid ? nil : orderCode
                $0.orderStatus = order
                $0.noticeMessage = msg
            }
        case let .failure(error):
            mutate {
                $0.isCheckingOrder = false
                $0.pendingOrderCode = orderCode
                $0.noticeMessage = "查单失败：\(error.userMessage)"
            }
        }
    }
}
