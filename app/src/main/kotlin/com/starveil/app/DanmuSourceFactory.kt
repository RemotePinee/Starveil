package com.starveil.app

import com.starveil.core.common.AppResult
import com.starveil.core.data.DanmuRepository
import com.starveil.core.model.Danmu
import com.starveil.core.model.DanmuTarget
import com.starveil.core.network.ApiClient
import com.starveil.feature.player.DanmuSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * 弹幕数据源：把仓库包成 feature 层能用的接口，避免播放器直接依赖 HTTP。
 *
 * 放在类外是因为 [AppContainer] 已贴着 450 行上限，而这段匿名对象是完整的一块；
 * 依赖由调用方注入，行为与原先的类内实现完全一致。
 */
internal fun createDanmuSource(repo: DanmuRepository, api: ApiClient): DanmuSource =
    object : DanmuSource {
        override suspend fun load(target: DanmuTarget, atTimeMs: Long): AppResult<List<Danmu>> =
            withContext(Dispatchers.IO) { repo.list(target) }

        override suspend fun send(
            target: DanmuTarget, content: String, atTimeMs: Long, colorHex: String, type: Int,
        ): AppResult<Unit> = withContext(Dispatchers.IO) {
            repo.send(target, content, atTimeMs, colorHex, type)
        }

        // 失败与"这一集没有官方弹幕"要能区分，所以不再把异常折成空列表
        override suspend fun fetchOfficial(url: String): AppResult<List<Danmu>> =
            withContext(Dispatchers.IO) { api.fetchOfficialDanmu(url) }
    }
