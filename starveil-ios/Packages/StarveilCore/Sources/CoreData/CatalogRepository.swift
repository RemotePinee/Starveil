import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 榜单仓储（v1.vod/vodphb）。
public protocol RankRepository: Sendable {
    func fetchBoard(order: RankOrder, page: Int) async -> AppResult<[VodSummary]>
}

/// 专题仓储（v1.topic/topicList & topicDetail）。
public protocol TopicRepository: Sendable {
    func fetchTopics() async -> AppResult<[TopicItem]>
    func fetchTopicDetail(topicId: String) async -> AppResult<TopicDetail>
}

/// 直播仓储（v1.zhibo）。
public protocol LiveRepository: Sendable {
    func fetchChannels(page: Int, group: String) async -> AppResult<LivePage>
}

public actor LiveCatalogRepository: RankRepository, TopicRepository, LiveRepository {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public func fetchBoard(order: RankOrder, page: Int) async -> AppResult<[VodSummary]> {
        let query = [
            URLQueryItem(name: "order_by", value: order.rawValue),
            URLQueryItem(name: "type", value: "0"),
            URLQueryItem(name: "page", value: String(page)),
            URLQueryItem(name: "limit", value: "20")
        ]
        let res: AppResult<RankBoardDto> = await apiClient.request(path: ApiPaths.vodRank, query: query)
        switch res {
        case let .success(dto):
            return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchTopics() async -> AppResult<[TopicItem]> {
        let res: AppResult<TopicListDto> = await apiClient.request(path: ApiPaths.topicList)
        switch res {
        case let .success(dto):
            return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchTopicDetail(topicId: String) async -> AppResult<TopicDetail> {
        let query = [URLQueryItem(name: "topic_id", value: topicId)]
        let res: AppResult<TopicDetailDto> = await apiClient.request(path: ApiPaths.topicDetail, query: query)
        switch res {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchChannels(page: Int, group: String) async -> AppResult<LivePage> {
        var query = [
            URLQueryItem(name: "page", value: String(page)),
            URLQueryItem(name: "limit", value: "30")
        ]
        if !group.isEmpty {
            query.append(URLQueryItem(name: "group", value: group))
        }
        let res: AppResult<LivePageDto> = await apiClient.request(path: ApiPaths.liveList, query: query)
        switch res {
        case let .success(dto):
            return .success(dto.toDomain(pageSize: 30))
        case let .failure(error):
            return .failure(error)
        }
    }
}
