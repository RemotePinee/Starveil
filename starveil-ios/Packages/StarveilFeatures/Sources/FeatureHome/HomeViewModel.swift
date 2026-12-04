import CoreModel
import Foundation
import StarveilData

/// 首页 ViewModel：SWR 首帧铺底 + 并发拉取分类 Tab、快捷入口、继续观看与首页分区。
@MainActor
public final class HomeViewModel: ObservableObject {
    @Published public private(set) var state = HomeUiState()
    private let repository: VodFeedRepository
    private let discoveryRepository: VodDiscoveryRepository?
    private var modules: [String] = []

    public init(repository: VodFeedRepository, discoveryRepository: VodDiscoveryRepository? = nil) {
        self.repository = repository
        self.discoveryRepository = discoveryRepository
    }

    public func load(modules: [String]) async {
        self.modules = modules
        let cached = await repository.cachedHomeFeed()
        state = HomeUiState(
            payload: cached,
            types: state.types,
            selectedTypeId: state.selectedTypeId,
            quickLinks: state.quickLinks,
            continueWatching: state.continueWatching,
            isLoading: cached.isEmpty
        )
        await refresh()
    }

    public func selectType(_ typeId: Int) async {
        guard typeId != state.selectedTypeId else { return }
        state = HomeUiState(
            payload: state.payload,
            types: state.types,
            selectedTypeId: typeId,
            quickLinks: state.quickLinks,
            continueWatching: state.continueWatching,
            isLoading: false,
            isSwitching: true
        )
        await fetchForCurrentType(typeId: typeId, fallbackPayload: state.payload)
    }

    public func refresh() async {
        let current = state.payload
        if current.isEmpty {
            state = HomeUiState(
                payload: current,
                types: state.types,
                selectedTypeId: state.selectedTypeId,
                quickLinks: state.quickLinks,
                continueWatching: state.continueWatching,
                isLoading: true
            )
        }
        await fetchForCurrentType(typeId: state.selectedTypeId, fallbackPayload: current)
    }

    private func fetchForCurrentType(typeId: Int, fallbackPayload: HomeFeedPayload) async {
        async let feedRes = repository.fetchHomeFeed(modules: modules, typeId: typeId)
        async let typesRes = loadPrimaryTypesIfNeeded()
        async let linksRes = discoveryRepository?.fetchQuickLinks(typeId: typeId) ?? []
        async let continueItems = discoveryRepository?.fetchContinueWatching() ?? []

        let (result, primaryTypes, links, progress) = await (feedRes, typesRes, linksRes, continueItems)
        guard typeId == state.selectedTypeId else { return }

        switch result {
        case let .success(latest):
            state = HomeUiState(
                payload: latest,
                types: primaryTypes,
                selectedTypeId: typeId,
                quickLinks: links,
                continueWatching: progress,
                isLoading: false,
                isSwitching: false
            )
        case let .failure(error):
            state = HomeUiState(
                payload: fallbackPayload,
                types: primaryTypes,
                selectedTypeId: typeId,
                quickLinks: links,
                continueWatching: progress,
                isLoading: false,
                isSwitching: false,
                errorMessage: fallbackPayload.isEmpty ? "\(error)" : nil
            )
        }
    }

    private func loadPrimaryTypesIfNeeded() async -> [VodTypeItem] {
        if !state.types.isEmpty { return state.types }
        let allTypes = await discoveryRepository?.fetchTypes() ?? []
        return allTypes.filter { $0.parentId == 0 }
    }
}
