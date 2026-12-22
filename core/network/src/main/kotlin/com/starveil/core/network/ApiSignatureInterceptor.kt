package com.starveil.core.network

import okhttp3.Interceptor
import okhttp3.Response

/**
 * 给客户端 `/api/` 请求统一注入 HMAC-SHA256 签名参数 `apikey` / `keytime`。
 *
 * 仅对匹配后端 `targetHost`（若指定）且路径以 `/api/` 开头的请求签名，
 * 避免把客户端签名参数泄露到第三方解析站或外部弹幕域名。
 */
class ApiSignatureInterceptor(
    private val signature: ApiSignature,
    private val targetHost: String? = null,
) : Interceptor {

    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        // 仅对后端 /api/ 且尚未显式带签名的请求注入，避免重复参数或泄露给第三方域名
        val alreadySigned = request.url.queryParameter(API_KEY_PARAM) != null
        if (alreadySigned || !shouldSign(request.url.host, request.url.encodedPath)) {
            return chain.proceed(request)
        }

        val sign = signature.sign(method = request.method, path = request.url.encodedPath)
        val signedUrl = request.url.newBuilder()
            .addQueryParameter(API_KEY_PARAM, sign.apiKey)
            .addQueryParameter(KEY_TIME_PARAM, sign.keyTime)
            .build()
        return chain.proceed(request.newBuilder().url(signedUrl).build())
    }

    private fun shouldSign(host: String, encodedPath: String): Boolean {
        if (!encodedPath.startsWith(API_PATH_PREFIX)) return false
        return targetHost.isNullOrBlank() || host.equals(targetHost, ignoreCase = true)
    }

    private companion object {
        const val API_PATH_PREFIX = "/${ApiPaths.PREFIX}"
        const val API_KEY_PARAM = "apikey"
        const val KEY_TIME_PARAM = "keytime"
    }
}
