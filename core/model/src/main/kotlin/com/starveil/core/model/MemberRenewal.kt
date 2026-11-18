package com.starveil.core.model

import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/**
 * 续费后的到期日。
 *
 * 语义只有一条：**在剩余时长上顺延**。
 * - 还没过期：从当前到期日往后加；
 * - 已过期或没到期日（`0`/非法值）：从现在开始算，不能让用户为过去的时间付费。
 *
 * 放在 `:core:model` 而不是页面里：续费文案（"续费后有效期至 …"）与
 * 结算逻辑必须用同一个口径，页面自己再算一遍迟早出现"提示写 31 号、实际给 30 号"。
 *
 * @param nowSeconds 当前时间（秒）。显式传入而不是内部取 `System.currentTimeMillis()`，
 *   这样测试不需要冻结时钟。
 */
fun renewalEndTime(currentEndSeconds: Long, days: Int, nowSeconds: Long): Long {
    if (days <= 0) return currentEndSeconds.coerceAtLeast(nowSeconds)
    val base = if (currentEndSeconds > nowSeconds) currentEndSeconds else nowSeconds
    return base + days * SECONDS_PER_DAY
}

/** 秒级时间戳 → `yyyy-MM-dd`；0 或负值返回空串（没有到期日，不渲染 1970）。 */
fun memberDateLabel(seconds: Long): String {
    if (seconds <= 0) return ""
    return SimpleDateFormat(DATE_PATTERN, Locale.getDefault()).format(Date(seconds * MILLIS_PER_SECOND))
}

private const val DATE_PATTERN = "yyyy-MM-dd"
private const val SECONDS_PER_DAY = 86_400L
private const val MILLIS_PER_SECOND = 1000L
