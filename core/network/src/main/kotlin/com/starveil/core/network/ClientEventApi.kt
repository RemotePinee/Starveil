package com.starveil.core.network

import retrofit2.Response
import retrofit2.http.FieldMap
import retrofit2.http.FormUrlEncoded
import retrofit2.http.POST

/**
 * 客户端埋点接口（`POST v1.client/event`）。
 *
 * 不走统一壳：[ApiPaths.CLIENT_EVENT] 成功回 204 空 body，解析 `{code,msg,data}` 会直接失败。
 * 调用方只判 HTTP 状态：2xx 视为落库，429 留待下次，其余 4xx 是本条事件本身非法、丢弃。
 *
 * 不阻塞业务跳转：调用方在后台队列里发，页面不等回包。
 */
interface ClientEventApi {

    @FormUrlEncoded
    @POST(ApiPaths.CLIENT_EVENT)
    suspend fun report(@FieldMap fields: Map<String, String>): Response<Unit>
}
