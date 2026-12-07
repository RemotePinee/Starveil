import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 后端启动配置快照模型（驱动首页模块、热搜词、支付方式与短剧分类配置）。
public struct StartupConfig: Sendable, Equatable, Codable {
    public let homeModules: [String]
    public let searchHot: [String]
    public let payments: [PaymentOption]
    public let memberEnabled: Bool
    public let shortplay: ShortplayConfig

    public init(
        homeModules: [String],
        searchHot: [String] = [],
        payments: [PaymentOption] = [],
        memberEnabled: Bool,
        shortplay: ShortplayConfig = .empty
    ) {
        self.homeModules = homeModules
        self.searchHot = searchHot
        self.payments = payments
        self.memberEnabled = memberEnabled
        self.shortplay = shortplay
    }

    public static let fallback = StartupConfig(
        homeModules: ["banner", "featured", "hot", "category"],
        memberEnabled: true
    )
}

/// 启动配置仓储：SWR 读取 + 拉取 v1.main/startup 覆盖本地配置。
public protocol StartupRepository: Sendable {
    func cachedConfig() async -> StartupConfig
    func fetchConfig() async -> AppResult<StartupConfig>
}

public actor LiveStartupRepository: StartupRepository {
    private static let snapshotKey = "main_startup"
    private let apiClient: ApiClient
    private let snapshotStore: SnapshotStore

    public init(apiClient: ApiClient, snapshotStore: SnapshotStore) {
        self.apiClient = apiClient
        self.snapshotStore = snapshotStore
    }

    public func cachedConfig() async -> StartupConfig {
        await snapshotStore.read(key: Self.snapshotKey, as: StartupConfig.self) ?? .fallback
    }

    public func fetchConfig() async -> AppResult<StartupConfig> {
        let generation = await snapshotStore.currentGeneration()
        let result: AppResult<StartupDto> = await apiClient.request(path: ApiPaths.startup)
        switch result {
        case let .success(dto):
            let config = StartupConfig(
                homeModules: dto.homeModules ?? StartupConfig.fallback.homeModules,
                searchHot: dto.searchHot ?? [],
                payments: (dto.payments ?? []).map { $0.toDomain() },
                memberEnabled: dto.isMemberEnabled,
                shortplay: dto.toShortplayConfig()
            )
            await snapshotStore.write(key: Self.snapshotKey, value: config, expectedGeneration: generation)
            return .success(config)
        case let .failure(error):
            return .failure(error)
        }
    }
}
