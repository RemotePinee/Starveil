import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格专题详情页：动态氛围背景 + 透明原生导航栏 + 柔焦融底头图 + 3 列 JellyGo 海报墙。
public struct TopicDetailScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var detail: TopicDetail?
    @State private var isLoading = true
    @State private var errorMessage: String?
    @State private var ambientOwner = UUID()

    private let topicId: String
    private let repository: TopicRepository?
    private let onSelectVod: (Int) -> Void

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    public init(
        topicId: String,
        repository: TopicRepository? = nil,
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        self.topicId = topicId
        self.repository = repository
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        contentBody
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .ambientPage()
            #if os(iOS)
            .toolbarBackground(.hidden, for: .navigationBar)
            .toolbar(.hidden, for: .tabBar)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .onAppear { AmbientStore.shared.detailDidAppear() }
            .onDisappear {
                AmbientStore.shared.pop(owner: ambientOwner)
                AmbientStore.shared.detailDidDisappear()
            }
            .task { await load() }
            .task(id: detail?.coverURL) { await syncAmbient() }
    }

    @ViewBuilder
    private var contentBody: some View {
        if isLoading && detail == nil {
            ProgressView().tint(theme.onImage)
        } else if let errorMessage, detail == nil {
            StarveilStatusView(title: "专题加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await load() }
            }
        } else if let detail {
            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 20) {
                    heroHeader(detail)
                    if !detail.content.isEmpty {
                        Text(detail.content)
                            .font(.subheadline)
                            .foregroundStyle(theme.onImageSubtle)
                            .padding(.horizontal, 20)
                    }
                    vodGrid(detail.vods)
                }
                .padding(.bottom, 64)
            }
            .ignoresSafeArea(edges: .top)
            .starveilHideTopScrollEdgeEffect()
        }
    }

    private func heroHeader(_ detail: TopicDetail) -> some View {
        ZStack(alignment: .bottomLeading) {
            StarveilPosterImage(urlString: detail.coverURL, cornerRadius: 0)
                .frame(maxWidth: .infinity)
                .frame(height: 300)
                .clipped()
                .overlay {
                    Rectangle()
                        .fill(.ultraThinMaterial)
                        .environment(\.colorScheme, .dark)
                        .mask(
                            LinearGradient(
                                stops: [
                                    .init(color: Color.clear, location: 0.45),
                                    .init(color: theme.onImage, location: 0.85)
                                ],
                                startPoint: .top,
                                endPoint: .bottom
                            )
                        )
                }
                .mask(
                    LinearGradient(
                        stops: [
                            .init(color: theme.onImage, location: 0.0),
                            .init(color: theme.onImage, location: 0.65),
                            .init(color: Color.clear, location: 1.0)
                        ],
                        startPoint: .top,
                        endPoint: .bottom
                    )
                )
                .starveilBackgroundExtension()

            Text(detail.name)
                .font(.title.weight(.bold))
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 20)
                .padding(.bottom, 16)
        }
    }

    private func vodGrid(_ vods: [VodSummary]) -> some View {
        LazyVGrid(columns: columns, spacing: 14) {
            ForEach(vods) { vod in
                let sourceId = "topic-\(topicId)-\(vod.id)"
                Button {
                    StarveilZoomContext.announce(vodId: vod.id, sourceId: sourceId)
                    onSelectVod(vod.id)
                } label: {
                    VStack(alignment: .leading, spacing: 5) {
                        ZStack(alignment: .bottomLeading) {
                            StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 10)
                                .aspectRatio(2.0 / 3.0, contentMode: .fit)
                            LinearGradient(
                                colors: [Color.clear, theme.onImageSurface.opacity(0.75)],
                                startPoint: .center,
                                endPoint: .bottom
                            )
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                            Text(vod.name)
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(theme.onImage)
                                .lineLimit(2)
                                .padding(.horizontal, 6)
                                .padding(.bottom, 6)
                        }
                        .shadow(color: theme.posterShadow, radius: 6, y: 3)
                        .starveilZoomSource(sourceId)

                        let sub = vod.remarks.isEmpty ? vod.year : vod.remarks
                        if !sub.isEmpty {
                            Text(sub)
                                .font(.caption2)
                                .foregroundStyle(theme.onImageFaint)
                                .lineLimit(1)
                        }
                    }
                }
                .buttonStyle(.plain)
            }
        }
        .padding(.horizontal, 20)
    }

    private func syncAmbient() async {
        guard let url = detail?.coverURL, !url.isEmpty else { return }
        if let palette = await StarveilArtworkAmbient.palette(for: url) {
            AmbientStore.shared.push(palette, owner: ambientOwner)
        }
    }

    private func load() async {
        guard let repository else {
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        switch await repository.fetchTopicDetail(topicId: topicId) {
        case let .success(loaded): detail = loaded
        case let .failure(error): errorMessage = "\(error)"
        }
        isLoading = false
    }
}
