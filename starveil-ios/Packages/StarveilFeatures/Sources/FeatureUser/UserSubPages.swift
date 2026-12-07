import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格我的收藏页：品牌极光背景 + 3 列电影海报网格。
struct UserFavoritesView: View {
    @Environment(\.starveilTheme) private var theme
    let repository: UserCenterRepository
    let onSelectVod: (Int) -> Void

    @State private var items: [UserFavoriteItem] = []
    @State private var isLoading = true

    var body: some View {
        Group {
            if isLoading {
                ProgressView().tint(theme.onImage)
            } else if items.isEmpty {
                StarveilStatusView(title: "暂无收藏", message: "在影片详情页点击收藏即可加入这里")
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
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("我的收藏")
        .task {
            if case let .success(list) = await repository.fetchFavorites(page: 1) {
                items = list
            }
            isLoading = false
        }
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
        .buttonStyle(.plain)
    }
}

/// JellyGo 风格观看记录页：品牌极光背景 + 玻璃行列表。
struct UserHistoryView: View {
    @Environment(\.starveilTheme) private var theme
    let items: [UserHistoryItem]
    let onSelectVod: (Int) -> Void

    var body: some View {
        Group {
            if items.isEmpty {
                StarveilStatusView(title: "暂无观看记录", message: "播放影片后将自动记录进度")
            } else {
                ScrollView(showsIndicators: false) {
                    LazyVStack(spacing: 12) {
                        ForEach(items) { item in
                            Button { onSelectVod(item.vodId) } label: {
                                HStack(spacing: 14) {
                                    StarveilPosterImage(urlString: item.vodPic, cornerRadius: 10)
                                        .frame(width: 112, height: 64)
                                    VStack(alignment: .leading, spacing: 4) {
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
                                .starveilGlassCard(cornerRadius: 18, bordered: false)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(DesignSpacingToken.lg)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("观看记录")
    }
}

/// 每日签到与积分任务页。
struct UserTasksSignView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository

    @State private var signStatus: SignStatus?
    @State private var tasks: [UserTaskItem] = []
    @State private var notice: String?

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 16) {
                signCard
                if let notice {
                    Text(notice)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(theme.brandGold)
                }
                Text("每日任务")
                    .font(.title3.weight(.bold))
                    .foregroundStyle(theme.onImage)
                ForEach(tasks) { task in
                    taskRow(task)
                }
            }
            .padding(DesignSpacingToken.lg)
        }
        .brandPage()
        .starveilPageHeader("签到与任务")
        .task { await reload() }
    }

    private var signCard: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text("当前积分：\(signStatus?.points ?? 0)")
                    .font(.headline.weight(.bold))
                    .foregroundStyle(theme.onImage)
                Text("每日签到可领 \(signStatus?.signPoints ?? 20) 积分")
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
            }
            Spacer()
            Button(signStatus?.signed == true ? "今日已签" : "立即签到") {
                Task { await handleSign() }
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(signStatus?.signed == true ? theme.onImageSubtle : theme.onPrimary)
            .padding(.horizontal, 16)
            .padding(.vertical, 9)
            .background {
                if signStatus?.signed == true {
                    Capsule().fill(theme.chipBackground)
                } else {
                    Capsule().fill(theme.brandGradient)
                }
            }
            .buttonStyle(.plain)
            .disabled(signStatus?.signed == true)
        }
        .padding(DesignSpacingToken.md)
        .starveilGlassCard(cornerRadius: 22, bordered: false)
    }

    private func taskRow(_ task: UserTaskItem) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(task.title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                Text("奖励 +\(task.points) 积分 · 进度 \(task.progress)/\(task.target)")
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
            }
            Spacer()
            if task.claimed {
                Text("已领取")
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
            } else if task.done {
                Button("领取") {
                    Task { await handleClaim(key: task.key) }
                }
                .font(.caption.weight(.bold))
                .foregroundStyle(theme.onPrimary)
                .padding(.horizontal, 14)
                .padding(.vertical, 6)
                .background(theme.brandGradient, in: Capsule())
                .buttonStyle(.plain)
            } else {
                Text("未完成")
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
            }
        }
        .padding(DesignSpacingToken.md)
        .starveilGlassCard(cornerRadius: 18, bordered: false)
    }

    private func handleSign() async {
        switch await repository.performSign() {
        case let .success(msg):
            notice = msg
            await reload()
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await handleSign() } }
            } else {
                notice = error.userMessage
            }
        }
    }

    private func handleClaim(key: String) async {
        switch await repository.claimTask(key: key) {
        case let .success(msg):
            notice = msg
            await reload()
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await handleClaim(key: key) } }
            } else {
                notice = error.userMessage
            }
        }
    }

    private func reload() async {
        if case let .success(status) = await repository.fetchSignStatus() {
            signStatus = status
        }
        if case let .success(list) = await repository.fetchTasks() {
            tasks = list
        }
    }
}

