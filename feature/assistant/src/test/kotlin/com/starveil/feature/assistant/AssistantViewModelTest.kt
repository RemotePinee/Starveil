package com.starveil.feature.assistant

import com.starveil.core.data.AssistantRepository
import com.starveil.core.model.AssistantCard
import com.starveil.core.model.AssistantEvent
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

/** 助手页状态机：流式回答、卡片、降级提示与错误重试。 */
class AssistantViewModelTest {

    @get:Rule
    val mainDispatcherRule = MainDispatcherRule()

    @Test
    fun `delta text is appended and cards replace the previous list`() = runTest {
        val repository = FakeAssistantRepository(
            listOf(
                AssistantEvent.Meta(sessionId = "s", tier = "user", degraded = false, degradedReason = null),
                AssistantEvent.Delta("找到 "),
                AssistantEvent.Delta("2 部："),
                AssistantEvent.Cards(listOf(card(1), card(2))),
                AssistantEvent.Done,
            ),
        )
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("悬疑剧")
        viewModel.send()

        val state = viewModel.state.value
        assertEquals("找到 2 部：", state.answer)
        assertEquals(listOf(1, 2), state.cards.map { it.vodId })
        assertFalse(state.isLoading)
        assertNull(state.error)
        assertEquals("悬疑剧", repository.lastMessage)
        // 发送后输入框清空，避免同一条重复发
        assertEquals("", state.input)
    }

    @Test
    fun `degraded meta surfaces the reason but keeps results`() = runTest {
        val repository = FakeAssistantRepository(
            listOf(
                AssistantEvent.Meta(
                    sessionId = null,
                    tier = "guest",
                    degraded = true,
                    degradedReason = "quota_exceeded",
                ),
                AssistantEvent.Delta("关键词结果："),
                AssistantEvent.Cards(listOf(card(7))),
                AssistantEvent.Done,
            ),
        )
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("x")
        viewModel.send()

        assertEquals("quota_exceeded", viewModel.state.value.degradedReason)
        assertEquals(1, viewModel.state.value.cards.size)
    }

    @Test
    fun `error stops loading and retry replays the last message`() = runTest {
        val repository = FakeAssistantRepository(
            listOf(AssistantEvent.Error("network", "网络异常，请稍后再试")),
        )
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("x")
        viewModel.send()

        assertFalse(viewModel.state.value.isLoading)
        assertEquals("网络异常，请稍后再试", viewModel.state.value.error)

        repository.events = mutableListOf(AssistantEvent.Delta("重试成功"), AssistantEvent.Done)
        viewModel.retry()

        assertEquals("重试成功", viewModel.state.value.answer)
        assertNull(viewModel.state.value.error)
        assertEquals(2, repository.calls)
    }

    @Test
    fun `blank input is ignored`() = runTest {
        val repository = FakeAssistantRepository(emptyList())
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("   ")
        viewModel.send()

        assertEquals(0, repository.calls)
        assertFalse(viewModel.state.value.isLoading)
    }

    @Test
    fun `second send clears the previous answer before streaming`() = runTest {
        val repository = FakeAssistantRepository(listOf(AssistantEvent.Delta("第一轮"), AssistantEvent.Done))
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("a")
        viewModel.send()
        assertEquals("第一轮", viewModel.state.value.answer)

        repository.events = mutableListOf(AssistantEvent.Delta("第二轮"), AssistantEvent.Done)
        viewModel.onInputChange("b")
        viewModel.send()

        assertEquals("第二轮", viewModel.state.value.answer)
        assertTrue(viewModel.state.value.cards.isEmpty())
    }
}

private class FakeAssistantRepository(
    var events: List<AssistantEvent>,
) : AssistantRepository {

    var calls = 0
    var lastMessage: String? = null

    override fun chat(message: String): Flow<AssistantEvent> {
        calls += 1
        lastMessage = message
        return flow { events.forEach { emit(it) } }
    }
}

private fun card(vodId: Int): AssistantCard = AssistantCard(
    vodId = vodId,
    name = "影片$vodId",
    poster = null,
    backdrop = null,
    year = "2024",
    area = "内地",
    typeName = "剧集",
    blurb = "简介",
    score = null,
    urlCount = 1,
    playTarget = null,
    reason = null,
)
