import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格专题精选页：品牌极光氛围背景 + 16:9 宽屏影院卡片 + VariableBlurView 玻璃底栏。
public struct TopicScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var topics: [TopicItem] = []
    @State private var isLoading = true
    @State private var errorMessage: String?

    private let repository: TopicRepository?
    private let onSelectTopic: (TopicItem) -> Void

    public init(
        repository: TopicRepository? = nil,
        onSelectTopic: @escaping (TopicItem) -> Void = { _ in }
    ) {
        self.repository = repository
        self.onSelectTopic = onSelectTopic
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text("专题精选")
                .font(.largeTitle.weight(.bold))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 20)
                .padding(.top, 10)

            ZStack {
                contentBody
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .brandPage()
        #if os(iOS)
        .toolbar(.hidden, for: .navigationBar)
        #endif
        .task { await load() }
    }

    @ViewBuilder
    private var contentBody: some View {
        if isLoading && topics.isEmpty {
            ProgressView().tint(theme.onImage)
        } else if let errorMessage, topics.isEmpty {
            StarveilStatusView(title: "专题加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await load() }
            }
        } else if topics.isEmpty {
            StarveilStatusView(title: "暂无专题", message: "稍后再来查看")
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(spacing: 16) {
                    ForEach(topics) { topic in
                        topicBannerCard(topic)
                    }
                }
                .padding(.horizontal, 20)
                .padding(.bottom, 100)
            }
            .refreshable { await load() }
        }
    }

    private func topicBannerCard(_ topic: TopicItem) -> some View {
        Button { onSelectTopic(topic) } label: {
            ZStack(alignment: .bottomLeading) {
                StarveilPosterImage(urlString: topic.coverURL, cornerRadius: 14)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)

                VariableBlurView(maxBlurRadius: 12, direction: .bottomToTop)
                    .frame(height: 86)
                    .allowsHitTesting(false)

                LinearGradient(
                    colors: [Color.clear, theme.onImageSurface.opacity(0.84)],
                    startPoint: .center,
                    endPoint: .bottom
                )
                .allowsHitTesting(false)

                VStack(alignment: .leading, spacing: 4) {
                    Text(topic.name)
                        .font(.headline.weight(.bold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if !topic.blurb.isEmpty {
                        Text(topic.blurb)
                            .font(.caption)
                            .foregroundStyle(theme.onImageSubtle)
                            .lineLimit(2)
                    }
                }
                .padding(DesignSpacingToken.md)
            }
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .strokeBorder(theme.glassBorder, lineWidth: 0.5)
            )
            .shadow(color: theme.posterShadow, radius: 8, y: 4)
        }
        .buttonStyle(.plain)
    }

    private func load() async {
        guard let repository else {
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        switch await repository.fetchTopics() {
        case let .success(list): topics = list
        case let .failure(error): errorMessage = "\(error)"
        }
        isLoading = false
    }
}
