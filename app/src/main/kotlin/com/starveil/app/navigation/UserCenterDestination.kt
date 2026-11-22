package com.starveil.app.navigation

import android.content.Context
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import com.starveil.app.AppContainer
import com.starveil.app.R
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.designsystem.LocalMemberEnabled
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.core.model.Skins
import com.starveil.core.model.UserCenterVariant
import com.starveil.feature.user.UserCenterActions
import com.starveil.feature.user.UserCenterScreen
import com.starveil.feature.user.UserCenterViewModel
import com.starveil.feature.user.UserNavigation
import com.starveil.feature.user.ScanLoginDialog
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.CoroutineScope

/** 用户中心的皮肤变体：本地选择优先，服务端 `app_theme_ui` 只当默认值。 */
@Composable
private fun rememberUserCenterVariant(container: AppContainer, localSkin: String) =
    androidx.compose.runtime.produceState(UserCenterVariant.A, container, localSkin) {
        value = when (val startup = container.startupRepository.load()) {
            is AppResult.Success ->
                Skins.userCenter(Skins.resolve(startup.value.skinCode, localSkin).skin)

            is AppResult.Failure -> UserCenterVariant.A
        }
    }

/** 我的页目的地：从 [AppDestinations] 挪出来，避免那个文件顶到 400 行闸门。 */
internal fun NavGraphBuilder.userCenterDestination(nav: NavHostController, container: AppContainer) {
    composable(UserNavigation.USER_CENTER_ROUTE) {
        TabDockFrame(UserNavigation.USER_CENTER_ROUTE) {
            UserCenterRoute(nav = nav, container = container)
        }
    }
}

/**
 * 目的地内容单独成一个 @Composable：它要读 5 个 CompositionLocal 再拼一串回调，
 * 挤在 `composable {}` 里会把外层函数顶过 LongMethod 阈值。
 */
@Composable
private fun UserCenterRoute(nav: NavHostController, container: AppContainer) {
    val localSkin by container.themePreference.skinCode
        .collectAsStateWithLifecycle(initialValue = "")
    val variant by rememberUserCenterVariant(container, localSkin)
    val context = LocalContext.current
    val memberEnabled = LocalMemberEnabled.current
    val loginPrompt = LocalLoginPrompt.current
    val scope = rememberCoroutineScope()
    // 扫到票后先弹确认框：二维码可能是别人发来的，直接确认会把当前账号登进对方浏览器。
    var pendingTicket by remember { mutableStateOf<String?>(null) }
    // 扫码登录：CaptureActivity 自带相机权限申请；确认成功后网页轮询即拿到会话。
    val scanner = rememberLauncherForActivityResult(ScanContract()) { result ->
        handleScannedContents(result.contents, context, scope) { ticket -> pendingTicket = ticket }
    }

    val userCenterViewModel = tabViewModel<UserCenterViewModel>(
        nav = nav,
        factory = UserCenterViewModel.factory(
            authRepository = container.authRepository,
            variant = variant,
            userRepository = container.userRepository,
            pointsRepository = container.pointsRepository,
            messageRepository = container.messageRepository,
            historyRepository = container.continueWatchingRepository,
            memberEnabled = memberEnabled,
            initialSession = container.sessionSnapshot(),
            initialProfile = container.userRepository.cachedProfile(),
            // 头像存的是站内相对路径，拼上域名才能请求
            apiHost = context.getString(R.string.starveil_api_host),
        ),
    )
    // 登录层不跳路由，页面不会 resume：会话一变就主动同步，否则登录完还显示"登录 / 注册"
    val session by container.session.collectAsStateWithLifecycle()
    LaunchedEffect(session?.userId) { userCenterViewModel.syncSession() }
    UserCenterScreen(
        viewModel = userCenterViewModel,
        actions = UserCenterActions(
            onLoginClick = { nav.openUserCenterEntry(container, loginPrompt) },
            // 收藏 / 设置 / 积分 / 提现 / 会员：未登录直接弹登录层，不进页面再显示"去登录"
            onEntryClick = { label ->
                if (session?.isLoggedIn == true || !entryRequiresAccount(label)) {
                    nav.handleUserEntry(label, memberEnabled, context)
                } else {
                    loginPrompt.show(LoginReason.GENERAL)
                }
            },
            onHistoryClick = { item -> nav.openContinueWatching(container, item, scope) },
            onOpenMessages = { nav.navigate(UserNavigation.MESSAGES_ROUTE) },
            // 扫码确认需要"我是谁"：未登录先走登录，登录后再扫。
            onScanClick = {
                if (session?.isLoggedIn == true) {
                    scanner.launch(
                        ScanOptions().apply {
                            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
                            setPrompt("扫描网页登录二维码")
                            setBeepEnabled(false)
                            setOrientationLocked(false)
                        },
                    )
                } else {
                    loginPrompt.show(LoginReason.GENERAL)
                }
            },
            onLogoutClick = {
                userCenterViewModel.logout()
                container.onSignedOut()
                nav.popBackStack()
            },
        ),
    )

    pendingTicket?.let { ticket ->
        ScanLoginDialog(
            accountName = container.sessionSnapshot()?.let { it.nickName.ifBlank { it.userName } }.orEmpty(),
            onConfirm = {
                pendingTicket = null
                scope.launch {
                    when (val confirmed = container.authRepository.qrConfirm(ticket)) {
                        is AppResult.Success ->
                            Toast.makeText(context, "已确认，网页正在登录", Toast.LENGTH_SHORT).show()

                        is AppResult.Failure ->
                            Toast.makeText(context, confirmed.error.scanErrorText(), Toast.LENGTH_SHORT).show()
                    }
                }
            },
            onDismiss = { pendingTicket = null },
        )
    }
}



