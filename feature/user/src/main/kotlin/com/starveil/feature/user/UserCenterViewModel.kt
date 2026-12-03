package com.starveil.feature.user

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.common.AppResult
import com.starveil.core.data.AuthRepository
import com.starveil.core.data.ContinueWatchingRepository
import com.starveil.core.data.MessageRepository
import com.starveil.core.data.PointsRepository
import com.starveil.core.data.UserRepository
import com.starveil.core.model.ContinueWatching
import com.starveil.core.model.Session
import com.starveil.core.model.ShareLink
import com.starveil.core.model.UserCenterVariant
import com.starveil.core.model.UserProfile
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

private const val SHARE_FAILED = "海报生成失败，稍后重试"

/** 面板拉不起来：设备上没有能接收 `ACTION_SEND` 的应用，与"海报生成失败"分开说。 */
private const val SHARE_NO_TARGET = "没有可用的分享应用，请稍后重试"
/**
 * 一次性事件走 Channel，不塞进 UiState）。
 */
data class UserCenterEvent(val text: String, val asToast: Boolean = false)

/**
 * 用户中心状态持有者。会话读 [AuthRepository]，资料读 [UserRepository]。
 *
 * 与的差别：旧 6 个 Fragment 各自在 `onResume` 里读一遍 SP 再手改控件可见性，
 * 数值还散落在各处手动 setText；这里只把会话和一份资料读进 [UserCenterUiState]，
 * 可见性差异由 [UserCenterLayouts] 的配置表达，数值由 [UserCenterUiState.values] 提供。
 *
 * @param variant 皮肤变体，由 `:app` 用 `Skins.userCenter(skin)` 算好后注入
 * @param userRepository 资料仓库；为 null 表示调用方还没接线，此时不发资料请求，
 *   三栏数值停在占位符（页面结构与皮肤不受影响）
 */
