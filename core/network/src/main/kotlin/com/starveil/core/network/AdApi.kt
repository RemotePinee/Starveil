package com.starveil.core.network

import com.starveil.core.network.dto.AdCompleteDto
import com.starveil.core.network.dto.AdProgressDto
import com.starveil.core.network.dto.AdSessionDto
import com.starveil.core.network.dto.ApiEnvelopeDto
import retrofit2.http.Field
import retrofit2.http.FormUrlEncoded
import retrofit2.http.POST

/**
 * 直投激励视频三段接口。
 *
 * 单独一个接口而不是继续堆在 [StarveilApi] 里：主接口已经贴着 450 行硬上限，
 * 广告这三段是完整的一组"领会话 → 报进度 → 核销"，拆出来既降行数也方便以后换广告实现。
 *
 * 顺序是契约：先 [adSession] 拿 token，再 [adProgress] 报位置，最后 [adComplete] 核销；
 * 跳过任何一步服务端都会拒绝。
 */
interface AdApi {

    /**
     * 领观看会话。表单 `vod_id` / `episode_number` / `slot`，回 `{token, seconds, video_url}`。
     * token 只在服务端有意义，客户端原样回传给 [adProgress] 与 [adComplete]。
     */
    @FormUrlEncoded
    @POST(ApiPaths.AD_SESSION)
    suspend fun adSession(
        @Field("vod_id") vodId: String,
        @Field("episode_number") episodeNumber: String,
        /**
         * 广告位标识。服务端把它写进 `ad_session.slot` 供审计与多渠道排查；
         * 缺省会落 `sdk_excitation`（旧版客户端兼容路径），但新请求必须显式带。
         */
        @Field("slot") slot: String,
    ): ApiEnvelopeDto<AdSessionDto>

    /**
     * 上报播放位置（秒）。播放期间约每 5 秒一次，`position` 是**当前播放位置**
     * 而不是增量；这一笔不解锁，只让服务端对着自己的时钟复核进度。
     */
    @FormUrlEncoded
    @POST(ApiPaths.AD_PROGRESS)
    suspend fun adProgress(
        @Field("token") token: String,
        @Field("position") positionSec: Int,
    ): ApiEnvelopeDto<AdProgressDto>

    /**
     * 完成并请求解锁。`data.unlocked == 1` 才算服务端写了本集解锁记录，
     * 客户端据此决定是否把控制权交回调用方（调用方会重查 `checkVodTrySee`）。
     */
    @FormUrlEncoded
    @POST(ApiPaths.AD_COMPLETE)
    suspend fun adComplete(@Field("token") token: String): ApiEnvelopeDto<AdCompleteDto>
}
