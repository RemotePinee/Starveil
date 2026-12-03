package com.starveil.app

import android.app.Activity
import android.content.Context
import com.starveil.app.ads.AdProviders
import com.starveil.app.ads.LocalAdGateway
import com.starveil.app.ads.RewardRequestContext
import com.starveil.core.common.ad.AdGateway
import com.starveil.core.common.ad.AdPlacements

/**
 * 按引用身份维护当前前台宿主：仅当摘除者与当前宿主是同一实例时才置空，
 * 避免冷启动开屏页后于 `MainActivity.onResume` 调 `onPause` 时误清空前台宿主。
 */
internal class ActiveHostSlot<T : Any> {
    @Volatile
    var current: T? = null
        private set

    fun attach(host: T) {
        current = host
    }

    fun detach(host: T) {
        if (current !== host) return
        current = null
    }
}

/** 广告宿主与网关生命周期管理：从 [AppContainer] 拆出以降低主容器职责耦合。 */
internal class AppAdHostGraph(
    private val createGateway: (AdPlacements, () -> Activity?) -> AdGateway,
) {
    constructor(appContext: Context) : this(
        createGateway = { placements, activityProvider ->
            AdProviders.create(appContext, placements, activityProvider, RewardRequestContext::snapshot)
        },
    )

    @Volatile
    private var adPlacements: AdPlacements = AdPlacements.NONE

    @Volatile
    var adGateway: AdGateway = LocalAdGateway { adPlacements }
        private set

    private val activitySlot = ActiveHostSlot<Activity>()

    fun attachActivity(activity: Activity) = activitySlot.attach(activity)

    fun detachActivity(activity: Activity) = activitySlot.detach(activity)

    fun updateAdPlacements(value: AdPlacements) {
        if (value == adPlacements) return
        adPlacements = value
        adGateway = createGateway(value) { activitySlot.current }
    }

    fun refreshAdGateway() {
        adGateway = createGateway(adPlacements) { activitySlot.current }
    }
}
