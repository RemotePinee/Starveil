import CoreCommon
import Foundation

/// 统一网络客户端：封装 {code,msg,data} 解包、Cookie 注入、204 上报与 SSE 流。
public final class ApiClient: Sendable {
    private static let defaultTimeoutSeconds: TimeInterval = 15
    private static let apiKeyParam = "apikey"
    private static let keyTimeParam = "keytime"

    private let baseURL: URL
    let session: URLSession
    private let cookieStore: KeychainCookieStore
    private let signature: ApiSignature
    private let decoder: JSONDecoder

    public init(
        baseURL: URL,
        session: URLSession = .shared,
        cookieStore: KeychainCookieStore = KeychainCookieStore(),
        signature: ApiSignature = ApiSignature(secret: "")
    ) {
        self.baseURL = baseURL
        self.session = session
        self.cookieStore = cookieStore
        self.signature = signature
        self.decoder = JSONDecoder()
    }

    public func request<T: Decodable & Sendable>(
        path: String,
        method: String = "GET",
        query: [URLQueryItem] = [],
        body: Data? = nil,
        contentType: String? = nil
    ) async -> AppResult<T> {
        guard var req = await buildRequest(path: path, method: method, query: query, body: body) else {
            return .failure(.unknown(message: "无效请求路径: \(path)"))
        }
        if let contentType {
            req.setValue(contentType, forHTTPHeaderField: "Content-Type")
        }
        do {
            let (data, response) = try await session.data(for: req)
            return await decodeEnvelope(data: data, response: response, requestURL: req.url)
        } catch {
            return .failure(.network(message: error.localizedDescription))
        }
    }

    /// 表单 POST/DELETE 辅助：按 x-www-form-urlencoded 规范编码（显式转义 `+`），防止密码/卡密被解成空格。
    public func sendForm<T: Decodable & Sendable>(
        path: String,
        method: String = "POST",
        fields: [String: String]
    ) async -> AppResult<T> {
        let formData = Self.encodeFormFields(fields)
        return await request(
            path: path,
            method: method,
            body: formData,
            contentType: "application/x-www-form-urlencoded"
        )
    }

    /// 适用于 `{code:200,msg,data:null}` 的表单/DELETE 操作，只校验 code == 200 并保留响应 Cookie。
    public func sendVoid(
        path: String,
        method: String = "POST",
        query: [URLQueryItem] = [],
        fields: [String: String] = [:]
    ) async -> AppResult<Void> {
        let formData = fields.isEmpty ? nil : Self.encodeFormFields(fields)
        guard var req = await buildRequest(path: path, method: method, query: query, body: formData) else {
            return .failure(.unknown(message: "无效请求路径: \(path)"))
        }
        if formData != nil {
            req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        }
        let data: Data
        let response: URLResponse
        do {
            (data, response) = try await session.data(for: req)
        } catch {
            return .failure(.network(message: error.localizedDescription))
        }
        return await decodeVoidStatus(data: data, response: response, requestURL: req.url)
    }

    /// 无响应体的表单上报（`204 No Content` 这类 fire-and-forget 接口）：只回 HTTP 状态码。
    /// 埋点接口成功时 body 为空，走 `sendVoid` 会按 `{code,msg,data}` 解析失败。
    public func sendFormStatus(path: String, fields: [String: String]) async -> AppResult<Int> {
        guard var req = await buildRequest(
            path: path,
            method: "POST",
            query: [],
            body: Self.encodeFormFields(fields)
        ) else {
            return .failure(.unknown(message: "无效请求路径: \(path)"))
        }
        req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        do {
            let (_, response) = try await session.data(for: req)
            guard let http = response as? HTTPURLResponse else {
                return .failure(.network(message: "非 HTTP 响应"))
            }
            if let url = req.url {
                await cookieStore.saveResponseCookies(headers: http.allHeaderFields, url: url)
            }
            return .success(http.statusCode)
        } catch {
            return .failure(.network(message: error.localizedDescription))
        }
    }

    /// 按 `application/x-www-form-urlencoded` 严格编码，额外转义 `+` 避免服务端把 `+` 还原为空格。
    public static func encodeFormFields(_ fields: [String: String]) -> Data {
        var components = URLComponents()
        components.queryItems = fields.map { URLQueryItem(name: $0.key, value: $0.value) }
        let encoded = (components.percentEncodedQuery ?? "").replacingOccurrences(of: "+", with: "%2B")
        return encoded.data(using: .utf8) ?? Data()
    }

