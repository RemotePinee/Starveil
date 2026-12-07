import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 短剧筛选页（对齐安卓 `ShortPlayCategoryScreen`）：
/// - 两级分类树联动（一级父分类 >= 2 才展示，二级随一级联动，选「全部」时聚合全部父分类 `type_ids`）；
/// - 3 列短剧海报网格 + 分页加载；
/// - 点击直接进入独立竖屏短剧剧场播放器（不走横屏正剧详情页）。
public struct ShortplayFilterScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var selectedParentId = 0
    @State private var selectedChildId = 0
    @State private var items: [VodSummary] = []
    @State private var page = 1
    @State private var hasMore = true
    @State private var isLoading = true
    @State private var isLoadingMore = false
    @State private var loadGeneration = 0
    @State private var errorMessage: String?

    private let shortplayConfig: ShortplayConfig
    private let repository: VodDiscoveryRepository?
    private let onSelectShortplay: (VodSummary) -> Void

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    public init(
        shortplayConfig: ShortplayConfig,
        repository: VodDiscoveryRepository? = nil,
        onSelectShortplay: @escaping (VodSummary) -> Void = { _ in }
    ) {
        self.shortplayConfig = shortplayConfig
        self.repository = repository
        self.onSelectShortplay = onSelectShortplay
    }

    private var parents: [ShortplayCategoryNode] { shortplayConfig.categories }
    private var showParents: Bool { parents.count > 1 }

    private var visibleChildren: [ShortplayCategoryNode] {
        if selectedParentId == 0 {
            var seen = Set<Int>()
            return parents.flatMap(\.children).filter { seen.insert($0.id).inserted }
        }
        return parents.first(where: { $0.id == selectedParentId })?.children ?? []
    }

    public var body: some View {
        VStack(spacing: 0) {
            categoryTreeHeader
            gridContainer
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .brandPage()
        .starveilPageHeader("短剧筛选")
        .task { await loadPage(reset: true) }
    }

    @ViewBuilder
    private var categoryTreeHeader: some View {
        if parents.isEmpty {
            Text("后台暂无分类配置")
                .font(.caption)
                .foregroundStyle(theme.textMuted)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 16)
                .padding(.vertical, 10)
        } else {
            VStack(spacing: DesignSpacingToken.sm) {
                if showParents {
                    categoryRow(
                        nodes: [ShortplayCategoryNode(id: 0, name: "全部")] + parents,
                        selectedId: selectedParentId,
                        isPrimary: true
                    ) { newId in
                        guard selectedParentId != newId else { return }
                        selectedParentId = newId
                        selectedChildId = 0
                        Task { await loadPage(reset: true) }
                    }
                }
                if !visibleChildren.isEmpty {
                    categoryRow(
                        nodes: [ShortplayCategoryNode(id: 0, name: "全部")] + visibleChildren,
                        selectedId: selectedChildId,
                        isPrimary: false
                    ) { newId in
                        guard selectedChildId != newId else { return }
                        selectedChildId = newId
                        Task { await loadPage(reset: true) }
                    }
                }
            }
            .padding(.top, DesignSpacingToken.xs)
            .padding(.bottom, DesignSpacingToken.sm)
        }
    }

    private func categoryRow(
        nodes: [ShortplayCategoryNode],
        selectedId: Int,
        isPrimary: Bool,
        onSelect: @escaping (Int) -> Void
    ) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(nodes, id: \.id) { node in
                    let active = node.id == selectedId
                    Button {
                        onSelect(node.id)
                    } label: {
                        Text(node.name.isEmpty ? "全部" : node.name)
                            .font(.system(size: isPrimary ? 15 : 13, weight: active ? .semibold : .regular))
                            .foregroundStyle(active ? theme.ctaForeground : theme.textMuted)
                            .padding(.horizontal, 14)
                            .padding(.vertical, isPrimary ? 7 : 6)
                            .background(
                                active ? theme.ctaBackground : theme.chipBackground,
                                in: Capsule()
                            )
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 16)
            .animation(.spring(response: 0.26, dampingFraction: 0.84), value: selectedId)
        }
        .starveilSelectionHaptic(trigger: selectedId)
    }
}

