import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 意见反馈页（对接 GET/POST v1.gbook，采用悬浮液态玻璃输入栏）。
struct UserFeedbackView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    let repository: UserCenterRepository

    @State private var feedbacks: [FeedbackItem] = []
    @State private var isLoading = true
    @State private var isSubmitting = false
    @State private var draft = ""
    @State private var notice: String?
    @State private var noticeIsError = false

    var body: some View {
        feedbackBody
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .safeAreaInset(edge: .bottom) { composerBar }
            .brandPage()
            .starveilPageHeader("意见反馈")
            .task { await loadFeedbacks() }
    }

    @ViewBuilder
    private var feedbackBody: some View {
        if isLoading {
            ProgressView().tint(theme.onImage)
        } else if feedbacks.isEmpty {
            StarveilStatusView(
                title: "暂无反馈记录",
                message: "遇到播放问题或功能建议，随时在下方留言",
                systemImage: "bubble.left.and.bubble.right"
            )
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(spacing: DesignSpacingToken.sm) {
                    ForEach(feedbacks) { item in
                        VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                            Text(item.nickName)
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(theme.onImageFaint)
                            Text(item.content)
                                .font(.subheadline)
                                .foregroundStyle(theme.onImage)
                        }
                        .padding(DesignSpacingToken.md)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .starveilLiquidGlassSurface(cornerRadius: 20)
                    }
                }
                .padding(.horizontal, DesignSpacingToken.lg)
                .padding(.vertical, DesignSpacingToken.md)
            }
            .starveilHeaderScrollTracking()
            .scrollDismissesKeyboard(.interactively)
        }
    }

    private var composerBar: some View {
        let canSend = !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !isSubmitting
        return VStack(spacing: DesignSpacingToken.xs) {
            if let notice {
                Text(notice)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(noticeIsError ? theme.badge : theme.brandGold)
            }
            HStack(spacing: DesignSpacingToken.xs) {
                TextField("写下你的问题或建议…", text: $draft)
                    .textFieldStyle(.plain)
                    .font(.subheadline)
                    .foregroundStyle(theme.onImage)
                    .tint(theme.onImage)
                    .padding(.leading, DesignSpacingToken.md)
                    .frame(height: 44)
                Button {
                    Task { await submit() }
                } label: {
                    Group {
                        if isSubmitting {
                            ProgressView().controlSize(.mini).tint(theme.onImageFaint)
                        } else {
                            Image(systemName: "arrow.up")
                                .font(.subheadline.weight(.bold))
                                .foregroundStyle(canSend ? theme.ctaForeground : theme.onImageFaint)
                        }
                    }
                    .frame(width: 34, height: 34)
                    .background(canSend ? theme.ctaBackground : theme.chipBackground, in: Circle())
                }
                .buttonStyle(StarveilButtonPressStyle())
                .disabled(!canSend)
                .padding(.trailing, 5)
            }
            .starveilGlassCapsule()
        }
        .padding(.horizontal, DesignSpacingToken.lg)
        .padding(.vertical, DesignSpacingToken.sm)
    }

    private func loadFeedbacks() async {
        if case let .success(list) = await repository.fetchFeedbacks() {
            feedbacks = list
        }
        isLoading = false
    }

    private func submit() async {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !isSubmitting else { return }
        isSubmitting = true
        defer { isSubmitting = false }
        switch await repository.submitFeedback(content: text) {
        case .success:
            draft = ""
            noticeIsError = false
            notice = "反馈已提交，感谢你的建议"
            await loadFeedbacks()
        case let .failure(error):
            if error.isUnauthorized {
                loginPrompt.show(.general) { Task { await submit() } }
            } else {
                noticeIsError = true
                notice = error.userMessage
            }
        }
    }
}
