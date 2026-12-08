import CoreModel
import Foundation

/// 设备登录响应 DTO（POST v1.auth/deviceLogin）。
public struct DeviceLoginDto: Decodable, Sendable {
    public let token: String?
}

/// 用户详细资料 DTO（GET v1.user/detail & POST v1.auth/login）。
public struct UserDetailDto: Decodable, Sendable {
    public let userId: Int
    public let userName: String?
    public let userNickName: String?
    public let userPortrait: String?
    public let groupId: Int?
    public let userLevel: String?
    public let points: Int?
    public let userPoints: Int?
    public let userGold: String?
    public let viewSeconds: Int?
    public let isVip: Bool?
    public let userEndTime: Int64?
    public let userViewCount: String?
    public let group: UserGroupInfoDto?

    private enum CodingKeys: String, CodingKey {
        case userId = "user_id"
        case userName = "user_name"
        case userNickName = "user_nick_name"
        case userPortrait = "user_portrait"
        case groupId = "group_id"
        case userLevel = "user_level"
        case points
        case userPoints = "user_points"
        case userGold = "user_gold"
        case viewSeconds = "view_seconds"
        case isVip = "is_vip"
        case userEndTime = "user_end_time"
        case userViewCount = "user_view_count"
        case group
    }

    public func toDomain() -> UserDetail {
        let name = userName ?? ""
        return UserDetail(
            userId: userId,
            userName: name,
            nickName: (userNickName?.isEmpty == false ? userNickName : nil) ?? name,
            avatarURL: userPortrait ?? "",
            groupId: groupId ?? 0,
            groupName: group?.groupName ?? "",
            userLevel: userLevel ?? "",
            points: points ?? userPoints ?? 0,
            gold: userGold ?? "0",
            viewSeconds: viewSeconds ?? 0,
            isVIP: isVip ?? false,
            endTime: userEndTime ?? 0,
            viewCount: userViewCount ?? "0"
        )
    }

    public func toAuthUser() -> AuthUser {
        let detail = toDomain()
        return AuthUser(
            userId: detail.userId,
            userName: detail.userName,
            nickName: detail.nickName,
            avatarURL: detail.avatarURL,
            isVIP: detail.isVIP,
            points: detail.points
        )
    }
}

public struct UserGroupInfoDto: Decodable, Sendable {
    public let groupId: Int?
    public let groupName: String?

    private enum CodingKeys: String, CodingKey {
        case groupId = "group_id"
        case groupName = "group_name"
    }
}

/// 签到状态 DTO（GET v1.user/sign）。
public struct SignStatusDto: Decodable, Sendable {
    public let points: Int?
    public let signed: Int?
    public let signPoints: Int?

    private enum CodingKeys: String, CodingKey {
        case points
        case signed
        case signPoints = "sign_points"
    }

    public func toDomain() -> SignStatus {
        SignStatus(
            points: points ?? 0,
            signed: (signed ?? 0) == 1,
            signPoints: signPoints ?? 0
        )
    }
}

/// 积分发放响应 DTO（POST v1.user/sign, task, shareScore）。
public struct ScoreEarnedDto: Decodable, Sendable {
    public let score: String?
}

/// 任务列表 DTO（GET v1.user/task）。
public struct TaskListDto: Decodable, Sendable {
    public let list: [UserTaskDto]?
}

public struct UserTaskDto: Decodable, Sendable {
    public let key: String
    public let title: String
    public let points: Int?
    public let done: Int?
    public let target: Int?
    public let progress: Int?
    public let claimed: Int?

    public func toDomain() -> UserTaskItem {
        UserTaskItem(
            key: key,
            title: title,
            points: points ?? 0,
            done: (done ?? 0) == 1,
            target: target ?? 1,
            progress: progress ?? 0,
            claimed: (claimed ?? 0) == 1
        )
    }
}

/// 收藏列表 DTO（GET v1.user/favs）。
public struct FavListDto: Decodable, Sendable {
    public let total: Int?
    public let list: [UserFavDto]?
}

public struct UserFavDto: Decodable, Sendable {
    public let vodId: Int
    public let title: String?
    public let poster: String?
    public let createdAt: Int64?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case title
        case poster
        case createdAt = "created_at"
    }

    public func toDomain() -> UserFavoriteItem {
        UserFavoriteItem(
            vodId: vodId,
            title: title ?? "",
            posterURL: poster ?? "",
            createdAt: createdAt ?? 0
        )
    }
}

/// 观看历史列表 DTO（GET v1.user/videoProgressList）。
public struct VideoProgressListDto: Decodable, Sendable {
    public let list: [UserVideoProgressDto]?
}

public struct UserVideoProgressDto: Decodable, Sendable {
    public let vodId: Int
    public let vodName: String?
    public let vodPic: String?
    public let vodPicSlide: String?
    public let typeId: FlexibleInt?
    public let typeName: String?
    public let sourceIndex: Int?
    public let episodeIndex: Int?
    public let progressSec: Int?
    public let updatedAt: Int64?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case vodName = "vod_name"
        case vodPic = "vod_pic"
        case vodPicSlide = "vod_pic_slide"
        case typeId = "type_id"
        case typeName = "type_name"
        case sourceIndex = "source_index"
        case episodeIndex = "episode_index"
        case progressSec = "progress_sec"
        case updatedAt = "updated_at"
    }

    public func toDomain() -> UserHistoryItem {
        UserHistoryItem(
            vodId: vodId,
            vodName: vodName ?? "",
            vodPic: vodPic ?? "",
            typeName: typeName ?? "",
            sourceIndex: sourceIndex ?? 0,
            episodeIndex: episodeIndex ?? 0,
            progressSec: progressSec ?? 0,
            updatedAt: updatedAt ?? 0,
            vodPicSlide: vodPicSlide ?? "",
            typeId: max(0, typeId?.value ?? 0)
        )
    }
}

/// 反馈列表 DTO（GET v1.gbook）。
public struct FeedbackListDto: Decodable, Sendable {
    public let list: [FeedbackDto]?
}

public struct FeedbackDto: Decodable, Sendable {
    public let gbookId: Int
    public let content: String?
    public let userNickName: String?
    public let userPortrait: String?
    public let createdAt: Int64?

    private enum CodingKeys: String, CodingKey {
        case gbookId = "gbook_id"
        case content
        case userNickName = "user_nick_name"
        case userPortrait = "user_portrait"
        case createdAt = "created_at"
    }

    public func toDomain() -> FeedbackItem {
        FeedbackItem(
            id: gbookId,
            content: content ?? "",
            nickName: userNickName ?? "用户",
            avatarURL: userPortrait ?? "",
            createdAt: createdAt ?? 0
        )
    }
}

/// 消息列表 DTO（GET v1.main/messages）。
public struct MessageListDto: Decodable, Sendable {
    public let list: [UserMessageDto]?
}

public struct UserMessageDto: Decodable, Sendable {
    public let id: Int
    public let title: String?
    public let content: String?
    public let read: Bool?
    public let isRead: Int?
    public let createdAt: Int64?

    private enum CodingKeys: String, CodingKey {
        case id
        case title
        case content
        case read
        case isRead = "is_read"
        case createdAt = "created_at"
    }

    public func toDomain() -> UserMessageItem {
        let resolvedRead = read ?? ((isRead ?? 0) == 1)
        return UserMessageItem(
            id: id,
            title: title ?? "系统通知",
            content: content ?? "",
            isRead: resolvedRead,
            createdAt: createdAt ?? 0
        )
    }
}
