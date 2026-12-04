import AVKit
import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// JellyGo `LiveTvView` 1:1 复刻：品牌极光背景 + 玻璃刷新按钮 + 品牌胶囊分组 + 2 列玻璃频道卡 + 全屏直播。
public struct LiveScreen: View {
    @Environment(\.starveilTheme) private var theme
    @State private var channels: [LiveChannel] = []
    @State private var groups: [LiveGroup] = []
    @State private var totalCount = 0
    @State private var activeGroup = ""
    @State private var page = 1
    @State private var hasMore = true
    @State private var isLoading = true
    @State private var errorMessage: String?
    @State private var playingChannel: LiveChannel?

    private let repository: LiveRepository?

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    public init(repository: LiveRepository? = nil) {
        self.repository = repository
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            headerSection
            if groups.count > 1 {
                groupBar
            }
            ZStack {
                channelGrid
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .brandPage()
        #if os(iOS)
        .toolbar(.hidden, for: .navigationBar)
        .fullScreenCover(item: $playingChannel) { channel in
            LivePlayerModalView(channel: channel) { playingChannel = nil }
        }
        #else
        .sheet(item: $playingChannel) { channel in
            LivePlayerModalView(channel: channel) { playingChannel = nil }
        }
        #endif
        .task(id: activeGroup) { await load(reset: true) }
    }

    private var headerSection: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text("电视直播")
                    .font(.largeTitle.weight(.bold))
                    .foregroundStyle(theme.onImage)
                Text(totalCount > 0 ? "共 \(totalCount) 路高清频道" : "高清实时频道")
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
            }
            Spacer()
            StarveilGlassCircleButton(systemName: "arrow.clockwise", size: 40) {
                Task { await load(reset: true) }
            }
        }
        .padding(.horizontal, 20)
        .padding(.top, 10)
    }

    private var groupBar: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(groups) { group in
                    let isSelected = group.name == activeGroup
                    let label = group.name.isEmpty ? "全部" : group.name
                    Button(label) {
                        withAnimation(.spring(response: 0.25, dampingFraction: 0.84)) {
                            activeGroup = group.name
                        }
                    }
                    .font(.subheadline.weight(isSelected ? .semibold : .medium))
                    .foregroundStyle(isSelected ? theme.onPrimary : theme.onImageSubtle)
                    .padding(.horizontal, 14)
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
            }
            .padding(.horizontal, 20)
        }
    }

    @ViewBuilder
    private var channelGrid: some View {
        if isLoading && channels.isEmpty {
            ProgressView().tint(theme.onImage)
        } else if let errorMessage, channels.isEmpty {
            StarveilStatusView(title: "直播加载失败", message: errorMessage, retryTitle: "重试") {
                Task { await load(reset: true) }
            }
        } else if channels.isEmpty {
            StarveilStatusView(title: "暂无直播频道", message: "切换分组或刷新试试")
        } else {
            ScrollView(showsIndicators: false) {
                LazyVGrid(columns: columns, spacing: 12) {
                    ForEach(channels) { channel in
                        LiveChannelCard(channel: channel) {
                            playingChannel = channel
                        }
                        .task {
                            if hasMore && channel.id == channels.last?.id {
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
        let res = await repository.fetchChannels(page: targetPage, group: activeGroup)
        isLoading = false
        switch res {
        case let .success(loaded):
            page = targetPage
            totalCount = loaded.total
            if groups.isEmpty && !loaded.groups.isEmpty {
                groups = loaded.groups
            }
            channels = reset ? loaded.items : (channels + loaded.items)
            hasMore = loaded.hasMore
        case let .failure(error):
            if reset { errorMessage = "\(error)" }
        }
    }
}

private struct LiveChannelCard: View {
    @Environment(\.starveilTheme) private var theme
    let channel: LiveChannel
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            VStack(alignment: .leading, spacing: 8) {
                channelCover
                VStack(alignment: .leading, spacing: 2) {
                    Text(channel.name)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if !channel.group.isEmpty {
                        Text(channel.group)
                            .font(.caption2)
                            .foregroundStyle(theme.onImageFaint)
                            .lineLimit(1)
                    }
                }
                .padding(.horizontal, 10)
                .padding(.bottom, 10)
            }
            .starveilGlassCard(cornerRadius: 16, bordered: false)
        }
        .buttonStyle(.plain)
    }

    private var channelCover: some View {
        ZStack(alignment: .topTrailing) {
            if !channel.coverURL.isEmpty {
                StarveilPosterImage(urlString: channel.coverURL, cornerRadius: 12)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
            } else {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(theme.surfaceCard)
                    .aspectRatio(16.0 / 9.0, contentMode: .fit)
                    .overlay(
                        Image(systemName: "tv")
                            .font(.title2)
                            .foregroundStyle(theme.onImageFaint)
                    )
            }
            HStack(spacing: 4) {
                Circle()
                    .fill(theme.onPrimary)
                    .frame(width: 5, height: 5)
                Text("LIVE")
                    .font(.system(size: 10, weight: .heavy))
                    .foregroundStyle(theme.onPrimary)
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(theme.brandGradient, in: Capsule())
            .padding(DesignSpacingToken.xs)
        }
        .padding([.top, .horizontal], 6)
    }
}

private struct LivePlayerModalView: View {
    @Environment(\.starveilTheme) private var theme
    let channel: LiveChannel
    let onClose: () -> Void

    var body: some View {
        ZStack(alignment: .topLeading) {
            theme.onImageSurface.ignoresSafeArea()
            if let url = URL(string: channel.streamURL) {
                VideoPlayer(player: AVPlayer(url: url))
                    .ignoresSafeArea()
            } else {
                StarveilStatusView(title: "无法播放", message: "无效的直播地址")
            }
            HStack(spacing: 12) {
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(theme.onImage)
                        .frame(width: 44, height: 44)
                        .starveilGlassCircle(clear: true)
                }
                .buttonStyle(.plain)

                Text(channel.name)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 16)
                    .frame(height: 44)
                    .starveilGlassCapsule(clear: true)
            }
            .padding(DesignSpacingToken.lg)
        }
        .onAppear { BackgroundMotion.shared.cover() }
        .onDisappear { BackgroundMotion.shared.uncover() }
    }
}
