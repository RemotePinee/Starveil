import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格 AI 选片助手：品牌极光底 + 原生透明顶栏 + 毛玻璃对话卡与输入胶囊。
public struct AssistantScreen: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var viewModel: AssistantViewModel
    private let onSelectVod: (Int) -> Void

    public init(
        repository: AssistantRepository? = nil,
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        _viewModel = StateObject(wrappedValue: AssistantViewModel(repository: repository))
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        VStack(spacing: 0) {
            conversationArea
            inputBar
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .navigationTitle("星幕 AI")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(.hidden, for: .navigationBar)
        .toolbar(.hidden, for: .tabBar)
        #endif
        .toolbar {
            if !viewModel.isEmptyState {
                ToolbarItem(placement: .primaryAction) {
                    Button("新对话") { viewModel.reset() }
                        .font(.subheadline.weight(.medium))
                }
            }
        }
    }

    @ViewBuilder
    private var conversationArea: some View {
        if viewModel.isEmptyState {
            GeometryReader { proxy in
                ScrollView {
                    VStack {
                        Spacer(minLength: 16)
                        AssistantEmptyState { viewModel.ask($0) }
                        Spacer(minLength: 16)
                    }
                    .frame(minHeight: proxy.size.height)
                }
            }
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(alignment: .leading, spacing: 18) {
                    ForEach(viewModel.history) { turn in
                        turnBlock(
                            question: turn.question,
                            answer: turn.answer,
                            cards: turn.cards,
                            error: turn.error
                        )
                    }
                    if !viewModel.question.isEmpty {
                        turnBlock(
                            question: viewModel.question,
                            answer: viewModel.answer,
                            cards: viewModel.cards,
                            error: viewModel.errorMessage
                        )
                    }
                }
                .padding(DesignSpacingToken.md)
            }
        }
    }

    private func turnBlock(
        question: String,
        answer: String,
        cards: [AssistantCard],
        error: String?
    ) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Spacer()
                Text(question)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(theme.onPrimary)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(theme.brandGradient, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            }
            if !answer.isEmpty {
                Text(answer)
                    .font(.subheadline)
                    .foregroundStyle(theme.textPrimary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DesignSpacingToken.md)
                    .starveilGlassCard(cornerRadius: 18)
            }
            if !cards.isEmpty {
                AssistantCardsRail(
                    cards: cards,
                    wishlistHits: viewModel.wishlistHits,
                    onSelectVod: onSelectVod,
                    onRequestWishlist: { viewModel.requestWishlist($0) }
                )
            }
            if let error {
                Text(error)
                    .font(.caption)
                    .foregroundStyle(theme.badge)
            }
        }
    }

    private var inputBar: some View {
        HStack(spacing: 10) {
            TextField("描述剧情、演员或想看的风格…", text: $viewModel.input)
                .textFieldStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.vertical, 12)
                .starveilGlassCapsule()
                .foregroundStyle(theme.textPrimary)
                .onSubmit { viewModel.send() }

            Button {
                if viewModel.isLoading {
                    viewModel.stop()
                } else {
                    viewModel.send()
                }
            } label: {
                Image(systemName: viewModel.isLoading ? "stop.fill" : "arrow.up")
                    .font(.subheadline.weight(.bold))
                    .foregroundStyle(theme.onPrimary)
                    .frame(width: 42, height: 42)
                    .background(theme.brandGradient, in: Circle())
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }
}
