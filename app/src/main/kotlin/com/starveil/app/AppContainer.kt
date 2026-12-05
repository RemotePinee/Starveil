package com.starveil.app

import android.app.Activity
import android.content.Context
import androidx.datastore.preferences.preferencesDataStore
import com.starveil.app.dialog.DialogHistoryStore
import com.starveil.app.dialog.DialogScheduler
import com.starveil.app.navigation.ShortPlayRecommendationCache
import com.starveil.app.probe.RestrictedWebProbe
import com.starveil.app.update.UpdateCheckSignal
import com.starveil.core.common.ad.AdGateway
import com.starveil.core.common.ad.AdPlacements
import com.starveil.core.data.AccessRepository
import com.starveil.core.data.AdUnlockRepository
import com.starveil.core.data.AuthRepository
import com.starveil.core.data.ClientEventRepository
import com.starveil.core.data.CommentRepository
import com.starveil.core.data.ContinueWatchingRepository
import com.starveil.core.data.DanmuRepository
import com.starveil.core.data.DataStoreThemePreference
import com.starveil.core.data.DefaultAccessRepository
import com.starveil.core.data.DefaultAdUnlockRepository
import com.starveil.core.data.DefaultAuthRepository
import com.starveil.core.data.DefaultCommentRepository
import com.starveil.core.data.DefaultContinueWatchingRepository
import com.starveil.core.data.DefaultDanmuRepository
import com.starveil.core.data.DefaultFavoriteRepository
import com.starveil.core.data.DefaultFeedbackRepository
import com.starveil.core.data.DefaultLiveRepository
import com.starveil.core.data.DefaultMessageRepository
import com.starveil.core.data.DefaultPayRepository
import com.starveil.core.data.DefaultPlaybackRepository
import com.starveil.core.data.DefaultPointsRepository
import com.starveil.core.data.DefaultRankRepository
import com.starveil.core.data.DefaultSearchHistoryStore
import com.starveil.core.data.DefaultShortPlayRepository
import com.starveil.core.data.DefaultStartupRepository
import com.starveil.core.data.DefaultTopicRepository
import com.starveil.core.data.DefaultUpdateRepository
import com.starveil.core.data.DefaultUserRepository
import com.starveil.core.data.DefaultVodRepository
import com.starveil.core.data.DefaultWithdrawRepository
import com.starveil.core.data.DetailSnapshotStore
import com.starveil.core.data.DeviceCredentialStore
import com.starveil.core.data.FavoriteRepository
import com.starveil.core.data.FeedbackRepository
import com.starveil.core.data.FilterSnapshotStore
import com.starveil.core.data.HomeSnapshotStore
import com.starveil.core.data.LiveRepository
import com.starveil.core.data.MessageRepository
import com.starveil.core.data.PageSnapshotStore
import com.starveil.core.data.PayRepository
import com.starveil.core.data.PlaybackRepository
import com.starveil.core.data.PointsRepository
import com.starveil.core.data.PreferenceSessionStore
import com.starveil.core.data.RankRepository
import com.starveil.core.data.SearchHistoryStore
import com.starveil.core.data.SessionStore
import com.starveil.core.data.ShortPlayRepository
import com.starveil.core.data.SnapshotStore
import com.starveil.core.data.StartupRepository
import com.starveil.core.data.ThemePreference
import com.starveil.core.data.TopicRepository
import com.starveil.core.data.UpdateRepository
import com.starveil.core.data.UserRepository
import com.starveil.core.data.VodRepository
import com.starveil.core.data.WithdrawRepository
import com.starveil.core.data.cast.CastRepository
import com.starveil.core.data.cast.createCastRepository
import com.starveil.core.model.Session
import com.starveil.core.model.TrySeeGate
import com.starveil.core.network.ApiClient
import com.starveil.core.network.ApiSignature
import com.starveil.feature.player.DanmuSource
import com.starveil.feature.player.Media3Player
import com.starveil.feature.player.PlayCountSink
import com.starveil.feature.player.PlayerDeps
import com.starveil.feature.player.VodDetailLoader
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withTimeoutOrNull
import java.io.File

/** 会话落盘位置。DataStore 单例挂在 Application context 上，与 Activity 生命周期无关。 */
private val Context.sessionDataStore by preferencesDataStore(name = "starveil_session")

/** 皮肤本地选择单独一个文件：清缓存/换号不该把用户选的主题一起清掉。 */
private val Context.themeDataStore by preferencesDataStore(name = "starveil_theme")

/** 登录成功后的资料/记录预热上限：本地/正常网络 ~20ms 完成，弱网不拖住弹层关闭。 */
private const val ACCOUNT_WARMUP_TIMEOUT_MS = 800L

