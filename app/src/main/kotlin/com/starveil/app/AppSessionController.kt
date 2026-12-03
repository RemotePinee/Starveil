package com.starveil.app

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.AuthRepository
import com.starveil.core.data.DeviceCredentialStore
import com.starveil.core.data.SessionStore
import com.starveil.core.model.Session
import com.starveil.core.network.ApiClient
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * 会话状态流与设备静默登录控制器：从 [AppContainer] 拆出，保持对外接口零变更。
 */
internal class AppSessionController(
    private val apiClient: ApiClient,
    private val sessionStore: SessionStore,
    val deviceCredentials: DeviceCredentialStore,
    private val authRepository: () -> AuthRepository,
) {
    /** cookie jar 里现有的会话（同步）；进"我的"页首帧用，避免先渲染成未登录。 */
    fun sessionSnapshot(): Session? = Session.fromCookies(apiClient.sessionCookies())

    private val loginState = MutableStateFlow(sessionSnapshot())
    val session: StateFlow<Session?> = loginState.asStateFlow()

    private var deviceLoginFailure: String? = null

    fun refreshSession() {
        loginState.value = sessionSnapshot()
    }

    suspend fun silentDeviceSignIn(publishSession: Boolean = true): Boolean = when {
        sessionSnapshot()?.isLoggedIn == true -> true
        deviceCredentials.isSuppressed -> false
        else -> createDeviceSession(publishSession = publishSession)
    }

    suspend fun deviceSignInNow(
        notifyFailure: (String) -> Unit = {},
        publishSession: Boolean = true,
    ): Boolean {
        deviceCredentials.clearSuppressed()
        deviceLoginFailure = null
        val signedIn = silentDeviceSignIn(publishSession = publishSession)
        if (!signedIn) notifyFailure(deviceLoginFailure ?: DEVICE_LOGIN_FAILED_MESSAGE)
        return signedIn
    }

    suspend fun restoreSessionCookies() {
        val stored = sessionStore.load() ?: return
        apiClient.restoreSessionCookies(stored.toCookieMap())
        refreshSession()
    }

    fun clearSession() {
        apiClient.clearSession()
        refreshSession()
    }

    private suspend fun createDeviceSession(publishSession: Boolean): Boolean {
        val token = deviceCredentials.loadOrCreate() ?: return false
        val result = authRepository().deviceLogin(
            token = token,
            deviceName = deviceCredentials.deviceName(),
            recovery = deviceCredentials.recoveryId(),
        )
        return when (result) {
            is AppResult.Success -> {
                deviceCredentials.save(result.value.token)
                if (publishSession) refreshSession()
                true
            }

            is AppResult.Failure -> {
                deviceLoginFailure = (result.error as? AppError.Business)?.message
                false
            }
        }
    }

    private companion object {
        const val DEVICE_LOGIN_FAILED_MESSAGE = "设备登录失败，请稍后再试或用账号密码登录"
    }
}
