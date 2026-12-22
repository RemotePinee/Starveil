package com.starveil.core.network

import java.util.Locale
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * 接口签名参数生成（HMAC-SHA256）。
 *
 * 与服务端 `transport.SignRequest` 保持逐字节一致：
 * - 规范串：`<keytime>\n<UPPERCASE_METHOD>\n<ENCODED_PATH>`
 * - 密文：`hex(HMAC-SHA256(secret, canonical))`（64 位小写十六进制）
 * - 时间窗：服务端强制校验 `|now - keytime| <= 300s`，空密钥或旧版 MD5 一律 403。
 */
class ApiSignature(private val secret: String) {

    fun sign(
        method: String,
        path: String,
        epochSeconds: Long = System.currentTimeMillis() / MILLIS_PER_SECOND,
    ): Signature {
        val canonical = "$epochSeconds\n${method.uppercase(Locale.US)}\n$path"
        return Signature(
            apiKey = hmacSha256Hex(secret = secret, payload = canonical),
            keyTime = epochSeconds.toString(),
        )
    }

    data class Signature(val apiKey: String, val keyTime: String)

    private companion object {
        const val ALGORITHM = "HmacSHA256"
        const val MILLIS_PER_SECOND = 1000L

        fun hmacSha256Hex(secret: String, payload: String): String {
            // SecretKeySpec 在 key 为空字节数组时会抛 IllegalArgumentException；
            // 开发占位（secret 为空）返回空串，由服务端 fail-closed 403 明确拒绝。
            val keyBytes = secret.toByteArray(Charsets.UTF_8)
            if (keyBytes.isEmpty()) return ""
            val mac = Mac.getInstance(ALGORITHM)
            mac.init(SecretKeySpec(keyBytes, ALGORITHM))
            return mac.doFinal(payload.toByteArray(Charsets.UTF_8))
                .joinToString("") { byte -> "%02x".format(Locale.US, byte) }
        }
    }
}
