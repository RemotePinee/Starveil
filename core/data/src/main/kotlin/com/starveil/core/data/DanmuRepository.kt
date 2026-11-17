package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget
import com.starveil.core.model.danmuAtMillisToSeconds
import com.starveil.core.model.danmuAtSecondsToMillis
import com.starveil.core.network.StarveilApi
import com.starveil.core.network.dto.DanmuItemDto
import com.starveil.core.network.dto.DanmuListDataDto
import kotlinx.coroutines.CancellationException
import retrofit2.HttpException
import java.io.IOException
import java.util.Locale
import java.util.UUID

/**
 * 弹幕收发：`v1.danmu` / `v1.danmu/add`（服务端新契约，苹果CMS 兼容壳已下线）。
 *
 * 坐标是 `vod_id / sid(播放源下标) / nid(集下标)`；一集一次拉全量，客户端不做增量订阅。
 * 成功判定是全站的 `code == 200`（不是 CMS 的 1）。发送时未登录回 HTTP 401、频控回 429，
 * 两个状态码都由 [AppError.Http] 带给上层——播放页要靠 401 区分"去登录"和"服务异常"。
 */
interface DanmuRepository {

    suspend fun list(target: DanmuTarget): AppResult<List<Danmu>>

    /**
     * 发一条弹幕。
     *
     * [type] 是展示方式：0 滚动 / 1 顶部 / 2 底部，与服务端 `danmaku_type` 同值。
     * 默认 0（滚动）——`:core:data` 看不到 feature 层的 `DanmuItem.TYPE_SCROLL`，
     * 两边靠"同值"对齐，常量只在 feature 层留一份。
     */
    suspend fun send(
        target: DanmuTarget,
        content: String,
        atTimeMs: Long,
        colorHex: String,
        type: Int = 0,
    ): AppResult<Unit>
}

/**
 * 每页条数：取服务端默认值 200（上限 500）。
 *
 * 不用上限是为了让"取满一页"和服务端实际返回的分页粒度对齐：客户端拿 500 去要，
 * 服务端只有 250 条时会一次给完，看上去省一次往返，但一页到底的边界就测不出来了；
 * 200 是服务端自己的默认值，两边口径一致，一集 1 万条以内最多 50 次请求。
 */
internal const val DANMU_PAGE_LIMIT = 200

/**
 * 页数兜底：keyset 分页靠游标前进，服务端若不认 `after_*`（每次回同一页），
 * 缺了这个上限就是死循环。200 × 50 = 1 万条，一集弹幕远超这个量本身就不正常。
 */
internal const val DANMU_MAX_PAGES = 50

class DefaultDanmuRepository(private val api: StarveilApi) : DanmuRepository {

    /*
     * 拉整集。
     *
     * keyset 分页：第一页 `after_time=0 & after_id=0`，之后回传上一页最后一条的
     * `(danmaku_time, danmaku_id)`。三条终止条件缺一不可：
     * 1. 返回条数 < limit —— 服务端已经没有更多；
     * 2. 已取满 total —— 服务端给了统计就提前收手，省一次空请求；
     * 3. DANMU_MAX_PAGES —— 游标不前进时防止把请求打成死循环。
     */
    override suspend fun list(target: DanmuTarget): AppResult<List<Danmu>> = guard {
        val out = mutableListOf<Danmu>()
        var cursor = Cursor(afterTime = 0.0, afterId = 0)
        var pages = 0
        while (pages < DANMU_MAX_PAGES) {
            pages++
            val data = when (val page = fetchPage(target, cursor)) {
                is AppResult.Success -> page.value
                is AppResult.Failure -> return@guard page
            }
            out += data.list.map { it.toDomain() }
            cursor = nextCursor(data, cursor, out.size) ?: break
        }
        AppResult.Success(out)
    }