    private func decodeVoidStatus(
        data: Data,
        response: URLResponse,
        requestURL: URL?
    ) async -> AppResult<Void> {
        guard let http = response as? HTTPURLResponse else {
            return .failure(.network(message: "非 HTTP 响应"))
        }
        if let requestURL {
            await cookieStore.saveResponseCookies(headers: http.allHeaderFields, url: requestURL)
        }
        guard (200..<300).contains(http.statusCode) else {
            return parseHTTPError(statusCode: http.statusCode, data: data)
        }
        do {
            let status = try decoder.decode(ApiStatusEnvelope.self, from: data)
            return status.code == ApiEnvelope<Int>.successCode
                ? .success(())
                : .failure(.business(code: status.code, message: status.msg ?? "请求失败"))
        } catch {
            return .failure(.serialization(message: error.localizedDescription))
        }
    }

    private func parseHTTPError<T>(statusCode: Int, data: Data) -> AppResult<T> {
        if statusCode != 401, statusCode != 429,
           let envelope = try? decoder.decode(ApiStatusEnvelope.self, from: data),
           let msg = envelope.msg, !msg.isEmpty {
            return .failure(.business(code: envelope.code, message: msg))
        }
        return .failure(.http(statusCode: statusCode, message: "HTTP \(statusCode)"))
    }

    /// 从任意文本响应中嗅探首个可播放媒体地址。
    public static func sniffFirstURL(in text: String) -> String? {
        let pattern = #"https?://[^\s"'<>]+?\.(m3u8|mp4|flv)(\?[^\s"'<>]*)?"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: .caseInsensitive) else {
            return nil
        }
        let range = NSRange(text.startIndex..<text.endIndex, in: text)
        guard let match = regex.firstMatch(in: text, range: range),
              let swiftRange = Range(match.range, in: text) else {
            return nil
        }
        return String(text[swiftRange])
    }
}

extension ApiClient {
    func buildRequest(
        path: String,
        method: String,
        query: [URLQueryItem],
        body: Data?
    ) async -> URLRequest? {
        let cleanPath = path.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        let fullURL = baseURL.appendingPathComponent(ApiPaths.prefix + cleanPath)
        guard var components = URLComponents(url: fullURL, resolvingAgainstBaseURL: false) else {
            return nil
        }
        var items = query
        if shouldSign(components: components, existingItems: items) {
            let signed = signature.sign(method: method, path: components.path)
            items.append(URLQueryItem(name: Self.apiKeyParam, value: signed.apiKey))
            items.append(URLQueryItem(name: Self.keyTimeParam, value: signed.keyTime))
        }
        if !items.isEmpty {
            components.queryItems = items
        }
        guard let finalURL = components.url else {
            return nil
        }
        var request = URLRequest(url: finalURL)
        request.httpMethod = method
        request.httpBody = body
        request.timeoutInterval = Self.defaultTimeoutSeconds
        // 统一由 KeychainCookieStore 注入与回收 Cookie，禁止 URLSession.shared 偷偷缓存/回传旧会话 Cookie。
        request.httpShouldHandleCookies = false
        if let cookie = await cookieStore.cookieHeader(for: finalURL.host) {
            request.setValue(cookie, forHTTPHeaderField: "Cookie")
        }
        return request
    }

    private func shouldSign(components: URLComponents, existingItems: [URLQueryItem]) -> Bool {
        guard components.path.hasPrefix("/" + ApiPaths.prefix) else { return false }
        if let baseHost = baseURL.host, !baseHost.isEmpty {
            guard components.host?.caseInsensitiveCompare(baseHost) == .orderedSame else {
                return false
            }
        }
        return !existingItems.contains { $0.name == Self.apiKeyParam || $0.name == Self.keyTimeParam }
    }

    private func decodeEnvelope<T: Decodable & Sendable>(
        data: Data,
        response: URLResponse,
        requestURL: URL?
    ) async -> AppResult<T> {
        guard let http = response as? HTTPURLResponse else {
            return .failure(.network(message: "非 HTTP 响应"))
        }
        if let requestURL {
            await cookieStore.saveResponseCookies(headers: http.allHeaderFields, url: requestURL)
        }
        guard (200..<300).contains(http.statusCode) else {
            return parseHTTPError(statusCode: http.statusCode, data: data)
        }
        do {
            return try decoder.decode(ApiEnvelope<T>.self, from: data).toAppResult()
        } catch {
            return .failure(.serialization(message: error.localizedDescription))
        }
    }
}
