import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 首页与详情仓储契约（支持 SWR 首帧快照与分频道快照）。
public protocol VodFeedRepository: Sendable {
    func cachedHomeFeed() async -> HomeFeedPayload
    func cachedHomeFeed(typeId: Int) async -> HomeFeedPayload
    func fetchHomeFeed(modules: [String], typeId: Int) async -> AppResult<HomeFeedPayload>
    func fetchDetail(vodId: Int) async -> AppResult<VodDetail>
}

public extension VodFeedRepository {
    func cachedHomeFeed(typeId: Int) async -> HomeFeedPayload {
        typeId == 0 ? await cachedHomeFeed() : HomeFeedPayload()
    }

    func fetchHomeFeed(modules: [String]) async -> AppResult<HomeFeedPayload> {
        await fetchHomeFeed(modules: modules, typeId: 0)
    }
}

public actor LiveVodFeedRepository: VodFeedRepository {
    private static let homeSnapshotKey = "home_feed_v2"

    private let apiClient: ApiClient
    private let snapshotStore: SnapshotStore

    public init(apiClient: ApiClient, snapshotStore: SnapshotStore) {
        self.apiClient = apiClient
        self.snapshotStore = snapshotStore
    }

    public func cachedHomeFeed() async -> HomeFeedPayload {
        await cachedHomeFeed(typeId: 0)
    }

    public func cachedHomeFeed(typeId: Int) async -> HomeFeedPayload {
        let key = typeId == 0 ? Self.homeSnapshotKey : "\(Self.homeSnapshotKey)_\(typeId)"
        return await snapshotStore.read(key: key, as: HomeFeedPayload.self) ?? HomeFeedPayload()
    }

    public func fetchHomeFeed(modules: [String], typeId: Int) async -> AppResult<HomeFeedPayload> {
        let generation = await snapshotStore.currentGeneration()
        let typeQuery = [URLQueryItem(name: "type_id", value: String(typeId))]
        let blockQuery = typeQuery + [URLQueryItem(name: "need_vod", value: "1")]
        let listQuery = [
            URLQueryItem(name: "type", value: String(typeId)),
            URLQueryItem(name: "page", value: "1"),
            URLQueryItem(name: "limit", value: "18")
        ]

        async let bannerRes: AppResult<BannerListDto> = apiClient.request(path: ApiPaths.banner, query: typeQuery)
        async let featuredRes: AppResult<FeaturedDto> = apiClient.request(path: ApiPaths.featured, query: typeQuery)
        async let hotRes: AppResult<FeaturedDto> = apiClient.request(path: ApiPaths.hot, query: typeQuery)
        async let guessRes: AppResult<FeaturedDto> = apiClient.request(path: ApiPaths.guess, query: typeQuery)
        async let categoryRes: AppResult<CategoryListDto> = apiClient.request(
            path: ApiPaths.category,
            query: blockQuery
        )
        async let listRes: AppResult<VodPageDto> = apiClient.request(path: ApiPaths.vodList, query: listQuery)

        let banners = (await bannerRes).valueOrNil?.list.map { $0.toDomain() } ?? []
        let fallbackList = (await listRes).valueOrNil?.list.map { $0.toDomain() } ?? []
        let spotlights = HomeSpotlights(
            featured: (await featuredRes).valueOrNil,
            hot: (await hotRes).valueOrNil,
            guess: (await guessRes).valueOrNil
        )
        let sections = buildSections(
            modules: modules,
            spotlights: spotlights,
            categories: (await categoryRes).valueOrNil?.list.map { $0.toDomain() } ?? [],
            fallbackList: fallbackList
        )
        let payload = HomeFeedPayload(banners: banners, sections: sections)
        if payload.isEmpty, case let .failure(error) = await listRes {
            return .failure(error)
        }
        let snapKey = typeId == 0 ? Self.homeSnapshotKey : "\(Self.homeSnapshotKey)_\(typeId)"
        if !payload.isEmpty {
            await snapshotStore.write(key: snapKey, value: payload, expectedGeneration: generation)
        }
        return .success(payload)
    }

    public func fetchDetail(vodId: Int) async -> AppResult<VodDetail> {
        let query = [URLQueryItem(name: "vod_id", value: String(vodId))]
        let result: AppResult<VodDetailDto> = await apiClient.request(path: ApiPaths.vodDetail, query: query)
        switch result {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    private struct HomeSpotlights {
        let featured: FeaturedDto?
        let hot: FeaturedDto?
        let guess: FeaturedDto?
    }

    private func buildSections(
        modules: [String],
        spotlights: HomeSpotlights,
        categories: [HomeSection],
        fallbackList: [VodSummary]
    ) -> [HomeSection] {
        let order = modules.isEmpty ? ["featured", "hot", "blocks", "guess"] : modules
        var sections: [HomeSection] = []
        for key in order {
            switch key {
            case "featured":
                if let featured = spotlights.featured, !featured.vods.isEmpty {
                    sections.append(makeSection(id: "featured", defaultTitle: "编辑精选", kind: "featured", dto: featured))
                }
            case "hot":
                if let hot = spotlights.hot, !hot.vods.isEmpty {
                    sections.append(makeSection(id: "hot", defaultTitle: "热度榜", kind: "hot", dto: hot))
                }
            case "blocks", "category":
                sections.append(contentsOf: categories.filter { !$0.vods.isEmpty })
            case "guess":
                let vods = (spotlights.guess?.vods.map { $0.toDomain() } ?? []).isEmpty
                    ? fallbackList
                    : (spotlights.guess?.vods.map { $0.toDomain() } ?? [])
                if !vods.isEmpty {
                    let title = (spotlights.guess?.title ?? "").isEmpty
                        ? "猜你喜欢"
                        : (spotlights.guess?.title ?? "猜你喜欢")
                    sections.append(HomeSection(
                        id: "guess",
                        title: title,
                        subtitle: spotlights.guess?.subtitle ?? "",
                        vods: vods,
                        layout: "grid3",
                        kind: "guess"
                    ))
                }
            default:
                break
            }
        }
        return sections
    }

    private func makeSection(
        id: String,
        defaultTitle: String,
        kind: String,
        dto: FeaturedDto
    ) -> HomeSection {
        let title = (dto.title ?? "").isEmpty ? defaultTitle : (dto.title ?? defaultTitle)
        return HomeSection(
            id: id,
            title: title,
            subtitle: dto.subtitle ?? "",
            vods: dto.vods.map { $0.toDomain() },
            layout: "row",
            kind: kind
        )
    }
}
