import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 专题仓储（v1.topic/topicList & topicDetail，供首页专题模块与专题详情页复用）。
public protocol TopicRepository: Sendable {
    func fetchTopics() async -> AppResult<[TopicItem]>
    func fetchTopicDetail(topicId: String) async -> AppResult<TopicDetail>
}

public actor LiveCatalogRepository: TopicRepository {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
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
}
