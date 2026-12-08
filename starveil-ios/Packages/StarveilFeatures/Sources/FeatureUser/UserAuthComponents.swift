import CoreDesignSystem
import CoreModel
import SwiftUI

enum AuthMode: String, CaseIterable, Equatable {
    case login
    case register

    var tabTitle: String {
        switch self {
        case .login: return "账号登录"
        case .register: return "新用户注册"
        }
    }

    var headline: String {
        switch self {
        case .login: return "登录星幕"
        case .register: return "创建星幕账号"
        }
    }

    var primaryButtonTitle: String {
        switch self {
        case .login: return "登录"
        case .register: return "注册并登录"
        }
    }

    var submittingTitle: String {
        switch self {
        case .login: return "正在登录…"
        case .register: return "正在创建账号…"
        }
    }
}

enum AuthFocusField: Hashable {
    case userName
    case password
    case passwordConfirm
    case inviteCode
}

enum AuthActiveAction: Equatable {
    case credentials
    case device
}

/// 顶部影院品牌标识头：微光 Logo 徽章 + 动态主副标题 + 右上液态玻璃关闭键。
struct AuthBrandHeader: View {
    @Environment(\.starveilTheme) private var theme
    let mode: AuthMode
    let loginSubtitle: String
    var showsClose: Bool = true
    let onDismiss: () -> Void

    private var subtitleText: String {
        mode == .login ? loginSubtitle : "注册后自动同步收藏、观影记录与会员权益"
    }

    var body: some View {
        VStack(spacing: DesignSpacingToken.md) {
            HStack {
                Spacer()
                if showsClose {
                    StarveilGlassCircleButton(systemName: "xmark", size: 36, action: onDismiss)
                        .accessibilityLabel("关闭")
                } else {
                    Color.clear.frame(width: 36, height: 36)
                }
            }

            brandEmblem

            VStack(spacing: DesignSpacingToken.xs) {
                Text(mode.headline)
                    .font(.title2.weight(.bold))
                    .foregroundStyle(theme.onImage)
                    .contentTransition(.opacity)
                Text(subtitleText)
                    .font(.subheadline)
                    .foregroundStyle(theme.onImageSubtle)
                    .multilineTextAlignment(.center)
                    .fixedSize(horizontal: false, vertical: true)
                    .contentTransition(.opacity)
            }
            .padding(.horizontal, DesignSpacingToken.sm)
        }
    }

    private var brandEmblem: some View {
        ZStack {
            Circle()
                .fill(theme.badge.opacity(0.24))
                .frame(width: 64, height: 64)
                .offset(x: 12, y: -10)
                .blur(radius: 26)
            Circle()
                .fill(theme.primary.opacity(0.18))
                .frame(width: 72, height: 72)
                .offset(x: -10, y: 10)
                .blur(radius: 28)

            RoundedRectangle(cornerRadius: 20, style: .continuous)
                .fill(theme.onImageSurface)
                .frame(width: 68, height: 68)
                .overlay {
                    StarveilBrandLogo(.homeLogo)
                        .frame(width: 38, height: 38)
                }
                .overlay(
                    RoundedRectangle(cornerRadius: 20, style: .continuous)
                        .strokeBorder(theme.glassBorder, lineWidth: DesignSpacingToken.stroke)
                )
                .shadow(color: theme.posterShadow, radius: 18, y: 10)
        }
        .padding(.top, DesignSpacingToken.xxs)
    }
}

/// 原生液态玻璃胶囊分段切换器（登录 / 注册滑动指示条 + 触感反馈）。
struct AuthModePicker: View {
    @Environment(\.starveilTheme) private var theme
    @Binding var mode: AuthMode
    @Namespace private var pillNamespace
    let onModeChanged: () -> Void

    var body: some View {
        HStack(spacing: DesignSpacingToken.xxs) {
            ForEach(AuthMode.allCases, id: \.self) { item in
                segmentButton(item)
            }
        }
        .padding(DesignSpacingToken.xxs)
        .starveilLiquidGlassCapsule(interactive: false)
        .starveilSelectionHaptic(trigger: mode)
    }

