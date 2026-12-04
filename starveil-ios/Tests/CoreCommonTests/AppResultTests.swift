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
}
