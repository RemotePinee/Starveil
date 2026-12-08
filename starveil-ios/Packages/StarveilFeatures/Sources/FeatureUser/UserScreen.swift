import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

enum UserRoute: Hashable {
    case favorites
    case history
    case tasks
    case messages
    case feedback
}

/// 个人中心后台策略配置（控制 `UserScreen.init` 参数个数 <= 5）。
public struct UserFeatureConfig: Sendable, Equatable {
    public let memberEnabled: Bool
    public let shortplay: ShortplayConfig
    public let authPolicy: AuthPolicyConfig

    public init(
        memberEnabled: Bool = true,
        shortplay: ShortplayConfig = .empty,
        authPolicy: AuthPolicyConfig = .default
    ) {
        self.memberEnabled = memberEnabled
        self.shortplay = shortplay
        self.authPolicy = authPolicy
    }
}

/// 个人中心导航动作集合（控制 `UserScreen.init` 参数个数 <= 5）。
@MainActor
public struct UserNavigationActions {
    public let onOpenPay: () -> Void
    public let onSelectVod: (Int) -> Void
    public let onSelectHistory: (UserHistoryItem) -> Void
    public let onSignedOut: () -> Void

    public init(
        onOpenPay: @escaping () -> Void = {},
        onSelectVod: @escaping (Int) -> Void = { _ in },
        onSelectHistory: ((UserHistoryItem) -> Void)? = nil,
        onSignedOut: @escaping () -> Void = {}
    ) {
        self.onOpenPay = onOpenPay
        self.onSelectVod = onSelectVod
        self.onSelectHistory = onSelectHistory ?? { onSelectVod($0.vodId) }
        self.onSignedOut = onSignedOut
    }
}

/// JellyGo `SettingsView` 1:1 复刻：品牌极光背景 + 64pt 渐变头像顶栏 + 26pt 金边 Pro 横幅 + 2×2 玻璃磁贴 + 56pt 缩进分组行。
public struct UserScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilCheckUpdate) private var checkUpdate
    @State private var detail: UserDetail?
    @State private var history: [UserHistoryItem] = []
    @State private var showAuthSheet = false
    @State private var showRenameAlert = false
    @State private var showLogoutConfirm = false
    @State private var nickDraft = ""
    @State private var hasLoadedInitial = false
    @State private var renameError: String?
    @State private var isCheckingUpdate = false
    @State private var updateNotice: String?

    private let repository: UserCenterRepository?
    private let sessionRepository: UserSessionRepository?
    private let featureConfig: UserFeatureConfig
    private let actions: UserNavigationActions

    public init(
        repository: UserCenterRepository? = nil,
        sessionRepository: UserSessionRepository? = nil,
        featureConfig: UserFeatureConfig = UserFeatureConfig(),
        actions: UserNavigationActions = UserNavigationActions()
    ) {
        self.repository = repository
        self.sessionRepository = sessionRepository
        self.featureConfig = featureConfig
        self.actions = actions
    }

    public var body: some View {
        dashboardScrollContent
            .brandPage()
            .starveilPageHeader("个人中心", revealsTitleOnScroll: true)
            .navigationDestination(for: UserRoute.self) { routeDestination($0) }
            .sheet(isPresented: $showAuthSheet) {
                if let repository {
                    UserAuthSheet(
                        repository: repository,
                        authPolicy: featureConfig.authPolicy
                    ) { signedIn in
                        detail = signedIn
                        Task { await loadHistory() }
                    }
                }
            }
            .alert("修改昵称", isPresented: $showRenameAlert) {
                TextField("新昵称", text: $nickDraft)
                Button("保存") { Task { await saveNickName() } }
                Button("取消", role: .cancel) {}
            }
            .confirmationDialog("确定退出当前账号？", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
                Button("退出登录", role: .destructive) { Task { await performLogout() } }
                Button("取消", role: .cancel) {}
            }
            .alert("修改昵称失败", isPresented: Binding(
                get: { renameError != nil },
                set: { if !$0 { renameError = nil } }
            )) {
                Button("好", role: .cancel) { renameError = nil }
            } message: {
                Text(renameError ?? "")
            }
            .alert("版本更新", isPresented: Binding(
                get: { updateNotice != nil },
                set: { if !$0 { updateNotice = nil } }
            )) {
                Button("好", role: .cancel) { updateNotice = nil }
            } message: {
                Text(updateNotice ?? "")
            }
            .task { await loadInitial() }
            .onAppear {
                guard hasLoadedInitial else { return }
                Task { await refreshLiveDetail() }
            }
            .refreshable { await refreshLiveDetail() }
    }

    private var dashboardScrollContent: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
                UserProfileHero(
                    detail: detail,
                    canLogin: repository != nil,
                    onTapLogin: { showAuthSheet = true },
                    onTapRename: {
                        nickDraft = detail?.nickName ?? ""
                        showRenameAlert = true
                    }
                )
                if featureConfig.memberEnabled {
                    UserProBanner(detail: detail, onOpenPay: actions.onOpenPay)
                }
                UserPrimaryTilesGrid(
                    points: detail?.points ?? 0,
                    historyCount: history.count
                )
                UserGroupedRowsCard(
                    viewDuration: detail?.formattedViewDuration ?? "0分钟",
                    versionLabel: currentVersionLabel,
                    isCheckingUpdate: isCheckingUpdate,
                    agreementURL: featureConfig.authPolicy.safeAgreementURL,
                    privacyURL: featureConfig.authPolicy.safePrivacyURL,
                    onCheckUpdate: { Task { await triggerUpdateCheck() } }
                )
                if detail != nil {
                    UserLogoutButton { showLogoutConfirm = true }
                        .padding(.top, DesignSpacingToken.xs)
                }
            }
            .padding(.horizontal, DesignSpacingToken.lg)
            .padding(.top, DesignSpacingToken.xs)
            .padding(.bottom, DesignSpacingToken.xl)
        }
        .starveilHeaderScrollTracking()
    }

    @ViewBuilder
    private func routeDestination(_ route: UserRoute) -> some View {
        if let repository {
            switch route {
            case .favorites:
                UserFavoritesView(repository: repository, onSelectVod: actions.onSelectVod)
            case .history:
                UserHistoryView(
                    repository: repository,
                    initialItems: history,
                    shortplayConfig: featureConfig.shortplay,
                    onSelectHistory: actions.onSelectHistory
                )
            case .tasks:
                UserTasksSignView(repository: repository)
            case .messages:
                UserMessagesView(repository: repository)
            case .feedback:
                UserFeedbackView(repository: repository)
            }
        }
    }
}

