package com.starveil.app

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import com.starveil.core.data.AssistantRepository
import com.starveil.core.data.ClientEventRepository
import com.starveil.core.data.DefaultAssistantRepository
import com.starveil.core.data.DefaultClientEventRepository
import com.starveil.core.network.ApiClient

/**
 * 依赖装配的薄工厂。
 *
 * 单独成文件是为了让 `AppContainer` 守住 450 行闸门：这里只有"拿现成依赖拼一个实现"，
 * 没有任何组装顺序或生命周期逻辑，放哪都不影响容器语义。
 */

/** 客户端埋点：离线队列，成功才出队；dataStore 与会话共用，登出一起清。 */
internal fun newClientEventRepository(
    apiClient: ApiClient,
    dataStore: DataStore<Preferences>,
): ClientEventRepository = DefaultClientEventRepository(
    api = apiClient.clientEventApi,
    dataStore = dataStore,
)

/** AI 助手：SSE 解析在 :core:data，这里只把 Retrofit 接口交进去。 */
internal fun newAssistantRepository(apiClient: ApiClient): AssistantRepository =
    DefaultAssistantRepository(api = apiClient.assistantApi)
