import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if canImport(AuthenticationServices) && os(iOS)
import AuthenticationServices
#endif

/// JellyGo `PaywallView` 1:1 复刻：#08070A 纯暗画布 + 金色光晕皇冠头 + 玻璃套餐卡 + 底部毛玻璃主色光晕购买栏。
public struct PayScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @Environment(\.scenePhase) private var scenePhase
    @StateObject private var viewModel: PayViewModel

    public init(viewModel: PayViewModel? = nil) {
        if let viewModel {
            _viewModel = StateObject(wrappedValue: viewModel)
        } else {
            _viewModel = StateObject(wrappedValue: PayViewModel(repository: EmptyPayOrderRepository()))
        }
    }

    public var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 24) {
                PayMembershipHero(userDetail: viewModel.state.userDetail)
                noticeBanner
                PayPlanSection(
                    plans: viewModel.state.plans,
                    selectedPlanId: viewModel.state.selectedPlanId,
                    onSelect: { viewModel.selectPlan($0) },
                    onRedeemPoints: { Task { await viewModel.redeemSelectedWithPoints() } }
                )
                PayPaymentSection(
                    payments: viewModel.state.payments,
                    selectedCode: viewModel.state.selectedPaymentCode,
                    onSelect: { viewModel.selectPayment($0) }
                )
                PayCardRedeemSection(
                    cardCode: Binding(
                        get: { viewModel.state.cardCode },
                        set: { viewModel.updateCardCode($0) }
                    ),
                    isRedeeming: viewModel.state.isRedeemingCard,
                    onRedeem: { Task { await viewModel.redeemCard() } }
                )
            }
            .padding(.horizontal, 20)
            .padding(.top, 16)
            .padding(.bottom, 32)
        }
        .starveilHeaderScrollTracking()
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom) { bottomFooter }
        .background(theme.background.ignoresSafeArea())
        .starveilPageHeader("会员中心")
        .task { await viewModel.loadInitial() }
        .onReceive(NotificationCenter.default.publisher(for: PayViewModel.payReturnNotification)) { note in
            let code = note.userInfo?["order_code"] as? String
            Task {
                if let code, !code.isEmpty {
                    await viewModel.settleOrder(orderCode: code)
                } else {
                    await viewModel.checkPendingOrderIfNeeded()
                }
            }
        }
        .onChange(of: scenePhase) { phase in
            if phase == .active {
                Task { await viewModel.checkPendingOrderIfNeeded() }
            }
        }
        .onChange(of: viewModel.activeCashierURL) { url in
            if let url { launchCashier(url: url) }
        }
        .onChange(of: viewModel.needsLogin) { need in
            if need {
                viewModel.needsLogin = false
                loginPrompt.show(.general) {
                    Task { await viewModel.loadInitial() }
                }
            }
        }
    }

    @ViewBuilder
    private var noticeBanner: some View {
        if let notice = viewModel.state.noticeMessage, !notice.isEmpty {
            HStack {
                Text(notice)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImage)
                Spacer()
                if let pending = viewModel.state.pendingOrderCode {
                    Button("查单") {
                        Task { await viewModel.settleOrder(orderCode: pending) }
                    }
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.brandGold)
                }
            }
            .padding(DesignSpacingToken.md)
            .starveilGlassCard(cornerRadius: 16)
        }
    }

    private var bottomFooter: some View {
        VStack(spacing: 10) {
            HStack {
                Text(viewModel.state.selectedPlan?.periodLabel ?? "会员套餐")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImageSubtle)
                Spacer()
                Text(viewModel.state.selectedPlan.map { "¥\($0.priceText)" } ?? "¥--")
                    .font(.headline.weight(.bold))
                    .foregroundStyle(theme.onImage)
            }

            Button {
                Task { await viewModel.submitSelected() }
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: "crown.fill")
                        .font(.subheadline.weight(.bold))
                    Text(viewModel.state.isSubmitting ? "正在创建订单…" : "立即开通会员")
                        .font(.body.weight(.bold))
                }
                .foregroundStyle(theme.ctaForeground)
                .frame(maxWidth: .infinity)
                .frame(height: 52)
                .background(theme.goldGradient, in: Capsule())
                .shadow(color: theme.brandGold.opacity(0.35), radius: 14, y: 6)
            }
            .buttonStyle(.plain)
            .disabled(viewModel.state.isSubmitting)
        }
        .padding(.horizontal, 20)
        .padding(.top, 12)
        .padding(.bottom, 12)
        .background(.regularMaterial)
        .overlay(alignment: .top) { Divider().overlay(theme.divider) }
    }

    private func launchCashier(url: URL) {
        #if canImport(AuthenticationServices) && os(iOS)
        PayWebAuthPresenter.shared.activeSession?.cancel()
        let session = ASWebAuthenticationSession(url: url, callbackURLScheme: "starveil") { callbackURL, _ in
            Task { @MainActor in
                PayWebAuthPresenter.shared.activeSession = nil
                viewModel.activeCashierURL = nil
                if let callbackURL {
                    await viewModel.handleDeepLinkReturn(url: callbackURL)
                } else {
                    await viewModel.checkPendingOrderIfNeeded()
                }
            }
        }
        session.presentationContextProvider = PayWebAuthPresenter.shared
        session.prefersEphemeralWebBrowserSession = true
        PayWebAuthPresenter.shared.activeSession = session
        session.start()
        #endif
    }
}

#if canImport(AuthenticationServices) && os(iOS)
@MainActor
private final class PayWebAuthPresenter: NSObject, ASWebAuthenticationPresentationContextProviding {
    static let shared = PayWebAuthPresenter()
    var activeSession: ASWebAuthenticationSession?
    func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap { $0.windows }
            .first(where: { $0.isKeyWindow }) ?? ASPresentationAnchor()
    }
}
#endif

private final class EmptyPayOrderRepository: PayOrderRepository, Sendable {
    func createOrder(planId: Int, price: String, payment: String) async -> AppResult<String> {
        .failure(.unknown(message: "未初始化支付仓储"))
    }
    func orderStatus(orderCode: String) async -> AppResult<OrderStatus> {
        .failure(.unknown(message: "未初始化支付仓储"))
    }
    func buildCashierURL(orderCode: String) -> URL? { nil }
}
