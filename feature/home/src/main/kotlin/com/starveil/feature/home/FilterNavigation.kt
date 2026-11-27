package com.starveil.feature.home

import com.starveil.core.model.VodOrder

/** 片库筛选页路由。`:app` 的 `AppDestinations` 用这个常量注册，首页「筛选」与各模块「更多」跳这里。 */
const val FILTER_ROUTE = "filter"
const val FILTER_ARG_TYPE_ID = "typeId"
const val FILTER_ARG_ORDER = "order"
const val FILTER_ROUTE_PATTERN =
    "$FILTER_ROUTE?$FILTER_ARG_TYPE_ID={$FILTER_ARG_TYPE_ID}&$FILTER_ARG_ORDER={$FILTER_ARG_ORDER}"

fun filterRoute(typeId: Int = 0, order: String = FILTER_ALL): String {
    val safeTypeId = typeId.coerceAtLeast(0)
    // safeOrder 仅放行 VodOrder 白名单（纯小写字母与下划线）或空串，无需依赖 android.net.Uri。
    val safeOrder = if (order in VodOrder.ALL) order else FILTER_ALL
    return "$FILTER_ROUTE?$FILTER_ARG_TYPE_ID=$safeTypeId&$FILTER_ARG_ORDER=$safeOrder"
}
