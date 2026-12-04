import Foundation

/// 统一业务与网络错误模型，严禁向 UI 暴露裸 Error。
public enum AppError: Error, Equatable, Sendable {
    case network(message: String)
    case http(statusCode: Int, message: String)
    case business(code: Int, message: String)
    case serialization(message: String)
    case unknown(message: String)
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
