import CoreDesignSystem
import CoreModel
import FeatureHome
import FeatureUser
import StarveilData
import SwiftUI

/// 根视图启动流程：配置加载、登录态恢复、开屏直投广告、强制登录锁屏与全局登录弹层。
extension StarveilRootView {
    @ViewBuilder
    func globalAuthSheet(reason: StarveilLoginReason) -> some View {
        if let userRepo = repositories?.user {
            UserAuthSheet(
                repository: userRepo,
                subtitle: reason.subtitle,
                authPolicy: config.authPolicy
            ) { detail in
                profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
                let resume = pendingAfterLogin
                pendingAfterLogin = nil
                resume?()
            }
            .environment(\.starveilTheme, activeTheme)
        }
    }

    /// 启动页结束：首次展示自建直投开屏广告，并触发版本检查。
    func handleSplashFinished() {
        if !hasShownSplashAd, let splash = config.directAds.splash, splash.isDrawable {
            hasShownSplashAd = true
            activeSplashAd = splash
        }
        Task { await updateCoordinator.checkOnLaunch(repository: repositories?.update) }
    }

    /// 冷启动：拉配置 → 刷新登录态；二者就绪后由 `forceLoginLockLayer` 决定是否锁屏。
    func bootstrap() async {
        #if os(iOS)
        if directPlayToken == nil, StarveilOrientationController.shared.isCurrentlyLandscape {
            StarveilOrientationController.shared.lockPortrait()
        }
        #endif
        await loadStartupConfig()
        await refreshProfileAvatar()
        await silentDeviceSignInIfNeeded()
        hasResolvedSession = true

        // 上次进程被杀时留在队列里的埋点，冷启动顺手补发一次；失败留在队列里，不影响启动。
        Task { await repositories?.clientEvents.flush() }
    }

    /// 冷启动静默设备登录（对齐安卓 `afterStartupLoaded`）：强制登录时不做，否则锁屏永远不出现；
    /// 用户主动退出过登录则跳过，直到下次手动登录成功；配置还没到手时也不做——`fallback`
    /// 里的默认策略会把后台的 `force_login` 当成关闭，凭空建出一个设备账号。失败静默忽略。
    func silentDeviceSignInIfNeeded() async {
        guard !profileBadge.isLoggedIn,
              hasStoredConfig,
              let userRepo = repositories?.user,
              UserDeviceSignIn.shouldSilentSignIn(policy: config.authPolicy) else { return }
        let outcome = await UserDeviceSignIn.signIn(
            repository: userRepo,
            includeRecovery: config.authPolicy.deviceRecovery
        )
        if case let .success(detail) = outcome {
            profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
        }
    }

    /// 后台开启 `force_login` 且未登录：整屏锁定登录（对齐安卓 `LoginLockScreen`）。
    /// 无关闭键、不可下滑或点空白收起；登录成功后淡出，退出登录 / 401 后重新锁定。
    var isForceLoginLocked: Bool {
        config.authPolicy.forceLogin && hasResolvedSession && !profileBadge.isLoggedIn
            && repositories?.user != nil
    }

    @ViewBuilder
    var forceLoginLockLayer: some View {
        if isForceLoginLocked, let userRepo = repositories?.user {
            UserAuthSheet(
                repository: userRepo,
                subtitle: "登录后开始观看",
                authPolicy: config.authPolicy,
                isForced: true
            ) { detail in
                withAnimation(.easeOut(duration: Motion.medium)) {
                    profileBadge = HomeProfileBadge(isLoggedIn: true, avatarURL: detail.avatarURL)
                }
            }
            .environment(\.starveilTheme, activeTheme)
            .contentShape(Rectangle())
            .ignoresSafeArea(.container)
            .transition(.opacity)
            .zIndex(40)
        }
    }
}

extension StarveilRootView {
    func loadStartupConfig() async {
        guard let startupRepository = repositories?.startup else { return }
        hasStoredConfig = await startupRepository.hasStoredConfig()
        config = await startupRepository.cachedConfig()
        if case let .success(latest) = await startupRepository.fetchConfig() {
            config = latest
            hasStoredConfig = true
        }
    }

    /// 切回前台静默刷新启动配置（对齐安卓前后台热更新）：失败保留当前有效配置不清空。
    func refreshStartupConfigSilently() async {
        guard hasResolvedSession, let startupRepository = repositories?.startup else { return }
        if case let .success(latest) = await startupRepository.fetchConfig() {
            config = latest
            hasStoredConfig = true
        }
    }
}
