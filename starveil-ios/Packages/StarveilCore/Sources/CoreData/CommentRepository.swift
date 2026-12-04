import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 影片评论仓储（v1.comment）。
public protocol CommentRepository: Sendable {
    func fetchComments(vodId: Int, page: Int) async -> AppResult<CommentPage>
    func postComment(vodId: Int, content: String) async -> AppResult<Void>
}

public actor LiveCommentRepository: CommentRepository {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public func fetchComments(vodId: Int, page: Int) async -> AppResult<CommentPage> {
        let query = [
            URLQueryItem(name: "vod_id", value: String(vodId)),
            URLQueryItem(name: "page", value: String(page)),
            URLQueryItem(name: "limit", value: "20")
        ]
        let res: AppResult<CommentPageDto> = await apiClient.request(path: ApiPaths.comment, query: query)
        switch res {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func postComment(vodId: Int, content: String) async -> AppResult<Void> {
        await apiClient.sendVoid(
            path: ApiPaths.comment,
            fields: ["vod_id": String(vodId), "content": content]
        )
    }
}
