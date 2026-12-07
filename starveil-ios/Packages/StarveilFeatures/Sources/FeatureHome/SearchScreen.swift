import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `SearchView` 1:1 复刻：品牌极光底 + 系统 `.searchable`（与 iOS 26 独立搜索 Tab 原生融合）+ 3 列海报网格。
public struct SearchScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var keyword = ""
    @State private var results: [VodSummary] = []
    @State private var history: [String] = []
    @State private var currentPage = 1
    @State private var hasMore = false
    @State private var hasSearched = false
    @State private var isLoading = false
    @State private var isLoadingMore = false
    @State private var searchGeneration = 0
    @State private var errorMessage: String?

    private static let historyKey = "starveil.search_history"
    private let hotKeywords: [String]
    private let repository: VodDiscoveryRepository?
    private let isTab: Bool
    private let onSelectVod: (Int) -> Void

    private let columns = [
        GridItem(.adaptive(minimum: 110, maximum: 140), spacing: 14)
    ]

    public init(
        hotKeywords: [String] = [],
        repository: VodDiscoveryRepository? = nil,
        isTab: Bool = false,
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        self.hotKeywords = hotKeywords
        self.repository = repository
        self.isTab = isTab
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        contentArea
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .brandPage()
            .navigationTitle("搜索")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.large)
            .toolbar(isTab ? .automatic : .hidden, for: .tabBar)
            #endif
            .searchable(text: $keyword, prompt: "电影、剧集、演员…")
            .onSubmit(of: .search) {
                Task { await performSearch(reset: true) }
            }
            .onChange(of: keyword) { newValue in
                if newValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    searchGeneration += 1
                    results = []
                    hasSearched = false
                    isLoading = false
                    isLoadingMore = false
                    errorMessage = nil
                }
            }
            .onAppear {
                history = UserDefaults.standard.stringArray(forKey: Self.historyKey) ?? []
            }
    }

    @ViewBuilder
    private var contentArea: some View {
        if isLoading && results.isEmpty {
            ProgressView().tint(theme.onImage)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .padding(.bottom, 54)
        } else if let errorMessage, results.isEmpty {
            StarveilStatusView(title: "搜索失败", message: errorMessage, retryTitle: "重试") {
                Task { await performSearch(reset: true) }
            }
            .padding(.bottom, 54)
        } else if hasSearched && results.isEmpty {
            StarveilStatusView(title: "未找到相关影片", message: "换个片名、主演或关键词试试")
                .padding(.bottom, 54)
        } else if results.isEmpty && history.isEmpty && hotKeywords.isEmpty {
            emptyPrompt
        } else if results.isEmpty {
            discoveryBody
        } else {
            resultsGrid
        }
    }

    private var discoveryBody: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 24) {
                if !history.isEmpty {
                    keywordSection(title: "最近搜索", words: history, showClear: true)
                }
                if !hotKeywords.isEmpty {
                    keywordSection(title: "热门搜索", words: hotKeywords, showClear: false)
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 16)
            .padding(.bottom, 84)
        }
        .scrollDismissesKeyboard(.interactively)
    }

    private func keywordSection(title: String, words: [String], showClear: Bool) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text(title)
                    .font(.title3.bold())
                    .foregroundStyle(theme.textPrimary)
                Spacer()
                if showClear {
                    Button("清空") {
                        history = []
                        UserDefaults.standard.removeObject(forKey: Self.historyKey)
                    }
                    .font(.subheadline)
                    .foregroundStyle(theme.textMuted)
                }
            }
            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 84), spacing: 8)],
                alignment: .leading,
                spacing: 8
            ) {
                ForEach(words, id: \.self) { word in
                    Button {
                        keyword = word
                        Task { await performSearch(reset: true) }
                    } label: {
                        Text(word)
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(theme.textPrimary)
                            .lineLimit(1)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity)
                            .starveilGlassCard(cornerRadius: 18)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var emptyPrompt: some View {
        VStack(spacing: 14) {
            Image(systemName: "magnifyingglass")
                .font(.system(size: 52))
                .foregroundStyle(theme.textFaint)
            Text("搜索电影、剧集或短剧")
                .font(.headline)
                .foregroundStyle(theme.textMuted)
            Text("输入片名或演员开始检索")
                .font(.subheadline)
                .foregroundStyle(theme.textFaint)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding(.horizontal, 24)
        .padding(.bottom, 54)
    }

    private var resultsGrid: some View {
        ScrollView(showsIndicators: false) {
            LazyVGrid(columns: columns, spacing: 20) {
                ForEach(results) { vod in
                    HomePosterCard(vod: vod) { onSelectVod(vod.id) }
                        .onAppear {
                            if hasMore && !isLoading && !isLoadingMore && vod.id == results.last?.id {
                                Task { await performSearch(reset: false) }
                            }
                        }
                }
            }
            .padding(.horizontal, 16)
            .padding(.top, 16)
            .padding(.bottom, 84)
        }
        .scrollDismissesKeyboard(.interactively)
    }
}

private extension SearchScreen {
    func performSearch(reset: Bool) async {
        let trimmed = keyword.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let repository else { return }
        if reset {
            searchGeneration += 1
            isLoading = true
            isLoadingMore = false
            errorMessage = nil
            currentPage = 1
            saveHistory(trimmed)
        } else {
            guard !isLoading, !isLoadingMore, hasMore else { return }
            isLoadingMore = true
        }
        let generation = searchGeneration
        let targetPage = reset ? 1 : currentPage + 1
        let res = await repository.search(keyword: trimmed, page: targetPage)
        guard generation == searchGeneration else { return }
        isLoading = false
        isLoadingMore = false
        hasSearched = true
        applySearchResult(res, targetPage: targetPage, reset: reset)
    }

    func applySearchResult(_ res: AppResult<VodPageResult>, targetPage: Int, reset: Bool) {
        switch res {
        case let .success(loaded):
            currentPage = targetPage
            if reset {
                results = loaded.list
            } else {
                let existing = Set(results.map(\.id))
                results.append(contentsOf: loaded.list.filter { !existing.contains($0.id) })
            }
            hasMore = loaded.list.count >= 20
        case let .failure(error):
            if reset { errorMessage = error.userMessage }
        }
    }

    func saveHistory(_ word: String) {
        var next = history.filter { $0 != word }
        next.insert(word, at: 0)
        history = Array(next.prefix(12))
        UserDefaults.standard.set(history, forKey: Self.historyKey)
    }
}
