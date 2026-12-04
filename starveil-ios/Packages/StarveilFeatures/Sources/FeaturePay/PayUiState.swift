import CoreModel
import Foundation

/// 支付页不可变状态。
public struct PayUiState: Sendable, Equatable {
    public var plans: [PayPlanItem]
    public var selectedPlanId: Int?
    public var payments: [PaymentOption]
    public var selectedPaymentCode: String?
    public var tips: PayTips
    public var userDetail: UserDetail?
    public var cardCode: String
    public var isLoading: Bool
    public var isSubmitting: Bool
    public var isRedeemingCard: Bool
    public var isCheckingOrder: Bool
    public var pendingOrderCode: String?
    public var orderStatus: OrderStatus?
    public var noticeMessage: String?

    public var selectedPlan: PayPlanItem? {
        plans.first(where: { $0.id == selectedPlanId }) ?? plans.first
    }

    public init(
        plans: [PayPlanItem] = [],
        selectedPlanId: Int? = nil,
        payments: [PaymentOption] = [],
        selectedPaymentCode: String? = nil,
        tips: PayTips = PayTips(),
        userDetail: UserDetail? = nil,
        cardCode: String = "",
        isLoading: Bool = false,
        isSubmitting: Bool = false,
        isRedeemingCard: Bool = false,
        isCheckingOrder: Bool = false,
        pendingOrderCode: String? = nil,
        orderStatus: OrderStatus? = nil,
        noticeMessage: String? = nil
    ) {
        self.plans = plans
        self.selectedPlanId = selectedPlanId
        self.payments = payments
        self.selectedPaymentCode = selectedPaymentCode
        self.tips = tips
        self.userDetail = userDetail
        self.cardCode = cardCode
        self.isLoading = isLoading
        self.isSubmitting = isSubmitting
        self.isRedeemingCard = isRedeemingCard
        self.isCheckingOrder = isCheckingOrder
        self.pendingOrderCode = pendingOrderCode
        self.orderStatus = orderStatus
        self.noticeMessage = noticeMessage
    }
}
