import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 后端启动配置快照模型（驱动首页模块、列数、热搜词、支付方式、短剧分类、详情开关、登录策略与直投广告）。
public struct StartupConfig: Sendable, Equatable, Codable {
    public let homeModules: [String]
    public let homeColumns: Int
    public let searchHot: [String]
    public let payments: [PaymentOption]
    public let memberEnabled: Bool
    public let shortplay: ShortplayConfig
    public let authPolicy: AuthPolicyConfig
    public let detailSections: DetailSectionsConfig
    public let directAds: DirectAdsConfig

    public init(
        homeModules: [String],
        searchHot: [String] = [],
        payments: [PaymentOption] = [],
        memberEnabled: Bool,
        shortplay: ShortplayConfig = .empty,
        homeColumns: Int = 3,
        authPolicy: AuthPolicyConfig = .default,
        detailSections: DetailSectionsConfig = .allEnabled,
        directAds: DirectAdsConfig = .empty
    ) {
        self.homeModules = homeModules
        self.homeColumns = homeColumns
        self.searchHot = searchHot
        self.payments = payments
        self.memberEnabled = memberEnabled
        self.shortplay = shortplay
        self.authPolicy = authPolicy
        self.detailSections = detailSections
        self.directAds = directAds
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

public extension StartupRepository {
    /// 是否已有可信配置（本地快照或服务端下发）。
    /// 缺省视为没有：拿不到配置时照 `fallback` 的默认策略静默建号会绕过后台开关，
    /// 对齐安卓启动门——配置未就绪就不执行 `afterStartupLoaded`。
    func hasStoredConfig() async -> Bool { false }
}

public actor LiveStartupRepository: StartupRepository {
    private static let snapshotKey = "main_startup_v2"
    private let apiClient: ApiClient
    private let snapshotStore: SnapshotStore

    public init(apiClient: ApiClient, snapshotStore: SnapshotStore) {
        self.apiClient = apiClient
        self.snapshotStore = snapshotStore
    }

    public func cachedConfig() async -> StartupConfig {
        await snapshotStore.read(key: Self.snapshotKey, as: StartupConfig.self) ?? .fallback
    }

    public func hasStoredConfig() async -> Bool {
        await snapshotStore.read(key: Self.snapshotKey, as: StartupConfig.self) != nil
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
                shortplay: dto.toShortplayConfig(),
                homeColumns: dto.resolvedHomeColumns,
                authPolicy: dto.toAuthPolicy(),
                detailSections: dto.detailSections?.toDomain() ?? .allEnabled,
                directAds: dto.ads?.toDomain() ?? .empty
            )
            await snapshotStore.write(key: Self.snapshotKey, value: config, expectedGeneration: generation)
            return .success(config)
        case let .failure(error):
            return .failure(error)
        }
    }
}