/**
 * 依赖容器：保持对外公开入口稳定，广告宿主与会话登录已下沉至 [AppAdHostGraph] / [AppSessionController]。
 */
class AppContainer(
    context: Context,
    apiHost: String,
    signatureSecret: String,
) {
    private val appContext = context.applicationContext
    private val adHostGraph = AppAdHostGraph(appContext)

    val adGateway: AdGateway
        get() = adHostGraph.adGateway

    fun attachActivity(activity: Activity) = adHostGraph.attachActivity(activity)
    fun detachActivity(activity: Activity) = adHostGraph.detachActivity(activity)
    fun updateAdPlacements(value: AdPlacements) = adHostGraph.updateAdPlacements(value)
    fun refreshAdGateway() = adHostGraph.refreshAdGateway()

    // 签名参数由拦截器统一注入，接口方法与仓库都不再感知 apikey/keytime
    private val apiClient = ApiClient(
        host = apiHost,
        signature = ApiSignature(secret = signatureSecret),
        enableLogging = BuildConfig.DEBUG,
    )

    private var sharedPlayer: Media3Player? = null

    /** 复用详情页内嵌播放器，避免每次进入承受 600–900ms 的冷构建成本。 */
    fun acquireSharedPlayer(): Media3Player =
        sharedPlayer ?: Media3Player(appContext).also { sharedPlayer = it }

    fun warmSharedPlayer() {
        if (sharedPlayer == null) sharedPlayer = Media3Player(appContext)
    }

    private val sessionStore: SessionStore = PreferenceSessionStore(appContext.sessionDataStore)
    val searchHistoryStore: SearchHistoryStore = DefaultSearchHistoryStore(appContext.sessionDataStore)
    val clientEventRepository: ClientEventRepository = newClientEventRepository(apiClient, appContext.sessionDataStore)
    val themePreference: ThemePreference = DataStoreThemePreference(appContext.themeDataStore)

    val authRepository: AuthRepository = DefaultAuthRepository(
        api = apiClient.api,
        cookies = { apiClient.sessionCookies() },
        store = sessionStore,
    )

    private val sessionController = AppSessionController(
        apiClient = apiClient,
        sessionStore = sessionStore,
        deviceCredentials = DeviceCredentialStore(appContext),
        authRepository = { authRepository },
    )

    val deviceCredentials: DeviceCredentialStore
        get() = sessionController.deviceCredentials

    val session: StateFlow<Session?>
        get() = sessionController.session

    fun assistantRepository() = newAssistantRepository(apiClient)
    fun sessionSnapshot(): Session? = sessionController.sessionSnapshot()
    fun refreshSession() = sessionController.refreshSession()
    suspend fun silentDeviceSignIn(): Boolean = sessionController.silentDeviceSignIn()
    suspend fun deviceSignInNow(notifyFailure: (String) -> Unit = {}): Boolean {
        val signedIn = sessionController.deviceSignInNow(
            notifyFailure = notifyFailure,
            publishSession = false,
        )
        if (signedIn) {
            // 推会话前先短暂预热资料与观看记录：避免弹层一关先闪原始设备号和骨架再二次跳变
            warmAccountData()
            refreshSession()
        }
        return signedIn
    }

    suspend fun restoreSessionCookies() = sessionController.restoreSessionCookies()
    fun clearSession() = sessionController.clearSession()

    /** 登录成功：解除"登出后不再自动设备登录"的压制，清掉身份快照并推一次会话流。 */
    fun onSignedIn() {
        deviceCredentials.clearSuppressed()
        pageSnapshot.clearAllInBackground()
        favoriteRepository.resetLocalCache()
        startupRepository.invalidate()
        refreshSession()
    }

    /** 弹层账号密码登录后：清掉旧账号缓存并短暂预热资料与观看记录，再推会话一步到位。 */
    suspend fun finishSignIn() {
        deviceCredentials.clearSuppressed()
        userRepository.clearCachedProfile()
        favoriteRepository.resetLocalCache()
        startupRepository.invalidate()
        warmAccountData()
        refreshSession()
    }

    /** 并发预热用户资料与观看记录（上限 800ms），超时不阻塞弹层关闭。 */
    private suspend fun warmAccountData() {
        withTimeoutOrNull(ACCOUNT_WARMUP_TIMEOUT_MS) {
            coroutineScope {
                val profile = async { userRepository.loadProfile() }
                val history = async { continueWatchingRepository.recent() }
                profile.await()
                history.await()
            }
        }
    }

    /** 退出登录后的本地收尾：压住静默设备登录并清理所有带身份的缓存与 cookie。 */
    fun onSignedOut() {
        deviceCredentials.suppress()
        userRepository.clearCachedProfile()
        pageSnapshot.clearAllInBackground()
        favoriteRepository.resetLocalCache()
        clearSession()
    }

    val startupRepository: StartupRepository = DefaultStartupRepository(api = apiClient.api)

    private val appScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)
    val castRepository: CastRepository = createCastRepository(appContext, appScope)

    private val snapshotStore = SnapshotStore(File(context.filesDir, "snapshots"))
    private val homeSnapshot = HomeSnapshotStore(snapshotStore)
    private val detailSnapshot = DetailSnapshotStore(snapshotStore)
    private val filterSnapshot = FilterSnapshotStore(snapshotStore)
    private val pageSnapshot = PageSnapshotStore(snapshotStore)

    val vodRepository: VodRepository = DefaultVodRepository(
        api = apiClient.api,
        typeApi = apiClient.typeApi,
        searchApi = apiClient.searchApi,
        homeApi = apiClient.homeApi,
        snapshot = homeSnapshot,
        detailSnapshot = detailSnapshot,
        filterSnapshot = filterSnapshot,
    )

    val continueWatchingRepository: ContinueWatchingRepository =
        DefaultContinueWatchingRepository(api = apiClient.progressApi, snapshot = pageSnapshot)
    val favoriteRepository: FavoriteRepository = DefaultFavoriteRepository(
        api = apiClient.api,
        snapshot = pageSnapshot,
    )
    val shortPlayRepository: ShortPlayRepository = DefaultShortPlayRepository(
        vodRepository = vodRepository,
        snapshot = pageSnapshot,
        configuredTypeId = { startupRepository.cached()?.shortplayTypeId ?: 0 },
    )
    /** 短剧相关推荐的按分类内存缓存：播剧时后台静默预载，点选集/相关推荐零转圈秒开。 */
    internal val shortPlayRecommendationCache: ShortPlayRecommendationCache = ShortPlayRecommendationCache()
    val userRepository: UserRepository = DefaultUserRepository(
        api = apiClient.api,
        profileApi = apiClient.profileApi,
    )
    val pointsRepository: PointsRepository = DefaultPointsRepository(
        api = apiClient.pointsApi,
        snapshot = pageSnapshot,
    )
    val messageRepository: MessageRepository = DefaultMessageRepository(api = apiClient.messageApi)
    val updateRepository: UpdateRepository = DefaultUpdateRepository(api = apiClient.messageApi)
    val updateCheckSignal = UpdateCheckSignal()
    internal val dialogScheduler: DialogScheduler = DialogScheduler(
        history = DialogHistoryStore(appContext),
    )
    val feedbackRepository: FeedbackRepository = DefaultFeedbackRepository(api = apiClient.gbookApi)
    val commentRepository: CommentRepository = DefaultCommentRepository(api = apiClient.commentApi)
    val danmuRepository: DanmuRepository = DefaultDanmuRepository(api = apiClient.api)
    val topicRepository: TopicRepository = DefaultTopicRepository(api = apiClient.api, snapshot = pageSnapshot)
    val liveRepository: LiveRepository = DefaultLiveRepository(api = apiClient.api, snapshot = pageSnapshot)
    val rankRepository: RankRepository = DefaultRankRepository(api = apiClient.api, snapshot = pageSnapshot)
    val accessRepository: AccessRepository = DefaultAccessRepository(api = apiClient.api)
    val adUnlockRepository: AdUnlockRepository = DefaultAdUnlockRepository(api = apiClient.api)
    val playbackRepository: PlaybackRepository =
        DefaultPlaybackRepository(api = apiClient.api, progressApi = apiClient.progressApi)
    val payRepository: PayRepository = DefaultPayRepository(
        api = apiClient.api,
        h5Host = apiHost,
        snapshot = pageSnapshot,
    )
    val withdrawRepository: WithdrawRepository = DefaultWithdrawRepository(
        api = apiClient.api,
        snapshot = pageSnapshot,
    )

    private val danmuSource: DanmuSource = createDanmuSource(danmuRepository, apiClient)

    fun playerDeps(gate: TrySeeGate? = null): PlayerDeps = PlayerDeps(
        probe = RestrictedWebProbe(appContext, apiClient),
        playCount = PlayCountSink { vodId -> vodRepository.reportPlay(vodId) },
        progressSink = RepositoryProgressSink(playbackRepository),
        danmuSource = danmuSource,
        trySeeAccess = gate?.access ?: com.starveil.core.model.TrySeeAccess.FREE,
        trySeeSeconds = gate?.trySeeSeconds ?: 0,
        detailLoader = VodDetailLoader { vodId -> vodRepository.detail(vodId) },
    )
}
