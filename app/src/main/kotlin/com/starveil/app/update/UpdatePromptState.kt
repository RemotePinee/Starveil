package com.starveil.app.update

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.starveil.app.BuildConfig
import com.starveil.core.common.AppResult
import com.starveil.core.data.UpdateRepository
import com.starveil.core.model.AppVersion

/**
 * 版本检查与下载阶段的状态机。
 *
 * 单独成类而不是写在 `@Composable` 里：分支一多，宿主的圈复杂度立刻超阈值，
 * 而这些都是"状态怎么变"的规则，本来就与 UI 无关。
 */
internal class UpdatePromptState(private val repository: UpdateRepository) {

    var offering by mutableStateOf<AppVersion?>(null)
        private set

    var stage by mutableStateOf<UpdateStage>(UpdateStage.Idle)
        private set

    /** 手动检查的结论文案；null 表示没有要说的。 */
    var notice by mutableStateOf<String?>(null)
        private set

    val downloadId: Long?
        get() = (stage as? UpdateStage.Downloading)?.downloadId

    /** 启动时静默检查：没有新版就什么都不做，失败也不打扰。 */
    suspend fun checkOnLaunch() {
        val result = checkVersion(repository)
        if (result is CheckResult.Newer) offering = result.version
    }

    /** 用户主动检查：**必须有结论**，否则点了没反应。 */
    suspend fun checkByUser() {
        when (val result = checkVersion(repository)) {
            is CheckResult.Newer -> {
                notice = null
                stage = UpdateStage.Idle
                offering = result.version
            }

            CheckResult.Latest -> notice = "当前已是最新版本 ${BuildConfig.VERSION_NAME}"
            CheckResult.Failed -> notice = CHECK_FAILED
        }
    }

    fun dismissNotice() {
        notice = null
    }

    fun startDownload(downloadId: Long) {
        stage = if (downloadId > 0L) {
            UpdateStage.Downloading(downloadId, fraction = null)
        } else {
            UpdateStage.Failed
        }
    }

    fun reportProgress(fraction: Float?) {
        downloadId?.let { stage = UpdateStage.Downloading(it, fraction) }
    }

    fun markInstalling() {
        stage = UpdateStage.Installing
    }

    fun markFailed() {
        stage = UpdateStage.Failed
    }

    /** 用户在系统安装确认框点取消：回到初始态，可重新点「立即更新」或（非强更时）「稍后再说」。 */
    fun resetAfterCancel() {
        if (stage is UpdateStage.Installing) {
            stage = UpdateStage.Idle
        }
    }

    /** 用户选「稍后再说」：关弹窗并复位。 */
    fun dismissOffer() {
        stage = UpdateStage.Idle
        offering = null
    }
}

/** 弹窗阶段：决定按钮文案、进度条与"能不能退出"。 */
internal sealed interface UpdateStage {
    data object Idle : UpdateStage

    /** 已入队；[fraction] 为 null 表示总长未知（连接没给 content-length）。 */
    data class Downloading(val downloadId: Long, val fraction: Float?) : UpdateStage

    data object Installing : UpdateStage

    /** 入队失败（地址非 https 或系统拒绝）。 */
    data object Failed : UpdateStage
}

/** 一次检查的三种结局。 */
internal sealed interface CheckResult {
    data class Newer(val version: AppVersion) : CheckResult
    data object Latest : CheckResult
    data object Failed : CheckResult
}

internal suspend fun checkVersion(repository: UpdateRepository): CheckResult =
    when (val result = repository.latest()) {
        is AppResult.Failure -> CheckResult.Failed
        is AppResult.Success -> if (result.value.isNewerThan(BuildConfig.VERSION_CODE)) {
            CheckResult.Newer(result.value)
        } else {
            CheckResult.Latest
        }
    }

internal const val CHECK_FAILED = "检查更新失败，请稍后再试"
