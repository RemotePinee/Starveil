import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// iOS 26 原生液态玻璃 AI 选片助手：极光影院底 + 无边界滚动顶栏 + 液态玻璃对话流与一体化悬浮输入胶囊。
public struct AssistantScreen: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var viewModel: AssistantViewModel
    /// 点卡片回调：`vodId` 与它在结果列表里的 1 起序号（埋点用，跳转不等上报）。
    private let onSelectVod: (Int, Int) -> Void

    public init(
        repository: AssistantRepository? = nil,
        onSelectVod: @escaping (Int, Int) -> Void = { _, _ in }
    ) {
        _viewModel = StateObject(wrappedValue: AssistantViewModel(repository: repository))
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        VStack(spacing: 0) {
            conversationArea
            composerBar
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("星幕 AI") {
            if !viewModel.isEmptyState {
                Button {
                    viewModel.reset()
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "square.and.pencil")
                            .font(.caption.weight(.semibold))
                        Text("新对话")
                            .font(.caption.weight(.semibold))
                    }
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 12)
                    .frame(height: 36)
                    .starveilGlassCapsule()
                }
                .buttonStyle(.plain)
            }
        }
        .onDisappear { viewModel.stop() }
    }

    @ViewBuilder
    private var conversationArea: some View {
        if viewModel.isEmptyState {
            GeometryReader { proxy in
                ScrollView(showsIndicators: false) {
                    VStack {
                        Spacer(minLength: 12)
                        AssistantEmptyState { viewModel.ask($0) }
                        Spacer(minLength: 20)
                    }
                    .frame(minHeight: proxy.size.height)
                }
                .starveilHeaderScrollTracking()
                .scrollDismissesKeyboard(.interactively)
            }
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(alignment: .leading, spacing: 20) {
                    ForEach(viewModel.history) { turn in
                        turnBlock(turn: turn, statusText: nil)
                    }
                    if !viewModel.question.isEmpty {
                        let current = AssistantTurn(
                            id: 0,
                            question: viewModel.question,
                            answer: viewModel.answer,
                            cards: viewModel.cards,
                            error: viewModel.errorMessage,
                            degradedReason: viewModel.degradedReason
                        )
                        turnBlock(turn: current, statusText: viewModel.statusText)
                    }
                }
                .padding(.horizontal, DesignSpacingToken.lg)
                .padding(.top, DesignSpacingToken.sm)
                .padding(.bottom, DesignSpacingToken.lg)
            }
            .starveilHeaderScrollTracking()
            .scrollDismissesKeyboard(.interactively)
        }
    }

    private func turnBlock(turn: AssistantTurn, statusText: String?) -> some View {
        VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
            userBubble(turn.question)
            aiAttributionRow(statusText: statusText)
            if let degraded = turn.degradedReason, !degraded.isEmpty {
                noticePill(degraded, color: theme.brandGold)
            }
            if !turn.answer.isEmpty {
                Text(turn.answer)
                    .font(.subheadline)
                    .lineSpacing(4)
                    .foregroundStyle(theme.onImage)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DesignSpacingToken.md)
                    .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: false)
            }
            if !turn.cards.isEmpty {
                AssistantCardsRail(
                    cards: turn.cards,
                    wishlistHits: viewModel.wishlistHits,
                    onSelectVod: onSelectVod,
                    onRequestWishlist: { viewModel.requestWishlist($0) }
                )
            }
            if let error = turn.error {
                noticePill(error, color: theme.badge)
            }
        }
    }

    private func userBubble(_ text: String) -> some View {
        HStack {
            Spacer(minLength: 48)
            Text(text)
                .font(.subheadline.weight(.medium))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, DesignSpacingToken.md)
                .padding(.vertical, 11)
                .starveilLiquidGlassSurface(
                    cornerRadius: 20,
                    tint: theme.primary.opacity(0.28),
                    interactive: false
                )
        }
    }

    private func noticePill(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.caption)
            .foregroundStyle(color)
            .padding(.horizontal, DesignSpacingToken.sm)
            .padding(.vertical, 6)
            .background(color.opacity(0.14), in: Capsule())
    }

    private func aiAttributionRow(statusText: String?) -> some View {
        HStack(spacing: DesignSpacingToken.xs) {
            Image(systemName: "sparkles")
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.brandGold)
            Text("星幕 AI")
                .font(.caption.weight(.semibold))
                .foregroundStyle(theme.onImageFaint)
            if let statusText, !statusText.isEmpty {
                HStack(spacing: 5) {
                    ProgressView().controlSize(.mini).tint(theme.onImageSubtle)
                    Text(statusText)
                        .font(.caption2)
                        .foregroundStyle(theme.onImageSubtle)
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(theme.chipBackground, in: Capsule())
            }
        }
    }

    private var composerBar: some View {
        let canSend = !viewModel.input.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return HStack(spacing: DesignSpacingToken.xs) {
            TextField("描述剧情、演员或想看的风格…", text: $viewModel.input)
                .textFieldStyle(.plain)
                .font(.subheadline)
                .foregroundStyle(theme.onImage)
                .padding(.leading, DesignSpacingToken.md)
                .padding(.vertical, 12)
                .onSubmit { viewModel.send() }

            Button {
                if viewModel.isLoading {
                    viewModel.stop()
                } else {
                    viewModel.send()
                }
            } label: {
                Image(systemName: viewModel.isLoading ? "stop.fill" : "arrow.up")
                    .font(.caption.weight(.bold))
                    .foregroundStyle(viewModel.isLoading || canSend ? theme.ctaForeground : theme.onImageFaint)
                    .frame(width: 36, height: 36)
                    .background(composerButtonFill(canSend: canSend), in: Circle())
            }
            .buttonStyle(StarveilButtonPressStyle())
            .disabled(!viewModel.isLoading && !canSend)
            .padding(.trailing, 5)
        }
        .starveilLiquidGlassCapsule(interactive: false)
        .padding(.horizontal, DesignSpacingToken.lg)
        .padding(.top, DesignSpacingToken.xs)
        .padding(.bottom, DesignSpacingToken.sm)
    }

    private func composerButtonFill(canSend: Bool) -> Color {
        if viewModel.isLoading { return theme.badge }
        return canSend ? theme.ctaBackground : theme.chipBackground
    }
}
