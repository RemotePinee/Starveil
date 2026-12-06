import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo 风格讨论区：液态玻璃输入胶囊 + 未登录 401 弹登录框并保留草稿自动续发。
struct DetailCommentsView: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt
    @ObservedObject var viewModel: DetailViewModel

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            composerRow
            if let notice = viewModel.actionNotice, !notice.isEmpty {
                Text(notice)
                    .font(.caption)
                    .foregroundStyle(theme.badge)
            }
            if viewModel.comments.isEmpty {
                VStack(spacing: 8) {
                    Image(systemName: "bubble.left.and.bubble.right")
                        .font(.title2)
                        .foregroundStyle(theme.onImageFaint)
                    Text("暂无评论，快来抢沙发吧")
                        .font(.subheadline)
                        .foregroundStyle(theme.onImageSubtle)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 36)
                .starveilGlassCard(cornerRadius: 18)
            } else {
                ForEach(viewModel.comments) { item in
                    commentCard(item)
                }
                if viewModel.hasMoreComments {
                    Button("加载更多评论") {
                        Task { await viewModel.loadMoreComments() }
                    }
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
                    .starveilGlassCapsule()
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 20)
    }

    private var composerRow: some View {
        HStack(spacing: 10) {
            TextField("说点什么吧…", text: $viewModel.commentDraft)
                .textFieldStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.vertical, 11)
                .starveilGlassCapsule()
                .foregroundStyle(theme.textPrimary)
                .onSubmit { Task { await handleSubmit() } }

            Button("发送") {
                Task { await handleSubmit() }
            }
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(theme.ctaForeground)
            .padding(.horizontal, 18)
            .padding(.vertical, 11)
            .background(theme.ctaBackground, in: Capsule())
            .buttonStyle(.plain)
        }
    }

    private func handleSubmit() async {
        let outcome = await viewModel.submitComment()
        if outcome == .unauthorized {
            loginPrompt.show(.comment) {
                Task { _ = await viewModel.submitComment() }
            }
        }
    }

    private func commentCard(_ item: CommentItem) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(item.userName)
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.onImage)
                Spacer()
                if item.upCount > 0 {
                    Label("\(item.upCount)", systemImage: "hand.thumbsup")
                        .font(.caption2)
                        .foregroundStyle(theme.onImageFaint)
                }
            }
            if !item.replyToContent.isEmpty {
                Text("回复 @\(item.replyToName): \(item.replyToContent)")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageSubtle)
                    .padding(DesignSpacingToken.xs)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(theme.glassFill, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            Text(item.content)
                .font(.subheadline)
                .foregroundStyle(theme.onImage.opacity(0.88))
        }
        .padding(DesignSpacingToken.md)
        .frame(maxWidth: .infinity, alignment: .leading)
        .starveilGlassCard(cornerRadius: 16)
    }
}
