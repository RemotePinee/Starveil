package com.starveil.feature.rank

import app.cash.turbine.test
import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.data.RankRepository
import com.starveil.core.model.RankCatalog
import com.starveil.core.model.Vod
import kotlinx.coroutines.test.runTest
import org.junit.Assert
import org.junit.Test

/**
 * 榜单页状态测试。
 *
 * 维度只有一个：日/周/月/总（`order_by`），分类不再参与（`type` 恒为 0）。
 * 覆盖：首页成功、翻页追加去重、翻页失败保留已有列表、切维度回到第一页、
 * 空榜单与失败可重试。
 */
class RankViewModelTest {

    @get:org.junit.Rule
    val dispatcherRule = MainDispatcherRule()

    @Test
    fun `first page success fills content with page one`() {
        val repository = FakeRankRepository(
            boards = mapOf(1 to AppResult.Success(listOf(vod(1), vod(2)))),
        )

        // pageSize = 3 时 2 条小于一页，直接判定到底。
        val board = RankViewModel(repository, pageSize = 3).state.value.board as RankBoardState.Content

        Assert.assertEquals(listOf(1, 2), board.items.map { it.id })
        Assert.assertEquals(1, board.page)
        Assert.assertTrue(board.endReached)
        Assert.assertNull(board.appendError)
        // 分类维度已移除：请求固定 type=0
        Assert.assertEquals(listOf(0), repository.boardCalls.map { it.type })
    }

    @Test
    fun `loading more appends the next page and dedupes by id`() {
        val repository = FakeRankRepository(
            boards = mapOf(
                1 to AppResult.Success(listOf(vod(1), vod(2))),
                2 to AppResult.Success(listOf(vod(2), vod(3))),
            ),
        )
        val viewModel = RankViewModel(repository, pageSize = 2)

        viewModel.loadMore()

        val board = viewModel.state.value.board as RankBoardState.Content
        Assert.assertEquals(listOf(1, 2, 3), board.items.map { it.id })
        Assert.assertEquals(2, board.page)
        Assert.assertEquals(listOf(1, 2), repository.boardCalls.map { it.page })
    }

    @Test
    fun `loading more failure keeps existing items and exposes retry`() {
        val repository = FakeRankRepository(
            boards = mapOf(1 to AppResult.Success(listOf(vod(1), vod(2)))),
        )
        val viewModel = RankViewModel(repository, pageSize = 2)

        // 第 2 页没配置结果，fake 返回 Failure。
        viewModel.loadMore()

        val board = viewModel.state.value.board as RankBoardState.Content
        Assert.assertEquals(listOf(1, 2), board.items.map { it.id })
        Assert.assertEquals(1, board.page)
        Assert.assertFalse(board.isAppending)
        Assert.assertNotNull(board.appendError)
    }

    @Test
    fun `switching order reloads from the first page with the new sort key`() {
        val repository = FakeRankRepository(
            boards = mapOf(
                1 to AppResult.Success(listOf(vod(1), vod(2))),
                2 to AppResult.Success(listOf(vod(3), vod(4))),
            ),
        )
        val viewModel = RankViewModel(repository, pageSize = 2)
        viewModel.loadMore()
        Assert.assertEquals(2, (viewModel.state.value.board as RankBoardState.Content).page)

        viewModel.selectOrder(RankOrder.WEEK)

        val board = viewModel.state.value.board as RankBoardState.Content
        Assert.assertEquals(RankOrder.WEEK, viewModel.state.value.order)
        Assert.assertEquals(1, board.page)
        Assert.assertEquals(RankOrder.WEEK.value, repository.boardCalls.last().orderBy)
        Assert.assertEquals(1, repository.boardCalls.last().page)
    }

    @Test
    fun `empty result becomes empty state`() {
        val repository = FakeRankRepository(boards = mapOf(1 to AppResult.Success(emptyList())))

        val board = RankViewModel(repository).state.value.board

        Assert.assertTrue(board is RankBoardState.Empty)
    }

    @Test
    fun `first page failure is retryable`() = runTest {
        val repository = FakeRankRepository(boards = mapOf(1 to AppResult.Failure(AppError.Network(null))))
        val viewModel = RankViewModel(repository)

        viewModel.state.test {
            val state = awaitItem()
            Assert.assertTrue(state.board is RankBoardState.Error)
            Assert.assertTrue((state.board as RankBoardState.Error).message.contains("网络"))
            cancelAndIgnoreRemainingEvents()
        }
    }

    private fun vod(id: Int) = Vod(
        id = id,
        name = "影片$id",
        poster = null,
        remarks = "更新至第1集",
        year = "2026",
        area = "内地",
        score = "9.1",
        blurb = null,
        playSources = emptyList(),
    )
}

/** 记录每次 board 调用的参数，便于断言维度与页码。 */
private data class BoardCall(
    val orderBy: String,
    val type: Int,
    val page: Int,
    val limit: Int,
)

private class FakeRankRepository(
    private val boards: Map<Int, AppResult<List<Vod>>> = emptyMap(),
) : RankRepository {

    val boardCalls = mutableListOf<BoardCall>()

    override suspend fun board(
        orderBy: String,
        type: Int,
        page: Int,
        limit: Int,
    ): AppResult<List<Vod>> {
        boardCalls += BoardCall(orderBy = orderBy, type = type, page = page, limit = limit)
        // 没配置的页返回失败，用来模拟翻页请求出错。
        return boards[page] ?: AppResult.Failure(AppError.Unknown(null))
    }

    // 分类目录已不在榜单页使用；接口保留给其它调用方，fake 返回空目录即可。
    override suspend fun catalog(): AppResult<RankCatalog> = AppResult.Success(RankCatalog(emptyList(), emptyList()))
}