    private func segmentButton(_ item: AuthMode) -> some View {
        let isSelected = mode == item
        return Button {
            guard mode != item else { return }
            withAnimation(.spring(response: 0.34, dampingFraction: 0.82)) {
                mode = item
            }
            onModeChanged()
        } label: {
            Text(item.tabTitle)
                .font(.subheadline.weight(isSelected ? .semibold : .medium))
                .foregroundStyle(isSelected ? theme.ctaForeground : theme.onImageSubtle)
                .frame(maxWidth: .infinity)
                .frame(height: 38)
                .background {
                    if isSelected {
                        Capsule()
                            .fill(theme.ctaBackground)
                            .matchedGeometryEffect(id: "auth_mode_pill", in: pillNamespace)
                    }
                }
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }
}

struct AuthInputSpec {
    let icon: String
    let iconTint: Color?
    let placeholder: String
    let isSecure: Bool
    let isFocused: Bool

    init(
        icon: String,
        iconTint: Color? = nil,
        placeholder: String,
        isSecure: Bool = false,
        isFocused: Bool = false
    ) {
        self.icon = icon
        self.iconTint = iconTint
        self.placeholder = placeholder
        self.isSecure = isSecure
        self.isFocused = isFocused
    }
}

/// 单行毛玻璃输入栏：焦点响应图标 + 自定义占位色 + 可选清空/显隐切换。
struct AuthInputRow<Trailing: View>: View {
    @Environment(\.starveilTheme) private var theme
    let spec: AuthInputSpec
    @Binding var text: String
    let trailing: () -> Trailing

    init(
        spec: AuthInputSpec,
        text: Binding<String>,
        @ViewBuilder trailing: @escaping () -> Trailing = { EmptyView() }
    ) {
        self.spec = spec
        self._text = text
        self.trailing = trailing
    }

    var body: some View {
        HStack(spacing: DesignSpacingToken.sm) {
            Image(systemName: spec.icon)
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(spec.iconTint ?? (spec.isFocused ? theme.onImage : theme.onImageFaint))
                .frame(width: IconSize.md, alignment: .center)
                .animation(.easeOut(duration: Motion.fast), value: spec.isFocused)

            inputField
                .textFieldStyle(.plain)
                .font(.body)
                .foregroundStyle(theme.onImage)
                .tint(theme.onImage)
                .autocorrectionDisabled()
                .modifier(AuthTextInputModifier())

            trailing()
        }
        .padding(.horizontal, DesignSpacingToken.md)
        .frame(height: 54)
        .contentShape(Rectangle())
    }

    @ViewBuilder
    private var inputField: some View {
        let promptText: Text = {
            if #available(iOS 17.0, macOS 14.0, *) {
                return Text(spec.placeholder).foregroundStyle(theme.onImageFaint)
            }
            return Text(spec.placeholder)
        }()
        if spec.isSecure {
            SecureField("", text: $text, prompt: promptText)
        } else {
            TextField("", text: $text, prompt: promptText)
        }
    }
}

private struct AuthTextInputModifier: ViewModifier {
    func body(content: Content) -> some View {
        #if os(iOS)
        content.textInputAutocapitalization(.never)
        #else
        content
        #endif
    }
}

/// 表单内嵌错误提示胶囊（柔和告警底色 + 图标 + 文案）。
struct AuthErrorBanner: View {
    @Environment(\.starveilTheme) private var theme
    let message: String

    var body: some View {
        HStack(spacing: DesignSpacingToken.xs) {
            Image(systemName: "exclamationmark.circle.fill")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(theme.badge)
            Text(message)
                .font(.footnote.weight(.medium))
                .foregroundStyle(theme.onImage)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, DesignSpacingToken.md)
        .padding(.vertical, DesignSpacingToken.sm)
        .background(theme.badge.opacity(0.16), in: RoundedRectangle(cornerRadius: AppShape.lg, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: AppShape.lg, style: .continuous)
                .strokeBorder(theme.badge.opacity(0.42), lineWidth: 0.8)
        )
    }
}

