import CoreModel
import Foundation

/// 在线更新版本响应 DTO（GET v1.main/version?platform=ios）。
public struct VersionDto: Decodable, Sendable {
    public let code: Int?
    public let name: String?
    public let url: String?
    public let sha256: String?
    public let force: Bool?
    public let changelog: String?
    public let installMode: String?
    public let sourceURL: String?

    private enum CodingKeys: String, CodingKey {
        case code
        case name
        case url
        case sha256
        case force
        case changelog
        case installMode = "install_mode"
        case sourceURL = "source_url"
    }

    public func toDomain() -> AppVersion {
        let cleanURL = (url ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedMode: UpdateInstallMode = {
            if let raw = installMode?.trimmingCharacters(in: .whitespacesAndNewlines),
               let parsed = UpdateInstallMode(rawValue: raw) {
                return parsed
            }
            if cleanURL.lowercased().hasPrefix("itms-services://") {
                return .ota
            }
            return .ipaSource
        }()
        return AppVersion(
            code: code ?? 0,
            name: (name ?? "").trimmingCharacters(in: .whitespacesAndNewlines),
            url: cleanURL,
            sha256: (sha256 ?? "").trimmingCharacters(in: .whitespacesAndNewlines),
            force: force ?? false,
            changelog: changelog ?? "",
            installMode: resolvedMode,
            sourceURL: (sourceURL ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        )
    }
}
