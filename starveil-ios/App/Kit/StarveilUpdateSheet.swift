import CoreDesignSystem
import CoreModel
import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// iOS 26 原生液态玻璃更新弹窗：高度自适应内容（超长滚动）、底部双胶囊平衡布局、强制更新锁闭关闭与空白区点击。
struct StarveilUpdateSheet: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL

    let version: AppVersion
    let currentVersionLabel: String
    let onDismiss: () -> Void

    @State private var copiedSource = false
    @State private var copyCount = 0
    @State private var changelogContentHeight: CGFloat = 0
    @State private var measuredSheetHeight: CGFloat = 310

    private static let maxChangelogHeight: CGFloat = 220

    private var primaryRoute: UpdatePrimaryAction {
        Self.resolvePrimaryAction(for: version)
    }

    private var displayVersionName: String {
        version.name.isEmpty ? "\(version.code)" : version.name
    }

    private var cleanCurrentName: String {
        currentVersionLabel.split(separator: " ").first.map(String.init) ?? currentVersionLabel
    }

    private var resolvedScrollHeight: CGFloat {
        guard changelogContentHeight > 0 else { return 64 }
        return min(changelogContentHeight, Self.maxChangelogHeight)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DesignSpacingToken.md) {
            editorialHeader
            Rectangle()
                .fill(theme.divider)
                .frame(height: 0.5)
            changelogSection
            actionFooter
                .padding(.top, DesignSpacingToken.xs)
        }
        .padding(.horizontal, DesignSpacingToken.xl)
        .padding(.top, DesignSpacingToken.xl)
        .padding(.bottom, DesignSpacingToken.lg)
        .background(
            GeometryReader { proxy in
                Color.clear
                    .onAppear { updateSheetHeight(proxy.size.height) }
                    .onChange(of: proxy.size.height) { updateSheetHeight($0) }
            }
        )
        .preferredColorScheme(.dark)
        .interactiveDismissDisabled(version.force)
        .starveilSuccessHaptic(trigger: copyCount)
        .modifier(UpdateSheetChromeModifier(sheetHeight: measuredSheetHeight, isForced: version.force))
    }

    private func updateSheetHeight(_ height: CGFloat) {
        let clamped = min(max(height, 220), 560)
        if abs(clamped - measuredSheetHeight) > 1 {
            measuredSheetHeight = clamped
        }
    }
}

