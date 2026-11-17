package com.starveil.feature.user

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.PointsRepository
import com.starveil.core.common.getOrNull
import com.starveil.core.data.PayRepository
import com.starveil.core.data.UserRepository
import com.starveil.core.model.PayPlan
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.receiveAsFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/**
 * 积分中心：签到 + 今日任务 + 积分兑会员。
 *
 * 每次领取成功都重新拉一次 `sign`/`task`，以服务端为准刷新余额与状态——
 * 客户端不做本地加减，避免和后端 `user_points` 出现两份数。兑换会员同理：
 * 服务端不回剩余积分，只能靠重拉。
 */
class PointsViewModel(
    private val repository: PointsRepository,
    /** 会员套餐来源。为 null 表示调用方还没接线，此时不出「积分兑会员」区块。 */
    private val payRepository: PayRepository? = null,
    /** 兑换成功后顺手刷新资料缓存：会员到期时间变了，「我的」页要跟着变。 */
    private val userRepository: UserRepository? = null,
) : ViewModel() {

    private val _state = MutableStateFlow(initialState())
    val state: StateFlow<PointsUiState> = _state.asStateFlow()

    private val _messages = Channel<String>(Channel.BUFFERED)

    /** 一次性提示（签到/领取结果），由页面用 Snackbar 展示。 */
    val messages = _messages.receiveAsFlow()

    /**
     * 在飞的刷新任务与代次。
     *
     * `init`、签到、领取、下拉都会发刷新；旧响应晚到就会整块覆盖 `points/tasks`，
     * 表现为"积分倒退、任务重新变可领"。两件保险：
     * - 新一次刷新先取消旧任务，不再白跑三个请求；
     * - 代次对不上直接丢响应——仓库实现不保证响应取消（同步返回、测试里的 fake 都是），
     *   取消之后旧协程仍可能执行到下面的 `_state.update`。
     */
    private var refreshJob: Job? = null
    private var refreshGeneration = 0

    /**
     * 价目表是否已经成功拿过一次。
     *
     * 价目表不随签到变化，但"没配可兑换套餐"也返回空列表——只看空列表会把
     * 老后端每次领奖都再问一遍。失败不留标记，留给下一次刷新重试。
     */
    private var plansLoaded = false

    init {
        refresh()
    }

    /**
     * 首帧状态：有快照就直接铺余额与任务列表，冷启动不再从 0 分跳变。
     * 签到由顶部按钮承担，过滤口径与 [refresh] 保持一致。
     */
    private fun initialState(): PointsUiState {
        val cached = repository.cachedPoints() ?: return PointsUiState()
        return PointsUiState(
            points = cached.status.points,
            signedToday = cached.status.signedToday,
            signPoints = cached.status.signPoints,
            tasks = cached.tasks.filterNot { it.key == SIGN_KEY },
            isLoading = false,
        )
    }

    fun refresh() {
        val generation = ++refreshGeneration
        refreshJob?.cancel()
        // 已有内容时不打回骨架屏：刷新在后台进行，页面保持上一帧
        _state.update { if (it.hasContent) it else it.copy(isLoading = true) }
        refreshJob = viewModelScope.launch {
            val status = repository.status()
            val tasks = repository.tasks()
            val share = repository.shareLink()
            // 价目表拿过一次就不再问：它不随签到变化（见 loadRedeemPlans 的注释）
            val plans = loadRedeemPlans()
            // 已经被更新的一次刷新取代：整块丢弃，界面只接受最新一次的数据
            if (generation != refreshGeneration) return@launch
            _state.update { current ->
                when {
                    status is AppResult.Failure -> current.copy(
                        isLoading = false,
                        errorMessage = status.error.toPointsMessage(),
                    )

                    tasks is AppResult.Failure -> current.copy(
                        isLoading = false,
                        errorMessage = tasks.error.toPointsMessage(),
                    )

                    else -> current.copy(
                        isLoading = false,
                        errorMessage = null,
                        points = (status as AppResult.Success).value.points,
                        signedToday = status.value.signedToday,
                        signPoints = status.value.signPoints,
                        // 签到由顶部按钮承担，列表里不再重复一行
                        tasks = (tasks as AppResult.Success).value.filterNot { it.key == SIGN_KEY },
                        // 分享文案是独立数据源：它失败时保留上一次的文案。
                        // 原来写成 `.orEmpty()`，share 接口抖动一次就把后台配好的分享标题/链接
                        // 清成空串，页面从"后台文案"回落到应用名——一次子请求失败
                        // 不该抹掉另一块已经拿到的内容。
                        shareUrl = (share as? AppResult.Success)?.value?.url ?: current.shareUrl,
                        shareTitle = (share as? AppResult.Success)?.value?.title ?: current.shareTitle,
                        redeemPlans = plans ?: current.redeemPlans,
                    )
                }
            }
        }
    }

    fun sign() {
        if (!_state.value.canSign) return
        submit(SIGN_KEY) { repository.signIn() }
    }

    fun claim(key: String) {
        if (key == SIGN_KEY) {
            sign()
            return
        }
        submit(key) {
            if (key == SHARE_KEY) repository.shareScore() else repository.claim(key)
        }
    }

    /**
     * 只取能兑换的档位。失败返回 null 而不是空列表：
     * 空列表的语义是"服务端没配可兑换套餐"（整块不显示），
     * 一次网络抖动不该把入口连同已经拿到的档位一起抹掉。
     *
     * 成功一次就置 [plansLoaded]：空列表同样是"问过了"的结论，不该每次领奖都再问。
     */
    private suspend fun loadRedeemPlans(): List<PayPlan>? {
        val repo = payRepository
        // 两个前置条件合成一次 return：detekt 的 ReturnCount 上限是 2，这里只能留一个出口。
        if (repo == null || plansLoaded) return null
        return repo.plans().getOrNull()?.let { plans ->
            plansLoaded = true
            plans.filter { it.redeemable }
        }
    }

    /** 点「兑换」：只弹二次确认，真扣积分发生在 [confirmRedeem]。 */
    fun askRedeem(plan: PayPlan) {
        if (_state.value.redeeming) return
        _state.update { it.copy(redeemTarget = plan) }
    }

    fun dismissRedeem() {
        if (_state.value.redeeming) return
        _state.update { it.copy(redeemTarget = null) }
    }

    /**
     * 二次确认后的提交。
     *
     * 成功仍然只重拉状态，不本地减积分：服务端不回剩余积分，自己减一次就会和后端
     * `user_points` 对不上。失败（积分不足 / 套餐已下架）用服务端原话提示。
     */
    fun confirmRedeem() {
        val plan = _state.value.redeemTarget
        val pay = payRepository
        // 空判断合成一个 return（ReturnCount 上限 2），进行中判断单独一个：
        // 三者写在一个条件里会撞 ComplexCondition（阈值 3）。
        if (plan == null || pay == null) return
        if (_state.value.redeeming) return
        viewModelScope.launch {
            _state.update { it.copy(redeeming = true) }
            when (val result = pay.redeemPlan(plan.id)) {
                is AppResult.Success -> {
                    _state.update { it.copy(redeeming = false, redeemTarget = null) }
                    _messages.trySend(REDEEM_SUCCESS)
                    // 会员状态写在用户资料里：先刷新进程内缓存，「我的」页回到前台先铺这一份。
                    // 失败不打扰用户——资料页自己还会再拉一次。
                    userRepository?.loadProfile()
                    refresh()
                }

                is AppResult.Failure -> {
                    _state.update { it.copy(redeeming = false, redeemTarget = null) }
                    _messages.trySend(result.error.toPointsMessage())
                }
            }
        }
    }

    /** 提交一次领取：成功提示 +N 积分并重新拉状态；失败只提示、不改余额。 */
    private fun submit(key: String, action: suspend () -> AppResult<Int>) {
        if (_state.value.submitting != null) return
        viewModelScope.launch {
            _state.update { it.copy(submitting = key) }
            when (val result = action()) {
                is AppResult.Success -> {
                    val gained = result.value
                    _messages.trySend(if (gained > 0) "获得 $gained 积分" else "今天已经领过了")
                    _state.update { it.copy(submitting = null) }
                    refresh()
                }

                is AppResult.Failure -> {
                    _state.update { it.copy(submitting = null) }
                    _messages.trySend(result.error.toPointsMessage())
                }
            }
        }
    }

    companion object {
        fun factory(
            repository: PointsRepository,
            payRepository: PayRepository? = null,
            userRepository: UserRepository? = null,
        ) = viewModelFactory {
            initializer { PointsViewModel(repository, payRepository, userRepository) }
        }
    }
}

internal const val SIGN_KEY = "sign"

internal const val SHARE_KEY = "share"

/** 兑换成功的提示语固定一句：详情（新增 30 天会员）已经在弹窗里说过。 */
private const val REDEEM_SUCCESS = "兑换成功"

/** 积分中心的错误文案：业务错误用后端 msg，其余按网络/服务分类。 */
internal fun AppError.toPointsMessage(): String = when (this) {
    is AppError.Business -> message.ifBlank { "操作失败，请重试" }
    is AppError.Network -> "网络异常，请稍后重试"
    is AppError.Http -> "服务异常（$code）"
    is AppError.Serialization -> "数据解析失败"
    is AppError.Unknown -> "未知错误"
}
