import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 后端启动配置快照模型（驱动底部 Dock 栏、皮肤、首页模块与短剧分类配置）。
public struct StartupConfig: Sendable, Equatable, Codable {
    public let themeCode: String
    public let bottomTabs: [BottomTabSpec]
    public let homeModules: [String]
    public let searchHot: [String]
    public let payments: [PaymentOption]
    public let memberEnabled: Bool
    public let shortplay: ShortplayConfig

    public init(
        themeCode: String,
        bottomTabs: [BottomTabSpec],
        homeModules: [String],
        searchHot: [String] = [],
        payments: [PaymentOption] = [],
        memberEnabled: Bool,
        shortplay: ShortplayConfig = .empty
    ) {
        self.themeCode = themeCode
        self.bottomTabs = BottomTabSpec.clamped(bottomTabs)
        self.homeModules = homeModules
        self.searchHot = searchHot
        self.payments = payments
        self.memberEnabled = memberEnabled
        self.shortplay = shortplay
    }

    public static let fallback = StartupConfig(
        themeCode: "",
        bottomTabs: [
            BottomTabSpec(id: "home", title: "首页", mode: "home", icon: "home"),
            BottomTabSpec(id: "shortplay", title: "短剧", mode: "shortplay", icon: "shortplay"),
            BottomTabSpec(id: "rank", title: "榜单", mode: "rank", icon: "rank"),
            BottomTabSpec(id: "mine", title: "我的", mode: "user", icon: "user")
        ],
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
            let visibleTabs = (dto.bottomTabs ?? [])
                .filter { $0.visible ?? true }
                .sorted { ($0.order ?? 0) < ($1.order ?? 0) }
                .map { $0.toDomain() }
            let config = StartupConfig(
                themeCode: dto.appThemeUi ?? "",
                bottomTabs: visibleTabs.isEmpty ? StartupConfig.fallback.bottomTabs : visibleTabs,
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
