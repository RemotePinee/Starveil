import Foundation

/// 应用 Deep Link 白名单路由器（仅放行站内显式注册的 starveil:// 路径）。
public enum StarveilDeepLink: Equatable, Sendable {
    case payReturn(orderCode: String?)
    case qrLogin(ticket: String)

    public static func parse(_ url: URL) -> StarveilDeepLink? {
        guard url.scheme?.lowercased() == "starveil" else {
            return nil
        }
        let host = url.host?.lowercased() ?? ""
        let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        if host == "pay" && url.path.lowercased() == "/return" {
            let orderCode = items.first(where: { $0.name == "order_code" })?.value
            return .payReturn(orderCode: orderCode)
        }
        if host == "qrlogin",
           let ticket = items.first(where: { $0.name == "ticket" })?.value,
           !ticket.isEmpty {
            return .qrLogin(ticket: ticket)
        }
        return nil
    }
}
