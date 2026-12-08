import CoreCommon
import CoreNetwork
@testable import StarveilData
import XCTest

/// 线上契约：`POST /api/v1.client/event`，表单字段、204 空 body、429/5xx 重试、其余 4xx 丢弃。
/// 用 `URLProtocol` 拦住真实网络，断言的是客户端发出去的请求本身。
final class ClientEventTransportTests: XCTestCase {
    private final class StubRegistry: @unchecked Sendable {
        static let shared = StubRegistry()

        private let lock = NSLock()
        private var status = 204
        private var failure: Error?
        private var requests: [URLRequest] = []

        func reset(status: Int, failure: Error? = nil) {
            lock.lock()
            defer { lock.unlock() }
            self.status = status
            self.failure = failure
            requests = []
        }

        func respond(to request: URLRequest, client: URLProtocolClient?, instance: URLProtocol) {
            lock.lock()
            requests.append(request)
            let status = self.status
            let failure = self.failure
            lock.unlock()

            if let failure {
                client?.urlProtocol(instance, didFailWithError: failure)
                return
            }
            guard let url = request.url,
                  let response = HTTPURLResponse(
                      url: url,
                      statusCode: status,
                      httpVersion: nil,
                      headerFields: nil
                  ) else { return }
            client?.urlProtocol(instance, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(instance, didLoad: Data())
            client?.urlProtocolDidFinishLoading(instance)
        }

        func capturedRequests() -> [URLRequest] {
            lock.lock()
            defer { lock.unlock() }
            return requests
        }
    }

    private class StubURLProtocol: URLProtocol {
        override class func canInit(with request: URLRequest) -> Bool { true }
        override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

        override func startLoading() {
            StubRegistry.shared.respond(to: request, client: client, instance: self)
        }

        override func stopLoading() {}
    }

    private func makeTransport() -> ApiClientEventTransport {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [StubURLProtocol.self]
        let client = ApiClient(
            baseURL: URL(string: "https://example.com")!,
            session: URLSession(configuration: config)
        )
        return ApiClientEventTransport(apiClient: client)
    }

    private func fields() -> [String: String] {
        [
            "event": "vod_card_click",
            "vod_id": "952",
            "target": "detail",
            "position": "assistant:2",
            "platform": "ios"
        ]
    }

    /// URLSession 会把表单 body 转成 stream，读出来才能断言字段。
    private func bodyString(of request: URLRequest) -> String {
        if let body = request.httpBody {
            return String(bytes: body, encoding: .utf8) ?? ""
        }
        guard let stream = request.httpBodyStream else { return "" }
        stream.open()
        defer { stream.close() }
        var data = Data()
        let bufferSize = 1024
        var buffer = [UInt8](repeating: 0, count: bufferSize)
        while stream.hasBytesAvailable {
            let read = stream.read(&buffer, maxLength: bufferSize)
            if read <= 0 { break }
            data.append(buffer, count: read)
        }
        return String(bytes: data, encoding: .utf8) ?? ""
    }

    func testPostsFormToClientEventAndTreats204AsDelivered() async {
        StubRegistry.shared.reset(status: 204)
        let outcome = await makeTransport().deliver(fields())
        XCTAssertEqual(outcome, .delivered)

        let request = StubRegistry.shared.capturedRequests().first
        XCTAssertEqual(request?.httpMethod, "POST")
        XCTAssertEqual(request?.url?.path, "/api/v1.client/event")
        XCTAssertEqual(request?.value(forHTTPHeaderField: "Content-Type"), "application/x-www-form-urlencoded")

        let empty = URLRequest(url: URL(string: "https://example.com")!)
        let body = bodyString(of: request ?? empty)
        // 按表单解析回来断言：服务端读到的值必须与入参逐字段一致。
        let form = Dictionary(
            uniqueKeysWithValues: (URLComponents(string: "?" + body)?.queryItems ?? [])
                .map { ($0.name, $0.value ?? "") }
        )
        XCTAssertEqual(form["event"], "vod_card_click")
        XCTAssertEqual(form["vod_id"], "952")
        XCTAssertEqual(form["target"], "detail")
        XCTAssertEqual(form["position"], "assistant:2")
        XCTAssertEqual(form["platform"], "ios")
    }

    func testRetriesOn429AndServerErrors() async {
        StubRegistry.shared.reset(status: 429)
        let throttled = await makeTransport().deliver(fields())
        XCTAssertEqual(throttled, .retry, "429 应留队下次再发")

        StubRegistry.shared.reset(status: 503)
        let outage = await makeTransport().deliver(fields())
        XCTAssertEqual(outage, .retry, "5xx 应留队下次再发")
    }

    func testDropsOnClientErrorsAndDropsPoisonEvents() async {
        StubRegistry.shared.reset(status: 400)
        let bad = await makeTransport().deliver(fields())
        XCTAssertEqual(bad, .drop, "其余 4xx 说明这条事件非法，丢弃避免毒丸")
    }

    func testRetriesOnNetworkFailure() async {
        StubRegistry.shared.reset(status: 0, failure: URLError(.notConnectedToInternet))
        let offline = await makeTransport().deliver(fields())
        XCTAssertEqual(offline, .retry, "断网应留队下次再发")
    }
}