class UserCenterViewModel(
    private val authRepository: AuthRepository,
    private val userRepository: UserRepository? = null,
    private val pointsRepository: PointsRepository? = null,
    /** 观看记录的来源：与历史页、首页「继续观看」同一份，不另建接口。 */
    private val historyRepository: ContinueWatchingRepository? = null,
    /** 消息中心：这里只用来取未读数，消息页自己持有仓库。 */
    private val messageRepository: MessageRepository? = null,
    private val variant: UserCenterVariant = UserCenterVariant.A,
    private val memberEnabled: Boolean = true,
    /** 冷启动进页时 cookie 里已有的会话：首帧就按登录态渲染，不会先闪一下"未登录"。 */
    initialSession: Session? = null,
    initialProfile: UserProfile? = null,
    apiHost: String = "",
) : ViewModel() {

    private val _state = MutableStateFlow(
        UserCenterUiState(
            variant = variant,
            session = initialSession,
            profile = initialProfile,
            isLoading = initialSession == null,
            // 首帧先铺快照（AGENTS.md §9）：进来直接看到上次的记录，网络回来原地覆盖
            history = historyRepository?.cachedHistory().orEmpty(),
            memberEnabled = memberEnabled,
            apiHost = apiHost,
        ),
    )
    val state: StateFlow<UserCenterUiState> = _state.asStateFlow()

    private val _events = Channel<UserCenterEvent>(Channel.BUFFERED)
    val events: Flow<UserCenterEvent> = _events.receiveAsFlow()

    /** 分享信息到位后交给页面去拼海报（Channel 不重放，旋屏不会重复弹分享面板）。 */
    private val shareRequests = Channel<ShareLink>(Channel.BUFFERED)
    val shareLinks: Flow<ShareLink> = shareRequests.receiveAsFlow()

    /** 分享面板是否已经拉起：只在 `startActivity` 成功后置位，拉起失败不发奖。 */
    private var shareLaunched = false
    /** 正在进行的会话/资料同步句柄，用于去重同帧触发的 syncSession（如 LaunchedEffect + onResumed）。 */
    private var syncJob: Job? = null

    private val _shareConfirm = MutableStateFlow(false)

    /**
     * 回到前台后是否要弹一次「分享完成了吗」。
     *
     * chooser 没有可靠的结果回调（见 `SharePoster.share` 的注释），"拉起即发奖"
     * 会把用户点开又取消也算成分享成功；改成回到前台再确认一次，确认了才发。
     */
    val shareConfirm: StateFlow<Boolean> = _shareConfirm.asStateFlow()

    init {
        load()
    }

    /** 退出登录。只清本地 SP，不请求 `/v1.auth/logout`（见 DefaultAuthRepository）。 */
    fun logout() {
        syncJob?.cancel()
        viewModelScope.launch {
            authRepository.logout()
            _state.update { it.withSignedOut() }
        }
    }

    /** 下拉刷新/重新进入页面：先重读会话，有会话再重拉资料。 */
    fun refresh() = load()

    /**
     * 回到前台或会话变更时同步状态。
     *
     * @param observedSession 宿主已观测到的最新会话；登录弹层已预热资料/记录时直接同步落地，
     *   避免再等 `authRepository.restore()` 挂起或重发一轮请求造成画面二次跳变。
     */
    fun syncSession(observedSession: Session? = null) {
        val currentUserId = _state.value.session?.userId
        val activeJob = syncJob
        val switched = observedSession?.takeIf { it.isLoggedIn && it.userId != currentUserId }
        if (switched != null) {
            activeJob?.cancel()
            val prewarmed = applyLoggedInSession(switched)
            if (!prewarmed) {
                syncJob = viewModelScope.launch { fetchAccountData(quietProfile = false) }
            }
            return
        }
        syncJob = viewModelScope.launch {
            val session = authRepository.restore()
            if (session?.userId != currentUserId) {
                activeJob?.cancel()
                applySessionChanged(session)
                return@launch
            }
            if (activeJob?.isActive == true || session == null) return@launch
            val cached = userRepository?.cachedProfile()
            if (cached != null && cached != _state.value.profile) {
                _state.update { it.copy(profile = cached) }
            }
            fetchAccountData(quietProfile = true)
        }
    }

    private suspend fun applySessionChanged(session: Session?) {
        if (session == null) {
            _state.update { it.withSignedOut() }
            return
        }
        if (!applyLoggedInSession(session)) {
            fetchAccountData(quietProfile = false)
        }
    }

    private fun applyLoggedInSession(session: Session): Boolean {
        val cachedProfile = userRepository?.cachedProfile()
        val cachedHistory = historyRepository?.cachedHistory().orEmpty()
        _state.update {
            it.withLoggedInSession(
                session = session,
                cachedProfile = cachedProfile,
                cachedHistory = cachedHistory,
                hasHistoryRepo = historyRepository != null,
            )
        }
        return cachedProfile != null
    }

    /**
     * 回到前台：同步会话 + 处理「待确认的分享奖励」。
     *
     * 分享面板是另一个 Activity，用户取消回来同样会触发 ON_RESUME，
     * 所以这里只能问一句，不能把"回到前台"当成分享成功的证据。
     */
    fun onResumed() {
        syncSession()
        if (!shareLaunched) return
        shareLaunched = false
        _shareConfirm.value = true
    }

    private fun load() {
        syncJob?.cancel()
        syncJob = viewModelScope.launch {
            // 未读数与登录态无关：游客也要能看到公告，所以先拉再判会话。
            refreshUnread()
            val session = authRepository.restore()
            if (session == null) {
                _state.update {
                    it.copy(
                        session = null,
                        profile = null,
                        history = emptyList(),
                        isHistoryLoading = false,
                        isLoading = false,
                    )
                }
                return@launch
            }
            _state.update {
                it.copy(
                    session = session,
                    isLoading = false,
                    isHistoryLoading = historyRepository != null && it.history.isEmpty(),
                )
            }
            fetchAccountData(quietProfile = false)
        }
    }

    /**
     * 未读消息数：只影响铃铛上的红点，失败就保持原值。
     *
     * 不为它弹错误、不把它并进整页的错误态——红点少亮一次远好过整页报错。
     */
    private suspend fun refreshUnread() {
        val repository = messageRepository ?: return
        val result = repository.unreadCount()
        if (result is AppResult.Success<Int>) {
            _state.update { it.copy(unreadMessages = result.value) }
        }
    }

    /** 并发拉取资料与观看记录，结果在单次 state.update 里合并提交，减少页面重排次数。 */
    private suspend fun fetchAccountData(quietProfile: Boolean) = coroutineScope {
        val profileDeferred = async { userRepository?.loadProfile() }
        val historyDeferred = async { historyRepository?.recent() }
        val profileResult = profileDeferred.await()
        val historyResult = historyDeferred.await()
        val failureMessage = (profileResult as? AppResult.Failure)
            ?.takeIf { !quietProfile }
            ?.error
            ?.toPageMessage()

        _state.update { current ->
            current.withAccountData(profileResult, historyResult, quietProfile, failureMessage)
        }
        if (failureMessage != null) {
            _events.send(UserCenterEvent(text = failureMessage))
        }
    }

    /** 分享：先拿后台配的标题 / 描述 / 链接，海报由页面画。 */
    fun share() {
        val repository = pointsRepository ?: return
        viewModelScope.launch {
            when (val link = repository.shareLink()) {
                is AppResult.Success -> shareRequests.send(link.value)
                is AppResult.Failure -> _events.send(UserCenterEvent(text = link.error.toPageMessage()))
            }
        }
    }

    /** 用户已确认分享发出后领分享积分；服务端每天只发一次，返回 0 表示今天已经领过。 */
    fun onShared() {
        val repository = pointsRepository ?: return
        viewModelScope.launch {
            when (val score = repository.shareScore()) {
                is AppResult.Success -> _events.send(
                    UserCenterEvent(
                        text = if (score.value > 0) "分享成功，积分 +${score.value}" else "今日分享奖励已领取",
                        asToast = true,
                    ),
                )
                is AppResult.Failure -> _events.send(UserCenterEvent(text = score.error.toPageMessage()))
            }
        }
    }

    /** 分享面板真的拉起来了（`SharePoster.share` 返回 true）：只记待发放，不发奖。 */
    fun onShareLaunched() {
        shareLaunched = true
    }

    /** 用户确认已分享：发奖。 */
    fun confirmShare() {
        _shareConfirm.value = false
        onShared()
    }

    /** 用户表示还没发出去：不发奖。 */
    fun dismissShareConfirm() {
        _shareConfirm.value = false
    }

    fun notifyShareFailed() {
        viewModelScope.launch { _events.send(UserCenterEvent(text = SHARE_FAILED)) }
    }

    /** 分享面板拉不起来：不发奖，只提示。 */
    fun notifyShareLaunchFailed() {
        viewModelScope.launch { _events.send(UserCenterEvent(text = SHARE_NO_TARGET)) }
    }
    companion object {

        fun factory(
            authRepository: AuthRepository,
            variant: UserCenterVariant,
            userRepository: UserRepository? = null,
            pointsRepository: PointsRepository? = null,
            historyRepository: ContinueWatchingRepository? = null,
            messageRepository: MessageRepository? = null,
            /** 会员体系开关；关闭时会员卡只不出开通按钮。 */
            memberEnabled: Boolean = true,
            initialSession: Session? = null,
            initialProfile: UserProfile? = null,
            apiHost: String = "",
        ): ViewModelProvider.Factory = viewModelFactory {
            initializer {
                UserCenterViewModel(
                    authRepository = authRepository,
                    userRepository = userRepository,
                    pointsRepository = pointsRepository,
                    historyRepository = historyRepository,
                    messageRepository = messageRepository,
                    variant = variant,
                    memberEnabled = memberEnabled,
                    initialSession = initialSession,
                    initialProfile = initialProfile,
                    apiHost = apiHost,
                )
            }
        }
    }
}

