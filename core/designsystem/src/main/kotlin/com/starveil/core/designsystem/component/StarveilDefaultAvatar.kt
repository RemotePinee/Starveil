package com.starveil.core.designsystem.component

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import com.starveil.core.designsystem.R

/**
 * App 与 Web 共用的默认头像：用户没设置头像或远程头像不可用时铺这张图。
 *
 * 图片本体只维护一份：Web 在 `frontend/src/assets/default-avatar.webp`，
 * Android 在 `core/designsystem/src/main/res/drawable-nodpi/default_avatar.webp`；
 * 两端都按圆形裁切，不再用昵称首字母兜底。
 */
@Composable
fun StarveilDefaultAvatar(
    modifier: Modifier = Modifier,
    contentDescription: String? = null,
) {
    Image(
        painter = painterResource(id = R.drawable.default_avatar),
        contentDescription = contentDescription,
        contentScale = ContentScale.Crop,
        modifier = modifier.fillMaxSize(),
    )
}
