package com.starveil.feature.assistant

import com.starveil.core.data.AssistantRepository
import com.starveil.core.model.AssistantCard
import com.starveil.core.model.AssistantCardAvailability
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

/** 助手页状态机：流式回答、多轮历史、卡片、降级提示、停止与错误重试。 */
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
    fun `error stops loading and retry replays the last message without duplicating history`() = runTest {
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
        assertTrue(viewModel.state.value.history.isEmpty())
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
    fun `second send archives previous turn into history and clears active answer`() = runTest {
        val repository = FakeAssistantRepository(
            listOf(
                AssistantEvent.Delta("第一轮"),
                AssistantEvent.Cards(listOf(card(1))),
                AssistantEvent.Done,
            ),
        )
        val viewModel = AssistantViewModel(repository)

        viewModel.onInputChange("a")
        viewModel.send()
        assertEquals("第一轮", viewModel.state.value.answer)

        repository.events = mutableListOf(AssistantEvent.Delta("第二轮"), AssistantEvent.Done)
        viewModel.onInputChange("b")
        viewModel.send()

        assertEquals("第二轮", viewModel.state.value.answer)
        assertTrue(viewModel.state.value.cards.isEmpty())
        assertEquals(1, viewModel.state.value.history.size)
        assertEquals("a", viewModel.state.value.history.first().question)
        assertEquals("第一轮", viewModel.state.value.history.first().answer)
        assertEquals(listOf(1), viewModel.state.value.history.first().cards.map { it.vodId })
    }

    @Test
    fun `reset clears both active turn and history`() = runTest {
        val repository = FakeAssistantRepository(listOf(AssistantEvent.Delta("内容"), AssistantEvent.Done))
        val viewModel = AssistantViewModel(repository)

        viewModel.ask("a")
        viewModel.ask("b")
        assertEquals(1, viewModel.state.value.history.size)

        viewModel.reset()

        val state = viewModel.state.value
        assertEquals("", state.question)
        assertEquals("", state.answer)
        assertTrue(state.history.isEmpty())
        assertFalse(state.isLoading)
    }

    @Test
    fun `status event updates statusText while streaming and clears on done`() = runTest {
        val repository = FakeAssistantRepository(
            listOf(
                AssistantEvent.Status(step = "search_vod", text = "正在检索片库分类与热门作品…"),
                AssistantEvent.Delta("已为你挑好"),
                AssistantEvent.Done,
            ),
        )
        val viewModel = AssistantViewModel(repository)

        viewModel.ask("悬疑")

        val state = viewModel.state.value
        assertEquals("已为你挑好", state.answer)
        assertNull(state.statusText)
        assertFalse(state.isLoading)
    }

    @Test
    fun `requestWishlist records hits for unlisted card`() = runTest {
        val unlisted = AssistantCard(
            vodId = 0,
            name = "未收录佳片",
            poster = null,
            backdrop = null,
            year = "2024",
            area = "香港",
            typeName = "悬疑",
            blurb = null,
            score = null,
            urlCount = 0,
            playTarget = null,
            reason = "口碑佳作",
            availability = AssistantCardAvailability.UNLISTED,
        )
        val repository = FakeAssistantRepository(emptyList(), wishlistHitsResult = 5)
        val viewModel = AssistantViewModel(repository)

        viewModel.requestWishlist(unlisted)

        assertEquals(5, viewModel.state.value.wishlistHits["未收录佳片"])
        assertEquals("未收录佳片", repository.lastWishlistName)
    }
}

private class FakeAssistantRepository(
    var events: List<AssistantEvent>,
    private val wishlistHitsResult: Int = 1,
) : AssistantRepository {

    var calls = 0
    var lastMessage: String? = null
    var lastWishlistName: String? = null

    override fun chat(message: String): Flow<AssistantEvent> {
        calls += 1
        lastMessage = message
        return flow { events.forEach { emit(it) } }
    }

    override suspend fun recordWishlist(vodName: String, year: String?, typeName: String?): Int {
        lastWishlistName = vodName
        return wishlistHitsResult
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
