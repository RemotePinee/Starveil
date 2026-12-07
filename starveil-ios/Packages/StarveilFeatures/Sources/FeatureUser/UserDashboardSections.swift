import CoreDesignSystem
import CoreModel
import SwiftUI

/// 居中 Apple Account 风格个人顶栏：78pt 微光头像（已登录自带右下液态玻璃编辑键）+ 标题副标题 + 未登录纯白登录胶囊。
struct UserProfileHero: View {
    @Environment(\.starveilTheme) private var theme
    let detail: UserDetail?
    let canLogin: Bool
    let onTapLogin: () -> Void
    let onTapRename: () -> Void

    var body: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            avatarCluster
            VStack(spacing: DesignSpacingToken.xxs) {
                HStack(spacing: DesignSpacingToken.xs) {
                    Text(detail?.nickName ?? "登录星幕")
                        .font(.title2.weight(.bold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if detail?.isVIP == true {
                        Text("PRO")
                            .font(.system(size: 10, weight: .heavy))
                            .foregroundStyle(theme.ctaForeground)
                            .padding(.horizontal, 7)
                            .padding(.vertical, 2)
                            .background(theme.goldGradient, in: Capsule())
                    }
                }
                Text(detail?.formattedEndTime ?? "同步观影记录、收藏片单与会员权益")
                    .font(.footnote)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
            if detail == nil && canLogin {
                Button("登录 / 注册", action: onTapLogin)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.ctaForeground)
                    .padding(.horizontal, DesignSpacingToken.xl)
                    .frame(height: 40)
                    .background(theme.ctaBackground, in: Capsule())
                    .buttonStyle(StarveilButtonPressStyle())
                    .padding(.top, DesignSpacingToken.xxs)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.top, DesignSpacingToken.xs)
        .padding(.bottom, DesignSpacingToken.xxs)
    }

    private var avatarCluster: some View {
        ZStack(alignment: .bottomTrailing) {
            ZStack {
                Circle()
                    .fill((detail?.isVIP == true ? theme.brandGold : theme.primary).opacity(0.14))
                    .frame(width: 96, height: 96)
                    .blur(radius: 24)
                StarveilAvatarView(urlString: detail?.avatarURL ?? "", isLoggedIn: detail != nil, size: 78)
                    .overlay {
                        if detail?.isVIP == true {
                            Circle()
                                .strokeBorder(theme.brandGold.opacity(0.6), lineWidth: DesignSpacingToken.strokeBold)
                        }
                    }
            }
            .contentShape(Circle())
            .onTapGesture {
                if detail == nil && canLogin {
                    onTapLogin()
                } else if detail != nil {
                    onTapRename()
                }
            }

            if detail != nil {
                StarveilGlassCircleButton(systemName: "pencil", size: 28, action: onTapRename)
                    .offset(x: 2, y: 2)
                    .accessibilityLabel("修改昵称")
            }
        }
    }
}

/// 轻奢黑金 Pro 横幅：微金斜向光泽 + 细金描边 + 透明圆环皇冠图标 + 右侧轻量行动胶囊。
struct UserProBanner: View {
    @Environment(\.starveilTheme) private var theme
    let detail: UserDetail?
    let onOpenPay: () -> Void

    var body: some View {
        let isVIP = detail?.isVIP == true
        return Button(action: onOpenPay) {
            HStack(spacing: DesignSpacingToken.sm) {
                Image(systemName: "crown.fill")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(theme.brandGold)
                    .frame(width: 38, height: 38)
                    .background(theme.brandGold.opacity(0.16), in: Circle())

                VStack(alignment: .leading, spacing: 2) {
                    Text(isVIP ? "星幕尊享会员" : "升级星幕 Pro")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                    Text(isVIP ? (detail?.formattedEndTime ?? "会员权益生效中") : "解锁全站高清片库与极速线路")
                        .font(.caption)
                        .foregroundStyle(theme.onImageFaint)
                        .lineLimit(1)
                }

                Spacer(minLength: 0)

                Text(isVIP ? "续费" : "开通")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.brandGold)
                    .padding(.horizontal, DesignSpacingToken.sm)
                    .padding(.vertical, 6)
                    .background(theme.brandGold.opacity(0.16), in: Capsule())
            }
            .padding(.horizontal, DesignSpacingToken.md)
            .padding(.vertical, 14)
            .contentShape(RoundedRectangle(cornerRadius: AppShape.xl, style: .continuous))
            .starveilLiquidGlassSurface(
                cornerRadius: AppShape.xl,
                tint: theme.brandGold.opacity(0.12),
                interactive: true
            )
        }
        .buttonStyle(.plain)
    }
}

/// 2×2 原生暗色磨砂磁贴：去白砖化半透明圆环语义图标 + 柔和层级字重 + 轻压微弹反馈。
struct UserPrimaryTilesGrid: View {
    @Environment(\.starveilTheme) private var theme
    let points: Int
    let historyCount: Int

    private let columns = [
        GridItem(.flexible(), spacing: 12),
        GridItem(.flexible(), spacing: 12)
    ]

