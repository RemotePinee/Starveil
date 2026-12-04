import Foundation

/// 日志脱敏器：遮蔽 Cookie、user_check、Authorization 与 spade_a 敏感凭据。
public enum LogRedactor {
    private static let sensitiveKeys = ["user_check", "spade_a", "token", "authorization", "cookie"]

    /// 对文本中的敏感键值对做掩码替换。
    public static func redact(_ raw: String) -> String {
        var result = raw
        for key in sensitiveKeys {
            let pattern = "(?i)(\(key)\\s*[=:]\\s*)([^\\s;,&\"]+)"
            if let regex = try? NSRegularExpression(pattern: pattern) {
                let range = NSRange(result.startIndex..<result.endIndex, in: result)
                result = regex.stringByReplacingMatches(
                    in: result,
                    range: range,
                    withTemplate: "$1***"
                )
            }
        }
        return result
    }
}
