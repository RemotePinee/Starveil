import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格排行榜：品牌极光氛围背景 + 品牌胶囊周期切换 + TOP3 电影海报卡 + 玻璃列表行。
public struct RankScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var selectedOrder: RankOrder = .day
    @State private var items: [VodSummary] = []
    @State private var page = 1
    @State private var hasMore = true
    @State private var isLoading = true
    @State private var errorMessage: String?

    private let repository: RankRepository?
    private let onSelectVod: (Int) -> Void

    public init(
        repository: RankRepository? = nil,
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        self.repository = repository
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            headerSection
            periodTabs
            ZStack {
                boardContent
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .brandPage()
        #if os(iOS)
        .toolbar(.hidden, for: .navigationBar)
        #endif
        .task(id: selectedOrder) { await load(reset: true) }
    }

    private var headerSection: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("排行榜")
                .font(.largeTitle.weight(.bold))
                .foregroundStyle(theme.onImage)
            Text(selectedOrder.hint)
                .font(.caption)
                .foregroundStyle(theme.onImageSubtle)
        }
        .padding(.horizontal, 20)
        .padding(.top, 10)
    }

    private var periodTabs: some View {
        HStack(spacing: 8) {
            ForEach(RankOrder.allCases) { order in
                let isSelected = order == selectedOrder
                Button(order.title) {
                    withAnimation(.spring(response: 0.25, dampingFraction: 0.84)) {
                        selectedOrder = order
                    }
                }
                .font(.subheadline.weight(isSelected ? .semibold : .medium))
                .foregroundStyle(isSelected ? theme.onPrimary : theme.onImageSubtle)
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .background {
                    if isSelected {
                        Capsule().fill(theme.brandGradient)
                    } else {
                        Color.clear.starveilGlassCapsule()
                    }
                }
                .buttonStyle(.plain)
            }
            Spacer()
        }
        .padding(.horizontal, 20)
    }

    @ViewBuilder
    private var boardContent: some View {
        if isLoading && items.isEmpty {
            ProgressView().tint(theme.onImage)
        } else if let errorMessage, items.isEmpty {
            StarveilStatusView(title: "榜单加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await load(reset: true) }
            }
        } else if items.isEmpty {
            StarveilStatusView(title: "暂无榜单数据", message: "稍后再来查看")
        } else {
            ScrollView(showsIndicators: false) {
                LazyVStack(spacing: 14) {
                    RankTopThreeRow(topItems: Array(items.prefix(3)), onSelectVod: onSelectVod)
                        .padding(.bottom, 6)
                    ForEach(Array(items.dropFirst(3).enumerated()), id: \.element.id) { index, vod in
                        RankListRow(vod: vod, rank: index + 4, onSelectVod: onSelectVod)
                            .task {
                                if hasMore && vod.id == items.last?.id {
                                    await load(reset: false)
                                }
                            }
                    }
                }
                .padding(.horizontal, 20)
                .padding(.bottom, 100)
            }
            .refreshable { await load(reset: true) }
        }
    }

    private func load(reset: Bool) async {
        guard let repository else {
            isLoading = false
            return
        }
        if reset {
            isLoading = true
            page = 1
            hasMore = true
            errorMessage = nil
        }
        let targetPage = reset ? 1 : page + 1
        let res = await repository.fetchBoard(order: selectedOrder, page: targetPage)
        isLoading = false
        switch res {
        case let .success(loaded):
            page = targetPage
            items = reset ? loaded : (items + loaded)
            hasMore = loaded.count >= 18
        case let .failure(error):
            if reset { errorMessage = "\(error)" }
        }
    }
}

private struct RankTopThreeRow: View {
    @Environment(\.starveilTheme) private var theme
    let topItems: [VodSummary]
    let onSelectVod: (Int) -> Void

    var body: some View {
        HStack(alignment: .top, spacing: 12) {
            ForEach(Array(topItems.enumerated()), id: \.element.id) { idx, vod in
                let sourceId = "rank-top-\(vod.id)"
                Button {
                    StarveilZoomContext.announce(vodId: vod.id, sourceId: sourceId)
                    onSelectVod(vod.id)
                } label: {
                    VStack(alignment: .leading, spacing: 6) {
                        posterTile(vod: vod, rankIndex: idx)
                            .starveilZoomSource(sourceId)
                        let sub = vod.remarks.isEmpty ? vod.year : vod.remarks
                        if !sub.isEmpty {
                            Text(sub)
                                .font(.caption2)
                                .foregroundStyle(theme.onImageFaint)
                                .lineLimit(1)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .buttonStyle(.plain)
            }
        }
    }

    private func posterTile(vod: VodSummary, rankIndex: Int) -> some View {
        ZStack(alignment: .bottomLeading) {
            StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 10)
                .aspectRatio(2 / 3, contentMode: .fit)
            LinearGradient(
                colors: [Color.clear, theme.onImageSurface.opacity(0.78)],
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
        .overlay(alignment: .topLeading) {
            Text("\(rankIndex + 1)")
                .font(.caption2.weight(.heavy))
                .foregroundStyle(rankIndex == 0 ? theme.ctaForeground : theme.onImage)
                .frame(width: 24, height: 24)
                .background {
                    if rankIndex == 0 {
                        Circle().fill(theme.goldGradient)
                    } else {
                        Circle().fill(theme.brandGradient)
                    }
                }
                .padding(DesignSpacingToken.xs)
        }
        .shadow(color: theme.posterShadow, radius: 6, y: 3)
    }
}

private struct RankListRow: View {
    @Environment(\.starveilTheme) private var theme
    let vod: VodSummary
    let rank: Int
    let onSelectVod: (Int) -> Void

    var body: some View {
        let sourceId = "rank-row-\(vod.id)"
        Button {
            StarveilZoomContext.announce(vodId: vod.id, sourceId: sourceId)
            onSelectVod(vod.id)
        } label: {
            HStack(spacing: 14) {
                Text(String(format: "%02d", rank))
                    .font(.title3.weight(.bold).monospacedDigit())
                    .foregroundStyle(theme.onImageFaint)
                    .frame(width: 30, alignment: .leading)

                StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 8)
                    .frame(width: 56, height: 84)
                    .shadow(color: theme.posterShadow, radius: 4, y: 2)
                    .starveilZoomSource(sourceId)

                VStack(alignment: .leading, spacing: 5) {
                    Text(vod.name)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if !vod.blurb.isEmpty {
                        Text(vod.blurb)
                            .font(.caption)
                            .foregroundStyle(theme.onImageSubtle)
                            .lineLimit(2)
                    }
                    HStack(spacing: 8) {
                        if !vod.score.isEmpty && vod.score != "0" && vod.score != "0.0" {
                            Text("★ \(vod.score)")
                                .font(.caption2.weight(.bold))
                                .foregroundStyle(theme.brandGold)
                        }
                        if !vod.remarks.isEmpty {
                            Text(vod.remarks)
                                .font(.caption2)
                                .foregroundStyle(theme.onImageFaint)
                        }
                    }
                }
                Spacer(minLength: 0)
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint)
            }
            .padding(DesignSpacingToken.sm)
            .starveilGlassCard(cornerRadius: 16, bordered: false)
        }
        .buttonStyle(.plain)
    }
}
