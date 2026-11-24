package com.starveil.core.designsystem.token

import androidx.compose.ui.graphics.Color

/**
 * 激励广告专用的"广告皮肤"：**故意不跟随应用主题色**。
 *
 * 广告主行动按钮（CTA）在商业实现里是一套独立的高饱和配色——用户能一眼分辨
 * "这是广告里的按钮"而不是应用自己的主色按钮。跟主题走会带来两个问题：
 * 皮肤是粉色时 CTA 也变粉，看着像普通功能按钮；浅色/深色主题切换时对比度还会飘。
 *
 * 放在 token 包的用意：这里允许出现颜色字面量（AGENTS 第 3 节按路径豁免），
 * 页面代码里不许再写 `Color(0x...)`。
 */
object AdSkin {

    /** CTA 渐变起点：暖金。 */
    val claimStart = Color(0xFFFFC53D)

    /** CTA 渐变终点：橙。 */
    val claimEnd = Color(0xFFFF6A00)

    /** CTA 文字与图标：压在橙金上必须是纯白。 */
    val claimText = Color(0xFFFFFFFF)

    /** 未看满时的 CTA 底：半透明白，让"还不能点"看起来是禁用而不是另一个品牌色。 */
    val pendingFill = Color(0x33FFFFFF)

    /** 未看满时的 CTA 文字：白到 80%，仍然可读但不抢眼。 */
    val pendingText = Color(0xCCFFFFFF)

    /** 角标、倒计时的托底：纯黑 60%，压在任意素材上都读得清。 */
    val scrim = Color(0x99000000)
}
