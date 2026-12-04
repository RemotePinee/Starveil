import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `ItemDetailView` 剧集与推荐区：毛玻璃线路下拉胶囊 + 横向剧集卡（红框高亮）+ 海报推荐轨。
struct DetailVideoTabView: View {
    @Environment(\.starveilTheme) private var theme
    @ObservedObject var viewModel: DetailViewModel
    let detail: VodDetail
    let onPlayEpisode: () -> Void
    let onSelectRecommend: (Int) -> Void
    @State private var showAllEpisodesSheet = false

    var body: some View {
        VStack(alignment: .leading, spacing: 28) {
            sourceAndEpisodesSection
            recommendationsRail
        }
        .sheet(isPresented: $showAllEpisodesSheet) {
            allEpisodesSheet
        }
    }

    @ViewBuilder
    private var sourceAndEpisodesSection: some View {
        if let episodes = viewModel.activeSource?.episodes, !episodes.isEmpty {
            VStack(alignment: .leading, spacing: 14) {
                HStack(spacing: 10) {
                    sourceDropdown
                    Spacer()
                    if episodes.count > 12 {
                        Button("全部 \(episodes.count) 集") {
                            showAllEpisodesSheet = true
                        }
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(theme.onImageSubtle)
                        .buttonStyle(.plain)
                    } else {
                        Text("共 \(episodes.count) 集")
                            .font(.caption.weight(.medium))
                            .foregroundStyle(theme.onImageFaint)
                    }
                }
                .padding(.horizontal, 20)

                ScrollViewReader { proxy in
                    ScrollView(.horizontal, showsIndicators: false) {
                        LazyHStack(spacing: 12) {
                            ForEach(Array(episodes.enumerated()), id: \.element.id) { index, episode in
                                DetailEpisodeCard(
                                    coverURL: detail.coverURL,
                                    episode: episode,
                                    index: index,
                                    active: index == viewModel.selectedEpisodeIndex
                                ) {
                                    viewModel.selectEpisode(index: index)
                                    onPlayEpisode()
                                }
                                .id(index)
                            }
                        }
                        .padding(.horizontal, 20)
                    }
                    .onAppear {
                        proxy.scrollTo(viewModel.selectedEpisodeIndex, anchor: .center)
                    }
                    .onChange(of: viewModel.selectedEpisodeIndex) { idx in
                        withAnimation(.easeInOut(duration: 0.25)) {
                            proxy.scrollTo(idx, anchor: .center)
                        }
                    }
                }
            }
        }
    }

    @ViewBuilder
    private var sourceDropdown: some View {
        if detail.sources.count > 1 {
            Menu {
                ForEach(Array(detail.sources.enumerated()), id: \.offset) { index, source in
                    Button {
                        viewModel.selectSource(index: index)
                    } label: {
                        if index == viewModel.selectedSourceIndex {
                            Label(source.label, systemImage: "checkmark")
                        } else {
                            Text(source.label)
                        }
                    }
                }
            } label: {
                HStack(spacing: 6) {
                    Text(viewModel.activeSource?.label ?? "默认线路")
                        .font(.subheadline.weight(.semibold))
                    Image(systemName: "chevron.down")
                        .font(.caption.weight(.bold))
                }
                .foregroundStyle(theme.onImage)
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .background(.regularMaterial, in: Capsule())
                .overlay(Capsule().strokeBorder(theme.glassBorder, lineWidth: 0.5))
            }
        } else if let label = viewModel.activeSource?.label {
            Text(label)
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)
        }
    }

    @ViewBuilder
    private var recommendationsRail: some View {
        if !viewModel.recommendations.isEmpty {
            VStack(alignment: .leading, spacing: 14) {
                Text("相关推荐")
                    .font(.title3.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 20)

                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: 12) {
                        ForEach(viewModel.recommendations) { vod in
                            DetailRecommendPosterCard(vod: vod) {
                                onSelectRecommend(vod.id)
                            }
                        }
                    }
                    .padding(.horizontal, 20)
                }
            }
        }
    }

    private var allEpisodesSheet: some View {
        let episodes = viewModel.activeSource?.episodes ?? []
        let columns = [GridItem(.adaptive(minimum: 84), spacing: 10)]
        return NavigationStack {
            ScrollView {
                LazyVGrid(columns: columns, spacing: 10) {
                    ForEach(Array(episodes.enumerated()), id: \.element.id) { index, episode in
                        let active = index == viewModel.selectedEpisodeIndex
                        Button {
                            viewModel.selectEpisode(index: index)
                            showAllEpisodesSheet = false
                            onPlayEpisode()
                        } label: {
                            Text(episode.name)
                                .font(.caption.weight(active ? .bold : .medium))
                                .foregroundStyle(active ? theme.ctaForeground : theme.textPrimary)
                                .lineLimit(1)
                                .frame(maxWidth: .infinity)
                                .padding(.vertical, 12)
                                .padding(.horizontal, 8)
                                .background {
                                    if active {
                                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                                            .fill(theme.ctaBackground)
                                    } else {
                                        Color.clear.starveilGlassCard(cornerRadius: 10)
                                    }
                                }
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(DesignSpacingToken.lg)
            }
            .background(theme.surfaceElevated.ignoresSafeArea())
            .navigationTitle("全部选集（\(episodes.count)）")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("关闭") { showAllEpisodesSheet = false }
                }
            }
        }
        .presentationDetents([.medium, .large])
    }
}

private struct DetailEpisodeCard: View {
    @Environment(\.starveilTheme) private var theme
    let coverURL: String
    let episode: EpisodeItem
    let index: Int
    let active: Bool
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            ZStack(alignment: .bottomLeading) {
                StarveilPosterImage(urlString: coverURL, cornerRadius: 10)
                    .frame(width: 160, height: 90)
                    .opacity(active ? 0.92 : 0.72)

                LinearGradient(
                    colors: [Color.clear, theme.onImageSurface.opacity(0.86)],
                    startPoint: .top,
                    endPoint: .bottom
                )
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))

                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 4) {
                        if active {
                            Image(systemName: "waveform")
                                .font(.caption2.weight(.bold))
                                .foregroundStyle(theme.primary)
                        }
                        Text("E\(index + 1)")
                            .font(.caption2.weight(.bold))
                            .foregroundStyle(active ? theme.primary : theme.onImageSubtle)
                    }
                    Text(episode.name)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                }
                .padding(DesignSpacingToken.sm)
            }
            .frame(width: 160, height: 90)
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .strokeBorder(
                        active ? theme.primary : theme.glassBorder,
                        lineWidth: active ? 2.5 : 0.5
                    )
            )
            .shadow(color: theme.posterShadow, radius: 6, y: 3)
        }
        .buttonStyle(.plain)
    }
}

private struct DetailRecommendPosterCard: View {
    @Environment(\.starveilTheme) private var theme
    let vod: VodSummary
    let onTap: () -> Void

    var body: some View {
        let sourceId = "detail-rec-\(vod.id)"
        Button {
            StarveilZoomContext.announce(vodId: vod.id, sourceId: sourceId)
            onTap()
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottomLeading) {
                    StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 10)
                        .frame(width: 120, height: 180)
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
                        .padding(.horizontal, 7)
                        .padding(.bottom, 7)
                }
                .frame(width: 120, height: 180)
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
            .frame(width: 120, alignment: .leading)
        }
        .buttonStyle(.plain)
    }
}
