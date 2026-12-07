import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 首页不可变状态（轮播 + 分类 Tab + 快捷入口 + 继续观看 + 首页专题模块 + 按 home_modules 顺序聚合的分区）。
public struct HomeUiState: Sendable, Equatable {
    public let payload: HomeFeedPayload
    public let types: [VodTypeItem]
    public let selectedTypeId: Int
    public let quickLinks: [QuickLinkItem]
    public let continueWatching: [ContinueWatchingItem]
    public let topics: [TopicItem]
    public let isLoading: Bool
    public let isSwitching: Bool
    public let errorMessage: String?

    public init(
        payload: HomeFeedPayload = HomeFeedPayload(),
        types: [VodTypeItem] = [],
        selectedTypeId: Int = 0,
        quickLinks: [QuickLinkItem] = [],
        continueWatching: [ContinueWatchingItem] = [],
        topics: [TopicItem] = [],
        isLoading: Bool = false,
        isSwitching: Bool = false,
        errorMessage: String? = nil
    ) {
        self.payload = payload
        self.types = types
        self.selectedTypeId = selectedTypeId
        self.quickLinks = quickLinks
        self.continueWatching = continueWatching
        self.topics = topics
        self.isLoading = isLoading
        self.isSwitching = isSwitching
        self.errorMessage = errorMessage
    }
}

final class EmptyVodFeedRepository: VodFeedRepository, Sendable {
    func cachedHomeFeed() async -> HomeFeedPayload { HomeFeedPayload() }
    func fetchHomeFeed(modules: [String], typeId: Int) async -> AppResult<HomeFeedPayload> {
        .success(HomeFeedPayload())
    }
    func fetchDetail(vodId: Int) async -> AppResult<VodDetail> {
        .failure(.unknown(message: "未配置仓储"))
    }
}
