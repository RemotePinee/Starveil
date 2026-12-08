import CoreCommon
import CoreModel
import CoreNetwork
import Foundation

/// 用户中心与认证仓储契约（登录/注册/设备登录/资料/签到/任务/收藏/历史/消息/反馈）。
public protocol UserCenterRepository: Sendable {
    func login(userName: String, password: String) async -> AppResult<UserDetail>
    func register(
        userName: String,
        password: String,
        passwordConfirm: String,
        inviteCode: String
    ) async -> AppResult<Void>
    func deviceLogin(token: String, deviceName: String, recovery: String) async -> AppResult<String>
    func fetchDetail() async -> AppResult<UserDetail>
    func fetchSignStatus() async -> AppResult<SignStatus>
    func performSign() async -> AppResult<String>
    func fetchTasks() async -> AppResult<[UserTaskItem]>
    func claimTask(key: String) async -> AppResult<String>
    func fetchFavorites(page: Int) async -> AppResult<[UserFavoriteItem]>
    func fetchWatchHistory() async -> AppResult<[UserHistoryItem]>
    func fetchMessages() async -> AppResult<[UserMessageItem]>
    func markMessageRead(id: Int) async -> AppResult<Void>
    func fetchFeedbacks() async -> AppResult<[FeedbackItem]>
    func submitFeedback(content: String) async -> AppResult<Void>
    func updateNickName(_ nickName: String) async -> AppResult<Void>
    func logout() async
}

public final class LiveUserCenterRepository: UserCenterRepository, Sendable {
    private let apiClient: ApiClient
    private let sessionRepository: LiveUserSessionRepository
    private let snapshotStore: SnapshotStore

    public init(
        apiClient: ApiClient,
        sessionRepository: LiveUserSessionRepository,
        snapshotStore: SnapshotStore
    ) {
        self.apiClient = apiClient
        self.sessionRepository = sessionRepository
        self.snapshotStore = snapshotStore
    }

    public func login(userName: String, password: String) async -> AppResult<UserDetail> {
        let res: AppResult<UserDetailDto> = await apiClient.sendForm(
            path: ApiPaths.login,
            fields: ["user_name": userName, "user_pwd": password]
        )
        switch res {
        case let .success(dto):
            await snapshotStore.clearAll()
            await snapshotStore.write(key: "auth_user", value: dto.toAuthUser())
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func register(
        userName: String,
        password: String,
        passwordConfirm: String,
        inviteCode: String
    ) async -> AppResult<Void> {
        await apiClient.sendVoid(
            path: ApiPaths.register,
            fields: [
                "user_name": userName,
                "user_pwd": password,
                "user_pwd2": passwordConfirm,
                "uid": inviteCode
            ]
        )
    }

    public func deviceLogin(token: String, deviceName: String, recovery: String) async -> AppResult<String> {
        let res: AppResult<DeviceLoginDto> = await apiClient.sendForm(
            path: ApiPaths.deviceLogin,
            fields: [
                "device_token": token,
                "device_name": deviceName,
                "recovery": recovery
            ]
        )
        switch res {
        case let .success(dto):
            // 只清理旧账号快照，资料由调用方（`UserDeviceSignIn`）登录取一次，
            // 避免同一次登录打两遍 `/user/detail`（对齐安卓 `createDeviceSession`）。
            await snapshotStore.clearAll()
            let issued = dto.token?.trimmingCharacters(in: .whitespacesAndNewlines)
            return .success((issued?.isEmpty == false ? issued : nil) ?? token)
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchDetail() async -> AppResult<UserDetail> {
        let generation = await snapshotStore.currentGeneration()
        let res: AppResult<UserDetailDto> = await apiClient.request(path: ApiPaths.userDetail)
        switch res {
        case let .success(dto):
            await snapshotStore.write(key: "auth_user", value: dto.toAuthUser(), expectedGeneration: generation)
            return .success(dto.toDomain())
        case let .failure(error):
            return .failure(error)
        }
    }

    public func fetchSignStatus() async -> AppResult<SignStatus> {
        let res: AppResult<SignStatusDto> = await apiClient.request(path: ApiPaths.sign)
        switch res {
        case let .success(dto): return .success(dto.toDomain())
        case let .failure(error): return .failure(error)
        }
    }

    public func performSign() async -> AppResult<String> {
        let res: AppResult<ScoreEarnedDto> = await apiClient.sendForm(path: ApiPaths.sign, fields: [:])
        switch res {
        case let .success(dto): return .success("签到成功，获得 \(dto.score ?? "0") 积分")
        case let .failure(error): return .failure(error)
        }
    }

    public func fetchTasks() async -> AppResult<[UserTaskItem]> {
        let res: AppResult<TaskListDto> = await apiClient.request(path: ApiPaths.taskList)
        switch res {
        case let .success(dto): return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error): return .failure(error)
        }
    }

    public func claimTask(key: String) async -> AppResult<String> {
        let res: AppResult<ScoreEarnedDto> = await apiClient.sendForm(
            path: ApiPaths.taskList,
            fields: ["key": key]
        )
        switch res {
        case let .success(dto): return .success("领取成功，+\(dto.score ?? "0") 积分")
        case let .failure(error): return .failure(error)
        }
    }

    public func fetchFavorites(page: Int) async -> AppResult<[UserFavoriteItem]> {
        let res: AppResult<FavListDto> = await apiClient.request(
            path: ApiPaths.favs,
            query: [
                URLQueryItem(name: "page", value: String(page)),
                URLQueryItem(name: "limit", value: "20")
            ]
        )
        switch res {
        case let .success(dto): return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error): return .failure(error)
        }
    }

    public func fetchWatchHistory() async -> AppResult<[UserHistoryItem]> {
        let res: AppResult<VideoProgressListDto> = await apiClient.request(path: ApiPaths.videoProgressList)
        switch res {
        case let .success(dto): return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error): return .failure(error)
        }
    }

    public func fetchMessages() async -> AppResult<[UserMessageItem]> {
        let res: AppResult<MessageListDto> = await apiClient.request(path: ApiPaths.messages)
        switch res {
        case let .success(dto): return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error): return .failure(error)
        }
    }

    public func markMessageRead(id: Int) async -> AppResult<Void> {
        await apiClient.sendVoid(path: ApiPaths.messageRead, fields: ["ids": String(id)])
    }

    public func fetchFeedbacks() async -> AppResult<[FeedbackItem]> {
        let res: AppResult<FeedbackListDto> = await apiClient.request(path: ApiPaths.feedback)
        switch res {
        case let .success(dto): return .success((dto.list ?? []).map { $0.toDomain() })
        case let .failure(error): return .failure(error)
        }
    }

    public func submitFeedback(content: String) async -> AppResult<Void> {
        await apiClient.sendVoid(path: ApiPaths.feedback, fields: ["content": content])
    }

    public func updateNickName(_ nickName: String) async -> AppResult<Void> {
        await apiClient.sendVoid(path: ApiPaths.userProfile, fields: ["user_nick_name": nickName])
    }

    public func logout() async {
        await sessionRepository.logout()
    }
}
