import CoreModel
import Foundation

/// 榜单列表 DTO（v1.vod/vodphb）。
public struct RankBoardDto: Decodable, Sendable {
    public let list: [VodSummaryDto]?
}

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

/// 直播分页 DTO（v1.zhibo）。
public struct LivePageDto: Decodable, Sendable {
    public let total: Int?
    public let groups: [LiveGroupDto]?
    public let list: [LiveChannelDto]?

    public func toDomain(pageSize: Int = 30) -> LivePage {
        let items = (list ?? []).map { $0.toDomain() }
        let resolvedTotal = total ?? items.count
        return LivePage(
            total: resolvedTotal,
            groups: (groups ?? []).map { $0.toDomain() },
            items: items,
            hasMore: items.count >= pageSize
        )
    }
}

public struct LiveGroupDto: Decodable, Sendable {
    public let group: String?
    public let count: Int?

    public func toDomain() -> LiveGroup {
        LiveGroup(name: group ?? "", count: count ?? 0)
    }
}

public struct LiveChannelDto: Decodable, Sendable {
    public let id: Int?
    public let name: String?
    public let img: String?
    public let url: String?
    public let group: String?

    public func toDomain() -> LiveChannel {
        LiveChannel(
            id: id ?? 0,
            name: name ?? "",
            coverURL: img ?? "",
            streamURL: url ?? "",
            group: group ?? ""
        )
    }
}
