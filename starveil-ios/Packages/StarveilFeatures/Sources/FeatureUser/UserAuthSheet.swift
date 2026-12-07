import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// 全局统一影院级登录 / 注册 / 本机免密登录弹层。
public struct UserAuthSheet: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.dismiss) private var dismiss

    private let repository: UserCenterRepository
    private let subtitle: String
    private let onSignedIn: (UserDetail) -> Void

    @State private var mode: AuthMode = .login
    @State private var userName = ""
    @State private var password = ""
    @State private var passwordConfirm = ""
    @State private var inviteCode = ""
    @State private var showPassword = false
    @State private var activeAction: AuthActiveAction?
    @State private var errorMessage: String?
    @State private var errorShakeCount = 0
    @State private var successCount = 0
    @FocusState private var focusedField: AuthFocusField?

    public init(
        repository: UserCenterRepository,
        subtitle: String = StarveilLoginReason.general.subtitle,
        onSignedIn: @escaping (UserDetail) -> Void
    ) {
        self.repository = repository
        self.subtitle = subtitle
        self.onSignedIn = onSignedIn
    }

    private var canSubmitCredentials: Bool {
        let hasName = !userName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        guard hasName, !password.isEmpty else { return false }
        return mode == .login || !passwordConfirm.isEmpty
    }

    private var confirmMatches: Bool {
        !passwordConfirm.isEmpty && password == passwordConfirm
    }

    private var confirmMismatch: Bool {
        !passwordConfirm.isEmpty && password != passwordConfirm
    }

    public var body: some View {
        ZStack {
            BrandGlowBackground()
            ScrollView(showsIndicators: false) {
                VStack(spacing: DesignSpacingToken.xl) {
                    AuthBrandHeader(mode: mode, loginSubtitle: subtitle) { dismiss() }
                        .contentShape(Rectangle())
                        .onTapGesture { focusedField = nil }
                    AuthModePicker(mode: $mode) { clearError() }
                    formSection
                    AuthActionFooter(
                        mode: mode,
                        canSubmit: canSubmitCredentials,
                        activeAction: activeAction,
                        onSubmitCredentials: { Task { await submitAuth() } },
                        onDeviceLogin: { Task { await performDeviceLogin() } }
                    )
                }
                .padding(.horizontal, DesignSpacingToken.lg)
                .padding(.top, DesignSpacingToken.md)
                .padding(.bottom, DesignSpacingToken.xxl)
            }
            .scrollDismissesKeyboard(.interactively)
        }
        .preferredColorScheme(.dark)
        .modifier(AuthSheetChromeModifier())
        .starveilErrorHaptic(trigger: errorShakeCount)
        .starveilSuccessHaptic(trigger: successCount)
    }
}

