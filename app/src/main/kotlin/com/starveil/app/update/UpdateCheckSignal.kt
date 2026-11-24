package com.starveil.app.update

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.setValue

/**
 * 手动"检查更新"的信号。
 *
 * 页面（`我的`）点一次 +1，[UpdatePromptHost] 读到计数变化就跑一次检查——
 * 比回调链少一层参数穿透，也不必让 feature 模块认识 `UpdateRepository`。
 * 放在 `AppContainer` 里持有，不做全局单例（AGENTS 第 6 节）。
 */
class UpdateCheckSignal {

    var count by mutableIntStateOf(0)
        private set

    fun request() {
        count += 1
    }
}
