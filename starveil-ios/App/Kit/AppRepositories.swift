import CoreNetwork
import Foundation
import StarveilData

struct AppRepositories {
    let startup: StartupRepository
    let vod: VodFeedRepository
    let discovery: VodDiscoveryRepository
    let assistant: AssistantRepository
    let playback: VodPlaybackRepository
    let comments: CommentRepository
    let catalog: LiveCatalogRepository
    let pay: PayOrderRepository
    let session: UserSessionRepository
    let user: UserCenterRepository
    let update: UpdateRepository
    let clientEvents: ClientEventRepository

    static func makeDefault() -> AppRepositories? {
        guard case let .success(appConfig) = StarveilAppConfig.resolve() else {
            return nil
        }
        let cookieStore = KeychainCookieStore()
        let client = ApiClient(
            baseURL: appConfig.apiBaseURL,
            cookieStore: cookieStore,
            signature: ApiSignature(secret: appConfig.apiSignatureSecret)
        )
        let store = SnapshotStore()
        let clientEvents = LiveClientEventRepository(transport: ApiClientEventTransport(apiClient: client))
        let sessionRepo = LiveUserSessionRepository(
            cookieStore: cookieStore,
            snapshotStore: store,
            clientEvents: clientEvents
        )
        return AppRepositories(
            startup: LiveStartupRepository(apiClient: client, snapshotStore: store),
            vod: LiveVodFeedRepository(apiClient: client, snapshotStore: store),
            discovery: LiveVodDiscoveryRepository(apiClient: client, snapshotStore: store),
            assistant: LiveAssistantRepository(apiClient: client),
            playback: LiveVodPlaybackRepository(apiClient: client),
            comments: LiveCommentRepository(apiClient: client),
            catalog: LiveCatalogRepository(apiClient: client),
            pay: LivePayOrderRepository(baseURL: appConfig.apiBaseURL, apiClient: client),
            session: sessionRepo,
            user: LiveUserCenterRepository(
                apiClient: client,
                sessionRepository: sessionRepo,
                snapshotStore: store
            ),
            update: LiveUpdateRepository(baseURL: appConfig.apiBaseURL, apiClient: client),
            clientEvents: clientEvents
        )
    }
}
