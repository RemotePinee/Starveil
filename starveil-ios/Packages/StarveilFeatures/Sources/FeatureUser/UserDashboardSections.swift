import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `proBanner` 1:1 复刻：26pt 圆角玻璃横幅 + 1pt 金色渐变描边 + 38pt 皇冠徽章。
struct UserProBanner: View {
    @Environment(\.starveilTheme) private var theme
    let detail: UserDetail?
    let onOpenPay: () -> Void

    var body: some View {
        Button(action: onOpenPay) {
            HStack(spacing: 14) {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(theme.goldGradient)
                    .frame(width: 38, height: 38)
                    .overlay(
                        Image(systemName: "crown.fill")
                            .font(.system(size: 17, weight: .bold))
                            .foregroundStyle(theme.ctaForeground)
                    )

                VStack(alignment: .leading, spacing: 2) {
                    Text(detail?.isVIP == true ? "星幕尊享会员" : "升级星幕 Pro")
                        .font(.subheadline.weight(.bold))
                        .foregroundStyle(theme.onImage)
                    Text(detail?.isVIP == true ? (detail?.formattedEndTime ?? "会员生效中") : "解锁全站高清片库与极速线路")
                        .font(.caption)
                        .foregroundStyle(theme.onImageSubtle)
                        .lineLimit(1)
                }

                Spacer(minLength: 0)

                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.brandGold)
            }
            .padding(DesignSpacingToken.md)
            .starveilGlassCard(cornerRadius: 26, bordered: false)
            .overlay(
                RoundedRectangle(cornerRadius: 26, style: .continuous)
                    .strokeBorder(theme.goldGradient.opacity(0.7), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }
}

/// JellyGo `primaryTiles` 1:1 复刻：2×2 26pt 圆角玻璃磁贴，左上 38pt 渐变徽章 + 右上箭头 + 底部标题与实时摘要。
struct UserPrimaryTilesGrid: View {
    @Environment(\.starveilTheme) private var theme
    let points: Int
    let gold: String
    let historyCount: Int

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    var body: some View {
        LazyVGrid(columns: columns, spacing: 12) {
            NavigationLink(value: UserRoute.favorites) {
                tileContent(icon: "heart.fill", title: "我的收藏", value: "片单与追剧")
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.history) {
                tileContent(
                    icon: "clock.arrow.circlepath",
                    title: "观看记录",
                    value: historyCount > 0 ? "最近 \(historyCount) 部" : "暂无记录"
                )
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.tasks) {
                tileContent(icon: "calendar.badge.checkmark", title: "签到任务", value: "\(points) 积分")
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.messages) {
                tileContent(icon: "bell.fill", title: "站内消息", value: "金币 \(gold)")
            }
            .buttonStyle(.plain)
        }
    }

    private func tileContent(icon: String, title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .top) {
                StarveilIconBadge(systemName: icon, size: 38)
                Spacer()
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint)
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                Text(value)
                    .font(.caption)
                    .foregroundStyle(theme.onImageSubtle)
                    .lineLimit(1)
            }
        }
        .padding(DesignSpacingToken.md)
        .frame(maxWidth: .infinity, minHeight: 104, alignment: .leading)
        .starveilGlassCard(cornerRadius: 26, bordered: false)
    }
}

/// JellyGo 16:9 续播记录横轨（底部 VariableBlurView 玻璃条）。
struct UserHistoryRailView: View {
    @Environment(\.starveilTheme) private var theme
    let history: [UserHistoryItem]
    let onSelectVod: (Int) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("继续观看")
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 12) {
                    ForEach(history) { item in
                        Button { onSelectVod(item.vodId) } label: {
                            ZStack(alignment: .bottomLeading) {
                                StarveilPosterImage(urlString: item.vodPic, cornerRadius: 12)
                                    .frame(width: 220, height: 124)

                                VariableBlurView(maxBlurRadius: 10, direction: .bottomToTop)
                                    .frame(height: 44)
                                    .allowsHitTesting(false)

                                LinearGradient(
                                    colors: [Color.clear, theme.onImageSurface.opacity(0.75)],
                                    startPoint: .top,
                                    endPoint: .bottom
                                )
                                .frame(height: 52)
                                .allowsHitTesting(false)

                                HStack(spacing: 6) {
                                    Image(systemName: "play.fill")
                                        .font(.caption2)
                                        .foregroundStyle(theme.onImage)
                                    Text(item.vodName)
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(theme.onImage)
                                        .lineLimit(1)
                                    Spacer(minLength: 4)
                                    Text(item.progressLabel)
                                        .font(.caption2)
                                        .foregroundStyle(theme.onImageSubtle)
                                        .lineLimit(1)
                                }
                                .padding(.horizontal, 10)
                                .padding(.bottom, 8)
                            }
                            .frame(width: 220, height: 124)
                            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                            .shadow(color: theme.posterShadow, radius: 6, y: 3)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }
}

/// JellyGo 26pt 分组玻璃卡片：30pt 渐变图标徽章 + 52pt 行高 + 56pt 左侧缩进细分割线。
struct UserGroupedRowsCard: View {
    @Environment(\.starveilTheme) private var theme
    let canRename: Bool
    let viewDuration: String
    let onRename: () -> Void
    let onLogout: (() -> Void)?

    var body: some View {
        VStack(spacing: 0) {
            rowContent(icon: "clock.fill", title: "累计观影时长", trailing: viewDuration, showChevron: false)

            Divider().overlay(theme.divider).padding(.leading, 56)

            NavigationLink(value: UserRoute.feedback) {
                rowContent(icon: "bubble.left.and.bubble.right.fill", title: "意见反馈", trailing: nil, showChevron: true)
            }
            .buttonStyle(.plain)

            if canRename {
                Divider().overlay(theme.divider).padding(.leading, 56)
                Button(action: onRename) {
                    rowContent(icon: "pencil", title: "修改昵称", trailing: nil, showChevron: true)
                }
                .buttonStyle(.plain)
            }

            if let onLogout {
                Divider().overlay(theme.divider).padding(.leading, 56)
                Button(action: onLogout) {
                    rowContent(
                        icon: "rectangle.portrait.and.arrow.right",
                        title: "退出登录",
                        trailing: nil,
                        showChevron: false,
                        muted: true
                    )
                }
                .buttonStyle(.plain)
            }
        }
        .starveilGlassCard(cornerRadius: 26, bordered: false)
    }

    private func rowContent(
        icon: String,
        title: String,
        trailing: String?,
        showChevron: Bool,
        muted: Bool = false
    ) -> some View {
        HStack(spacing: 12) {
            StarveilIconBadge(systemName: icon, size: 30, muted: muted)
            Text(title)
                .font(.subheadline.weight(.medium))
                .foregroundStyle(muted ? theme.onImageSubtle : theme.onImage)
            Spacer()
            if let trailing {
                Text(trailing)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(theme.onImageSubtle)
            }
            if showChevron {
                Image(systemName: "chevron.right")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint)
            }
        }
        .padding(.horizontal, 16)
        .frame(minHeight: 52)
    }
}
