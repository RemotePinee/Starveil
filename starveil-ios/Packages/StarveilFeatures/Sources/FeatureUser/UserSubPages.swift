import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格我的收藏页：品牌极光背景 + 3 列电影海报网格（区分未登录 / 空态 / 失败重试）。
struct UserFavoritesView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository
    let onSelectVod: (Int) -> Void

    @State private var items: [UserFavoriteItem] = []
    @State private var isLoading = true
    @State private var requiresLogin = false
    @State private var errorMessage: String?

    var body: some View {
        Group {
            if isLoading {
                ProgressView().tint(theme.onImage)
            } else if requiresLogin {
                UserLoginRequiredView(
                    icon: "heart.fill",
                    title: "登录后查看我的收藏",
                    message: "跨设备自动同步你的收藏片单与追剧进度"
                ) {
                    loginPrompt.show(.favorite) { Task { await load() } }
                }
            } else if let errorMessage, items.isEmpty {
                StarveilStatusView(
                    title: "加载失败",
                    message: errorMessage,
                    systemImage: "wifi.exclamationmark",
                    retryTitle: "重试"
                ) {
                    Task { await load() }
                }
            } else if items.isEmpty {
                StarveilStatusView(
                    title: "暂无收藏",
                    message: "在影片详情页点击收藏即可加入这里",
                    systemImage: "heart"
                )
            } else {
                ScrollView(showsIndicators: false) {
                    LazyVGrid(
                        columns: Array(repeating: GridItem(.flexible(), spacing: 12), count: 3),
                        spacing: 14
                    ) {
                        ForEach(items) { item in
                            favoriteCard(item)
                        }
                    }
                    .padding(DesignSpacingToken.lg)
                }
                .refreshable { await load() }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("我的收藏")
        .task { await load() }
    }

    private func load() async {
        if items.isEmpty { isLoading = true }
        requiresLogin = false
        errorMessage = nil
        switch await repository.fetchFavorites(page: 1) {
        case let .success(list):
            items = list
        case let .failure(error):
            if error.isUnauthorized {
                requiresLogin = true
            } else {
                errorMessage = error.userMessage
            }
        }
        isLoading = false
    }

    private func favoriteCard(_ item: UserFavoriteItem) -> some View {
        Button { onSelectVod(item.vodId) } label: {
            ZStack(alignment: .bottomLeading) {
                StarveilPosterImage(urlString: item.posterURL, cornerRadius: 10)
                    .aspectRatio(2 / 3, contentMode: .fit)
                LinearGradient(
                    colors: [Color.clear, theme.onImageSurface.opacity(0.75)],
                    startPoint: .center,
                    endPoint: .bottom
                )
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                Text(item.title)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(2)
                    .padding(.horizontal, 6)
                    .padding(.bottom, 6)
            }
            .shadow(color: theme.posterShadow, radius: 6, y: 3)
        }
        .buttonStyle(StarveilCardPressStyle())
    }
}

/// JellyGo 风格观看记录页：主动拉取后端最新进度并支持未登录引导与下拉刷新。
struct UserHistoryView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository
    let initialItems: [UserHistoryItem]
    let onSelectVod: (Int) -> Void

    @State private var items: [UserHistoryItem]
    @State private var isLoading = false
    @State private var requiresLogin = false
    @State private var errorMessage: String?

    init(
        repository: UserCenterRepository,
        initialItems: [UserHistoryItem],
        onSelectVod: @escaping (Int) -> Void
    ) {
        self.repository = repository
        self.initialItems = initialItems
        self.onSelectVod = onSelectVod
        self._items = State(initialValue: initialItems)
    }

    var body: some View {
        Group {
            if isLoading && items.isEmpty {
                ProgressView().tint(theme.onImage)
            } else if requiresLogin {
                UserLoginRequiredView(
                    icon: "clock.arrow.circlepath",
                    title: "登录后查看观看记录",
                    message: "自动同步你每一集的播放进度，换设备也能续播"
                ) {
                    loginPrompt.show(.general) { Task { await load() } }
                }
            } else if let errorMessage, items.isEmpty {
                StarveilStatusView(
                    title: "加载失败",
                    message: errorMessage,
                    systemImage: "wifi.exclamationmark",
                    retryTitle: "重试"
                ) {
                    Task { await load() }
                }
            } else if items.isEmpty {
                StarveilStatusView(
                    title: "暂无观看记录",
                    message: "播放影片后将自动记录进度",
                    systemImage: "clock.arrow.circlepath"
                )
            } else {
                historyList
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("观看记录")
        .task { await load() }
    }

    private var historyList: some View {
        ScrollView(showsIndicators: false) {
            LazyVStack(spacing: DesignSpacingToken.sm) {
                ForEach(items) { item in
                    Button { onSelectVod(item.vodId) } label: {
                        HStack(spacing: 14) {
                            StarveilPosterImage(urlString: item.vodPic, cornerRadius: 10)
                                .frame(width: 112, height: 64)
                            VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                                Text(item.vodName)
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundStyle(theme.onImage)
                                    .lineLimit(1)
                                Text(item.progressLabel)
                                    .font(.caption)
                                    .foregroundStyle(theme.onImageSubtle)
                            }
                            Spacer()
                            Image(systemName: "play.circle.fill")
                                .font(.title3)
                                .foregroundStyle(theme.onImageSubtle)
                        }
                        .padding(DesignSpacingToken.sm)
                        .contentShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                        .starveilLiquidGlassSurface(cornerRadius: 20, interactive: true)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(DesignSpacingToken.lg)
        }
        .refreshable { await load() }
    }

    private func load() async {
        if items.isEmpty { isLoading = true }
        requiresLogin = false
        errorMessage = nil
        switch await repository.fetchWatchHistory() {
        case let .success(list):
            items = list
        case let .failure(error):
            if error.isUnauthorized {
                requiresLogin = true
            } else {
                errorMessage = error.userMessage
            }
        }
        isLoading = false
    }
}

/// 站内消息页（完整对接 GET v1.main/messages 与 POST v1.main/messageRead）。
struct UserMessagesView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository

    @State private var messages: [UserMessageItem] = []
    @State private var isLoading = true
    @State private var requiresLogin = false
    @State private var errorMessage: String?

    var body: some View {
        Group {
            if isLoading {
                ProgressView().tint(theme.onImage)
            } else if requiresLogin {
                UserLoginRequiredView(
                    icon: "bell.fill",
                    title: "登录后查看站内消息",
                    message: "及时接收系统通知、活动公告与更新提醒"
                ) {
                    loginPrompt.show(.general) { Task { await load() } }
                }
            } else if let errorMessage, messages.isEmpty {
                StarveilStatusView(
                    title: "加载失败",
                    message: errorMessage,
                    systemImage: "wifi.exclamationmark",
                    retryTitle: "重试"
                ) {
                    Task { await load() }
                }
            } else if messages.isEmpty {
                StarveilStatusView(
                    title: "暂无消息",
                    message: "系统通知与活动消息会显示在这里",
                    systemImage: "bell"
                )
            } else {
                messageList
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("站内消息")
        .task { await load() }
    }

    private var messageList: some View {
        ScrollView(showsIndicators: false) {
            LazyVStack(spacing: DesignSpacingToken.sm) {
                ForEach(messages) { msg in
                    VStack(alignment: .leading, spacing: 6) {
                        HStack {
                            Text(msg.title)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(theme.onImage)
                            Spacer()
                            if !msg.isRead {
                                Circle()
                                    .fill(theme.badge)
                                    .frame(width: 8, height: 8)
                            }
                        }
                        Text(msg.content)
                            .font(.caption)
                            .foregroundStyle(theme.onImageSubtle)
                    }
                    .padding(DesignSpacingToken.md)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .contentShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                    .starveilLiquidGlassSurface(cornerRadius: 20, interactive: true)
                    .onTapGesture {
                        Task { await markRead(msg) }
                    }
                }
            }
            .padding(DesignSpacingToken.lg)
        }
        .refreshable { await load() }
    }

    private func load() async {
        if messages.isEmpty { isLoading = true }
        requiresLogin = false
        errorMessage = nil
        switch await repository.fetchMessages() {
        case let .success(list):
            messages = list
        case let .failure(error):
            if error.isUnauthorized {
                requiresLogin = true
            } else {
                errorMessage = error.userMessage
            }
        }
        isLoading = false
    }

    private func markRead(_ msg: UserMessageItem) async {
        guard !msg.isRead else { return }
        if case .success = await repository.markMessageRead(id: msg.id),
           let idx = messages.firstIndex(where: { $0.id == msg.id }) {
            messages[idx] = UserMessageItem(
                id: msg.id,
                title: msg.title,
                content: msg.content,
                isRead: true,
                createdAt: msg.createdAt
            )
        }
    }
}
