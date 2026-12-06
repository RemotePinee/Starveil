import Foundation

/// 红果中转地址解析与命中判定（1:1 对齐安卓 `HongguoRelay` + `HongguoConfig`）。
public enum HongguoRelay {
    /// 匹配 `/<前缀>/<series_id>/<episode>.mp4`（前缀不写死，支持 hongguo / hema 等任意部署名）。
    public static func parse(_ rawURL: String?) -> (seriesId: String, episode: String)? {
        guard let rawURL else { return nil }
        let trimmed = rawURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        let pathPart = trimmed.components(separatedBy: "?").first ?? trimmed
        guard let regex = try? NSRegularExpression(pattern: "/[A-Za-z][A-Za-z0-9_-]*/(\\d+)/(\\d+)(?:\\.\\w+)?$") else {
            return nil
        }
        let range = NSRange(pathPart.startIndex..<pathPart.endIndex, in: pathPart)
        guard let match = regex.firstMatch(in: pathPart, range: range),
              match.numberOfRanges >= 3,
              let seriesRange = Range(match.range(at: 1), in: pathPart),
              let episodeRange = Range(match.range(at: 2), in: pathPart) else {
            return nil
        }
        return (String(pathPart[seriesRange]), String(pathPart[episodeRange]))
    }

    /// 中转地址拼接 `?d=1` 或 `&d=1` 得到材料接口（返回 `spade_a` 与 `main_url`）。
    public static func materialURL(_ rawURL: String) -> String? {
        guard parse(rawURL) != nil else { return nil }
        return rawURL.contains("?") ? "\(rawURL)&d=1" : "\(rawURL)?d=1"
    }

    /// 命中判定：开关开启、规则非空、地址命中任一子串且符合中转结构。
    public static func shouldDecrypt(url: String?, enabled: Bool, match: String) -> Bool {
        guard enabled, let url, !url.isEmpty, parse(url) != nil else { return false }
        let patterns = match
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        guard !patterns.isEmpty else { return false }
        let lowered = url.lowercased()
        return patterns.contains { lowered.contains($0.lowercased()) }
    }
}