    /*
     * 发送。
     *
     * 颜色原样传：选择器只给 `#RRGGBB`，服务端还有 `COALESCE(danmaku_color,'#FFFFFF')` 兜底，
     * 仓库这一层再"补井号"只会多出一套口径，让渲染层的解析规则和它打架。
     */
    override suspend fun send(
        target: DanmuTarget,
        content: String,
        atTimeMs: Long,
        colorHex: String,
        type: Int,
    ): AppResult<Unit> = guard {
        val response = api.danmuSend(
            mapOf(
                "vod_id" to target.vodId.toString(),
                "sid" to target.sid.toString(),
                "nid" to target.nid.toString(),
                "text" to content,
                // 服务端 `at` 是秒（可带小数），对外统一毫秒；换算与格式化各管一件事
                "at" to String.format(Locale.ROOT, "%.3f", danmuAtMillisToSeconds(atTimeMs)),
                "color" to colorHex,
                "type" to type.toString(),
                // 幂等键：服务端靠它去重，挡弱网重发与连点，每次发送一条新值
                "client_msg_id" to UUID.randomUUID().toString(),
            ),
        )
        if (response.code == SUCCESS_CODE) {
            AppResult.Success(Unit)
        } else {
            AppResult.Failure(AppError.Business(response.code, response.msg.orEmpty()))
        }
    }

    /** 取一页。`code != 200` 归业务失败；`data` 缺失按空页处理，让上层拿到"没有弹幕"。 */
    private suspend fun fetchPage(target: DanmuTarget, cursor: Cursor): AppResult<DanmuListDataDto> {
        val response = api.danmuList(
            vodId = target.vodId,
            sid = target.sid,
            nid = target.nid,
            limit = DANMU_PAGE_LIMIT,
            afterTime = cursor.afterTime,
            afterId = cursor.afterId,
        )
        return if (response.code == SUCCESS_CODE) {
            AppResult.Success(response.data ?: DanmuListDataDto())
        } else {
            AppResult.Failure(AppError.Business(response.code, response.msg.orEmpty()))
        }
    }

    /** 下一页游标；null 表示到底了（空页 / 不满一页 / 取满 total / 游标不前进）。 */
    private fun nextCursor(data: DanmuListDataDto, cursor: Cursor, fetched: Int): Cursor? {
        val last = data.list.lastOrNull() ?: return null
        val next = Cursor(afterTime = last.time, afterId = last.id)
        val pageEnded = data.list.size < DANMU_PAGE_LIMIT
        val totalReached = data.total > 0 && fetched >= data.total
        // 服务端忽略了 after_*：再请求还是同一页，宁可少拿也不空转
        val stuck = next == cursor
        return when {
            pageEnded -> null
            totalReached -> null
            stuck -> null
            else -> next
        }
    }

    /**
     * 异常收敛，口径与 [apiCall] 一致。
     *
     * 不复用 [apiCall] 是因为它会把带壳的 HTTP 401 折成 `AppError.Business(401)`，
     * 而播放页要靠 `AppError.Http(401)` 判断"未登录"并弹登录层——状态码在业务壳里会丢。
     */
    private suspend fun <T> guard(block: suspend () -> AppResult<T>): AppResult<T> = try {
        block()
    } catch (cancellation: CancellationException) {
        throw cancellation
    } catch (io: IOException) {
        AppResult.Failure(AppError.Network(io))
    } catch (http: HttpException) {
        AppResult.Failure(AppError.Http(http.code(), http.message().orEmpty()))
    } catch (other: Exception) {
        AppResult.Failure(AppError.Unknown(other))
    }
}

/** keyset 游标：上一页最后一条的 `(danmaku_time, danmaku_id)`。 */
private data class Cursor(val afterTime: Double, val afterId: Int)

/**
 * 行 → 领域模型。三条约定：
 * 1. 秒转毫秒走 `danmuAtSecondsToMillis`，不在本文件里再乘一次 1000；
 * 2. `pending == true` 折算成 `status = 0`（待审），其余 1（已过审）——
 *    服务端只把待审的那条回给作者本人，客户端据此把这条画淡；
 * 3. 昵称空串折成 null，作者 id 服务端不下发，恒为 0 仅占位。
 */
private fun DanmuItemDto.toDomain(): Danmu = Danmu(
    id = id,
    content = text,
    userId = 0,
    atTimeMs = danmuAtSecondsToMillis(time),
    createdAt = sendTime,
    status = if (pending) Danmu.STATUS_PENDING else Danmu.STATUS_APPROVED,
    likeCount = 0,
    color = color,
    type = type,
    userName = userName.ifBlank { null },
)
