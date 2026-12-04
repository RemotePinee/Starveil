import CoreCommon
import Foundation

/// 统一后端响应壳 `{code, msg, data}`。
public struct ApiEnvelope<Payload: Decodable & Sendable>: Decodable, Sendable {
    public static var successCode: Int { 200 }

    public let code: Int
    public let msg: String?
    public let data: Payload?

    public func toAppResult() -> AppResult<Payload> {
        guard code == Self.successCode else {
            return .failure(.business(code: code, message: msg ?? "请求失败"))
        }
        guard let data else {
            return .failure(.serialization(message: "响应缺少 data 字段"))
        }
        return .success(data)
    }
}

/// 仅校验 `{code, msg}` 的空载荷响应壳（用于 data 为 null 的写入接口）。
public struct ApiStatusEnvelope: Decodable, Sendable {
    public let code: Int
    public let msg: String?
}
