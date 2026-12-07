import CoreModel
import CoreNetwork
import Foundation

/// 短剧视频地址解析辅助（兼容直链、`needParse` 解析线路与红果 CENC 本地回环实时解密）。
public enum ShortplayStreamResolver {
    public static func resolve(source: PlaySource, rawURL: String) async -> String? {
        let resolved: String?
        if let direct = ParseRules.normalizePlayURL(rawURL), !source.needParse {
            resolved = direct
        } else if source.needParse && !source.parseURL.isEmpty,
                  let encoded = rawURL.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed),
                  let targetURL = URL(string: source.parseURL + encoded) {
            let probe = RestrictedWebProbe()
            let probed: String? = await probe.withSlot(urlString: targetURL.absoluteString) {
                guard let (data, _) = try? await URLSession.shared.data(from: targetURL),
                      let html = String(data: data, encoding: .utf8) else {
                    return nil
                }
                return ApiClient.sniffFirstURL(in: html)
            }
            resolved = probed ?? ParseRules.normalizePlayURL(rawURL)
        } else {
            resolved = ParseRules.normalizePlayURL(rawURL)
        }
        guard let finalURL = resolved else { return nil }
        if let proxied = await HongguoLoopbackProxy.shared.prepareProxyURL(
            relayURL: finalURL,
            hongguoEnabled: source.hongguoEnabled,
            hongguoMatch: source.hongguoMatch
        ) {
            return proxied
        }
        return finalURL
    }
}
