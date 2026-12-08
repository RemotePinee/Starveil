import CoreDesignSystem
import CoreModel
import SwiftUI

/// 观看记录列表单行内容（2:3 自然竖版海报 + 标题/短剧标 + 集数时长 + 细进度条 + 液态玻璃圆形播放键）。
struct UserHistoryRowContent: View {
    @Environment(\.starveilTheme) private var theme
    let item: UserHistoryItem
    let isShortplay: Bool

    var body: some View {
        HStack(spacing: DesignSpacingToken.sm) {
            StarveilPosterImage(urlString: item.vodPic, cornerRadius: AppShape.sm)
                .frame(width: 52, height: 72)
                .overlay {
                    RoundedRectangle(cornerRadius: AppShape.sm, style: .continuous)
                        .strokeBorder(theme.divider, lineWidth: 0.5)
                }

            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: DesignSpacingToken.xs) {
                    Text(item.vodName)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                        .lineLimit(1)
                    if isShortplay {
                        Text("短剧")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(theme.primary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(theme.primary.opacity(0.16), in: Capsule())
                    }
                }
                Text(item.progressLabel)
                    .font(.caption)
                    .monospacedDigit()
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
                UserHistoryProgressTrack(ratio: item.estimatedProgressRatio)
            }

            Spacer(minLength: DesignSpacingToken.xs)

            Image(systemName: "play.fill")
                .font(.caption.weight(.bold))
                .foregroundStyle(theme.onImage)
                .frame(width: 36, height: 36)
                .starveilGlassCircle()
        }
    }
}

/// 观看记录细线进度胶囊（3pt 高）。
struct UserHistoryProgressTrack: View {
    @Environment(\.starveilTheme) private var theme
    let ratio: Double

    var body: some View {
        GeometryReader { proxy in
            let clamped = min(max(ratio, 0), 1)
            ZStack(alignment: .leading) {
                Capsule().fill(theme.chipBackground)
                if clamped > 0 {
                    Capsule()
                        .fill(theme.primary)
                        .frame(width: max(8, proxy.size.width * clamped))
                }
            }
        }
        .frame(height: 3)
    }
}
