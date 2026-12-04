import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo `PaywallView` 发光金色皇冠头 + `.regularMaterial` 16pt 权益矩阵。
struct PayMembershipHero: View {
    @Environment(\.starveilTheme) private var theme
    let userDetail: UserDetail?

    var body: some View {
        VStack(spacing: 20) {
            crownHeader
            benefitGrid
        }
    }

    private var crownHeader: some View {
        VStack(spacing: 12) {
            ZStack {
                Circle()
                    .fill(theme.goldGradient.opacity(0.36))
                    .frame(width: 120, height: 120)
                    .blur(radius: 26)

                Image(systemName: "crown.fill")
                    .font(.system(size: 54, weight: .semibold))
                    .foregroundStyle(theme.goldGradient)
            }
            .frame(height: 96)

            Text("星幕会员 Pro")
                .font(.title.weight(.bold))
                .foregroundStyle(theme.onImage)

            Text(statusLabel)
                .font(.caption.weight(.semibold))
                .foregroundStyle(isMember ? theme.ctaForeground : theme.onImageSubtle)
                .padding(.horizontal, 14)
                .padding(.vertical, 6)
                .background {
                    if isMember {
                        Capsule().fill(theme.goldGradient)
                    } else {
                        Capsule().fill(.ultraThinMaterial)
                            .overlay(Capsule().strokeBorder(theme.glassBorder, lineWidth: 0.5))
                    }
                }
        }
        .frame(maxWidth: .infinity)
    }

    private var benefitGrid: some View {
        LazyVGrid(columns: [GridItem(.flexible(), spacing: 12), GridItem(.flexible(), spacing: 12)], spacing: 12) {
            benefitCard(icon: "film.stack.fill", title: "全站高清片库", subtitle: "畅看无限制")
            benefitCard(icon: "sparkles.tv.fill", title: "纯净无广告", subtitle: "秒开即播")
            benefitCard(icon: "bolt.fill", title: "极速专享线", subtitle: "高码率流畅")
            benefitCard(icon: "icloud.fill", title: "云端同步", subtitle: "进度与收藏")
        }
    }

    private func benefitCard(icon: String, title: String, subtitle: String) -> some View {
        HStack(spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(theme.brandGold)
                .frame(width: 40, height: 40)
                .background(theme.brandGold.opacity(0.16), in: Circle())

            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                Text(subtitle)
                    .font(.caption2)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
        }
        .padding(DesignSpacingToken.sm)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .strokeBorder(theme.glassBorder, lineWidth: 0.5)
        )
    }

    private var isMember: Bool { userDetail?.isVIP == true }

    private var statusLabel: String {
        guard let detail = userDetail else { return "登录后查看当前会员状态" }
        return detail.formattedEndTime
    }
}

