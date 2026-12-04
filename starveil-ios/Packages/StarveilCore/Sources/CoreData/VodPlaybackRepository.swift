import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 弹幕发送参数（控制参数个数 <= 5）。
public struct DanmuSendPayload: Sendable {
    public let vodId: Int
    public let sid: Int
    public let nid: Int
    public let text: String
    public let colorHex: String
    public let atSeconds: Int

    public init(vodId: Int, sid: Int, nid: Int, text: String, colorHex: String, atSeconds: Int) {
        self.vodId = vodId
        self.sid = sid
        self.nid = nid
        self.text = text
        self.colorHex = colorHex
        self.atSeconds = atSeconds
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

/// 播放与详情扩展仓储（弹幕、试看判定、云端进度、收藏）。
public protocol VodPlaybackRepository: Sendable {
    func fetchDanmu(vodId: Int, sid: Int, nid: Int) async -> [DanmuItem]
    func sendDanmu(_ payload: DanmuSendPayload) async -> AppResult<Void>
    func checkTrySee(vodId: Int, nid: Int) async -> AppResult<TrySeeGate>
    func fetchProgress(vodId: Int) async -> VideoProgressSnapshot
    func saveProgress(_ payload: ProgressSavePayload) async
    func reportPlay(vodId: Int) async
    func isFavorited(vodId: Int) async -> Bool
    func toggleFavorite(vodId: Int, currentlyFavorited: Bool) async -> AppResult<Bool>
}

public actor LiveVodPlaybackRepository: VodPlaybackRepository {
    private let apiClient: ApiClient

    public init(apiClient: ApiClient) {
        self.apiClient = apiClient
    }

    public func fetchDanmu(vodId: Int, sid: Int, nid: Int) async -> [DanmuItem] {
        let query = [
            URLQueryItem(name: "vod_id", value: String(vodId)),
            URLQueryItem(name: "sid", value: String(sid)),
            URLQueryItem(name: "nid", value: String(nid)),
            URLQueryItem(name: "limit", value: "200"),
            URLQueryItem(name: "after_time", value: "0"),
            URLQueryItem(name: "after_id", value: "0")
        ]
        let res: AppResult<DanmuListDataDto> = await apiClient.request(path: ApiPaths.danmu, query: query)
        return res.valueOrNil?.list?.map { $0.toDomain() } ?? []
    }

    public func sendDanmu(_ payload: DanmuSendPayload) async -> AppResult<Void> {
        let fields: [String: String] = [
            "vod_id": String(payload.vodId),
            "sid": String(payload.sid),
            "nid": String(payload.nid),
            "text": payload.text,
            "color": payload.colorHex,
            "at": String(payload.atSeconds),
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

    public func isFavorited(vodId: Int) async -> Bool {
        let query = [
            URLQueryItem(name: "page", value: "1"),
            URLQueryItem(name: "limit", value: "50"),
            URLQueryItem(name: "ulog_type", value: "2")
        ]
        let res: AppResult<FavoriteListDto> = await apiClient.request(path: ApiPaths.favs, query: query)
        let ids = res.valueOrNil?.list?.compactMap(\.ulogRid) ?? []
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
