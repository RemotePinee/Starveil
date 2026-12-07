import Foundation

/// 归一化后的播放流描述。
public struct PlayStream: Sendable, Equatable {
    public let videoURL: String
    public let audioURL: String?
    public let streamType: String?
    public let referer: String?

    public init(
        videoURL: String,
        audioURL: String? = nil,
        streamType: String? = nil,
        referer: String? = nil
    ) {
        self.videoURL = videoURL
        self.audioURL = audioURL
        self.streamType = streamType
        self.referer = referer
    }
}

/// 解析线路与播放地址归一化规则。
public enum ParseRules {
    public static let lineProbeSeconds = 15
    public static let successCode = "200"
    private static let playURLMarkers = [".mp4", ".m3u8", "/m3u8?", ".flv"]
    private static let streamTypes: Set<String> = ["dash", "m3u8", "mp4", "flv", "hls"]

    /// 拼接解析线路请求地址；模板非法返回 nil。
    public static func buildParseURL(template: String, vodURL: String) -> String? {
        let base = template.trimmingCharacters(in: .whitespacesAndNewlines)
        guard isHTTPURL(base) else {
            return nil
        }
        let raw = "\(base)\(vodURL)"
        if usesJsonEndpoint(raw), let range = raw.range(of: "..") {
            return raw.replacingCharacters(in: range, with: ".")
        }
        return raw
    }

    public static func usesJsonEndpoint(_ requestURL: String) -> Bool {
        requestURL.contains("json") || requestURL.contains("..")
    }

    /// 归一化播放地址（协议相对地址补 https:，其余缺失补 https://）。
    public static func normalizePlayURL(_ raw: String?) -> String? {
        let url = raw?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !url.isEmpty else {
            return nil
        }
        let lower = url.lowercased()
        if lower.hasPrefix("https://") || lower.hasPrefix("http://") { // security-baseline-allow: 协议前缀归一化非明文站点
            return url
        }
        if url.hasPrefix("//") {
            return "https:\(url)"
        }
        if url.contains("://") {
            return nil
        }
        if let colon = url.firstIndex(of: ":") {
            let prefix = url[..<colon]
            if !prefix.contains("/") && !prefix.contains(".") {
                return nil
            }
        }
        return "https://\(url)"
    }

    public static func isPlayableURL(_ url: String, streamType: String? = nil) -> Bool {
        if let type = streamType?.lowercased(), streamTypes.contains(type) {
            return true
        }
        let lower = url.lowercased()
        return playURLMarkers.contains { lower.contains($0) }
    }

    private static func isHTTPURL(_ value: String) -> Bool {
        let lower = value.lowercased()
        let prefixLength: Int
        if lower.hasPrefix("https://") {
            prefixLength = 8
        } else if lower.hasPrefix("http://") { // security-baseline-allow: 协议前缀判定非明文站点
            prefixLength = 7
        } else {
            return false
        }
        let rest = value.dropFirst(prefixLength)
        let host = rest.prefix { $0 != "/" && $0 != "?" && $0 != "#" }
        return !host.isEmpty
    }
}
