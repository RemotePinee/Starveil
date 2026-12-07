@testable import CoreCommon
import XCTest

final class AppResultTests: XCTestCase {
    func testSuccessReturnsValueAndNilError() {
        let result: AppResult<Int> = .success(200)
        XCTAssertEqual(result.valueOrNil, 200)
        XCTAssertNil(result.errorOrNil)
    }

    func testFailureReturnsErrorAndNilValue() {
        let error = AppError.business(code: 401, message: "unauthorized")
        let result: AppResult<Int> = .failure(error)
        XCTAssertNil(result.valueOrNil)
        XCTAssertEqual(result.errorOrNil, error)
    }

    func testAppErrorUnauthorizedAndUserMessages() {
        XCTAssertTrue(AppError.http(statusCode: 401, message: "HTTP 401").isUnauthorized)
        XCTAssertTrue(AppError.business(code: 401, message: "未登录").isUnauthorized)
        XCTAssertFalse(AppError.http(statusCode: 500, message: "HTTP 500").isUnauthorized)
        XCTAssertFalse(AppError.network(message: "offline").isUnauthorized)

        XCTAssertEqual(AppError.http(statusCode: 401, message: "raw").userMessage, "请先登录")
        XCTAssertEqual(AppError.http(statusCode: 429, message: "raw").userMessage, "操作太频繁，请稍后再试")
        XCTAssertEqual(AppError.http(statusCode: 503, message: "raw").userMessage, "服务暂时不可用（503）")
        XCTAssertEqual(AppError.business(code: 1001, message: "卡密无效").userMessage, "卡密无效")
        XCTAssertEqual(AppError.serialization(message: "decode").userMessage, "数据解析异常，请稍后再试")
    }
}
