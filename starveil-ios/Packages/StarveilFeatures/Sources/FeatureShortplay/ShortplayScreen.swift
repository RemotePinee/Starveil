import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo 风格短剧剧场：#08070A 全屏竖滑分页 + VariableBlurView 顶底柔焦 + 液态玻璃分类胶囊 + 白胶囊看全集。
public struct ShortplayScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var types: [VodTypeItem] = []
    @State private var selectedTypeId = 0
    @State private var items: [VodSummary] = []
    @State private var activeVodId: Int?
    @State private var page = 1
    @State private var hasMore = true
    @State private var isLoading = true
    @State private var errorMessage: String?

    private let repository: VodDiscoveryRepository?
    private let onSelectVod: (Int) -> Void
    private let onOpenSearch: () -> Void
    private let playerSlot: ((Int) -> AnyView)?

    public init(
        repository: VodDiscoveryRepository? = nil,
        onSelectVod: @escaping (Int) -> Void = { _ in },
        onOpenSearch: @escaping () -> Void = {},
        playerSlot: ((Int) -> AnyView)? = nil
    ) {
        self.repository = repository
        self.onSelectVod = onSelectVod
        self.onOpenSearch = onOpenSearch
        self.playerSlot = playerSlot
    }

    public var body: some View {
        ZStack(alignment: .top) {
            theme.background.ignoresSafeArea()
            feedArea
            topCategoryBar
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        #if os(iOS)
        .toolbar(.hidden, for: .navigationBar)
        #endif
        .task { await loadInitial() }
    }

    private var topCategoryBar: some View {
        HStack(spacing: 10) {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    categoryChip(id: 0, title: "推荐")
                    ForEach(types) { item in
                        categoryChip(id: item.id, title: item.name)
                    }
                }
                .padding(.horizontal, 16)
            }
            StarveilGlassCircleButton(systemName: "magnifyingglass", size: 38, action: onOpenSearch)
                .padding(.trailing, 16)
        }
        .padding(.vertical, 8)
    }

    private func categoryChip(id: Int, title: String) -> some View {
        let isSelected = selectedTypeId == id
        return Button {
            guard selectedTypeId != id else { return }
            selectedTypeId = id
            Task { await loadFeed(reset: true) }
        } label: {
            Text(title)
                .font(.caption.weight(isSelected ? .bold : .medium))
                .foregroundStyle(isSelected ? theme.ctaForeground : theme.onImage)
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background {
                    if isSelected {
                        Capsule().fill(theme.ctaBackground)
                    } else {
                        Color.clear.starveilGlassCapsule(clear: true)
                    }
                }
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private var feedArea: some View {
        if isLoading && items.isEmpty {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let errorMessage, items.isEmpty {
            StarveilStatusView(title: "短剧加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await loadFeed(reset: true) }
            }
        } else if items.isEmpty {
            StarveilStatusView(title: "暂无短剧", message: "切换上方分类试试")
        } else {
            GeometryReader { proxy in
                pagingScroll(size: proxy.size)
            }
            .ignoresSafeArea(edges: .top)
        }
    }

    @ViewBuilder
    private func pagingScroll(size: CGSize) -> some View {
        let content = ScrollView(.vertical, showsIndicators: false) {
            LazyVStack(spacing: 0) {
                ForEach(items) { vod in
                    ShortplayPageCard(
                        vod: vod,
                        size: size,
                        isActive: activeVodId == vod.id,
                        playerSlot: playerSlot,
                        onSelectVod: onSelectVod
                    )
                    .id(vod.id)
                    .onAppear {
                        activeVodId = vod.id
                        if hasMore && vod.id == items.last?.id {
                            Task { await loadFeed(reset: false) }
                        }
                    }
                }
            }
        }
        if #available(iOS 17.0, macOS 14.0, *) {
            content.scrollTargetBehavior(.paging)
        } else {
            content
        }
    }

    private func loadInitial() async {
        guard let repository else {
            isLoading = false
            return
        }
        if types.isEmpty {
            let all = await repository.fetchTypes()
            let shortplayRoot = all.first { $0.name.contains("短剧") }
            if let root = shortplayRoot {
                let children = all.filter { $0.parentId == root.id }
                types = children.isEmpty ? [root] : children
                selectedTypeId = root.id
            } else {
                types = all.filter { $0.parentId == 0 }
            }
        }
        await loadFeed(reset: true)
    }

    private func loadFeed(reset: Bool) async {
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
        let query = VodFilterQuery(typeId: selectedTypeId, order: "time", page: targetPage)
        let res = await repository.filter(query: query)
        isLoading = false
        switch res {
        case let .success(loaded):
            page = targetPage
            items = reset ? loaded.list : (items + loaded.list)
            if activeVodId == nil { activeVodId = items.first?.id }
            hasMore = loaded.list.count >= 18
        case let .failure(error):
            if reset { errorMessage = "\(error)" }
        }
    }
}

private struct ShortplayPageCard: View {
    @Environment(\.starveilTheme) private var theme
    let vod: VodSummary
    let size: CGSize
    let isActive: Bool
    let playerSlot: ((Int) -> AnyView)?
    let onSelectVod: (Int) -> Void

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 0)
                .blur(radius: 24)
                .scaleEffect(1.12)
                .frame(width: size.width, height: size.height)
                .clipped()

            if isActive, let playerSlot {
                playerSlot(vod.id)
                    .frame(width: size.width, height: size.height)
            }

            VStack(spacing: 0) {
                VariableBlurView(maxBlurRadius: 10, direction: .topToBottom)
                    .frame(height: 110)
                Spacer()
                VariableBlurView(maxBlurRadius: 14, direction: .bottomToTop)
                    .frame(height: 220)
            }
            .allowsHitTesting(false)

            LinearGradient(
                stops: [
                    .init(color: theme.onImageSurface.opacity(0.45), location: 0.0),
                    .init(color: Color.clear, location: 0.22),
                    .init(color: Color.clear, location: 0.56),
                    .init(color: theme.background.opacity(0.92), location: 1.0)
                ],
                startPoint: .top,
                endPoint: .bottom
            )
            .allowsHitTesting(false)

            infoOverlay
        }
        .frame(width: size.width, height: size.height)
    }

    private var infoOverlay: some View {
        VStack(alignment: .leading, spacing: 10) {
            if !vod.remarks.isEmpty {
                Text(vod.remarks)
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 5)
                    .starveilGlassCapsule(clear: true)
            }
            Text(vod.name)
                .font(.title2.weight(.bold))
                .foregroundStyle(theme.onImage)
                .lineLimit(2)
            if !vod.blurb.isEmpty {
                Text(vod.blurb)
                    .font(.footnote)
                    .foregroundStyle(theme.onImageSubtle)
                    .lineLimit(2)
            }
            StarveilCinemaCTAButton("看全集 · 选集", systemImage: "play.fill", horizontalPadding: 32) {
                onSelectVod(vod.id)
            }
            .padding(.top, 2)
        }
        .padding(.horizontal, 20)
        .padding(.bottom, 108)
    }
}