/**
 * 扫码结果统一在这里处理：非本站二维码只提示，不把随机串当登录票据；
 * 合法票据等 Activity 回来、系统栏动画落定后再弹确认框。
 */
private fun handleScannedContents(
    contents: String?,
    context: Context,
    scope: CoroutineScope,
    onTicket: (String) -> Unit,
) {
    val ticket = contents?.let(::parseQrTicket)
    if (ticket == null) {
        if (!contents.isNullOrBlank()) {
            Toast.makeText(context, "这不是登录二维码", Toast.LENGTH_SHORT).show()
        }
        return
    }
    scope.launch {
        delay(180)
        onTicket(ticket)
    }
}

/**
 * 「我的」页的登录入口：已登录进「个人资料」，未登录弹登录层。
 *
 * 不跳 `LOGIN_ROUTE`：用户中心的定位是"登录后还在原地"，
 * 跳独立登录页会丢掉他刚看的卡片位置。
 */
private fun NavHostController.openUserCenterEntry(container: AppContainer, prompt: LoginPrompt) {
    if (container.sessionSnapshot()?.isLoggedIn == true) {
        navigate(UserNavigation.PROFILE_ROUTE)
    } else {
        prompt.show(LoginReason.GENERAL)
    }
}

/**
 * 从扫码结果里取 ticket：只认本站的 `starveil://qrlogin?ticket=...`。
 *
 * 不把任意 URL/文本当凭证：扫到别的二维码时应明确提示，而不是拿一段随机串去确认。
 */
private fun parseQrTicket(raw: String): String? {
    val text = raw.trim()
    if (!text.startsWith("starveil://qrlogin", ignoreCase = true)) return null
    return Regex("[?&]ticket=([^&]+)")
        .find(text)
        ?.groupValues
        ?.getOrNull(1)
        ?.takeIf { it.isNotBlank() }
}

/** 扫码确认失败时的短提示；toast 只放一句，详细错误看日志。 */
private fun AppError.scanErrorText(): String = when (this) {
    is AppError.Business -> message.ifBlank { "扫码确认失败" }
    is AppError.Network -> "网络异常，请稍后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "扫码确认失败"
}
