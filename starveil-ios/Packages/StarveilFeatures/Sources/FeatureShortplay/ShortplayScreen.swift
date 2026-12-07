import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if os(iOS)
import UIKit
#endif

/// 短剧信息流视口状态（控制 ShortplayFeedRenderContext.init 参数 <= 5）。
public struct ShortplayFeedViewport: Equatable {
    public let isPaused: Bool
    public let isExpanded: Bool
    public let safeInsets: EdgeInsets

    public init(isPaused: Bool, isExpanded: Bool, safeInsets: EdgeInsets) {
        self.isPaused = isPaused
        self.isExpanded = isExpanded
        self.safeInsets = safeInsets
    }
}

/// 短剧信息流整屏舞台上下文（由 :app 桥接至 FeaturePlayer 单 VM 舞台，严守模块单向依赖）。
public struct ShortplayFeedRenderContext {
    public let items: [VodSummary]
    public let activeIndex: Int
    public let reloadToken: Int
    public let viewport: ShortplayFeedViewport
    public let onPageSettled: (Int) -> Void

    public init(
        items: [VodSummary],
        activeIndex: Int,
        reloadToken: Int,
        viewport: ShortplayFeedViewport,
        onPageSettled: @escaping (Int) -> Void
    ) {
        self.items = items
        self.activeIndex = activeIndex
        self.reloadToken = reloadToken
        self.viewport = viewport
        self.onPageSettled = onPageSettled
    }
}

/// 短剧信息流外部播放状态（控制 ShortplayScreen.init 参数 <= 5）。
public struct ShortplayFeedPlaybackState: Equatable, Sendable {
    public let isPaused: Bool

    public init(isPaused: Bool = false) {
        self.isPaused = isPaused
    }
}

/// 短剧剧场交互回调集合（控制 init 参数 <= 5）。
@MainActor
public struct ShortplayFeedActions {
    public let onOpenFilter: () -> Void
    public let onPrefetch: ([Int]) -> Void
    public let feedStageSlot: ((ShortplayFeedRenderContext) -> AnyView)?

    public init(
        onOpenFilter: @escaping () -> Void = {},
        onPrefetch: @escaping ([Int]) -> Void = { _ in },
        feedStageSlot: ((ShortplayFeedRenderContext) -> AnyView)? = nil
    ) {
        self.onOpenFilter = onOpenFilter
        self.onPrefetch = onPrefetch
        self.feedStageSlot = feedStageSlot
    }
}

/// 短剧剧场：满屏零黑边原生竖向分页 + 后台配置居中分类条 + 右上角短剧筛选 + 单 VM 共享播放器。
public struct ShortplayScreen: View {
    @Environment(\.starveilTheme) private var theme
    @Binding private var isSeriesExpanded: Bool
    @State private var selectedTypeId = 0
    @State private var items: [VodSummary] = []
    @State private var activeIndex = 0
    @State private var reloadToken = 0
    @State private var page = 1
    @State private var hasMore = true
    @State private var isLoading = true
    @State private var isLoadingMore = false
    @State private var errorMessage: String?
    @State private var safeInsets = EdgeInsets()
    @State private var categoryCache: [Int: [VodSummary]] = [:]
    @State private var feedLoadTask: Task<Void, Never>?
    @State private var prewarmTask: Task<Void, Never>?

    private let shortplayConfig: ShortplayConfig
    private let repository: VodDiscoveryRepository?
    private let playbackState: ShortplayFeedPlaybackState
    private let actions: ShortplayFeedActions

    public init(
        shortplayConfig: ShortplayConfig = .empty,
        repository: VodDiscoveryRepository? = nil,
        playbackState: ShortplayFeedPlaybackState = ShortplayFeedPlaybackState(),
        isSeriesExpanded: Binding<Bool> = .constant(false),
        actions: ShortplayFeedActions = ShortplayFeedActions()
    ) {
        self.shortplayConfig = shortplayConfig
        self.repository = repository
        self.playbackState = playbackState
        _isSeriesExpanded = isSeriesExpanded
        self.actions = actions
    }

    private var isFeedPaused: Bool { playbackState.isPaused }