private extension StarveilUpdateSheet {
    var editorialHeader: some View {
        HStack(alignment: .center, spacing: DesignSpacingToken.md) {
            appIconMark
            VStack(alignment: .leading, spacing: DesignSpacingToken.xxs) {
                Text("星幕 \(displayVersionName)")
                    .font(.title2.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .lineLimit(1)
                Text(version.force ? "当前 \(cleanCurrentName) · 重要更新" : "当前 \(cleanCurrentName) · 新版本可用")
                    .font(.subheadline)
                    .foregroundStyle(theme.onImageFaint)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
            if !version.force {
                StarveilGlassCircleButton(systemName: "xmark", size: 34, action: onDismiss)
                    .accessibilityLabel("稍后再说")
            }
        }
    }

    var appIconMark: some View {
        let shape = RoundedRectangle(cornerRadius: 14, style: .continuous)
        return ZStack {
            shape.fill(theme.background)
            StarveilBrandLogo(.homeLogo)
                .padding(DesignSpacingToken.sm)
        }
        .frame(width: 54, height: 54)
        .clipShape(shape)
        .overlay(shape.strokeBorder(theme.glassBorder, lineWidth: 0.5))
        .shadow(color: theme.posterShadow, radius: 10, y: 4)
    }

    var changelogSection: some View {
        let lines = version.changelogLines.isEmpty ? ["优化播放体验与系统稳定性"] : version.changelogLines
        return VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
            Text("本次更新")
                .font(.footnote.weight(.semibold))
                .foregroundStyle(theme.onImageFaint)

            ScrollView(showsIndicators: changelogContentHeight > Self.maxChangelogHeight) {
                VStack(alignment: .leading, spacing: DesignSpacingToken.sm) {
                    ForEach(Array(lines.enumerated()), id: \.offset) { _, line in
                        HStack(alignment: .top, spacing: DesignSpacingToken.sm) {
                            Circle()
                                .fill(theme.onImage.opacity(0.45))
                                .frame(width: 5, height: 5)
                                .padding(.top, 8)
                            Text(line)
                                .font(.subheadline)
                                .foregroundStyle(theme.onImage.opacity(0.92))
                                .lineSpacing(3)
                                .fixedSize(horizontal: false, vertical: true)
                                .frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .background(
                    GeometryReader { proxy in
                        Color.clear
                            .onAppear { changelogContentHeight = proxy.size.height }
                            .onChange(of: proxy.size.height) { changelogContentHeight = $0 }
                    }
                )
            }
            .modifier(UpdateScrollBounceModifier())
            .frame(height: resolvedScrollHeight)
        }
    }

    var actionFooter: some View {
        let hasSource = !version.sourceURL.isEmpty
        return VStack(spacing: DesignSpacingToken.xs) {
            HStack(spacing: DesignSpacingToken.sm) {
                if hasSource {
                    Button(action: copySourceURL) {
                        HStack(spacing: 6) {
                            Image(systemName: copiedSource ? "checkmark" : "doc.on.doc")
                                .font(.subheadline.weight(.semibold))
                            Text(copiedSource ? "已复制" : "复制源")
                                .font(.subheadline.weight(.semibold))
                        }
                        .foregroundStyle(copiedSource ? theme.success : theme.onImage)
                        .padding(.horizontal, DesignSpacingToken.lg)
                        .frame(height: 50)
                        .contentShape(Capsule())
                        .starveilLiquidGlassCapsule(interactive: true)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("复制软件源")
                }

                Button {
                    if let url = primaryRoute.targetURL {
                        openURL(url)
                    }
                } label: {
                    Text(primaryRoute.title)
                        .font(.body.weight(.semibold))
                        .foregroundStyle(theme.ctaForeground)
                        .frame(maxWidth: .infinity)
                        .frame(height: 50)
                        .background(theme.ctaBackground, in: Capsule())
                }
                .buttonStyle(StarveilButtonPressStyle())
            }

            if copiedSource {
                Text("已复制软件源，可粘贴至 SideStore / AltStore / 轻松签更新")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageFaint)
                    .multilineTextAlignment(.center)
                    .transition(.opacity)
            } else if version.force {
                Text("当前版本需完成更新后继续使用")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageFaint)
            }
        }
    }

    func copySourceURL() {
        #if canImport(UIKit)
        UIPasteboard.general.string = version.sourceURL
        #endif
        copyCount += 1
        withAnimation(.easeOut(duration: Motion.fast)) {
            copiedSource = true
        }
    }

    static func resolvePrimaryAction(for version: AppVersion) -> UpdatePrimaryAction {
        let directURL = URL(string: version.url)
        if version.isOTADirectInstall {
            return UpdatePrimaryAction(title: "立即安装", targetURL: directURL)
        }
        if version.installMode == .certSite {
            return UpdatePrimaryAction(title: "前往更新", targetURL: directURL)
        }
        if let signingAction = detectInstalledSigningToolAction(for: version) {
            return signingAction
        }
        return UpdatePrimaryAction(title: "立即更新", targetURL: directURL)
    }

    static func detectInstalledSigningToolAction(for version: AppVersion) -> UpdatePrimaryAction? {
        #if os(iOS)
        if AppVersion.isInstalledViaTrollStore(),
           let trollURL = AppVersion.trollStoreInstallURL(for: version.url) {
            return UpdatePrimaryAction(title: "使用巨魔更新", targetURL: trollURL)
        }
        guard !version.sourceURL.isEmpty else { return nil }
        if let featherURL = AppVersion.featherSourceURL(for: version.sourceURL),
           let probe = URL(string: "feather://"),
           UIApplication.shared.canOpenURL(probe) {
            return UpdatePrimaryAction(title: "在 Feather 中更新", targetURL: featherURL)
        }
        if let sideURL = AppVersion.sideStoreSourceURL(for: version.sourceURL),
           let probe = URL(string: "sidestore://"),
           UIApplication.shared.canOpenURL(probe) {
            return UpdatePrimaryAction(title: "在 SideStore 中更新", targetURL: sideURL)
        }
        if let altURL = AppVersion.altStoreSourceURL(for: version.sourceURL),
           let probe = URL(string: "altstore://"),
           UIApplication.shared.canOpenURL(probe) {
            return UpdatePrimaryAction(title: "在 AltStore 中更新", targetURL: altURL)
        }
        #endif
        return nil
    }
}

private struct UpdateSheetChromeModifier: ViewModifier {
    let sheetHeight: CGFloat
    let isForced: Bool

    func body(content: Content) -> some View {
        #if os(iOS)
        if #available(iOS 26.0, *) {
            content
                .presentationDetents([.height(sheetHeight)])
                .presentationDragIndicator(isForced ? .hidden : .visible)
        } else if #available(iOS 16.4, *) {
            content
                .presentationDetents([.height(sheetHeight)])
                .presentationDragIndicator(isForced ? .hidden : .visible)
                .presentationBackground(.ultraThinMaterial)
                .presentationCornerRadius(32)
        } else {
            content
                .presentationDetents([.medium])
                .presentationDragIndicator(isForced ? .hidden : .visible)
        }
        #else
        content
        #endif
    }
}

private struct UpdateScrollBounceModifier: ViewModifier {
    func body(content: Content) -> some View {
        if #available(iOS 16.4, macOS 13.3, *) {
            content.scrollBounceBehavior(.basedOnSize)
        } else {
            content
        }
    }
}

private struct UpdatePrimaryAction {
    let title: String
    let targetURL: URL?
}
