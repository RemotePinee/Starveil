import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 弹幕发送参数（对齐安卓 `DanmuRepository.send`：vod_id/sid/nid/text/at/color/type/client_msg_id）。
public struct DanmuSendPayload: Sendable {
    public let vodId: Int
    public let sid: Int
    public let nid: Int
    public let text: String
    public let colorHex: String
    public let atSeconds: Double
    public let type: Int

    public init(
        vodId: Int,
        sid: Int,
        nid: Int,
        text: String,
        colorHex: String,
        atSeconds: Double,
        type: Int = 0
    ) {
        self.vodId = vodId
        self.sid = sid
        self.nid = nid
        self.text = text
        self.colorHex = colorHex
        self.atSeconds = atSeconds
        self.type = type
    }
}

/// 播放进度上报参数。
public struct ProgressSavePayload: Sendable {
    public let vodId: Int
    public let sourceIndex: Int
    public let episodeIndex: Int
    public let positionSeconds: Int
    public let vodName: String
    public let vodPic: String

    public init(
        vodId: Int,
        sourceIndex: Int,
        episodeIndex: Int,
        positionSeconds: Int,
        vodName: String = "",
        vodPic: String = ""
    ) {
        self.vodId = vodId
        self.sourceIndex = sourceIndex
        self.episodeIndex = episodeIndex
        self.positionSeconds = positionSeconds
        self.vodName = vodName
        self.vodPic = vodPic
    }
}

/// 播放与详情扩展仓储（弹幕、试看判定、单集解锁、直投激励广告、云端进度、观影时长、收藏）。
public protocol VodPlaybackRepository: Sendable {
    func fetchDanmu(vodId: Int, sid: Int, nid: Int) async -> [DanmuItem]
    func sendDanmu(_ payload: DanmuSendPayload) async -> AppResult<Void>
    func checkTrySee(vodId: Int, nid: Int) async -> AppResult<TrySeeGate>
    func unlockEpisode(vodId: Int, episodeIndex: Int) async -> AppResult<EpisodeUnlockResult>
    func startAdSession(vodId: Int, episodeNumber: Int) async -> AppResult<AdRewardSession>
    func reportAdProgress(token: String, positionSeconds: Int) async -> AppResult<Void>
    func completeAdSession(token: String) async -> AppResult<Bool>
    func fetchProgress(vodId: Int) async -> VideoProgressSnapshot
    func saveProgress(_ payload: ProgressSavePayload) async
    func reportPlay(vodId: Int) async
    func reportViewSeconds(_ seconds: Int) async
    func isFavorited(vodId: Int) async -> Bool
    func toggleFavorite(vodId: Int, currentlyFavorited: Bool) async -> AppResult<Bool>
}

public extension VodPlaybackRepository {
    func unlockEpisode(vodId: Int, episodeIndex: Int) async -> AppResult<EpisodeUnlockResult> {
        .failure(.business(code: 0, message: "当前实现不支持单集积分解锁"))
    }
    func startAdSession(vodId: Int, episodeNumber: Int) async -> AppResult<AdRewardSession> {
        .failure(.business(code: 0, message: "当前实现不支持激励视频解锁"))
    }
    func reportAdProgress(token: String, positionSeconds: Int) async -> AppResult<Void> {
        .failure(.business(code: 0, message: "当前实现不支持激励视频上报"))
    }
    func completeAdSession(token: String) async -> AppResult<Bool> {
        .failure(.business(code: 0, message: "当前实现不支持激励视频核销"))
    }
    func reportViewSeconds(_ seconds: Int) async {}
}

