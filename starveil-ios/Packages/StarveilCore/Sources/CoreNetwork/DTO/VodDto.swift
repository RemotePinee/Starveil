import CoreModel
import Foundation

/// 影片摘要 DTO，禁止直接进入 UI 层，必须通过 toDomain() 映射。
public struct VodSummaryDto: Decodable, Sendable {
    public let vodId: Int
    public let vodName: String
    public let vodPic: String?
    public let vodPicSlide: String?
    public let vodRemarks: String?
    public let vodScore: String?
    public let vodYear: String?
    public let vodBlurb: String?
    public let typeName: String?

    private enum CodingKeys: String, CodingKey {
        case vodId = "vod_id"
        case vodName = "vod_name"
        case vodPic = "vod_pic"
        case vodPicSlide = "vod_pic_slide"
        case vodRemarks = "vod_remarks"
        case vodScore = "vod_score"
        case vodYear = "vod_year"
        case vodBlurb = "vod_blurb"
        case typeName = "type_name"
    }

    public func toDomain() -> VodSummary {
        VodSummary(
            id: vodId,
            name: vodName,
            coverURL: vodPic ?? "",
            remarks: vodRemarks ?? "",
            score: vodScore ?? "",
            backdropURL: vodPicSlide ?? "",
            year: vodYear ?? "",
            blurb: vodBlurb ?? "",
            typeName: typeName ?? ""
        )
    }
}

/// 付费墙判定 DTO。
public struct TrySeeGateDto: Decodable, Sendable {
    public let status: Int?
    public let tryseeSeconds: Int?
    public let canVip: Int?
    public let canPoints: Int?
    public let canAd: Int?
    public let pointsPrice: Int?

    private enum CodingKeys: String, CodingKey {
        case status
        case tryseeSeconds = "trysee_seconds"
        case canVip = "can_vip"
        case canPoints = "can_points"
        case canAd = "can_ad"
        case pointsPrice = "points_price"
    }

    public func toDomain() -> TrySeeGate {
        let resolvedAccess = TrySeeRules.access(status: status ?? TrySeeRules.statusFree)
        return TrySeeGate(
            access: resolvedAccess,
            trySeeSeconds: tryseeSeconds ?? 0,
            canUpgrade: canVip.map { $0 == 1 },
            canRedeemPoints: canPoints.map { $0 == 1 },
            canWatchAd: (canAd ?? 0) == 1,
            pointsPrice: pointsPrice ?? 0
        )
    }
}

/// 单集积分买断解锁 DTO（POST v1.shortPlay/unlock）。
public struct UnlockEpisodeDto: Decodable, Sendable {
    public let unlocked: Bool?
    public let pointsBalance: Int?
    public let pointsPrice: Int?

    private enum CodingKeys: String, CodingKey {
        case unlocked
        case pointsBalance = "points_balance"
        case pointsPrice = "points_price"
    }

    public func toDomain() -> EpisodeUnlockResult {
        EpisodeUnlockResult(
            unlocked: unlocked ?? false,
            pointsBalance: pointsBalance ?? 0,
            pointsPrice: pointsPrice ?? 0
        )
    }
}

/// 直投激励视频会话 DTO（POST v1.ad/session）。
public struct AdSessionDto: Decodable, Sendable {
    public let token: String?
    public let seconds: Int?
    public let videoUrl: String?

    private enum CodingKeys: String, CodingKey {
        case token, seconds
        case videoUrl = "video_url"
    }

    public func toDomain() -> AdRewardSession {
        AdRewardSession(
            token: token ?? "",
            seconds: seconds ?? 0,
            videoURL: videoUrl ?? ""
        )
    }
}

/// 直投激励视频完成核销 DTO（POST v1.ad/complete）。
public struct AdCompleteDto: Decodable, Sendable {
    public let unlocked: Int?
}
