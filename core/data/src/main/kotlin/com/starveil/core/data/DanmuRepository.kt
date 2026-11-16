package com.starveil.core.data

import com.starveil.core.common.AppError
import com.starveil.core.common.AppResult
import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget
import com.starveil.core.network.CmsDanmakuApi
import com.starveil.core.network.dto.CmsDanmakuRowDto
import kotlinx.coroutines.CancellationException
import retrofit2.HttpException
import java.io.IOException

/**
 * 弹幕收发：直接读写**苹果CMS 内置弹幕库**（`/api.php/danmaku/...`）。
 *
 * 这样网页播放器、后台「弹幕管理」和 App 用的是同一份数据：用户在 App 发的弹幕后台
 * 能看到、能删；后台删掉的 App 也拉不到。此前写插件自建表 `cuican_danmu`，
 * 后台弹幕管理永远空着。
 *
 * 坐标是 `vod_id / sid(播放源下标) / nid(集下标)`，与 CMS 弹幕表字段一一对应。
 * 该接口成功码是 `code == 1`（不是 200），失败时 `msg` 可直接展示给用户。
 */
interface DanmuRepository {

    suspend fun list(target: DanmuTarget): AppResult<List<Danmu>>

    suspend fun send(
        target: DanmuTarget,
        content: String,
        atTimeMs: Long,
        colorHex: String,
    ): AppResult<Unit>
}

private const val MAX_PAGES = 50

class DefaultDanmuRepository(private val api: CmsDanmakuApi) : DanmuRepository {

    /*
     * 一次拉整集。
     *
     * 服务端每页上限 100，超出的部分以前会静默丢掉（客户端写 limit=2000 但
     * 后端钳到 100 且不翻页），热门集第 101 条之后永远看不到。
     * 现在按 info.total 循环取完，最多 MAX_PAGES 页，防止脏数据把请求打成死循环。
     */
    override suspend fun list(target: DanmuTarget): AppResult<List<Danmu>> =
        guard {
            val out = mutableListOf<Danmu>()
            var page = 1
            while (page <= MAX_PAGES) {
                val response = api.list(
                    vodId = target.vodId,
                    sid = target.sid,
                    nid = target.nid,
                    limit = CmsDanmakuApi.PAGE_LIMIT,
                    page = page,
                )
                if (response.code != SUCCESS_CODE) {
                    return@guard AppResult.Failure(AppError.Business(response.code, response.msg))
                }
                val info = response.info
                val rows = info?.rows.orEmpty()
                out += rows.map { it.toDomain() }
                // 没有总数或已经取满：到此为止
                val total = info?.total ?: 0
                if (rows.size < CmsDanmakuApi.PAGE_LIMIT || out.size >= total) break
                page++
            }
            AppResult.Success(out)
        }

    override suspend fun send(
        target: DanmuTarget,
        content: String,
        atTimeMs: Long,
        colorHex: String,
    ): AppResult<Unit> = guard {
        val response = api.send(
            mapOf(
                "vod_id" to target.vodId.toString(),
                "sid" to target.sid.toString(),
                "nid" to target.nid.toString(),
                // CMS 的 time 是秒（可带小数），对外统一毫秒
                "time" to String.format(java.util.Locale.ROOT, "%.3f", atTimeMs.coerceAtLeast(0L) / 1000f),
                "text" to content,
                "type" to "0",
                "color" to normalizeColor(colorHex),
            ),
        )
        if (response.code != SUCCESS_CODE) {
            AppResult.Failure(AppError.Business(response.code, response.msg))
        } else {
            AppResult.Success(Unit)
        }
    }

    /** 接口不走 Retrofit 的泛型壳，这里自己收敛异常，口径与 `apiCall` 保持一致。 */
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

    /** CMS 只认 `#RRGGBB`，客户端传的是不带 `#` 的主题色。 */
    private fun normalizeColor(colorHex: String): String {
        val raw = colorHex.ifBlank { DEFAULT_COLOR }
        return if (raw.startsWith("#")) raw else "#$raw"
    }

    private companion object {
        /** CMS 弹幕接口的成功码。 */
        const val SUCCESS_CODE = 1

        const val DEFAULT_COLOR = "FFFFFF"
    }
}

/** 行 → 领域模型：秒转毫秒，其余字段直传。 */
private fun CmsDanmakuRowDto.toDomain(): Danmu = Danmu(
    id = id,
    content = text,
    userId = 0,
    atTimeMs = (time * 1000).toLong().coerceAtLeast(0L),
    createdAt = sendTime,
    status = 1,
    likeCount = 0,
    color = color,
)