private extension ShortplayFilterScreen {
    @ViewBuilder
    var gridContainer: some View {
        if isLoading && items.isEmpty {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let errorMessage, items.isEmpty {
            StarveilStatusView(title: "加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await loadPage(reset: true) }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if items.isEmpty {
            StarveilStatusView(title: "这个分类还没有短剧", message: "换个分类试试", retryTitle: "刷新") {
                Task { await loadPage(reset: true) }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            posterGrid
        }
    }

    var posterGrid: some View {
        ScrollView(showsIndicators: false) {
            LazyVGrid(columns: columns, spacing: 16) {
                ForEach(items) { vod in
                    shortplayPosterCell(vod)
                        .onAppear {
                            if hasMore && !isLoadingMore && vod.id == items.last?.id {
                                Task { await loadPage(reset: false) }
                            }
                        }
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 8)
            .padding(.bottom, 32)

            if isLoadingMore {
                ProgressView().tint(theme.textMuted)
                    .padding(.vertical, 16)
            } else if !hasMore && !items.isEmpty {
                Text("已经到底了")
                    .font(.caption)
                    .foregroundStyle(theme.textFaint)
                    .padding(.vertical, 16)
            }
        }
    }

    func shortplayPosterCell(_ vod: VodSummary) -> some View {
        Button {
            onSelectShortplay(vod)
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                ZStack(alignment: .bottomLeading) {
                    StarveilPosterImage(urlString: vod.coverURL, cornerRadius: 12)
                        .aspectRatio(2.0 / 3.0, contentMode: .fill)
                        .clipped()
                    if !vod.remarks.isEmpty {
                        Text(vod.remarks)
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(theme.onImage)
                            .lineLimit(1)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 3)
                            .background(theme.onImageSurface.opacity(0.72), in: Capsule())
                            .padding(DesignSpacingToken.xs)
                    }
                }
                Text(vod.name)
                    .font(.footnote.weight(.medium))
                    .foregroundStyle(theme.textPrimary)
                    .lineLimit(1)
            }
        }
        .buttonStyle(StarveilCardPressStyle())
    }

    func resolvedQuery(page targetPage: Int) -> VodFilterQuery? {
        if selectedChildId > 0 {
            return VodFilterQuery(typeId: selectedChildId, order: "time", page: targetPage)
        }
        if selectedParentId > 0 {
            return VodFilterQuery(typeId: selectedParentId, order: "time", page: targetPage)
        }
        let parentIds = parents.map(\.id).filter { $0 > 0 }
        if !parentIds.isEmpty {
            let joined = parentIds.map(String.init).joined(separator: ",")
            return VodFilterQuery(typeId: 0, typeIds: joined, order: "time", page: targetPage)
        }
        let fallbackId = shortplayConfig.typeId
        guard fallbackId > 0 else { return nil }
        return VodFilterQuery(typeId: fallbackId, order: "time", page: targetPage)
    }

    func loadPage(reset: Bool) async {
        guard let repository else {
            isLoading = false
            return
        }
        if !reset {
            guard !isLoading, !isLoadingMore, hasMore else { return }
        }
        let targetPage = reset ? 1 : page + 1
        guard let query = resolvedQuery(page: targetPage) else {
            isLoading = false
            items = []
            return
        }
        if reset {
            loadGeneration += 1
            isLoadingMore = false
        } else {
            isLoadingMore = true
        }
        let generation = loadGeneration
        if reset {
            await hydrateCachedItems(for: query, repository: repository)
            guard generation == loadGeneration else { return }
            isLoading = items.isEmpty
            page = 1
            hasMore = true
            errorMessage = nil
        }
        let res = await repository.filter(query: query)
        guard generation == loadGeneration else { return }
        isLoading = false
        isLoadingMore = false
        applyPageResult(res, targetPage: targetPage, reset: reset)
    }

    func applyPageResult(_ res: AppResult<VodPageResult>, targetPage: Int, reset: Bool) {
        switch res {
        case let .success(loaded):
            page = targetPage
            if reset {
                items = loaded.list
            } else {
                let existing = Set(items.map(\.id))
                items.append(contentsOf: loaded.list.filter { !existing.contains($0.id) })
            }
            hasMore = loaded.list.count >= 18
        case let .failure(error):
            if reset && items.isEmpty { errorMessage = error.userMessage }
        }
    }

    func hydrateCachedItems(for query: VodFilterQuery, repository: VodDiscoveryRepository) async {
        let memCached = repository.cachedFilterSync(query: query)
        if !memCached.isEmpty {
            items = memCached
            return
        }
        let diskCached = await repository.cachedFilter(query: query)
        if !diskCached.isEmpty {
            items = diskCached
        }
    }
}