/// JellyGo `PaywallView` 3 列玻璃套餐选择区 + 积分兑换入口。
struct PayPlanSection: View {
    @Environment(\.starveilTheme) private var theme
    let plans: [PayPlanItem]
    let selectedPlanId: Int?
    let onSelect: (Int) -> Void
    let onRedeemPoints: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("选择方案")
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)

            if plans.isEmpty {
                Text("暂无可购买的套餐，稍后再来看看")
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(DesignSpacingToken.md)
                    .starveilGlassCard(cornerRadius: 16)
            } else {
                LazyVGrid(
                    columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 3),
                    spacing: 10
                ) {
                    ForEach(plans) { plan in
                        PayPlanCard(
                            plan: plan,
                            isSelected: plan.id == (selectedPlanId ?? plans.first?.id),
                            isBestValue: plan.id == bestValuePlanId,
                            onTap: { onSelect(plan.id) }
                        )
                    }
                }
                if let selected = plans.first(where: { $0.id == (selectedPlanId ?? plans.first?.id) }),
                   selected.pointsPrice > 0 {
                    Button(action: onRedeemPoints) {
                        HStack(spacing: 6) {
                            Image(systemName: "sparkles")
                            Text("使用 \(selected.pointsPrice) 积分兑换「\(selected.periodLabel)」")
                                .font(.caption.weight(.bold))
                        }
                        .foregroundStyle(theme.brandGold)
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .starveilGlassCapsule()
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var bestValuePlanId: Int? {
        plans.filter { $0.days > 0 }.min(by: { $0.perDayPrice < $1.perDayPrice })?.id
    }
}

private struct PayPlanCard: View {
    @Environment(\.starveilTheme) private var theme
    let plan: PayPlanItem
    let isSelected: Bool
    let isBestValue: Bool
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            VStack(spacing: 6) {
                badge
                Text(plan.periodLabel)
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                HStack(alignment: .firstTextBaseline, spacing: 2) {
                    Text("¥")
                        .font(.caption2.weight(.bold))
                        .foregroundStyle(theme.onImageSubtle)
                    Text(plan.priceText)
                        .font(.title3.weight(.bold))
                        .foregroundStyle(theme.onImage)
                }
                Text(plan.perDayText)
                    .font(.caption2)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 16)
            .padding(.horizontal, 8)
            .starveilGlassCard(cornerRadius: 18, highlighted: isSelected)
        }
        .buttonStyle(.plain)
    }

    @ViewBuilder
    private var badge: some View {
        if isBestValue {
            Text("最划算")
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(theme.ctaForeground)
                .padding(.horizontal, 8)
                .padding(.vertical, 2)
                .background(theme.goldGradient, in: Capsule())
        } else if isSelected {
            Text("已选")
                .font(.system(size: 10, weight: .bold))
                .foregroundStyle(theme.onPrimary)
                .padding(.horizontal, 8)
                .padding(.vertical, 2)
                .background(theme.brandGradient, in: Capsule())
        } else {
            Text(" ").font(.system(size: 10))
        }
    }
}

/// 支付方式区：品牌胶囊渠道切换。
struct PayPaymentSection: View {
    @Environment(\.starveilTheme) private var theme
    let payments: [PaymentOption]
    let selectedCode: String?
    let onSelect: (String) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("支付方式")
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)
            if payments.isEmpty {
                Text("暂无可用在线支付渠道，可使用下方卡密兑换")
                    .font(.caption)
                    .foregroundStyle(theme.onImageFaint)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 10) {
                        ForEach(payments) { item in
                            let selected = item.payment == (selectedCode ?? payments.first?.payment)
                            Button { onSelect(item.payment) } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "creditcard.fill")
                                        .font(.caption)
                                    Text(item.name)
                                        .font(.subheadline.weight(selected ? .semibold : .medium))
                                }
                                .foregroundStyle(selected ? theme.onPrimary : theme.onImageSubtle)
                                .padding(.horizontal, 16)
                                .padding(.vertical, 10)
                                .background {
                                    if selected {
                                        Capsule().fill(theme.brandGradient)
                                    } else {
                                        Color.clear.starveilGlassCapsule()
                                    }
                                }
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
        }
    }
}

/// 卡密兑换区：液态玻璃输入框 + 白色胶囊兑换按钮。
struct PayCardRedeemSection: View {
    @Environment(\.starveilTheme) private var theme
    @Binding var cardCode: String
    let isRedeeming: Bool
    let onRedeem: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("卡密激活")
                .font(.title3.weight(.bold))
                .foregroundStyle(theme.onImage)
            HStack(spacing: 10) {
                TextField("输入激活码 / 卡号-密码", text: $cardCode)
                    .textFieldStyle(.plain)
                    .font(.subheadline)
                    .foregroundStyle(theme.onImage)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 12)
                    .starveilGlassCapsule()
                Button(action: onRedeem) {
                    Text(isRedeeming ? "兑换中…" : "兑换")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.ctaForeground)
                        .padding(.horizontal, 20)
                        .padding(.vertical, 12)
                        .background(theme.ctaBackground, in: Capsule())
                }
                .buttonStyle(.plain)
                .disabled(isRedeeming)
            }
        }
    }
}
