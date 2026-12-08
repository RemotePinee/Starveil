import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 原生 iOS 26 无边框未登录引导视图（直接呼吸于深空极光画布之上，摒弃笨重外框与白底块状图标）。
struct UserLoginRequiredView: View {
    @Environment(\.starveilTheme) private var theme
    let icon: String
    let title: String
    let message: String
    let onLogin: () -> Void

    var body: some View {
        VStack(spacing: DesignSpacingToken.md) {
            ZStack {
                Circle()
                    .fill(theme.primary.opacity(0.14))
                    .frame(width: 84, height: 84)
                    .blur(radius: 24)
                Image(systemName: icon)
                    .font(.system(size: 28, weight: .light))
                    .symbolRenderingMode(.hierarchical)
                    .foregroundStyle(theme.onImage.opacity(0.9))
                    .frame(width: 72, height: 72)
                    .starveilGlassCircle(clear: true)
            }
            .padding(.bottom, DesignSpacingToken.xxs)

            VStack(spacing: DesignSpacingToken.xs) {
                Text(title)
                    .font(.title3.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .multilineTextAlignment(.center)
                Text(message)
                    .font(.subheadline)
                    .foregroundStyle(theme.onImageFaint)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: 260)
            }

            Button("登录账号", action: onLogin)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(theme.ctaForeground)
                .padding(.horizontal, DesignSpacingToken.xxl)
                .frame(height: 44)
                .background(theme.ctaBackground, in: Capsule())
                .buttonStyle(StarveilButtonPressStyle())
                .padding(.top, DesignSpacingToken.xs)
        }
        .padding(.horizontal, DesignSpacingToken.xl)
        .offset(y: -28)
    }
}

/// 每日签到与积分任务页（完整对接 GET/POST v1.user/sign & v1.user/task）。
struct UserTasksSignView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository

    @State private var signStatus: SignStatus?
    @State private var tasks: [UserTaskItem] = []
    @State private var isLoading = true
    @State private var isSubmitting = false
    @State private var requiresLogin = false
    @State private var errorMessage: String?
    @State private var notice: String?
    @State private var noticeIsError = false

    var body: some View {
        Group {
            if isLoading {
                ProgressView().tint(theme.onImage)
            } else if requiresLogin {
                UserLoginRequiredView(
                    icon: "calendar.badge.checkmark",
                    title: "登录后查看签到与任务",
                    message: "每日签到与观影任务积分将自动累计至你的账户"
                ) {
                    loginPrompt.show(.general) { Task { await reload() } }
                }
            } else if let errorMessage, signStatus == nil && tasks.isEmpty {
                StarveilStatusView(
                    title: "加载失败",
                    message: errorMessage,
                    systemImage: "wifi.exclamationmark",
                    retryTitle: "重试"
                ) {
                    Task { await reload() }
                }
            } else {
                contentList
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("签到与任务")
        .task { await reload() }
    }

    private var contentList: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: DesignSpacingToken.lg) {
                signHeroCard
                if let notice {
                    HStack(spacing: DesignSpacingToken.xs) {
                        Image(systemName: noticeIsError ? "exclamationmark.circle.fill" : "checkmark.circle.fill")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(noticeIsError ? theme.badge : theme.brandGold)
                        Text(notice)
                            .font(.footnote.weight(.medium))
                            .foregroundStyle(theme.onImage)
                    }
                    .padding(.horizontal, DesignSpacingToken.md)
                    .padding(.vertical, DesignSpacingToken.sm)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .starveilLiquidGlassSurface(cornerRadius: AppShape.lg)
                }
                tasksSection
            }
            .padding(.horizontal, DesignSpacingToken.lg)
            .padding(.top, DesignSpacingToken.sm)
            .padding(.bottom, DesignSpacingToken.xxl)
        }
        .starveilHeaderScrollTracking()
        .refreshable { await reload() }
    }
}

