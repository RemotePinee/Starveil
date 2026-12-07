import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 在线更新仓储：查询 iOS 最新已发布版本并提供标准软件源地址。
public protocol UpdateRepository: Sendable {
    func fetchLatestVersion() async -> AppResult<AppVersion>
    func defaultIOSSourceURL() -> String
}

public extension UpdateRepository {
    func defaultIOSSourceURL() -> String { "" }
}

public actor LiveUpdateRepository: UpdateRepository {
    private let baseURL: URL
    private let apiClient: ApiClient

    public init(baseURL: URL, apiClient: ApiClient) {
        self.baseURL = baseURL
        self.apiClient = apiClient
    }

    public nonisolated func defaultIOSSourceURL() -> String {
        baseURL.appendingPathComponent(ApiPaths.prefix + ApiPaths.iosSource).absoluteString
    }

    public func fetchLatestVersion() async -> AppResult<AppVersion> {
        let query = [URLQueryItem(name: "platform", value: "ios")]
        let res: AppResult<VersionDto> = await apiClient.request(path: ApiPaths.version, query: query)
        switch res {
        case let .success(dto):
            let domain = dto.toDomain()
            if domain.installMode == .ipaSource, domain.sourceURL.isEmpty {
                return .success(
                    AppVersion(
                        code: domain.code,
                        name: domain.name,
                        url: domain.url,
                        sha256: domain.sha256,
                        force: domain.force,
                        changelog: domain.changelog,
                        installMode: domain.installMode,
                        sourceURL: defaultIOSSourceURL()
                    )
                )
            }
            return .success(domain)
        case let .failure(error):
            return .failure(error)
        }
    }
}
