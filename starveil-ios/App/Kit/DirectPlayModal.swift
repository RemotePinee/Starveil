import CoreCommon
import CoreDesignSystem
import CoreModel
import FeaturePlayer
import FeatureUser
import StarveilData
import SwiftUI

/// 全屏直播标识（用于首页 Hero 「▶ 播放」和「继续观看」直接起播）。
struct DirectPlayToken: Identifiable, Equatable {
    let id: Int
}

/// 首页点击「▶ 播放」直达影院全屏横屏播放器：自动加载详情与断点进度，起播失败可一键切详情页。
struct DirectPlayModalView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilDismissLandscape) private var dismissLandscape
    let vodId: Int
    let repositories: AppRepositories?
    let pauseAd: DirectAdSlot?
    let authPolicy: AuthPolicyConfig
    let onClose: @MainActor @Sendable () -> Void
    let onOpenDetail: @MainActor @Sendable () -> Void
    let onOpenVip: @MainActor @Sendable () -> Void
    let onSignedIn: (UserDetail) -> Void

    @State private var target: PlaybackTarget?
    @State private var errorMessage: String?

    var body: some View {
        StarveilModalLoginHost(
            userRepository: repositories?.user,
            authPolicy: authPolicy,
            onSignedIn: onSignedIn
        ) {
            ZStack {
                theme.onImageSurface.ignoresSafeArea()
                if let target {
                    PlayerStageView(
                        target: target,
                        repository: repositories?.playback,
                        pauseAd: pauseAd,
                        onBack: onClose,
                        onOpenVip: onOpenVip
                    )
                } else if let errorMessage {
                    StarveilStatusView(
                        title: "无法起播",
                        message: errorMessage,
                        retryTitle: "查看详情",
                        onRetry: openDetailModal
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .overlay(alignment: .topLeading) { closeButton }
                } else {
                    VStack(spacing: DesignSpacingToken.md) {
                        ProgressView().controlSize(.large).tint(theme.onImage)
                        Text("正在解析播放线路…")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(theme.onImageSubtle)
                    }
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    // 先撑满整屏再叠关闭键：叠在内容上时 overlay 只有内容那么大，
                    // 关闭键会正好压在加载指示与文案上（topLeading 落到了居中的内容框里）。
                    .overlay(alignment: .topLeading) { closeButton }
                }
            }
        }
        .task(id: vodId) { await resolveTarget() }
    }

    private var closeButton: some View {
        StarveilGlassCircleButton(systemName: "xmark", size: 44, action: closeModal)
            .padding(DesignSpacingToken.lg)
    }

    private func closeModal() {
        dismissLandscape(then: { onClose() })
    }

    private func openDetailModal() {
        dismissLandscape(then: { onOpenDetail() })
    }

    private func resolveTarget() async {
        guard let repos = repositories else {
            errorMessage = "未初始化播放仓储"
            return
        }
        async let detailRes = repos.vod.fetchDetail(vodId: vodId)
        async let progressRes = repos.playback.fetchProgress(vodId: vodId)

        switch await detailRes {
        case let .success(detail):
            let progress = await progressRes
            let srcIdx = detail.sources.indices.contains(progress.sourceIndex) ? progress.sourceIndex : 0
            guard detail.sources.indices.contains(srcIdx) else {
                errorMessage = "该影片暂无可播放线路"
                return
            }
            let source = detail.sources[srcIdx]
            let epIdx = source.episodes.indices.contains(progress.episodeIndex) ? progress.episodeIndex : 0
            guard source.episodes.indices.contains(epIdx) else {
                errorMessage = "该线路暂无可播剧集"
                return
            }
            target = PlaybackTarget(
                vodId: detail.id,
                vodName: detail.name,
                vodPic: detail.coverURL,
                sourceIndex: srcIdx,
                episodeIndex: epIdx,
                source: source,
                episode: source.episodes[epIdx],
                resumeSeconds: progress.progressSeconds,
                allSources: detail.sources
            )
        case let .failure(error):
            errorMessage = error.userMessage
        }
    }
}

/// 挂在全屏 Cover（如全屏播放器）上的独立登录弹层宿主，确保全屏态下触发 401 也能直接弹出登录框。
struct StarveilModalLoginHost<Content: View>: View {
    let userRepository: UserCenterRepository?
    var authPolicy: AuthPolicyConfig = .default
    let onSignedIn: (UserDetail) -> Void
    @ViewBuilder let content: () -> Content

    @State private var activeReason: StarveilLoginReason?
    @State private var pendingAction: StarveilLoginPrompt.Completion?

    var body: some View {
        content()
            .environment(\.starveilLoginPrompt, StarveilLoginPrompt { reason, completion in
                activeReason = reason
                pendingAction = completion
            })
            .sheet(
                item: $activeReason,
                onDismiss: { pendingAction = nil },
                content: { reason in
                    if let userRepository {
                        UserAuthSheet(
                            repository: userRepository,
                            subtitle: reason.subtitle,
                            authPolicy: authPolicy
                        ) { detail in
                            onSignedIn(detail)
                            let resume = pendingAction
                            pendingAction = nil
                            resume?()
                        }
                    }
                }
            )
    }
}
