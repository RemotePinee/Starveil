import CoreModel
import CoreNetwork
import Foundation
import StarveilData

enum StarveilTabIcon {
    static func systemName(for tab: BottomTabSpec) -> String {
        switch tab.icon.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "home": return "house.fill"
        case "rank": return "chart.bar.fill"
        case "vip", "member": return "crown.fill"
        case "user", "mine": return "person.fill"
        case "topic": return "number"
        case "shortplay": return "play.rectangle.fill"
        case "live": return "dot.radiowaves.left.and.right"
        default: return "square.grid.2x2.fill"
        }
    }
}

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

    static func makeDefault() -> AppRepositories? {
        guard case let .success(appConfig) = StarveilAppConfig.resolve() else {
            return nil
        }
        let cookieStore = KeychainCookieStore()
        let client = ApiClient(baseURL: appConfig.apiBaseURL, cookieStore: cookieStore)
        let store = SnapshotStore()
        let sessionRepo = LiveUserSessionRepository(cookieStore: cookieStore, snapshotStore: store)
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
            )
        )
    }
}
