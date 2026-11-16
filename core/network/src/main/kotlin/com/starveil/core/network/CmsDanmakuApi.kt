package com.starveil.core.network

import com.starveil.core.network.dto.CmsDanmakuListDto
import com.starveil.core.network.dto.CmsDanmakuSendDto
import retrofit2.http.FieldMap
import retrofit2.http.FormUrlEncoded
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Query

/**
 * 弹幕接口（`api.php/danmaku` 下的 get_list / send）的兼容层。
 *
 * 路径以站点根为基准，与 `v1.*` 那套（带 `/icciu_api.php/` 前缀）不是同一个
 * baseUrl，所以由 [ApiClient] 单独建一个 Retrofit。成功码是 `code == 1`，
 * 这是 macCMS 的契约，不是全站的 200。
 *
 * **服务端每页上限 100**：超过 100 的 limit 会被静默归一成 100，
 * 所以这里也不要写 2000——仓库层按 [page] 循环翻页取满。
 */
interface CmsDanmakuApi {

    @GET("danmaku/get_list")
    suspend fun list(
        @Query("vod_id") vodId: Int,
        @Query("sid") sid: Int,
        @Query("nid") nid: Int,
        /** 每页条数；服务端上限 100，超了按 100 处理。 */
        @Query("limit") limit: Int = PAGE_LIMIT,
        /** 从 1 开始。配合响应里的 `info.total` 循环翻页。 */
        @Query("page") page: Int = 1,
    ): CmsDanmakuListDto

    /**
     * 发送弹幕。字段用 Map 传：`vod_id/sid/nid/time/text/type/color`。
     * `time` 是秒（可带小数），由调用方从毫秒换算。
     */
    @FormUrlEncoded
    @POST("danmaku/send")
    suspend fun send(@FieldMap fields: Map<String, String>): CmsDanmakuSendDto

    companion object {
        /** 服务端 danmakuPageLimit 的上限，写在这里避免两边各改一次。 */
        const val PAGE_LIMIT = 100
    }
}