private fun UserCenterUiState.withSignedOut(): UserCenterUiState = copy(
    session = null,
    profile = null,
    history = emptyList(),
    isHistoryLoading = false,
    errorMessage = null,
)

private fun UserCenterUiState.withLoggedInSession(
    session: Session,
    cachedProfile: UserProfile?,
    cachedHistory: List<ContinueWatching>,
    hasHistoryRepo: Boolean,
): UserCenterUiState {
    val prewarmed = cachedProfile != null
    val nextHistory = cachedHistory.ifEmpty { history }
    val needHistoryLoading = !prewarmed && hasHistoryRepo
    return copy(
        session = session,
        profile = cachedProfile ?: profile,
        history = nextHistory,
        isHistoryLoading = needHistoryLoading && nextHistory.isEmpty(),
        errorMessage = null,
    )
}

private fun UserCenterUiState.withAccountData(
    profileResult: AppResult<UserProfile>?,
    historyResult: AppResult<List<ContinueWatching>>?,
    quietProfile: Boolean,
    failureMessage: String?,
): UserCenterUiState {
    val nextHistory = (historyResult as? AppResult.Success<List<ContinueWatching>>)?.value ?: history
    return when (profileResult) {
        is AppResult.Success -> copy(
            profile = profileResult.value,
            history = nextHistory,
            isHistoryLoading = false,
            errorMessage = null,
        )
        is AppResult.Failure -> if (quietProfile) {
            copy(history = nextHistory, isHistoryLoading = false)
        } else {
            copy(
                profile = null,
                history = nextHistory,
                isHistoryLoading = false,
                errorMessage = failureMessage,
            )
        }
        null -> copy(history = nextHistory, isHistoryLoading = false)
    }
}
