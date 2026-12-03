package com.starveil.app.navigation

import android.widget.Toast
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.starveil.app.AppContainer
import com.starveil.core.designsystem.LocalLoginPrompt
import com.starveil.core.designsystem.LoginPrompt
import com.starveil.core.designsystem.LoginReason
import com.starveil.feature.user.LoginHostActions
import com.starveil.feature.user.LoginPromptConfig
import com.starveil.feature.user.LoginSheet
import kotlinx.coroutines.launch

/**
 * 登录弹层宿主：把 [LocalLoginPrompt] 接到 [LoginSheet] 上。
 *
 * 必须包住**整棵需要登录能力的树**（含广告全屏层）：广告层里的激励浮层会在游客点
 * 「看广告」时唤起登录，若它在这个宿主外面，读到的就是默认空实现——表现为点了没反应。
 */
@Composable
internal fun LoginPromptHost(
    container: AppContainer,
    config: LoginPromptConfig,
    onOpenAuthForm: (AuthForm) -> Unit,
    content: @Composable () -> Unit,
) {
    var reason by remember { mutableStateOf<LoginReason?>(null) }
    var deviceBusy by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val prompt = remember { LoginPrompt { requested -> reason = requested } }
    CompositionLocalProvider(LocalLoginPrompt provides prompt) {
        content()
        val current = reason
        if (current != null) {
            LoginSheet(
                viewModel = config.viewModel,
                subtitle = current.subtitle,
                choices = config.choices,
                deviceBusy = deviceBusy,
                actions = LoginHostActions(
                    // 先预热资料与记录、推会话并等下层页完成绘制后再撤弹层，避免露出未登录或半成品帧
                    onSignedIn = {
                        scope.launch {
                            container.finishSignIn()
                            awaitUnderlyingFrame()
                            reason = null
                        }
                    },
                    // 不清 reason：弹层留在原处，注册 / 找回密码是盖在它上面的整页表单。
                    // 清掉的话表单关掉后就回不到弹层，用户会以为"登录框被弄没了"。
                    onRegisterClick = { onOpenAuthForm(AuthForm.REGISTER) },
                    onForgotPasswordClick = { onOpenAuthForm(AuthForm.RESET) },
                    onDismiss = { reason = null },
                    onDeviceLogin = {
                        // 用户主动点：解除"登出后不自动登录"的压制再试
                        scope.launch {
                            deviceBusy = true
                            val ok = container.deviceSignInNow()
                            if (ok) {
                                awaitUnderlyingFrame()
                                reason = null
                            } else {
                                // 设备登录失败必须出声：否则界面只是"点了没反应"
                                Toast.makeText(
                                    context,
                                    "设备登录失败，请改用账号或手机号登录",
                                    Toast.LENGTH_SHORT,
                                ).show()
                            }
                            deviceBusy = false
                        }
                    },
                ),
            )
        }
    }
}

/**
 * 「登录后自动续跑」的闸门：未登录先弹登录组件，登录成功立刻执行同一个动作。
 *
 * 用户点的本来是"看广告解锁 / 积分兑换 / 开通会员"，登录只是中间一步；
 * 登录完还要他自己再点一次，体验就是断的。这里把动作挂起来，
 * 等 [AppContainer.session] 变成已登录后自动补跑一次（只跑一次）。
 *
 * 返回的 lambda 直接当按钮回调用。
 */
@Composable
internal fun rememberLoginGate(
    container: AppContainer,
    prompt: LoginPrompt,
    reason: LoginReason = LoginReason.GENERAL,
): (() -> Unit) -> Unit {
    val session by container.session.collectAsStateWithLifecycle()
    var pending by remember { mutableStateOf<(() -> Unit)?>(null) }
    LaunchedEffect(session?.isLoggedIn, pending) {
        if (session?.isLoggedIn == true) {
            val resume = pending ?: return@LaunchedEffect
            pending = null
            resume()
        }
    }
    return { action ->
        if (container.sessionSnapshot()?.isLoggedIn == true) {
            action()
        } else {
            pending = action
            prompt.show(reason)
        }
    }
}
/** 等两帧（约 16–32ms）：第 1 帧让下层页面收到会话并同步状态，第 2 帧完成绘制后再撤弹层。 */
private suspend fun awaitUnderlyingFrame() {
    withFrameNanos { }
    withFrameNanos { }
}

/** 登录原因对应的一句副标题。文案比"请先登录"更具体，用户知道登录能换来什么。 */
private val LoginReason.subtitle: String
    get() = when (this) {
        LoginReason.GENERAL -> "登录后同步收藏、观看记录与会员权益"
        LoginReason.FAVORITE -> "登录后即可收藏，换设备也能找到"
        LoginReason.COMMENT -> "登录后才能发布评论与弹幕"
        LoginReason.PLAY -> "登录后开始观看完整内容"
    }
