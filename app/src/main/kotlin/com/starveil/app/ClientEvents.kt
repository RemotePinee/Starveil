package com.starveil.app

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import com.starveil.core.data.ClientEventRepository
import com.starveil.core.data.DefaultClientEventRepository
import com.starveil.core.network.ApiClient

/**
 * 客户端埋点仓库的装配。
 *
 * 单独成文件是为了让 `AppContainer` 守住 450 行闸门：这里只有"拿现成依赖拼一个实现"，
 * 没有任何组装顺序或生命周期逻辑，放哪都不影响容器语义。
 */
internal fun newClientEventRepository(
    apiClient: ApiClient,
    dataStore: DataStore<Preferences>,
): ClientEventRepository = DefaultClientEventRepository(
    api = apiClient.clientEventApi,
    dataStore = dataStore,
)
