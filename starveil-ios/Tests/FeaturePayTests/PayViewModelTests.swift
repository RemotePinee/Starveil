@testable import CoreCommon
@testable import CoreModel
@testable import CoreNetwork
@testable import FeaturePay
@testable import StarveilAppKit
@testable import StarveilData
import XCTest

private final class FakePayOrderRepository: PayOrderRepository, Sendable {
    let orderCode = "SP20261204001"
    let settledStatus = OrderStatus(
        orderId: 99,
        orderCode: "SP20261204001",
        status: 1,
        priceText: "30.00"
    )

    func createOrder(planId: Int, price: String, payment: String) async -> AppResult<String> {
        .success(orderCode)
    }

    func orderStatus(orderCode: String) async -> AppResult<OrderStatus> {
        .success(settledStatus)
    }

    func buildCashierURL(orderCode: String) -> URL? {
        URL(string: "https://api.example.com/api/v1.user/pay?order_code=\(orderCode)")
    }
}

private final class FailingStatusPayRepository: PayOrderRepository, Sendable {
    func createOrder(planId: Int, price: String, payment: String) async -> AppResult<String> {
        .success("SP20261204002")
    }

    func orderStatus(orderCode: String) async -> AppResult<OrderStatus> {
        .failure(.network(message: "timeout"))
    }

    func buildCashierURL(orderCode: String) -> URL? {
        URL(string: "https://api.example.com/api/v1.user/pay?order_code=\(orderCode)")
    }
}

final class PayViewModelTests: XCTestCase {
    @MainActor
    func testSubmitOrderAndDeepLinkReturnSettlesOrder() async throws {
        let repo = FakePayOrderRepository()
        let viewModel = PayViewModel(repository: repo)

        await viewModel.submitOrder(planId: 1, price: "30.00", payment: "alipay")
        XCTAssertEqual(viewModel.state.pendingOrderCode, "SP20261204001")
        XCTAssertEqual(
            viewModel.activeCashierURL?.absoluteString,
            "https://api.example.com/api/v1.user/pay?order_code=SP20261204001"
        )

        let callback = try XCTUnwrap(URL(string: "starveil://pay/return?order_code=SP20261204001"))
        await viewModel.handleDeepLinkReturn(url: callback)
        XCTAssertNil(viewModel.activeCashierURL)
        XCTAssertNil(viewModel.state.pendingOrderCode)
        XCTAssertEqual(viewModel.state.orderStatus?.isPaid, true)
    }

    func testDeepLinkParserAndAssistantSSE() throws {
        let payURL = try XCTUnwrap(URL(string: "starveil://pay/return?order_code=SP1"))
        XCTAssertEqual(StarveilDeepLink.parse(payURL), .payReturn(orderCode: "SP1"))
        let invalidURL = try XCTUnwrap(URL(string: "https://evil.example.com/pay"))
        XCTAssertNil(StarveilDeepLink.parse(invalidURL))

        let event = AssistantSSEParser.parseLine(#"data: {"type":"delta","text":"推荐短剧"}"#)
        XCTAssertEqual(event?.type, "delta")
        XCTAssertEqual(event?.text, "推荐短剧")
    }

    @MainActor
    func testSettleOrderFailureRetainsPendingOrderCodeForRetry() async {
        let viewModel = PayViewModel(repository: FailingStatusPayRepository())
        await viewModel.settleOrder(orderCode: "SP20261204002")
        XCTAssertEqual(viewModel.state.pendingOrderCode, "SP20261204002")
        XCTAssertNotNil(viewModel.state.noticeMessage)
    }
}
