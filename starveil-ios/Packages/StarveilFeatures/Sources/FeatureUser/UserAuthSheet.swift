import CoreCommon
import CoreDesignSystem
import CoreModel
import StarveilData
import SwiftUI

/// 全局统一登录 / 注册 / 设备一键登录弹窗（对齐安卓 `LoginSheet`，支持按 `StarveilLoginReason` 显示专属副标题）。
public struct UserAuthSheet: View {
    @Environment(\.starveilTheme) private var theme
    @Environment(\.dismiss) private var dismiss

    private let repository: UserCenterRepository
    private let subtitle: String
    private let onSignedIn: (UserDetail) -> Void

    @State private var isRegisterMode = false
    @State private var userName = ""
    @State private var password = ""
    @State private var passwordConfirm = ""
    @State private var inviteCode = ""
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    public init(
        repository: UserCenterRepository,
        subtitle: String = StarveilLoginReason.general.subtitle,
        onSignedIn: @escaping (UserDetail) -> Void
    ) {
        self.repository = repository
        self.subtitle = subtitle
        self.onSignedIn = onSignedIn
    }

    public var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(isRegisterMode ? "创建星幕账号" : "登录星幕")
                            .font(.title.weight(.bold))
                            .foregroundStyle(theme.onImage)
                        Text(isRegisterMode ? "注册后自动同步收藏与观影记录" : subtitle)
                            .font(.subheadline)
                            .foregroundStyle(theme.onImageSubtle)
                    }
                    formFields
                    if let errorMessage {
                        Text(errorMessage)
                            .font(.caption)
                            .foregroundStyle(theme.badge)
                    }
                    Button {
                        Task { await submitAuth() }
                    } label: {
                        Text(isSubmitting ? "处理中…" : (isRegisterMode ? "注册并登录" : "登录"))
                            .font(.body.weight(.bold))
                            .foregroundStyle(theme.onPrimary)
                            .frame(maxWidth: .infinity)
                            .frame(height: 50)
                            .background(theme.brandGradient, in: Capsule())
                    }
                    .buttonStyle(.plain)
                    .disabled(isSubmitting)
                    secondaryActions
                }
                .padding(DesignSpacingToken.xl)
            }
            .brandPage()
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("关闭") { dismiss() }
                }
            }
        }
    }

    private var formFields: some View {
        VStack(spacing: 12) {
            TextField("账号 / 手机号", text: $userName)
                .textFieldStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.vertical, 13)
                .starveilGlassCapsule()
                .foregroundStyle(theme.onImage)
            SecureField("密码", text: $password)
                .textFieldStyle(.plain)
                .padding(.horizontal, 16)
                .padding(.vertical, 13)
                .starveilGlassCapsule()
                .foregroundStyle(theme.onImage)
            if isRegisterMode {
                SecureField("确认密码", text: $passwordConfirm)
                    .textFieldStyle(.plain)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .starveilGlassCapsule()
                    .foregroundStyle(theme.onImage)
                TextField("邀请码（选填）", text: $inviteCode)
                    .textFieldStyle(.plain)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .starveilGlassCapsule()
                    .foregroundStyle(theme.onImage)
            }
        }
    }

    private var secondaryActions: some View {
        HStack {
            Button(isRegisterMode ? "已有账号？去登录" : "没有账号？去注册") {
                isRegisterMode.toggle()
                errorMessage = nil
            }
            .font(.subheadline.weight(.medium))
            .foregroundStyle(theme.onImage)
            Spacer()
            Button("设备一键登录") {
                Task { await performDeviceLogin() }
            }
            .font(.subheadline)
            .foregroundStyle(theme.onImageSubtle)
        }
        .padding(.top, 4)
    }

    private func submitAuth() async {
        let name = userName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, !password.isEmpty else {
            errorMessage = "请输入账号和密码"
            return
        }
        isSubmitting = true
        errorMessage = nil
        if isRegisterMode {
            guard password == passwordConfirm else {
                isSubmitting = false
                errorMessage = "两次输入的密码不一致"
                return
            }
            let regRes = await repository.register(
                userName: name,
                password: password,
                passwordConfirm: passwordConfirm,
                inviteCode: inviteCode.trimmingCharacters(in: .whitespacesAndNewlines)
            )
            if case let .failure(err) = regRes {
                isSubmitting = false
                errorMessage = "注册失败：\(err.userMessage)"
                return
            }
        }
        let loginRes = await repository.login(userName: name, password: password)
        isSubmitting = false
        switch loginRes {
        case let .success(detail):
            onSignedIn(detail)
            dismiss()
        case let .failure(err):
            errorMessage = "登录失败：\(err.userMessage)"
        }
    }

    private func performDeviceLogin() async {
        isSubmitting = true
        errorMessage = nil
        let key = "starveil_device_token"
        let token = UserDefaults.standard.string(forKey: key) ?? ""
        switch await repository.deviceLogin(token: token, deviceName: "iPhone") {
        case let .success(returnedToken):
            UserDefaults.standard.set(returnedToken, forKey: key)
            if case let .success(detail) = await repository.fetchDetail() {
                isSubmitting = false
                onSignedIn(detail)
                dismiss()
                return
            }
            isSubmitting = false
            dismiss()
        case let .failure(err):
            isSubmitting = false
            errorMessage = "设备登录失败：\(err.userMessage)"
        }
    }
}
