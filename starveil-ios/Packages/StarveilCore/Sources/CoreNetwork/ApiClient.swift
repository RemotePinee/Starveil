import CoreCommon
import Foundation

/// 统一网络客户端：封装 {code,msg,data} 解包、Cookie 注入、204 上报与 SSE 流。
public final class ApiClient: Sendable {
    private let baseURL: URL
    let session: URLSession
    private let cookieStore: KeychainCookieStore
    private let decoder: JSONDecoder

    public init(
        baseURL: URL,
        session: URLSession = .shared,
        cookieStore: KeychainCookieStore = KeychainCookieStore()
    ) {
        self.baseURL = baseURL
        self.session = session
        self.cookieStore = cookieStore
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

    /// 表单 POST/DELETE 辅助：自动 URL 编码字段并设置 application/x-www-form-urlencoded。
    public func sendForm<T: Decodable & Sendable>(
        path: String,
        method: String = "POST",
        fields: [String: String]
    ) async -> AppResult<T> {
        var components = URLComponents()
        components.queryItems = fields.map { URLQueryItem(name: $0.key, value: $0.value) }
        let formData = components.percentEncodedQuery?.data(using: .utf8) ?? Data()
        return await request(
            path: path,
            method: method,
            body: formData,
            contentType: "application/x-www-form-urlencoded"
        )
    }

    /// 适用于 `{code:200,msg,data:null}` 的表单/DELETE 操作，只校验 code == 200。
    public func sendVoid(
        path: String,
        method: String = "POST",
        query: [URLQueryItem] = [],
        fields: [String: String] = [:]
    ) async -> AppResult<Void> {
        var formData: Data?
        if !fields.isEmpty {
            var components = URLComponents()
            components.queryItems = fields.map { URLQueryItem(name: $0.key, value: $0.value) }
            formData = components.percentEncodedQuery?.data(using: .utf8)
        }
        guard var req = await buildRequest(path: path, method: method, query: query, body: formData) else {
            return .failure(.unknown(message: "无效请求路径: \(path)"))
        }
        if formData != nil {
            req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        }
        do {
            let (data, response) = try await session.data(for: req)
            guard let http = response as? HTTPURLResponse, (200..<300).contains(http.statusCode) else {
                let code = (response as? HTTPURLResponse)?.statusCode ?? 0
                if code != 401, code != 429,
                   let envelope = try? decoder.decode(ApiStatusEnvelope.self, from: data),
                   let msg = envelope.msg, !msg.isEmpty {
                    return .failure(.business(code: envelope.code, message: msg))
                }
                return .failure(.http(statusCode: code, message: "HTTP \(code)"))
            }
            let status = try decoder.decode(ApiStatusEnvelope.self, from: data)
            return status.code == ApiEnvelope<Int>.successCode
                ? .success(())
                : .failure(.business(code: status.code, message: status.msg ?? "请求失败"))
        } catch {
            return .failure(.network(message: error.localizedDescription))
        }
    }

    /// 兼容 v1.client/event（成功返回 HTTP 204 空响应体）。
    public func sendNoContent(path: String, formBody: Data) async -> AppResult<Void> {
        guard var req = await buildRequest(path: path, method: "POST", query: [], body: formBody) else {
            return .failure(.unknown(message: "无效请求路径: \(path)"))
        }
        req.setValue("application/x-www-form-urlencoded", forHTTPHeaderField: "Content-Type")
        do {
            let (_, response) = try await session.data(for: req)
            guard let http = response as? HTTPURLResponse else {
                return .failure(.network(message: "非 HTTP 响应"))
            }
            return (200..<300).contains(http.statusCode)
                ? .success(())
                : .failure(.http(statusCode: http.statusCode, message: "HTTP \(http.statusCode)"))
        } catch {
            return .failure(.network(message: error.localizedDescription))
        }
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
        if !query.isEmpty {
            components.queryItems = query
        }
        guard let finalURL = components.url else {
            return nil
        }
        var request = URLRequest(url: finalURL)
        request.httpMethod = method
        request.httpBody = body
        // 统一由 KeychainCookieStore 注入与回收 Cookie，禁止 URLSession.shared 偷偷缓存/回传旧会话 Cookie。
        request.httpShouldHandleCookies = false
        if let cookie = await cookieStore.cookieHeader(for: finalURL.host) {
            request.setValue(cookie, forHTTPHeaderField: "Cookie")
        }
        return request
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
            if http.statusCode != 401, http.statusCode != 429,
               let envelope = try? decoder.decode(ApiStatusEnvelope.self, from: data),
               let msg = envelope.msg, !msg.isEmpty {
                return .failure(.business(code: envelope.code, message: msg))
            }
            return .failure(.http(statusCode: http.statusCode, message: "HTTP \(http.statusCode)"))
        }
        do {
            return try decoder.decode(ApiEnvelope<T>.self, from: data).toAppResult()
        } catch {
            return .failure(.serialization(message: error.localizedDescription))
        }
    }
}