/// 底部操作区：纯白主按钮 + 分隔线 + 液态玻璃本机一键免密登录。
struct AuthActionFooter: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.openURL) private var openURL
    let mode: AuthMode
    let canSubmit: Bool
    let activeAction: AuthActiveAction?
    let authPolicy: AuthPolicyConfig
    let onSubmitCredentials: () -> Void
    let onDeviceLogin: () -> Void

    private var isBusy: Bool { activeAction != nil }

    var body: some View {
        VStack(spacing: DesignSpacingToken.md) {
            if authPolicy.supportsPasswordLogin {
                primaryButton
            }
            if authPolicy.supportsPasswordLogin && authPolicy.supportsDeviceLogin {
                dividerRow
            }
            if authPolicy.supportsDeviceLogin {
                deviceLoginButton
                Text("本机免密登录将自动绑定当前设备并同步观看进度")
                    .font(.caption2)
                    .foregroundStyle(theme.onImageFaint)
                    .multilineTextAlignment(.center)
                    .padding(.top, DesignSpacingToken.xxs)
            }
            legalLinksRow
        }
    }

    @ViewBuilder
    private var legalLinksRow: some View {
        let agreement = authPolicy.safeAgreementURL
        let privacy = authPolicy.safePrivacyURL
        if agreement != nil || privacy != nil {
            HStack(spacing: DesignSpacingToken.sm) {
                if let agreement {
                    Button("用户协议") { openURL(agreement) }
                        .font(.caption2.weight(.medium))
                        .foregroundStyle(theme.onImageSubtle)
                        .buttonStyle(.plain)
                }
                if agreement != nil && privacy != nil {
                    Text("·").font(.caption2).foregroundStyle(theme.onImageFaint)
                }
                if let privacy {
                    Button("隐私政策") { openURL(privacy) }
                        .font(.caption2.weight(.medium))
                        .foregroundStyle(theme.onImageSubtle)
                        .buttonStyle(.plain)
                }
            }
            .padding(.top, DesignSpacingToken.xxs)
        }
    }

    private var primaryButton: some View {
        Button(action: onSubmitCredentials) {
            HStack(spacing: DesignSpacingToken.xs) {
                if activeAction == .credentials {
                    ProgressView()
                        .tint(theme.ctaForeground)
                }
                Text(activeAction == .credentials ? mode.submittingTitle : mode.primaryButtonTitle)
                    .font(.body.weight(.bold))
                if activeAction != .credentials && canSubmit {
                    Image(systemName: "arrow.right")
                        .font(.subheadline.weight(.bold))
                        .transition(.opacity.combined(with: .scale(scale: 0.8)))
                }
            }
            .foregroundStyle(theme.ctaForeground)
            .frame(maxWidth: .infinity)
            .frame(height: 54)
            .background(theme.ctaBackground, in: Capsule())
            .opacity(canSubmit || activeAction == .credentials ? 1.0 : 0.52)
            .animation(.easeOut(duration: Motion.medium), value: canSubmit)
        }
        .buttonStyle(StarveilButtonPressStyle())
        .disabled(isBusy)
    }

    private var dividerRow: some View {
        HStack(spacing: DesignSpacingToken.sm) {
            Rectangle()
                .fill(theme.divider)
                .frame(height: 0.5)
            Text("或")
                .font(.caption)
                .foregroundStyle(theme.onImageFaint)
            Rectangle()
                .fill(theme.divider)
                .frame(height: 0.5)
        }
        .padding(.vertical, DesignSpacingToken.xxs)
    }

    private var deviceLoginButton: some View {
        Button(action: onDeviceLogin) {
            HStack(spacing: DesignSpacingToken.sm) {
                if activeAction == .device {
                    ProgressView()
                        .tint(theme.onImage)
                } else {
                    Image(systemName: "iphone.gen3")
                        .font(.body.weight(.semibold))
                        .foregroundStyle(theme.onImage)
                }
                Text(activeAction == .device ? "正在识别本机账号…" : "本机一键免密登录")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(theme.onImage)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 52)
            .contentShape(Capsule())
            .starveilGlassCapsule()
        }
        .buttonStyle(StarveilButtonPressStyle())
        .disabled(isBusy)
    }
}
