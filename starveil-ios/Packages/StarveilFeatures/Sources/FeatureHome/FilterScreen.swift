import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `LibraryBrowseView` 风格片库筛选页：品牌极光底 + 原生透明导航栏 + 品牌红胶囊筛选 + 3 列 PosterCardView。
public struct FilterScreen: View {
    @Environment(\.starveilTheme) private var theme
    @StateObject private var viewModel: FilterViewModel
    private let onSelectVod: (Int) -> Void

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    public init(
        initialTypeId: Int = 0,
        repository: VodDiscoveryRepository? = nil,
        onSelectVod: @escaping (Int) -> Void = { _ in }
    ) {
        _viewModel = StateObject(
            wrappedValue: FilterViewModel(initialTypeId: initialTypeId, repository: repository)
        )
        self.onSelectVod = onSelectVod
    }

    public var body: some View {
        VStack(spacing: 8) {
            filterHeaderRows
            ZStack {
                resultsGrid
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .brandPage()
        .navigationTitle("片库筛选")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarBackground(.hidden, for: .navigationBar)
        .toolbar(.hidden, for: .tabBar)
        #endif
        .task { await viewModel.loadInitial() }
    }

    private var filterHeaderRows: some View {
        VStack(spacing: 8) {
            ForEach(viewModel.rows) { row in
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(row.options) { option in
                            filterChip(
                                title: option.label,
                                isActive: row.selected == option.value
                            ) {
                                Task { await viewModel.select(kind: row.kind, value: option.value) }
                            }
                        }
                    }
                    .padding(.horizontal, 16)
                }
            }
        }
        .padding(.vertical, 6)
    }

    @ViewBuilder
    private var resultsGrid: some View {
        if viewModel.isLoading && viewModel.items.isEmpty {
            ProgressView().tint(theme.onImage)
        } else if let error = viewModel.errorMessage, viewModel.items.isEmpty {
            StarveilStatusView(title: "加载失败", message: error, retryTitle: "重试") {
                Task { await viewModel.reload() }
            }
        } else if viewModel.items.isEmpty {
            StarveilStatusView(title: "暂无结果", message: "换个筛选条件试试")
        } else {
            ScrollView(showsIndicators: false) {
                LazyVGrid(columns: columns, spacing: 16) {
                    ForEach(viewModel.items) { vod in
                        HomePosterCard(vod: vod) { onSelectVod(vod.id) }
                            .onAppear {
                                Task { await viewModel.loadMoreIfNeeded(currentItem: vod) }
                            }
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 8)
                .padding(.bottom, 40)
            }
        }
    }

    private func filterChip(title: String, isActive: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title)
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(isActive ? theme.onPrimary : theme.textMuted)
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background(isActive ? theme.primary : theme.chipBackground, in: Capsule())
                .overlay(
                    Capsule().strokeBorder(isActive ? Color.clear : theme.glassBorder, lineWidth: 0.5)
                )
        }
        .buttonStyle(.plain)
    }
}
