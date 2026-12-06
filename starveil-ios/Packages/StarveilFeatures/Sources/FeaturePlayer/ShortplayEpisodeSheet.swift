import CoreDesignSystem
import CoreModel
import SwiftUI

/// 竖屏短剧选集弹窗（对齐安卓 `VerticalEpisodeSheetContent`：剧头 + 可展开简介 + 30 集分页 + 6 列集数网格）。
struct ShortplayEpisodeSheet: View {
    @Environment(\.starveilTheme) private var theme
    let title: String
    let coverURL: String
    let blurb: String
    let episodes: [EpisodeItem]
    let currentIndex: Int
    let isPlaying: Bool
    let onSelect: (Int) -> Void
    let onClose: () -> Void

    @State private var selectedPage = 0
    @State private var synopsisExpanded = false

    private let pageSize = 30
    private let columns = Array(repeating: GridItem(.flexible(), spacing: 8), count: 6)

    private var pageCount: Int {
        max(1, (episodes.count + pageSize - 1) / pageSize)
    }

    private var pageRange: Range<Int> {
        let start = selectedPage * pageSize
        let end = min(episodes.count, start + pageSize)
        return start..<max(start, end)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            headerRow
            if !blurb.isEmpty { synopsisSection }
            if pageCount > 1 { rangeTabs }
            episodeGrid
        }
        .padding(.horizontal, 18)
        .padding(.top, 18)
        .padding(.bottom, 26)
        .frame(maxWidth: .infinity)
        .starveilSmokedLiquidGlassRect(cornerRadius: 26)
        .padding(.horizontal, 10)
        .padding(.bottom, 10)
        .onAppear {
            selectedPage = min(pageCount - 1, currentIndex / pageSize)
        }
    }

    private var headerRow: some View {
        HStack(spacing: 12) {
            StarveilPosterImage(urlString: coverURL, cornerRadius: 10)
                .frame(width: 52, height: 74)
            VStack(alignment: .leading, spacing: 4) {
                Text(title.isEmpty ? "短剧" : title)
                    .font(.headline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(2)
                Text("全 \(episodes.count) 集 · 当前第 \(currentIndex + 1) 集")
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
            }
            Spacer(minLength: 0)
            Button(action: onClose) {
                Image(systemName: "xmark")
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .frame(width: 30, height: 30)
                    .background(theme.onImage.opacity(0.14), in: Circle())
            }
            .buttonStyle(.plain)
        }
    }

    private var synopsisSection: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(blurb)
                .font(.caption)
                .foregroundStyle(theme.onImageSubtle)
                .lineLimit(synopsisExpanded ? nil : 2)
            Button {
                withAnimation(.easeOut(duration: 0.18)) { synopsisExpanded.toggle() }
            } label: {
                HStack(spacing: 4) {
                    Text(synopsisExpanded ? "收起简介" : "展开简介")
                    Image(systemName: synopsisExpanded ? "chevron.up" : "chevron.down")
                }
                .font(.caption2.weight(.semibold))
                .foregroundStyle(theme.onImage)
            }
            .buttonStyle(.plain)
        }
    }

    private var rangeTabs: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(0..<pageCount, id: \.self) { idx in
                    let start = idx * pageSize + 1
                    let end = min(episodes.count, (idx + 1) * pageSize)
                    let active = selectedPage == idx
                    Button {
                        selectedPage = idx
                    } label: {
                        Text("\(start)-\(end)")
                            .font(.caption.weight(active ? .semibold : .regular))
                            .foregroundStyle(active ? theme.ctaForeground : theme.onImageSubtle)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 6)
                            .background(
                                active ? theme.ctaBackground : theme.onImage.opacity(0.12),
                                in: Capsule()
                            )
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var episodeGrid: some View {
        ScrollView(showsIndicators: false) {
            LazyVGrid(columns: columns, spacing: 8) {
                ForEach(Array(pageRange), id: \.self) { idx in
                    let active = idx == currentIndex
                    Button {
                        onSelect(idx)
                    } label: {
                        HStack(spacing: 3) {
                            if active && isPlaying {
                                Image(systemName: "waveform")
                                    .font(.caption2.weight(.bold))
                            }
                            Text("\(idx + 1)")
                                .font(.caption.weight(active ? .bold : .medium))
                        }
                        .foregroundStyle(active ? theme.ctaForeground : theme.onImage)
                        .frame(maxWidth: .infinity)
                        .frame(height: 40)
                        .background(
                            active ? theme.ctaBackground : theme.onImage.opacity(0.12),
                            in: RoundedRectangle(cornerRadius: 10, style: .continuous)
                        )
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .frame(maxHeight: 236)
    }
}