private extension UserAuthSheet {
    var formSection: some View {
        VStack(spacing: DesignSpacingToken.sm) {
            formCard
            if let errorMessage {
                AuthErrorBanner(message: errorMessage)
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
        .modifier(AuthShakeEffect(animatableData: CGFloat(errorShakeCount)))
        .animation(.spring(response: 0.34, dampingFraction: 0.84), value: mode)
        .animation(.spring(response: 0.30, dampingFraction: 0.82), value: errorMessage)
    }

    var formCard: some View {
        VStack(spacing: DesignSpacingToken.none) {
            userNameRow
            AuthFieldDivider()
            passwordRow
            if mode == .register {
                registerExtraRows
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
        .starveilLiquidGlassSurface(cornerRadius: AppShape.xl)
    }

    var userNameRow: some View {
        AuthInputRow(
            spec: AuthInputSpec(
                icon: "person.fill",
                placeholder: "账号或手机号",
                isFocused: focusedField == .userName
            ),
            text: $userName
        ) {
            if !userName.isEmpty && focusedField == .userName {
                Button {
                    userName = ""
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .font(.subheadline)
                        .foregroundStyle(theme.onImageFaint)
                }
                .buttonStyle(.plain)
            }
        }
        .focused($focusedField, equals: .userName)
        .onTapGesture { focusedField = .userName }
        .submitLabel(.next)
        .onSubmit { focusedField = .password }
        .modifier(AuthContentTypeModifier(kind: .username))
    }

    var passwordRow: some View {
        AuthInputRow(
            spec: AuthInputSpec(
                icon: "lock.fill",
                placeholder: mode == .register ? "设置密码" : "密码",
                isSecure: !showPassword,
                isFocused: focusedField == .password
            ),
            text: $password
        ) {
            Button {
                togglePasswordVisibility()
            } label: {
                Image(systemName: showPassword ? "eye.slash.fill" : "eye.fill")
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(showPassword ? theme.onImage : theme.onImageFaint)
                    .frame(width: IconSize.xl, height: IconSize.xl)
                    .contentShape(Rectangle())
                    .starveilSymbolBounce(trigger: showPassword)
            }
            .buttonStyle(.plain)
        }
        .focused($focusedField, equals: .password)
        .onTapGesture { focusedField = .password }
        .submitLabel(mode == .register ? .next : .go)
        .onSubmit { handlePasswordSubmit() }
        .modifier(AuthContentTypeModifier(kind: mode == .register ? .newPassword : .password))
    }

    @ViewBuilder
    var registerExtraRows: some View {
        AuthFieldDivider()
        AuthInputRow(
            spec: AuthInputSpec(
                icon: "checkmark.shield.fill",
                iconTint: confirmMatches ? theme.success : nil,
                placeholder: "再次输入密码",
                isSecure: !showPassword,
                isFocused: focusedField == .passwordConfirm
            ),
            text: $passwordConfirm
        ) {
            confirmStatusIndicator
        }
        .focused($focusedField, equals: .passwordConfirm)
        .onTapGesture { focusedField = .passwordConfirm }
        .submitLabel(.next)
        .onSubmit { focusedField = .inviteCode }
        .modifier(AuthContentTypeModifier(kind: .newPassword))

        AuthFieldDivider()
        AuthInputRow(
            spec: AuthInputSpec(
                icon: "ticket.fill",
                placeholder: "邀请码",
                isFocused: focusedField == .inviteCode
            ),
            text: $inviteCode
        ) {
            Text("选填")
                .font(.caption2.weight(.medium))
                .foregroundStyle(theme.onImageFaint)
                .padding(.horizontal, DesignSpacingToken.xs)
                .padding(.vertical, DesignSpacingToken.xxs)
                .background(theme.chipBackground, in: Capsule())
        }
        .focused($focusedField, equals: .inviteCode)
        .onTapGesture { focusedField = .inviteCode }
        .submitLabel(.go)
        .onSubmit { Task { await submitAuth() } }
    }

    @ViewBuilder
    var confirmStatusIndicator: some View {
        if confirmMatches {
            Image(systemName: "checkmark.circle.fill")
                .font(.subheadline)
                .foregroundStyle(theme.success)
                .transition(.scale.combined(with: .opacity))
        } else if confirmMismatch {
            Image(systemName: "exclamationmark.circle.fill")
                .font(.subheadline)
                .foregroundStyle(theme.badge)
                .transition(.scale.combined(with: .opacity))
        }
    }
}

private extension UserAuthSheet {
    func clearError() {
        withAnimation(.easeOut(duration: Motion.fast)) {
            errorMessage = nil
        }
    }

    func triggerError(_ message: String) {
        withAnimation(.spring(response: 0.36, dampingFraction: 0.45)) {
            errorMessage = message
            errorShakeCount += 1
        }
    }

    func togglePasswordVisibility() {
        let previousFocus = focusedField
        showPassword.toggle()
        if previousFocus == .password || previousFocus == .passwordConfirm {
            focusedField = previousFocus
        }
    }

    func handlePasswordSubmit() {
        if mode == .register {
            focusedField = .passwordConfirm
        } else {
            Task { await submitAuth() }
        }
    }

    func submitAuth() async {
        focusedField = nil
        let name = userName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, !password.isEmpty else {
            triggerError("请输入账号和密码")
            focusedField = name.isEmpty ? .userName : .password
            return
        }
        if mode == .register && password != passwordConfirm {
            triggerError("两次输入的密码不一致")
            focusedField = .passwordConfirm
            return
        }

        activeAction = .credentials
        clearError()
        if mode == .register {
            let regRes = await repository.register(
                userName: name,
                password: password,
                passwordConfirm: passwordConfirm,
                inviteCode: inviteCode.trimmingCharacters(in: .whitespacesAndNewlines)
            )
            if case let .failure(err) = regRes {
                activeAction = nil
                triggerError("注册失败：\(err.userMessage)")
                return
            }
        }
        await completePasswordLogin(name: name)
    }

    func completePasswordLogin(name: String) async {
        let loginRes = await repository.login(userName: name, password: password)
        activeAction = nil
        switch loginRes {
        case let .success(detail):
            successCount += 1
            onSignedIn(detail)
            dismiss()
        case let .failure(err):
            triggerError("登录失败：\(err.userMessage)")
        }
    }

    func performDeviceLogin() async {
        focusedField = nil
        activeAction = .device
        clearError()
        let token = DeviceCredentialStore.loadOrCreateToken()
        #if canImport(UIKit)
        let deviceName = UIDevice.current.name
        let recovery = DeviceCredentialStore.recoveryAnchor(
            vendorId: UIDevice.current.identifierForVendor?.uuidString
        )
        #else
        let deviceName = "iPhone"
        let recovery = DeviceCredentialStore.recoveryAnchor(vendorId: nil)
        #endif
        switch await repository.deviceLogin(token: token, deviceName: deviceName, recovery: recovery) {
        case let .success(returnedToken):
            DeviceCredentialStore.saveToken(returnedToken)
            switch await repository.fetchDetail() {
            case let .success(detail):
                activeAction = nil
                successCount += 1
                onSignedIn(detail)
                dismiss()
            case let .failure(err):
                activeAction = nil
                triggerError("账号信息同步失败：\(err.userMessage)")
            }
        case let .failure(err):
            activeAction = nil
            triggerError("设备登录失败：\(err.userMessage)")
        }
    }
}

private enum AuthContentKind {
    case username
    case password
    case newPassword
}

private struct AuthContentTypeModifier: ViewModifier {
    let kind: AuthContentKind

    func body(content: Content) -> some View {
        #if os(iOS)
        switch kind {
        case .username:
            content.textContentType(.username)
        case .password:
            content.textContentType(.password)
        case .newPassword:
            content.textContentType(.newPassword)
        }
        #else
        content
        #endif
    }
}
