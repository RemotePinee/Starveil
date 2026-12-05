package com.starveil.app.update

import com.starveil.core.common.AppResult
import com.starveil.core.data.UpdateRepository
import com.starveil.core.model.AppVersion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * 自更新安装完成后的响应判定与弹窗阶段恢复测试。
 */
class UpdateInstallPolicyTest {

    @Test
    fun `在时效窗口内升级到目标或更高版本时允许响应`() {
        val record = PendingUpdateRecord(
            targetCode = 4,
            targetName = "0.1.3",
            triggeredAtMs = 10_000L,
            downloadId = 99L,
        )
        assertTrue(record.shouldHandleUpgrade(currentVersionCode = 4, nowMs = 10_000L))
        assertTrue(record.shouldHandleUpgrade(currentVersionCode = 5, nowMs = 10_000L + PENDING_UPDATE_TTL_MS))
    }

    @Test
    fun `未升级到目标版本或超过时效或时钟回拨时拒绝响应`() {
        val record = PendingUpdateRecord(
            targetCode = 4,
            targetName = "0.1.3",
            triggeredAtMs = 10_000L,
            downloadId = 99L,
        )
        assertFalse(record.shouldHandleUpgrade(currentVersionCode = 3, nowMs = 15_000L))
        assertFalse(record.shouldHandleUpgrade(currentVersionCode = 4, nowMs = 10_000L + PENDING_UPDATE_TTL_MS + 1L))
        assertFalse(record.shouldHandleUpgrade(currentVersionCode = 4, nowMs = 9_999L))
        assertFalse(record.copy(targetCode = 0).shouldHandleUpgrade(currentVersionCode = 4, nowMs = 15_000L))
    }

    @Test
    fun `安装取消后从 Installing 回到 Idle，失败切到 Failed，非安装阶段取消不误伤`() {
        val version = AppVersion(
            code = 99,
            name = "9.9.9",
            url = "",
            sha256 = "",
            force = false,
            changelog = "",
        )
        val repo = object : UpdateRepository {
            override suspend fun latest(): AppResult<AppVersion> = AppResult.Success(version)
        }
        val state = UpdatePromptState(repo)

        state.startDownload(42L)
        assertTrue(state.stage is UpdateStage.Downloading)

        // 下载过程中收到无关取消不误回 Idle
        state.resetAfterCancel()
        assertTrue(state.stage is UpdateStage.Downloading)

        state.markInstalling()
        assertEquals(UpdateStage.Installing, state.stage)

        state.resetAfterCancel()
        assertEquals(UpdateStage.Idle, state.stage)

        state.markInstalling()
        state.markFailed()
        assertEquals(UpdateStage.Failed, state.stage)
    }
}
