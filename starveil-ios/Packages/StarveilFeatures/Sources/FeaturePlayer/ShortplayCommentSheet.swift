import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 短剧竖屏剧场评论抽屉（对齐安卓 `ShortPlayCommentSheet`：就地弹出、不中断视频播放、支持发评、401 弹登录与键盘精准避让）。
struct ShortplayCommentSheet: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.starveilLoginPrompt) private var loginPrompt

    let vodId: Int
    let title: String
    let repository: CommentRepository?
    let onClose: () -> Void

    @State private var comments: [CommentItem] = []
    @State private var isLoading = true
    @State private var draft = ""
    @State private var isSending = false
    @State private var errorMessage: String?
    @State private var keyboardHeight: CGFloat = 0
    @FocusState private var isInputFocused: Bool

    private var sheetHeight: CGFloat {
        keyboardHeight > 0 ? 310 : 460
    }

    var body: some View {
        VStack(spacing: 0) {
            headerRow
            Divider().background(theme.divider.opacity(0.4))
            listArea
            Divider().background(theme.divider.opacity(0.4))
            inputBar
        }
        .frame(maxWidth: .infinity)
        .frame(height: sheetHeight)
        .starveilSmokedLiquidGlassRect(cornerRadius: 26)
        .padding(.horizontal, 10)
        .padding(.bottom, keyboardHeight > 0 ? keyboardHeight + 8 : 16)
        .animation(.easeOut(duration: 0.25), value: keyboardHeight)
        .task(id: vodId) { await loadComments() }
        #if os(iOS)
        .onReceive(
            NotificationCenter.default.publisher(for: UIResponder.keyboardWillChangeFrameNotification)
        ) { note in
            updateKeyboardHeight(from: note)
        }
        .onReceive(
            NotificationCenter.default.publisher(for: UIResponder.keyboardWillHideNotification)
        ) { _ in
            keyboardHeight = 0
        }
        #endif
    }

    private var headerRow: some View {
        HStack {
            Text(comments.isEmpty ? "评论" : "评论（\(comments.count)）")
                .font(.headline.weight(.semibold))
                .foregroundStyle(theme.onImage)
            Spacer()
            Button {
                isInputFocused = false
                onClose()
            } label: {
                Image(systemName: "xmark")
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 30, height: 30)
                    .background(theme.onImage.opacity(0.14), in: Circle())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 14)
        .contentShape(Rectangle())
        .onTapGesture { isInputFocused = false }
    }

    @ViewBuilder
    private var listArea: some View {
        if isLoading && comments.isEmpty {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let errorMessage, comments.isEmpty {
            VStack(spacing: 8) {
                Text(errorMessage)
                    .font(.footnote)
                    .foregroundStyle(theme.onImageSubtle)
                Button("重试") { Task { await loadComments() } }
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if comments.isEmpty {
            VStack(spacing: 6) {
                Image(systemName: "bubble.left.and.bubble.right")
                    .font(.title2)
                    .foregroundStyle(theme.onImageFaint)
                Text("还没有评论，来发表第一条吧")
                    .font(.footnote)
                    .foregroundStyle(theme.onImageSubtle)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .contentShape(Rectangle())
            .onTapGesture { isInputFocused = false }
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(alignment: .leading, spacing: 14) {
                    ForEach(comments) { item in
                        commentRow(item)
                    }
                }
                .padding(.horizontal, 18)
                .padding(.vertical, 14)
            }
            .scrollDismissesKeyboard(.interactively)
        }
    }

    private func commentRow(_ item: CommentItem) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(item.userName.isEmpty ? "观众" : item.userName)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageSubtle)
                Spacer()
                if item.createdAt > 0 {
                    Text(formatTimestamp(item.createdAt))
                        .font(.caption2)
                        .foregroundStyle(theme.onImageFaint)
                }
            }
            Text(item.content)
                .font(.subheadline)
                .foregroundStyle(theme.onImage)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    private var inputBar: some View {
        HStack(spacing: 10) {
            TextField(
                "",
                text: $draft,
                prompt: Text("说点什么…").foregroundColor(theme.onImageFaint)
            )
            .focused($isInputFocused)
            .font(.subheadline)
            .foregroundStyle(theme.onImage)
            .tint(theme.onImage)
            .submitLabel(.send)
            .onSubmit { Task { await submitComment() } }
            .padding(.horizontal, 14)
            .frame(height: 38)
            .background(theme.onImage.opacity(0.12), in: Capsule())

            Button {
                Task { await submitComment() }
            } label: {
                Text(isSending ? "发送中" : "发送")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.ctaForeground)
                    .padding(.horizontal, 14)
                    .frame(height: 38)
                    .background(
                        draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                            ? theme.onImage.opacity(0.25)
                            : theme.ctaBackground,
                        in: Capsule()
                    )
            }
            .buttonStyle(.plain)
            .disabled(isSending || draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }
}

private extension ShortplayCommentSheet {
    #if os(iOS)
    func updateKeyboardHeight(from notification: Notification) {
        guard let frame = notification.userInfo?[UIResponder.keyboardFrameEndUserInfoKey] as? CGRect else {
            return
        }
        let windowScene = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive })
            ?? UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.first
        let screenHeight = windowScene?.screen.bounds.height ?? frame.maxY
        let overlap = max(0, screenHeight - frame.minY)
        keyboardHeight = overlap > 20 ? overlap : 0
    }
    #endif

    func loadComments() async {
        guard let repository else {
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        let res = await repository.fetchComments(vodId: vodId, page: 1)
        isLoading = false
        switch res {
        case let .success(page):
            comments = page.list
        case let .failure(error):
            errorMessage = error.userMessage
        }
    }

    private static let commentTimeFormat: Date.VerbatimFormatStyle = {
        let hour = Date.FormatStyle.Symbol.VerbatimHour.twoDigits(clock: .twentyFourHour, hourCycle: .zeroBased)
        return Date.VerbatimFormatStyle(
            format: "\(month: .twoDigits)-\(day: .twoDigits) \(hour: hour):\(minute: .twoDigits)",
            timeZone: .current,
            calendar: .current
        )
    }()

    func formatTimestamp(_ epoch: Int) -> String {
        Date(timeIntervalSince1970: TimeInterval(epoch)).formatted(Self.commentTimeFormat)
    }

    func submitComment() async {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !isSending, let repository else { return }
        isSending = true
        let res = await repository.postComment(vodId: vodId, content: text)
        isSending = false
        switch res {
        case .success:
            draft = ""
            isInputFocused = false
            await loadComments()
        case let .failure(error):
            if error.isUnauthorized {
                isInputFocused = false
                loginPrompt.show(.comment) {
                    Task { await submitComment() }
                }
            } else {
                errorMessage = error.userMessage
            }
        }
    }
}
