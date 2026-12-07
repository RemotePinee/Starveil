import CoreModel
import Foundation

/// 专题列表 DTO（v1.topic/topicList）。
public struct TopicListDto: Decodable, Sendable {
    public let list: [TopicDto]?
}

public struct TopicDto: Decodable, Sendable {
    public let topicId: String?
    public let topicName: String?
    public let topicPic: String?
    public let topicBlurb: String?
    public let topicContent: String?

    private enum CodingKeys: String, CodingKey {
        case topicId = "topic_id"
        case topicName = "topic_name"
        case topicPic = "topic_pic"
        case topicBlurb = "topic_blurb"
        case topicContent = "topic_content"
    }

    public func toDomain() -> TopicItem {
        TopicItem(
            id: topicId ?? "",
            name: topicName ?? "",
            coverURL: topicPic ?? "",
            blurb: topicBlurb ?? "",
            content: topicContent ?? ""
        )
    }
}

/// 专题详情 DTO（v1.topic/topicDetail）。
public struct TopicDetailDto: Decodable, Sendable {
    public let topicName: String?
    public let topicPic: String?
    public let topicBlurb: String?
    public let topicContent: String?
    public let topicTag: String?
    public let vodList: [VodSummaryDto]?

    private enum CodingKeys: String, CodingKey {
        case topicName = "topic_name"
        case topicPic = "topic_pic"
        case topicBlurb = "topic_blurb"
        case topicContent = "topic_content"
        case topicTag = "topic_tag"
        case vodList = "vod_list"
    }

    public func toDomain() -> TopicDetail {
        TopicDetail(
            name: topicName ?? "",
            coverURL: topicPic ?? "",
            blurb: topicBlurb ?? "",
            content: topicContent ?? "",
            tag: topicTag ?? "",
            vods: (vodList ?? []).map { $0.toDomain() }
        )
    }
}
