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

/// JellyGo `SettingsView` 1:1 复刻：品牌极光背景 + 64pt 渐变头像顶栏 + 26pt 金边 Pro 横幅 + 2×2 玻璃磁贴 + 56pt 缩进分组行。
public struct UserScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var detail: UserDetail?
    @State private var history: [UserHistoryItem] = []
    @State private var showAuthSheet = false
    @State private var showRenameAlert = false
    @State private var nickDraft = ""

    private let repository: UserCenterRepository?
    private let sessionRepository: UserSessionRepository?
    private let memberEnabled: Bool
    private let onOpenPay: () -> Void
    private let onSelectVod: (Int) -> Void

    public init(
        repository: UserCenterRepository? = nil,
        sessionRepository: UserSessionRepository? = nil,
        memberEnabled: Bool = true,
        onOpenPay: @escaping () -> Void = {},
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        self.repository = repository
        self.sessionRepository = sessionRepository
        self.memberEnabled = memberEnabled
        self.onOpenPay = onOpenPay
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 18) {
                    profileHeader
                    if memberEnabled {
                        UserProBanner(detail: detail, onOpenPay: onOpenPay)
                    }
                    UserPrimaryTilesGrid(
                        points: detail?.points ?? 0,
                        gold: detail?.gold ?? "0",
                        historyCount: history.count
                    )
                    if !history.isEmpty {
                        UserHistoryRailView(history: history, onSelectVod: onSelectVod)
                    }
                    UserGroupedRowsCard(
                        canRename: detail != nil,
                        viewDuration: detail?.formattedViewDuration ?? "0分钟",
                        onRename: {
                            nickDraft = detail?.nickName ?? ""
                            showRenameAlert = true
                        },
                        onLogout: detail != nil ? { Task { await performLogout() } } : nil
                    )
                }
                .padding(.horizontal, 20)
                .padding(.top, 12)
                .padding(.bottom, 104)
            }
            .brandPage()
            #if os(iOS)
            .toolbar(.hidden, for: .navigationBar)
            #endif
            .navigationDestination(for: UserRoute.self) { routeDestination($0) }
            .sheet(isPresented: $showAuthSheet) {
                if let repository {
                    UserAuthSheet(repository: repository) { signedIn in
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
            .task { await loadInitial() }
        }
    }

    private var profileHeader: some View {
        HStack(spacing: 14) {
            ZStack {
                Circle()
                    .fill(theme.brandGradient)
                    .frame(width: 64, height: 64)
                if let initial = profileInitial {
                    Text(initial)
                        .font(.system(size: 26, weight: .bold))
                        .foregroundStyle(theme.onPrimary)
                } else {
                    Image(systemName: "person.fill")
                        .font(.system(size: 26, weight: .semibold))
                        .foregroundStyle(theme.onPrimary)
                }
            }

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    Text(detail?.nickName ?? "未登录")
                        .font(.title2.weight(.bold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if detail?.isVIP == true {
                        Text("VIP")
                            .font(.system(size: 10, weight: .heavy))
                            .foregroundStyle(theme.ctaForeground)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(theme.goldGradient, in: Capsule())
                    }
                }
                Text(detail?.formattedEndTime ?? "登录同步观影记录、收藏与会员权益")
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
                    .lineLimit(1)
            }

            Spacer(minLength: 0)

            if detail == nil && repository != nil {
                Button("登录") { showAuthSheet = true }
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.ctaForeground)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 9)
                    .background(theme.ctaBackground, in: Capsule())
                    .buttonStyle(.plain)
            } else if detail != nil {
                StarveilGlassCircleButton(systemName: "pencil", size: 38) {
                    nickDraft = detail?.nickName ?? ""
                    showRenameAlert = true
                }
            }
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
        .onTapGesture {
            if detail == nil && repository != nil { showAuthSheet = true }
        }
    }

    private var profileInitial: String? {
        guard let name = detail?.nickName.trimmingCharacters(in: .whitespacesAndNewlines),
              let first = name.first else {
            return nil
        }
        return String(first).uppercased()
    }

    @ViewBuilder
    private func routeDestination(_ route: UserRoute) -> some View {
        if let repository {
            switch route {
            case .favorites:
                UserFavoritesView(repository: repository, onSelectVod: onSelectVod)
            case .history:
                UserHistoryView(items: history, onSelectVod: onSelectVod)
            case .tasks:
                UserTasksSignView(repository: repository)
            case .messages:
                UserMessagesView(repository: repository)
            case .feedback:
                UserFeedbackView(repository: repository)
            }
        }
    }

    private func loadInitial() async {
        if let cached = await sessionRepository?.cachedUser() {
            detail = UserDetail(
                userId: cached.userId,
                userName: cached.userName,
                nickName: cached.nickName,
                points: cached.points,
                isVIP: cached.isVIP
            )
        }
        if case let .success(loaded) = await repository?.fetchDetail() {
            detail = loaded
            await loadHistory()
        }
    }

    private func loadHistory() async {
        if case let .success(list) = await repository?.fetchWatchHistory() {
            history = list
        }
    }

    private func saveNickName() async {
        let trimmed = nickDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let repository else { return }
        if case .success = await repository.updateNickName(trimmed),
           case let .success(refreshed) = await repository.fetchDetail() {
            detail = refreshed
        }
    }

    private func performLogout() async {
        await repository?.logout()
        await sessionRepository?.logout()
        detail = nil
        history = []
    }
}