    var body: some View {
        LazyVGrid(columns: columns, spacing: 12) {
            NavigationLink(value: UserRoute.favorites) {
                tileContent(
                    icon: "heart.fill",
                    iconTint: theme.badge,
                    iconBg: theme.badge.opacity(0.14),
                    title: "我的收藏",
                    value: "片单与追剧"
                )
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.history) {
                tileContent(
                    icon: "clock.fill",
                    iconTint: theme.onImage.opacity(0.9),
                    iconBg: theme.chipBackground,
                    title: "观看记录",
                    value: historyCount > 0 ? "最近 \(historyCount) 部" : "暂无记录"
                )
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.tasks) {
                tileContent(
                    icon: "calendar.badge.checkmark",
                    iconTint: theme.brandGold,
                    iconBg: theme.brandGold.opacity(0.14),
                    title: "签到任务",
                    value: "\(points) 积分"
                )
            }
            .buttonStyle(.plain)

            NavigationLink(value: UserRoute.messages) {
                tileContent(
                    icon: "bell.fill",
                    iconTint: theme.onImage.opacity(0.9),
                    iconBg: theme.chipBackground,
                    title: "站内消息",
                    value: "通知与公告"
                )
            }
            .buttonStyle(.plain)
        }
    }

    private func tileContent(
        icon: String,
        iconTint: Color,
        iconBg: Color,
        title: String,
        value: String
    ) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .center) {
                Image(systemName: icon)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(iconTint)
                    .frame(width: 36, height: 36)
                    .background(iconBg, in: Circle())
                Spacer()
                Image(systemName: "chevron.right")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint.opacity(0.55))
            }
            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                Text(value)
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
        }
        .padding(DesignSpacingToken.md)
        .frame(maxWidth: .infinity, minHeight: 102, alignment: .leading)
        .contentShape(RoundedRectangle(cornerRadius: AppShape.xl, style: .continuous))
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: true)
    }
}

/// 16:9 续播记录横轨（底部 VariableBlurView 玻璃条）。
struct UserHistoryRailView: View {
    @Environment(\.starveilTheme) private var theme
    let history: [UserHistoryItem]
    let onSelectVod: (Int) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
            Text("继续观看")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(theme.onImageFaint)
                .padding(.leading, DesignSpacingToken.xxs)

            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: DesignSpacingToken.sm) {
                    ForEach(history) { item in
                        Button { onSelectVod(item.vodId) } label: {
                            historyCard(item)
                        }
                        .buttonStyle(StarveilCardPressStyle())
                    }
                }
            }
        }
    }

    private func historyCard(_ item: UserHistoryItem) -> some View {
        ZStack(alignment: .bottomLeading) {
            StarveilPosterImage(urlString: item.vodPic, cornerRadius: 14)
                .frame(width: 216, height: 122)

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
        .frame(width: 216, height: 122)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .shadow(color: theme.posterShadow, radius: 6, y: 3)
    }
}

/// iOS 原生分组工具卡：细线 SF Symbol 图标 + 52pt 舒展行高 + 缩进细分割线。
struct UserGroupedRowsCard: View {
    @Environment(\.starveilTheme) private var theme
    let viewDuration: String
    let versionLabel: String
    let isCheckingUpdate: Bool
    let onCheckUpdate: () -> Void

    var body: some View {
        VStack(spacing: DesignSpacingToken.none) {
            rowContent(icon: "clock", title: "累计观影时长", trailing: viewDuration, showChevron: false)

            rowDivider

            NavigationLink(value: UserRoute.feedback) {
                rowContent(
                    icon: "bubble.left.and.bubble.right",
                    title: "意见反馈",
                    trailing: nil,
                    showChevron: true
                )
            }
            .buttonStyle(.plain)

            rowDivider

            Button(action: onCheckUpdate) {
                rowContent(
                    icon: "arrow.down.circle",
                    title: "检查更新",
                    trailing: isCheckingUpdate ? "检查中…" : versionLabel,
                    showChevron: !isCheckingUpdate
                )
            }
            .buttonStyle(.plain)
            .disabled(isCheckingUpdate)
        }
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl, interactive: false)
    }

    private var rowDivider: some View {
        Rectangle()
            .fill(theme.divider)
            .frame(height: 0.5)
            .padding(.leading, 50)
    }

    private func rowContent(
        icon: String,
        title: String,
        trailing: String?,
        showChevron: Bool
    ) -> some View {
        HStack(spacing: DesignSpacingToken.sm) {
            Image(systemName: icon)
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(theme.onImageSubtle)
                .frame(width: IconSize.md, alignment: .center)
            Text(title)
                .font(.subheadline.weight(.medium))
                .foregroundStyle(theme.onImage)
            Spacer()
            if let trailing {
                Text(trailing)
                    .font(.subheadline)
                    .monospacedDigit()
                    .foregroundStyle(theme.onImageFaint)
            }
            if showChevron {
                Image(systemName: "chevron.right")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(theme.onImageFaint.opacity(0.55))
            }
        }
        .padding(.horizontal, DesignSpacingToken.md)
        .frame(minHeight: 52)
        .contentShape(Rectangle())
    }
}

/// 独立退出登录胶囊按钮（微红磨砂玻璃描边 + 居中强调 + 按压微弹）。
struct UserLogoutButton: View {
    @Environment(\.starveilTheme) private var theme
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: DesignSpacingToken.xs) {
                Image(systemName: "rectangle.portrait.and.arrow.right")
                    .font(.subheadline.weight(.semibold))
                Text("退出登录")
                    .font(.subheadline.weight(.semibold))
            }
            .foregroundStyle(theme.badge)
            .frame(maxWidth: .infinity)
            .frame(height: 50)
            .contentShape(Capsule())
            .starveilLiquidGlassCapsule(tint: theme.badge.opacity(0.14), interactive: true)
        }
        .buttonStyle(.plain)
    }
}
