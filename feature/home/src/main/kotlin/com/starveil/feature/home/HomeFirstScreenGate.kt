package com.starveil.feature.home

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.withFrameNanos
import com.starveil.core.designsystem.LocalFirstScreenReady
import com.starveil.core.designsystem.LocalSplashActive
import com.starveil.core.designsystem.LocalSplashCovering

/**
 * 首页首屏可见 → 放行全局弹窗。
 *
 * "可见"要同时满足三件事，缺一件都会出现用户看得出来的错位：
 *  1. 首页正文已经有数据（[contentReady]）：否则弹出来的是"空页面 + 协议框"；
 *  2. 品牌开屏层已退场（[LocalSplashCovering]）；
 *  3. 广告开屏也已退场（[LocalSplashActive]）——只等品牌层会压到广告上，
 *     Dialog 是独立 window，会盖在开屏广告上。
 *
 * 满足后再等一帧，等这一帧画完才通知宿主 `DialogScheduler.arm()`。
 *
 * 单独成文件：HomeScreen 的行数贴着 450 的上限，这块是纯副作用、没有布局。
 */
@Composable
internal fun HomeFirstScreenGate(contentReady: Boolean) {
    val covering = LocalSplashCovering.current
    val adActive = LocalSplashActive.current
    val onReady = LocalFirstScreenReady.current
    // 两个开屏任一还在盖着都算没准备好（拆成两行，避免 detekt 的 ComplexCondition）
    val splashBlocking = covering || adActive
    LaunchedEffect(contentReady, splashBlocking, onReady) {
        if (!contentReady || splashBlocking) return@LaunchedEffect
        withFrameNanos { }
        onReady()
    }
}