public actor LiveVodPlaybackRepository: VodPlaybackRepository {
    private static let danmuPageLimit = 200
    private static let danmuMaxPages = 50
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    /// Keyset 分页拉取整集弹幕（与安卓 `DefaultDanmuRepository.list` 口径 1:1 一致）。
    public func fetchDanmu(vodId: Int, sid: Int, nid: Int) async -> [DanmuItem] {
        var collected: [DanmuItem] = []
        var afterTime: Double = 0
        var afterId = 0

        for _ in 0..<Self.danmuMaxPages {
            let query = [
                URLQueryItem(name: "vod_id", value: String(vodId)),
                URLQueryItem(name: "sid", value: String(sid)),
                URLQueryItem(name: "nid", value: String(nid)),
                URLQueryItem(name: "limit", value: String(Self.danmuPageLimit)),
                URLQueryItem(name: "after_time", value: String(afterTime)),
                URLQueryItem(name: "after_id", value: String(afterId))
            ]
            let res: AppResult<DanmuListDataDto> = await apiClient.request(path: ApiPaths.danmu, query: query)
            guard let page = res.valueOrNil, let list = page.list, !list.isEmpty else {
                break
            }
            let mapped = list.map { $0.toDomain() }
            collected.append(contentsOf: mapped)
            let total = page.total ?? 0
            if list.count < Self.danmuPageLimit || (total > 0 && collected.count >= total) {
                break
            }
            guard let last = mapped.last, last.timeSeconds != afterTime || last.id != afterId else {
                break
            }
            afterTime = last.timeSeconds
            afterId = last.id
        }
        return collected
    }

    public func sendDanmu(_ payload: DanmuSendPayload) async -> AppResult<Void> {
        let color = payload.colorHex.isEmpty ? "#FFFFFF" : payload.colorHex
        let fields: [String: String] = [
            "vod_id": String(payload.vodId),
            "sid": String(payload.sid),
            "nid": String(payload.nid),
            "text": payload.text,
            "color": color,
            "type": String(payload.type),
            "at": String(format: "%.3f", max(0, payload.atSeconds)),
            "client_msg_id": UUID().uuidString
        ]
        return await apiClient.sendVoid(path: ApiPaths.danmuAdd, fields: fields)
    }

    public func checkTrySee(vodId: Int, nid: Int) async -> AppResult<TrySeeGate> {
        let query = [
            URLQueryItem(name: "id", value: String(vodId)),
            URLQueryItem(name: "nid", value: String(nid)),
            URLQueryItem(name: "mid", value: "1")
        ]
        let res: AppResult<TrySeeGateDto> = await apiClient.request(path: ApiPaths.checkVodTrySee, query: query)
        switch res {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func unlockEpisode(vodId: Int, episodeIndex: Int) async -> AppResult<EpisodeUnlockResult> {
        let res: AppResult<UnlockEpisodeDto> = await apiClient.sendForm(
            path: ApiPaths.unlockEpisode,
            fields: ["vod_id": String(vodId), "episode_index": String(max(1, episodeIndex))]
        )
        switch res {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func startAdSession(vodId: Int, episodeNumber: Int) async -> AppResult<AdRewardSession> {
        let res: AppResult<AdSessionDto> = await apiClient.sendForm(
            path: ApiPaths.adSession,
            fields: [
                "vod_id": String(vodId),
                "episode_number": String(max(1, episodeNumber)),
                "slot": "sdk_excitation"
            ]
        )
        switch res {
        case let .success(dto):
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func reportAdProgress(token: String, positionSeconds: Int) async -> AppResult<Void> {
        await apiClient.sendVoid(
            path: ApiPaths.adProgress,
            fields: ["token": token, "position": String(max(0, positionSeconds))]
        )
    }

    public func completeAdSession(token: String) async -> AppResult<Bool> {
        let res: AppResult<AdCompleteDto> = await apiClient.sendForm(
            path: ApiPaths.adComplete,
            fields: ["token": token]
        )
        switch res {
        case let .success(dto):
            return .success((dto.unlocked ?? 0) == 1)
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchProgress(vodId: Int) async -> VideoProgressSnapshot {
        let query = [URLQueryItem(name: "vod_id", value: String(vodId))]
        let res: AppResult<VideoProgressDto> = await apiClient.request(path: ApiPaths.vodProgress, query: query)
        return res.valueOrNil?.toDomain() ?? VideoProgressSnapshot(vodId: vodId)
    }

    public func saveProgress(_ payload: ProgressSavePayload) async {
        let fields: [String: String] = [
            "vod_id": String(payload.vodId),
            "source_index": String(payload.sourceIndex),
            "episode_index": String(payload.episodeIndex),
            "progress": String(payload.positionSeconds),
            "vod_name": payload.vodName,
            "vod_pic": payload.vodPic
        ]
        _ = await apiClient.sendVoid(path: ApiPaths.vodProgress, fields: fields)
    }

    public func reportPlay(vodId: Int) async {
        _ = await apiClient.sendVoid(
            path: ApiPaths.vodPlay,
            fields: ["vod_id": String(vodId)]
        )
    }

    public func reportViewSeconds(_ seconds: Int) async {
        guard seconds > 0 else { return }
        _ = await apiClient.sendVoid(
            path: ApiPaths.viewSeconds,
            fields: ["view_seconds": String(seconds)]
        )
    }

    /// 收藏列表接口返回 `vod_id`（`FavListDto`），非旧 CMS 的 `ulog_rid`。
    public func isFavorited(vodId: Int) async -> Bool {
        let query = [
            URLQueryItem(name: "page", value: "1"),
            URLQueryItem(name: "limit", value: "100")
        ]
        let res: AppResult<FavListDto> = await apiClient.request(path: ApiPaths.favs, query: query)
        let ids = res.valueOrNil?.list?.map(\.vodId) ?? []
        return ids.contains(vodId)
    }

    public func toggleFavorite(vodId: Int, currentlyFavorited: Bool) async -> AppResult<Bool> {
        if currentlyFavorited {
            let query = [
                URLQueryItem(name: "ids", value: String(vodId)),
                URLQueryItem(name: "type", value: "2")
            ]
            let res = await apiClient.sendVoid(path: ApiPaths.ulog, method: "DELETE", query: query)
            switch res {
            case .success:
                return .success(false)
            case let .failure(error):
                return .failure(error)
            }
        }
        let fields = ["id": String(vodId), "mid": "1", "type": "2"]
        let res = await apiClient.sendVoid(path: ApiPaths.ulog, fields: fields)
        switch res {
        case .success:
            return .success(true)
        case let .failure(error):
            return .failure(error)
        }
    }
}
