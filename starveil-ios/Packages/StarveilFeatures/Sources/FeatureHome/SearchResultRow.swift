import CoreDesignSystem
import CoreModel
import SwiftUI

/// JellyGo 风格搜索结果行：纯黑底 + 干净连续圆角海报 + 清晰片名与简介。
struct SearchResultRow: View {
    @Environment(\.starveilTheme) private var theme
    let vod: VodSummary
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            HStack(alignment: .top, spacing: DesignSpacingToken.md) {
                StarveilPosterImage(urlString: vod.coverURL, cornerRadius: AppShape.md)
                    .frame(width: DesignSpacingToken.xxl * 2.6, height: DesignSpacingToken.xxl * 3.8)
                    .overlay(
                        RoundedRectangle(cornerRadius: AppShape.md, style: .continuous)
                            .stroke(theme.divider, lineWidth: DesignSpacingToken.stroke * 0.5)
                    )
                VStack(alignment: .leading, spacing: DesignSpacingToken.xs) {
                    Text(vod.name)
                        .font(.headline.weight(.bold))
                        .foregroundStyle(theme.textPrimary)
                        .lineLimit(2)
                    metaLine
                    if !vod.blurb.isEmpty {
                        Text(vod.blurb)
                            .font(.caption)
                            .foregroundStyle(theme.textMuted)
                            .lineLimit(3)
                    }
                }
                Spacer(minLength: 0)
            }
            .padding(.vertical, DesignSpacingToken.xxs)
        }
        .buttonStyle(.plain)
    }

    private var metaLine: some View {
        HStack(spacing: DesignSpacingToken.xs) {
            if !vod.score.isEmpty && vod.score != "0" && vod.score != "0.0" {
                Text("★ \(vod.score)")
                    .font(.caption.weight(.bold))
                    .foregroundStyle(theme.brandGold)
            }
            if !vod.year.isEmpty {
                Text(vod.year)
                    .font(.caption)
                    .foregroundStyle(theme.textFaint)
            }
            if !vod.remarks.isEmpty {
                Text(vod.remarks)
                    .font(.caption)
                    .foregroundStyle(theme.textMuted)
                    .lineLimit(1)
            }
        }
    }
}