private extension UserScreen {
    func loadInitial() async {
        hasLoadedInitial = true
        if let cached = await sessionRepository?.cachedUser() {
            detail = UserDetail(
                userId: cached.userId,
                userName: cached.userName,
                nickName: cached.nickName,
                avatarURL: cached.avatarURL,
                points: cached.points,
                isVIP: cached.isVIP
            )
        }
        await refreshLiveDetail()
    }

    func refreshLiveDetail() async {
        switch await repository?.fetchDetail() {
        case let .success(loaded):
            detail = loaded
            await loadHistory()
        case let .failure(error) where error.isUnauthorized:
            await sessionRepository?.logout()
            detail = nil
            history = []
            actions.onSignedOut()
        default:
            break
        }
    }

    func loadHistory() async {
        if case let .success(list) = await repository?.fetchWatchHistory() {
            history = list
        }
    }

    func saveNickName() async {
        let trimmed = nickDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let repository else { return }
        switch await repository.updateNickName(trimmed) {
        case .success:
            if case let .success(refreshed) = await repository.fetchDetail() {
                detail = refreshed
            }
        case let .failure(error):
            renameError = error.userMessage
        }
    }

    var currentVersionLabel: String {
        let info = AppVersion.currentBundleVersion()
        return "v\(info.name) (\(info.code))"
    }

    func triggerUpdateCheck() async {
        guard !isCheckingUpdate else { return }
        isCheckingUpdate = true
        let message = await checkUpdate.check()
        isCheckingUpdate = false
        if let message, !message.isEmpty {
            updateNotice = message
        }
    }

    func performLogout() async {
        DeviceCredentialStore.suppressSilentSignIn()
        await repository?.logout()
        await sessionRepository?.logout()
        detail = nil
        history = []
        actions.onSignedOut()
    }
}
