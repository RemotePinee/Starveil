import Foundation

/// iOS 版本分发模式（与服务端 `app_version.install_mode` 逐字对齐）。
public enum UpdateInstallMode: String, Sendable, Equatable, Codable {
    /// 开源 0 成本：未签名 IPA 直链 + 自动软件源 JSON（支持 SideStore / AltStore / 轻松签 / 巨魔 / 浏览器）。
    case ipaSource = "ipa_source"
    /// 证书站分发页（如逸雨签应用管理页，跳转 Safari 在线重签安装）。
    case certSite = "cert_site"
    /// 正规企业签 / 超级签 / Ad-Hoc OTA 一键直装（itms-services:// 弹出原生系统安装框）。
    case ota
}

/// 在线更新：后端下发的最新客户端版本信息（GET v1.main/version?platform=ios）。
public struct AppVersion: Sendable, Equatable, Codable, Identifiable {
    public var id: Int { code }
    public let code: Int
    public let name: String
    public let url: String
    public let sha256: String
    public let force: Bool
    public let changelog: String
    public let installMode: UpdateInstallMode
    public let sourceURL: String

    public init(
        code: Int = 0,
        name: String = "",
        url: String = "",
        sha256: String = "",
        force: Bool = false,
        changelog: String = "",
        installMode: UpdateInstallMode = .ipaSource,
        sourceURL: String = ""
    ) {
        self.code = code
        self.name = name
        self.url = url
        self.sha256 = sha256
        self.force = force
        self.changelog = changelog
        self.installMode = installMode
        self.sourceURL = sourceURL
    }

    /// 按行拆分的更新说明（过滤空行）。
    public var changelogLines: [String] {
        changelog
            .split(whereSeparator: \.isNewline)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    /// 校验下发的更新地址安全合法（仅放行 https:// 与合法 itms-services:// OTA 清单）。
    public var hasValidInstallURL: Bool {
        let trimmed = url.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let parsed = URL(string: trimmed) else { return false }
        let scheme = parsed.scheme?.lowercased() ?? ""
        if scheme == "https" {
            return !(parsed.host ?? "").isEmpty
        }
        if scheme == "itms-services" {
            let items = URLComponents(url: parsed, resolvingAgainstBaseURL: false)?.queryItems ?? []
            let action = items.first(where: { $0.name == "action" })?.value
            let manifestRaw = items.first(where: { $0.name == "url" })?.value ?? ""
            guard action == "download-manifest",
                  let manifest = URL(string: manifestRaw),
                  manifest.scheme?.lowercased() == "https",
                  !(manifest.host ?? "").isEmpty else {
                return false
            }
            return true
        }
        return false
    }

    public var isOTADirectInstall: Bool {
        installMode == .ota || url.lowercased().hasPrefix("itms-services://")
    }

    /// 是否存在可安装的更新版本（code 必须大于当前 build 且地址合法）。
    public func isNewerThan(_ currentCode: Int) -> Bool {
        code > 0 && code > currentCode && hasValidInstallURL
    }

    /// 读取当前 App Bundle 的版本名与构建号。
    public static func currentBundleVersion(bundle: Bundle = .main) -> (name: String, code: Int) {
        let shortName = (bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? "1.0.0"
        let buildRaw = (bundle.object(forInfoDictionaryKey: "CFBundleVersion") as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? "1"
        let buildNum = Int(buildRaw) ?? 1
        return (shortName.isEmpty ? "1.0.0" : shortName, max(1, buildNum))
    }

    /// 构造巨魔（TrollStore）一键直装 URL（仅对 https IPA 直链有效）。
    public static func trollStoreInstallURL(for downloadURL: String) -> URL? {
        guard isHTTPS(downloadURL),
              let encoded = encodeQueryValue(downloadURL) else {
            return nil
        }
        return URL(string: "apple-magnifier://install?url=\(encoded)")
    }

    /// 构造 SideStore 一键订阅/打开软件源 URL。
    public static func sideStoreSourceURL(for sourceURL: String) -> URL? {
        guard isHTTPS(sourceURL),
              let encoded = encodeQueryValue(sourceURL) else {
            return nil
        }
        return URL(string: "sidestore://source?url=\(encoded)")
    }

    /// 构造 AltStore 一键订阅/打开软件源 URL。
    public static func altStoreSourceURL(for sourceURL: String) -> URL? {
        guard isHTTPS(sourceURL),
              let encoded = encodeQueryValue(sourceURL) else {
            return nil
        }
        return URL(string: "altstore://source?url=\(encoded)")
    }

    /// 构造 Feather 签名器一键订阅/打开软件源 URL（格式：`feather://source/<https_url>`）。
    public static func featherSourceURL(for sourceURL: String) -> URL? {
        let trimmed = sourceURL.trimmingCharacters(in: .whitespacesAndNewlines)
        guard isHTTPS(trimmed) else { return nil }
        return URL(string: "feather://source/\(trimmed)")
    }

    /// 精准判定当前 App 是否由巨魔（TrollStore / TrollStore Lite）安装：
    /// 依据 opa334/TrollStore 源码，巨魔安装时必然在 `.app` 同级容器目录写入 `_TrollStore` / `_TrollStoreLite` 标记文件，
    /// 避免单纯用 `apple-magnifier://` 误把系统自带「放大器」识别成巨魔。
    public static func isInstalledViaTrollStore(bundleURL: URL = Bundle.main.bundleURL) -> Bool {
        let containerDir = bundleURL.deletingLastPathComponent()
        let fm = FileManager.default
        let markers = ["_TrollStore", "_TrollStoreLite"]
        return markers.contains { fm.fileExists(atPath: containerDir.appendingPathComponent($0).path) }
    }

    private static func isHTTPS(_ raw: String) -> Bool {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: trimmed) else { return false }
        return url.scheme?.lowercased() == "https" && !(url.host ?? "").isEmpty
    }

    private static func encodeQueryValue(_ value: String) -> String? {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "&=?+#")
        return value.trimmingCharacters(in: .whitespacesAndNewlines)
            .addingPercentEncoding(withAllowedCharacters: allowed)
    }
}