private extension UserTasksSignView {
    var signHeroCard: some View {
        let signPts = signStatus?.signPoints ?? 0
        let isSigned = signStatus?.signed == true
        let subtitle = signPts > 0 ? "每日签到 +\(signPts) 积分" : "坚持每日签到可获得积分"
        return HStack(alignment: .center, spacing: DesignSpacingToken.md) {
            VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                Text("当前可用积分")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImageFaint)
                Text("\(signStatus?.points ?? 0)")
                    .font(.system(size: 34, weight: .bold, design: .rounded))
                    .monospacedDigit()
                    .foregroundStyle(theme.onImage)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
            }
            Spacer(minLength: 0)
            Button {
                Task { await handleSign() }
            } label: {
                HStack(spacing: DesignSpacingToken.xxs) {
                    if isSigned {
                        Image(systemName: "checkmark")
                            .font(.caption.weight(.bold))
                    }
                    Text(isSigned ? "今日已签" : "立即签到")
                        .font(.subheadline.weight(.semibold))
                }
                .foregroundStyle(isSigned ? theme.onImageFaint : theme.ctaForeground)
                .padding(.horizontal, DesignSpacingToken.md)
                .frame(height: 40)
                .background {
                    if isSigned {
                        Capsule().fill(theme.chipBackground)
                    } else {
                        Capsule().fill(theme.ctaBackground)
                    }
                }
            }
            .buttonStyle(StarveilButtonPressStyle())
            .disabled(isSigned || isSubmitting)
        }
        .padding(DesignSpacingToken.lg)
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl)
    }

    var tasksSection: some View {
        VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
            Text("每日任务")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(theme.onImageFaint)
                .padding(.leading, DesignSpacingToken.xxs)

            if tasks.isEmpty {
                Text("今日暂无可参与的积分任务")
                    .font(.subheadline)
                    .foregroundStyle(theme.onImageFaint)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DesignSpacingToken.md)
                    .starveilLiquidGlassSurface(cornerRadius: AppShape.xl)
            } else {
                VStack(spacing: DesignSpacingToken.none) {
                    ForEach(Array(tasks.enumerated()), id: \.element.id) { idx, task in
                        if idx > 0 {
                            Rectangle()
                                .fill(theme.divider)
                                .frame(height: 0.5)
                                .padding(.leading, 56)
                        }
                        taskRow(task)
                    }
                }
                .starveilLiquidGlassSurface(cornerRadius: AppShape.xl)
            }
        }
    }

    func taskRow(_ task: UserTaskItem) -> some View {
        let ratio = task.target > 0 ? min(1.0, Double(task.progress) / Double(task.target)) : 0
        return HStack(spacing: DesignSpacingToken.sm) {
            Image(systemName: taskIcon(for: task))
                .font(.system(size: 16, weight: .medium))
                .symbolRenderingMode(.hierarchical)
                .foregroundStyle(theme.onImage.opacity(0.88))
                .frame(width: 34, height: 34)
                .background(theme.chipBackground, in: Circle())

            VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                HStack(spacing: DesignSpacingToken.xs) {
                    Text(task.title)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                    Text("+\(task.points)")
                        .font(.caption2.weight(.semibold))
                        .foregroundStyle(theme.brandGold)
                }
                Text(formattedProgress(task))
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
                GeometryReader { proxy in
                    ZStack(alignment: .leading) {
                        Capsule().fill(theme.chipBackground)
                        Capsule()
                            .fill(task.claimed || task.done ? theme.success : theme.onImage.opacity(0.72))
                            .frame(width: max(0, proxy.size.width * ratio))
                    }
                }
                .frame(height: 3)
                .padding(.top, 2)
            }

            Spacer(minLength: DesignSpacingToken.xs)
            taskTrailingStatus(task)
        }
        .padding(.horizontal, DesignSpacingToken.md)
        .padding(.vertical, 14)
    }

    @ViewBuilder
    func taskTrailingStatus(_ task: UserTaskItem) -> some View {
        if task.claimed {
            Text("已领取")
                .font(.caption.weight(.medium))
                .foregroundStyle(theme.onImageFaint)
        } else if task.done {
            Button("领取") {
                Task { await handleClaim(key: task.key) }
            }
            .font(.caption.weight(.bold))
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, 14)
            .frame(height: 30)
            .background(theme.ctaBackground, in: Capsule())
            .buttonStyle(StarveilButtonPressStyle())
            .disabled(isSubmitting)
        } else {
            Text("进行中")
                .font(.caption)
                .foregroundStyle(theme.onImageFaint)
        }
    }

    func taskIcon(for task: UserTaskItem) -> String {
        if task.title.contains("签到") { return "calendar" }
        if task.title.contains("观看") { return "play.fill" }
        if task.title.contains("分享") { return "square.and.arrow.up" }
        return "star.fill"
    }

    func formattedProgress(_ task: UserTaskItem) -> String {
        if task.target >= 60 {
            let doneMin = task.progress / 60
            let targetMin = task.target / 60
            return "今日进度 \(doneMin)/\(targetMin) 分钟"
        }
        return "今日进度 \(task.progress)/\(task.target)"
    }

    func handleSign() async {
        guard !isSubmitting else { return }
        isSubmitting = true
        defer { isSubmitting = false }
        switch await repository.performSign() {
        case let .success(msg):
            noticeIsError = false
            notice = msg
            await reload()
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await handleSign() } }
            } else {
                noticeIsError = true
                notice = error.userMessage
            }
        }
    }

    func handleClaim(key: String) async {
        guard !isSubmitting else { return }
        isSubmitting = true
        defer { isSubmitting = false }
        switch await repository.claimTask(key: key) {
        case let .success(msg):
            noticeIsError = false
            notice = msg
            await reload()
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await handleClaim(key: key) } }
            } else {
                noticeIsError = true
                notice = error.userMessage
            }
        }
    }

    func reload() async {
        if signStatus == nil && tasks.isEmpty { isLoading = true }
        requiresLogin = false
        errorMessage = nil

        async let signRes = repository.fetchSignStatus()
        async let taskRes = repository.fetchTasks()
        let signOutcome = await signRes
        let taskOutcome = await taskRes

        switch signOutcome {
        case let .success(status):
            signStatus = status
        case let .failure(error):
            if error.isUnauthorized {
                requiresLogin = true
            } else {
                errorMessage = error.userMessage
            }
        }

        switch taskOutcome {
        case let .success(list):
            tasks = list
        case let .failure(error):
            if error.isUnauthorized {
                requiresLogin = true
            } else if errorMessage == nil {
                errorMessage = error.userMessage
            }
        }
        isLoading = false
    }
}
