package com.starveil.app.navigation

import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import com.starveil.app.AppContainer
import com.starveil.core.data.ClientEventRepository
import com.starveil.feature.assistant.ASSISTANT_ROUTE
import com.starveil.feature.assistant.AssistantRoute
import com.starveil.feature.assistant.AssistantViewModel
import com.starveil.feature.detail.detailRoute

/**
 * AI 找片目的地。
 *
 * 单独成文件：`AppDestinations.kt` 已到 450 行的判断线，而这条路由只做注册、注入与
 * 跳转，与首页/目录页没有共享逻辑，放这里不增加任何耦合。
 *
 * 入口等 owner 的 Lottie 通过 `HomeActions.onAssistant` 触发；本轮没有可见按钮。
 */
internal fun NavGraphBuilder.assistantDestination(nav: NavHostController, container: AppContainer) {
    composable(
        route = ASSISTANT_ROUTE,
        // 与详情/筛选同一套 push 转场：从首页推进来，返回时向右退出
        enterTransition = { pushEnter() },
        exitTransition = { pushExit() },
        popEnterTransition = { pushPopEnter() },
        popExitTransition = { pushPopExit() },
    ) {
        val assistantViewModel: AssistantViewModel = viewModel(
            factory = AssistantViewModel.factory(container.assistantRepository()),
        )
        AssistantRoute(
            viewModel = assistantViewModel,
            onBack = { nav.popBackStack() },
            onCardClick = { card, positionIndex ->
                // 埋点先记、导航不等它：队列在后台发，失败也不阻塞用户
                container.clientEventRepository.reportVodCardClick(
                    vodId = card.vodId,
                    target = ClientEventRepository.TARGET_PLAY,
                    positionIndex = positionIndex,
                )
                val target = card.playTarget
                if (target == null) {
                    nav.navigate(detailRoute(card.vodId))
                } else {
                    // 服务端 play_target.episode 是 1 起集号；详情路由用 0 起下标。
                    // 过渡期 sid 与 sourceIndex 稠密同值，直接透传；切稀疏后需要按 sid 反查下标。
                    nav.navigate(
                        detailRoute(
                            vodId = card.vodId,
                            sourceIndex = target.sid,
                            episodeIndex = (target.episode - 1).coerceAtLeast(0),
                        ),
                    )
                }
            },
        )
    }
}