    private var topTabs: [ShortplayCategoryNode] {
        shortplayConfig.resolvedTopTabs
    }

    private var resolvedSafeInsets: EdgeInsets {
        if safeInsets.top > 0 || safeInsets.bottom > 0 { return safeInsets }
        return Self.initialWindowSafeInsets()
    }

    public var body: some View {
        ZStack(alignment: .top) {
            theme.background.ignoresSafeArea()
            safeAreaReader
            feedArea
                .ignoresSafeArea()
            topCategoryBar
                .opacity(isSeriesExpanded ? 0 : 1)
                .offset(y: isSeriesExpanded ? -24 : 0)
                .allowsHitTesting(!isSeriesExpanded)
                .animation(.spring(response: 0.32, dampingFraction: 0.88), value: isSeriesExpanded)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .starveilHiddenSystemNavBar()
        .task(id: shortplayConfig) {
            await syncConfigAndLoad()
        }
        .onDisappear {
            feedLoadTask?.cancel()
            prewarmTask?.cancel()
        }
    }

    /// 独立安全区探测器：不包裹分页容器，既能拿到真实刘海/底部安全区，又让舞台真正铺满全屏零黑边。
    private var safeAreaReader: some View {
        Color.clear
            .background(
                GeometryReader { proxy in
                    Color.clear
                        .onAppear { safeInsets = proxy.safeAreaInsets }
                        .onChange(of: proxy.safeAreaInsets) { safeInsets = $0 }
                }
            )
            .allowsHitTesting(false)
    }

    private var topCategoryBar: some View {
        ZStack {
            ShortplayCategoryStrip(
                categories: topTabs,
                selectedId: selectedTypeId,
                onSelect: { newId in
                    switchCategory(to: newId)
                }
            )
            .padding(.horizontal, 54)

            HStack {
                Spacer()
                Button(action: actions.onOpenFilter) {
                    StarveilFunnelShape()
                        .stroke(
                            theme.onImage,
                            style: StrokeStyle(lineWidth: 1.85, lineCap: .round, lineJoin: .round)
                        )
                        .frame(width: 18, height: 17)
                        .shadow(color: theme.onImageSurface.opacity(0.75), radius: 4, y: 1)
                        .frame(width: 40, height: 40)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("短剧筛选")
            }
            .padding(.horizontal, 12)
        }
        .padding(.top, 6)
    }

    @ViewBuilder
    private var feedArea: some View {
        if isLoading && items.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                Spacer(minLength: 0)
                StarveilRollingStatusTicker(
                    statusText: "正在载入短剧列表",
                    transitionKey: "feed_loading_\(selectedTypeId)",
                    showsSpinner: true,
                    alignment: .leading
                )
                .padding(.horizontal, 20)
                .padding(.bottom, resolvedSafeInsets.bottom + 188)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let errorMessage, items.isEmpty {
            StarveilStatusView(title: "短剧加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await loadFeed(reset: true) }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if items.isEmpty {
            StarveilStatusView(title: "暂无短剧内容", message: "切换上方分类或稍后再试")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let feedStageSlot = actions.feedStageSlot {
            feedStageSlot(
                ShortplayFeedRenderContext(
                    items: items,
                    activeIndex: activeIndex,
                    reloadToken: reloadToken,
                    viewport: ShortplayFeedViewport(
                        isPaused: isFeedPaused,
                        isExpanded: isSeriesExpanded,
                        safeInsets: resolvedSafeInsets
                    ),
                    onPageSettled: { settled in
                        handlePageSettled(settled)
                    }
                )
            )
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            StarveilBlurredBackdrop(urlString: items[min(activeIndex, items.count - 1)].coverURL)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}

private extension ShortplayScreen {
    @MainActor
    static func initialWindowSafeInsets() -> EdgeInsets {
        #if os(iOS)
        let insets = UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .flatMap(\.windows)
            .first(where: \.isKeyWindow)?
            .safeAreaInsets ?? .zero
        return EdgeInsets(
            top: insets.top,
            leading: insets.left,
            bottom: insets.bottom,
            trailing: insets.right
        )
        #else
        return EdgeInsets()
        #endif
    }

    func handlePageSettled(_ settled: Int) {
        guard items.indices.contains(settled) else { return }
        if activeIndex != settled {
            activeIndex = settled
            isSeriesExpanded = false
        }
        notifyPrefetch(from: settled)
        if hasMore && !isLoading && !isLoadingMore && settled >= items.count - 3 {
            Task { await loadFeed(reset: false) }
        }
    }

    func syncConfigAndLoad() async {
        let tabs = topTabs
        if !tabs.contains(where: { $0.id == selectedTypeId }) || selectedTypeId == 0 {
            selectedTypeId = tabs.first?.id ?? 0
        }
        await loadFeed(reset: true)
    }

    func loadFeed(reset: Bool) async {
        guard let repository else {
            isLoading = false
            return
        }
        guard selectedTypeId > 0 else {
            isLoading = false
            items = []
            activeIndex = 0
            reloadToken += 1
            return
        }
        if reset {
            page = 1
            hasMore = true
            isLoadingMore = false
            errorMessage = nil
            if items.isEmpty { isLoading = true }
        } else {
            guard !isLoading, !isLoadingMore, hasMore else { return }
            isLoadingMore = true
        }
        let requestTypeId = selectedTypeId
        let targetPage = reset ? 1 : page + 1
        let query = VodFilterQuery(typeId: requestTypeId, order: "time", page: targetPage)
        let res = await repository.filter(query: query)
        guard !Task.isCancelled, requestTypeId == selectedTypeId else { return }
        isLoading = false
        isLoadingMore = false
        switch res {
        case let .success(loaded):
            applyLoadedFeed(loaded.list, requestTypeId: requestTypeId, targetPage: targetPage, reset: reset)
        case let .failure(error):
            if reset && items.isEmpty { errorMessage = error.userMessage }
        }
    }

    func applyLoadedFeed(_ list: [VodSummary], requestTypeId: Int, targetPage: Int, reset: Bool) {
        page = targetPage
        if reset {
            categoryCache[requestTypeId] = list
            let sameHead = items.first?.id == list.first?.id && !items.isEmpty
            items = list
            if !sameHead {
                activeIndex = 0
                reloadToken += 1
            }
            if !list.isEmpty { notifyPrefetch(from: activeIndex) }
            prewarmSiblingCategories()
        } else {
            let existing = Set(items.map(\.id))
            items.append(contentsOf: list.filter { !existing.contains($0.id) })
        }
        hasMore = list.count >= 18
    }

    func switchCategory(to newId: Int) {
        guard selectedTypeId != newId else { return }
        feedLoadTask?.cancel()
        selectedTypeId = newId
        isSeriesExpanded = false
        isLoadingMore = false
        activeIndex = 0
        page = 1
        hasMore = true
        errorMessage = nil
        if let cached = categoryCache[newId], !cached.isEmpty {
            items = cached
            isLoading = false
            reloadToken += 1
            notifyPrefetch(from: 0)
        } else {
            items = []
            isLoading = true
            reloadToken += 1
        }
        feedLoadTask = Task { await loadFeed(reset: true) }
    }

    func notifyPrefetch(from index: Int) {
        guard !isFeedPaused else { return }
        let nextRange = (index + 1)..<min(items.count, index + 3)
        guard !nextRange.isEmpty else { return }
        actions.onPrefetch(items[nextRange].map(\.id))
    }

    func prewarmSiblingCategories() {
        guard !isFeedPaused, let repository else { return }
        let pendingIds = topTabs.map(\.id).filter { $0 > 0 && $0 != selectedTypeId && categoryCache[$0] == nil }
        guard !pendingIds.isEmpty else { return }
        prewarmTask?.cancel()
        prewarmTask = Task.detached(priority: .utility) {
            try? await Task.sleep(for: .milliseconds(900))
            for typeId in pendingIds {
                if Task.isCancelled { return }
                let query = VodFilterQuery(typeId: typeId, order: "time", page: 1)
                if case let .success(loaded) = await repository.filter(query: query), !loaded.list.isEmpty {
                    await MainActor.run {
                        if categoryCache[typeId] == nil {
                            categoryCache[typeId] = loaded.list
                        }
                    }
                }
            }
        }
    }
}
