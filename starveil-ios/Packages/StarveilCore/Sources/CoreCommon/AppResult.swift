import Foundation

/// 统一业务与网络错误模型，严禁向 UI 暴露裸 Error。
public enum AppError: Error, Equatable, Sendable {
    case network(message: String)
    case http(statusCode: Int, message: String)
    case business(code: Int, message: String)
    case serialization(message: String)
    case unknown(message: String)

    /// 后端 401（HTTP 401 或业务码 401）统一判定为未登录/登录过期。
    public var isUnauthorized: Bool {
        switch self {
        case .http(statusCode: 401, _), .business(code: 401, _):
            return true
        default:
            return false
        }
    }

    /// 面向用户的简洁中文提示（避免把 Swift enum 调试串直接吐给界面）。
    public var userMessage: String {
        switch self {
        case .http(statusCode: 401, _), .business(code: 401, _):
            return "请先登录"
        case .http(statusCode: 429, _):
            return "操作太频繁，请稍后再试"
        case let .business(_, message):
            return message.isEmpty ? "请求失败，请稍后再试" : message
        case let .http(statusCode, _):
            return "服务暂时不可用（\(statusCode)）"
        case .network:
            return "网络开小差了，请稍后再试"
        case .serialization:
            return "数据解析异常，请稍后再试"
        case let .unknown(message):
            return message.isEmpty ? "操作失败" : message
        }
    }
}

/// 所有可能失败调用的统一返回壳。
public enum AppResult<Value: Sendable>: Sendable {
    case success(Value)
    case failure(AppError)
}

public extension AppResult {
    /// 获取成功值；失败返回 nil。
    var valueOrNil: Value? {
        guard case let .success(value) = self else {
            return nil
        }
        return value
    }

    /// 获取失败错误；成功返回 nil。
    var errorOrNil: AppError? {
        guard case let .failure(error) = self else {
            return nil
        }
        return error
    }
}
