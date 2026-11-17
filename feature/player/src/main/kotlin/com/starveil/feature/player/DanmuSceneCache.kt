package com.starveil.feature.player

import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget

/**
 * 切集缓存：`(vod, sid, nid) → 整集弹幕`。
 *
 * `reset()` 会把当前集的缓冲清空（退避、官方弹幕地址、本地序号都作废），
 * 但用户来回切集时同一集往往马上又被打开：没有缓存就得重新打整集请求，
 * 中间那几百毫秒画面上一片空白。命中时先铺缓存、再照常拉一次原地覆盖，
 * 口径与 `PageSnapshotStore` 的 stale-while-revalidate 一致。
 *
 * 只留最近 [CAPACITY] 集：整集弹幕是"拿一次整批换掉"的数据，缓存再多也没有复用价值，
 * 上限固定才能把内存钉死。不落盘——弹幕很便宜，冷启动重拉一次比维护磁盘格式划算。
 */
internal class DanmuSceneCache(private val capacity: Int = CAPACITY) {

    /** `accessOrder = true` 就是 LRU：命中会挪到队尾，被淘汰的永远是最久没打开的那一集。 */
    private val scenes = object : LinkedHashMap<DanmuTarget, List<Danmu>>(capacity, LOAD_FACTOR, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<DanmuTarget, List<Danmu>>): Boolean =
            size > capacity
    }

    fun get(target: DanmuTarget): List<Danmu>? = scenes[target]

    /**
     * 只缓存成功拉到的非空整集。
     *
     * 空集不入：它没有回显价值，占掉一格反而把真正有内容的那一集挤出去；
     * 失败也不入——失败覆盖上一次的好数据，正是快照口径里明令禁止的那条。
     */
    fun put(target: DanmuTarget, danmu: List<Danmu>) {
        if (danmu.isNotEmpty()) scenes[target] = danmu
    }

    private companion object {
        /** 留最近 3 集：够覆盖"切回去看一眼"，再多就只是白占内存。 */
        const val CAPACITY = 3

        const val LOAD_FACTOR = 0.75f
    }
}
