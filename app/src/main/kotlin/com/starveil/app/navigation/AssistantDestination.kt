package com.starveil.app.navigation

import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import com.starveil.feature.assistant.ASSISTANT_ROUTE
import com.starveil.feature.assistant.AssistantRoute

/**
 * AI 找片目的地。
 *
 * 单独成文件：`AppDestinations.kt` 已到 450 行的判断线，而这条路由只做注册与转场，
 * 与首页/目录页没有共享逻辑，放这里不增加任何耦合。
 *
 * 本轮只有页面骨架：入口等 owner 的 Lottie 通过 `HomeActions.onAssistant` 触发，
 * 结果卡片等 Ui设计稿，数据等后端 assistant 接口契约。
 */
internal fun NavGraphBuilder.assistantDestination(nav: NavHostController) {
    composable(
        route = ASSISTANT_ROUTE,
        // 与详情/筛选同一套 push 转场：从首页推进来，返回时向右退出
        enterTransition = { pushEnter() },
        exitTransition = { pushExit() },
        popEnterTransition = { pushPopEnter() },
        popExitTransition = { pushPopExit() },
    ) {
        AssistantRoute(onBack = { nav.popBackStack() })
    }
}
