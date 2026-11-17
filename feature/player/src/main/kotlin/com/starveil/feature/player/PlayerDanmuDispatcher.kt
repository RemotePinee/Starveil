package com.starveil.feature.player

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.DanmuTarget
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** 弹幕发送失败时的兜底文案：后端没给原因才用它。 */
private const val DANMU_FAILED = "弹幕发送失败，请稍后再试"

/** 未登录发弹幕的状态码：`v1.danmu/add` 用 HTTP 401 表达"请先登录"。 */
private const val UNAUTHORIZED = 401

/** 频控状态码：服务端按用户限速，回 429。 */
private const val TOO_MANY_REQUESTS = 429

/**
 * 播放页的弹幕门面。
 *
 * ViewModel 只留三行调用（上屏、发送、换集重置），把 [DanmuController] 的细节与
 * 错误文案收在这里——PlayerViewModel 的类行数有上限（detekt LargeClass 200 行）。
 */
internal class PlayerDanmuDispatcher(
    source: DanmuSource?,
    scope: CoroutineScope,
    videoRef: () -> DanmuTarget,
    clock: PlayerClock = SystemPlayerClock,
    private val emit: (PlayerEvent) -> Unit,
) {

    private val controller = DanmuController(
        source = source,
        scope = scope,
        videoRef = videoRef,
        clock = clock,
    )

    /** 整集弹幕，交给 DanmuLayer 按播放位置绘制。 */
    val items: StateFlow<List<DanmuItem>> = controller.items

    /**
     * 发送是否在途。
     *
     * 输入框的发送键按它禁用：连点会真的发出两条（服务端的 `client_msg_id` 只挡同一条的重发，
     * 两次点击生成的是两个不同的请求）。由 [send] 的结果回置，成功失败都要解锁。
     */
    private val _sending = MutableStateFlow(false)
    val sending: StateFlow<Boolean> = _sending.asStateFlow()

    fun onPosition() = controller.onPosition()

    fun reset() = controller.reset()

    fun ensureOfficial(url: String) = controller.ensureOfficial(url)

    /**
     * 发送弹幕；失败把后端原话透出来（429 冷却 / 401 未登录 能一眼区分）。
     *
     * [type] 是展示方式（0 滚动 / 1 顶部 / 2 底部），默认滚动：
     * 调用链（面板三选一 → ViewModel）先把它接到这里，等 `DanmuSource.send` 补上参数即可真正下发。
     */
    fun send(content: String, atTimeMs: Long, colorHex: String, type: Int = DanmuItem.TYPE_SCROLL) {
        val text = content.trim()
        if (text.isEmpty() || _sending.value) return
        _sending.value = true
        controller.send(text, atTimeMs, colorHex, type) { result ->
            // 回置放在回调里：失败也要解锁，否则一次失败会让发送键永久点不动
            _sending.value = false
            if (result is AppResult.Failure) emitFailure(result.error)
        }
    }

    /** 401 走登录引导，其余照旧提示；弹幕问题不改播放状态。 */
    private fun emitFailure(error: AppError) {
        if (error.isUnauthorized()) {
            emit(PlayerEvent.DanmuNeedLogin)
        } else {
            emit(PlayerEvent.DanmuFailed(messageOf(error)))
        }
    }

    private fun messageOf(error: AppError): String = when (error) {
        is AppError.Business -> error.message.ifBlank { DANMU_FAILED }
        is AppError.Network -> "网络异常，弹幕没发出去"
        is AppError.Http -> when (error.code) {
            TOO_MANY_REQUESTS -> "弹幕发得太快，稍等一下"
            else -> "服务异常（${error.code}），弹幕没发出去"
        }
        else -> DANMU_FAILED
    }
}

/**
 * "未登录"可能以 HTTP 401 到达，也可能被响应壳折成 `AppError.Business(401)`
 * （401 的 body 也是 `{code,msg,data}` 壳，仓库层解析得出来时就是后一种），两种都要认。
 */
private fun AppError.isUnauthorized(): Boolean = when (this) {
    is AppError.Http -> code == UNAUTHORIZED
    is AppError.Business -> code == UNAUTHORIZED
    else -> false
}