/// 站内消息页。
struct UserMessagesView: View {
    @Environment(\.starveilTheme) private var theme
    let repository: UserCenterRepository
    @State private var messages: [UserMessageItem] = []

    var body: some View {
        Group {
            if messages.isEmpty {
                StarveilStatusView(title: "暂无消息", message: "系统通知与活动消息会显示在这里")
            } else {
                ScrollView(showsIndicators: false) {
                    LazyVStack(spacing: 12) {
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
                            .starveilGlassCard(cornerRadius: 18, bordered: false)
                            .onTapGesture {
                                Task { _ = await repository.markMessageRead(id: msg.id) }
                            }
                        }
                    }
                    .padding(DesignSpacingToken.lg)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("站内消息")
        .task {
            if case let .success(list) = await repository.fetchMessages() {
                messages = list
            }
        }
    }
}

/// 意见反馈页。
struct UserFeedbackView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository
    @State private var feedbacks: [FeedbackItem] = []
    @State private var draft = ""
    @State private var notice: String?

    var body: some View {
        VStack(spacing: 0) {
            ScrollView(showsIndicators: false) {
                LazyVStack(spacing: 12) {
                    ForEach(feedbacks) { item in
                        VStack(alignment: .leading, spacing: 4) {
                            Text(item.nickName)
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(theme.onImageSubtle)
                            Text(item.content)
                                .font(.subheadline)
                                .foregroundStyle(theme.onImage)
                        }
                        .padding(DesignSpacingToken.md)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .starveilGlassCard(cornerRadius: 18, bordered: false)
                    }
                }
                .padding(DesignSpacingToken.lg)
            }

            VStack(spacing: 8) {
                if let notice {
                    Text(notice).font(.caption).foregroundStyle(theme.brandGold)
                }
                HStack(spacing: 10) {
                    TextField("写下你的问题或建议…", text: $draft)
                        .textFieldStyle(.plain)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                        .starveilGlassCapsule()
                        .foregroundStyle(theme.onImage)
                    Button("提交") {
                        Task { await submit() }
                    }
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onPrimary)
                    .padding(.horizontal, 18)
                    .padding(.vertical, 12)
                    .background(theme.brandGradient, in: Capsule())
                    .buttonStyle(.plain)
                }
            }
            .padding(DesignSpacingToken.md)
            .background(.regularMaterial)
        }
        .brandPage()
        .starveilPageHeader("意见反馈")
        .task {
            if case let .success(list) = await repository.fetchFeedbacks() {
                feedbacks = list
            }
        }
    }

    private func submit() async {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else { return }
        switch await repository.submitFeedback(content: text) {
        case .success:
            draft = ""
            notice = "反馈已提交"
            if case let .success(list) = await repository.fetchFeedbacks() {
                feedbacks = list
            }
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await submit() } }
            } else {
                notice = error.userMessage
            }
        }
    }
}
