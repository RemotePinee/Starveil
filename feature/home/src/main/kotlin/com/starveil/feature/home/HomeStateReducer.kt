package com.starveil.feature.home

import com.starveil.core.model.ContinueWatching
import com.starveil.core.model.HomeBanner
import com.starveil.core.model.HomeBlock
import com.starveil.core.model.HomeLink
import com.starveil.core.model.HomeModule
import com.starveil.core.model.HomeSpotlight
import com.starveil.core.model.HomeVariant
import com.starveil.core.model.LiveChannel
import com.starveil.core.model.SkinId
import com.starveil.core.model.Skins
import com.starveil.core.model.StartupConfig
import com.starveil.core.model.Topic
import com.starveil.core.model.Vod
import com.starveil.core.model.VodType

/** 启动配置里影响首页布局的几项：收成一个对象，免得写回函数参数超限。 */
internal data class HomeLayout(
    val variant: HomeVariant = HomeVariant.CARD_GRID_C,
    val columns: Int = StartupConfig.DEFAULT_HOME_COLUMNS,
    val modules: List<HomeModule> = HomeModule.entries.toList(),
    val searchHot: List<String> = emptyList(),
    val pushEnabled: Boolean = false,
) {
    /** 模块列表或每日推荐开关变化时，需要补拉对应可选内容位。 */
    fun modulesChangedFrom(other: HomeLayout): Boolean =
        modules != other.modules || pushEnabled != other.pushEnabled
}

/**
 * 首页内部状态的不可变归约载体。
 *
 * 把原 [HomeViewModel] 里散落的十几个可变字段收拢成单一不可变数据对象，
 * 状态变换与 UI 投影全写成纯函数，既压缩 ViewModel 体积，也便于单测直接校验。
 */
internal data class HomeDraft(
    val layout: HomeLayout = HomeLayout(),
    val types: List<VodType> = emptyList(),
    val selectedTypeId: Int = 0,
    val blocks: List<HomeBlock> = emptyList(),
    val links: List<HomeLink> = emptyList(),
    val hot: HomeSpotlight = HomeSpotlight(),
    val guess: HomeSpotlight = HomeSpotlight(),
    val topics: List<Topic> = emptyList(),
    val lives: List<LiveChannel> = emptyList(),
    val pushCount: Int = 0,
    val continueWatching: List<ContinueWatching> = emptyList(),
) {
    fun withStartup(config: StartupConfig): HomeDraft = copy(
        layout = HomeLayout(
            variant = Skins.home(config.skin.skin),
            columns = config.homeCardColumns,
            modules = config.homeModules.ifEmpty { HomeModule.entries.toList() },
            searchHot = config.searchHot,
            pushEnabled = config.pushEnabled,
        ),
    )

    fun withDefaultLayout(): HomeDraft = copy(
        layout = layout.copy(
            variant = Skins.home(SkinId.DEFAULT),
            columns = StartupConfig.DEFAULT_HOME_COLUMNS,
            searchHot = emptyList(),
            pushEnabled = false,
        ),
    )

    fun withCategory(snapshot: HomeCategoryLoader.Snapshot): HomeDraft = copy(
        hot = snapshot.hot,
        guess = snapshot.guess,
        // 专区/快捷入口按分类取；请求失败时保留当前帧，不能把已经铺出来的模块清空
        blocks = snapshot.blocks ?: blocks,
        links = snapshot.links ?: links,
    )

    fun toContent(
        items: List<Vod>,
        banners: List<HomeBanner>,
        featured: HomeSpotlight,
    ): HomeUiState.Content = HomeUiState.Content(
        items = items,
        variant = layout.variant,
        columns = layout.columns,
        types = types,
        selectedTypeId = selectedTypeId,
        banners = banners,
        blocks = blocks,
        links = links,
        modules = layout.modules,
        continueWatching = continueWatching,
        featured = featured,
        hot = hot,
        guess = guess,
        topics = topics,
        lives = lives,
        pushCount = pushCount,
        pushEnabled = layout.pushEnabled,
        searchHot = layout.searchHot,
    )

    fun toEmpty(message: String): HomeUiState.Empty = HomeUiState.Empty(
        message = message,
        variant = layout.variant,
        columns = layout.columns,
        types = types,
        selectedTypeId = selectedTypeId,
        searchHot = layout.searchHot,
    )

    companion object {
        fun initial(cachedStartup: StartupConfig?): HomeDraft = HomeDraft(
            layout = HomeLayout(modules = cachedStartup.moduleOrder()),
        )
    }
}

/** 后台模块顺序；缓存缺失或后台没配时退回全部模块。 */
internal fun StartupConfig?.moduleOrder(): List<HomeModule> =
    this?.homeModules?.ifEmpty { HomeModule.entries.toList() } ?: HomeModule.entries.toList()

/** 首页列表请求失败时的状态收敛。 */
internal fun HomeUiState.withItemsFailure(message: String): HomeUiState =
    if (this is HomeUiState.Content) copy(isRefreshing = false, isSwitching = false) else HomeUiState.Error(message)

/** 把启动配置写回当前状态。 */
internal fun HomeUiState.withLayout(layout: HomeLayout): HomeUiState = when (this) {
    is HomeUiState.Loading -> HomeUiState.Loading(searchHot = layout.searchHot, modules = layout.modules)
    is HomeUiState.Content -> copy(
        variant = layout.variant,
        columns = layout.columns,
        modules = layout.modules,
        searchHot = layout.searchHot,
        pushEnabled = layout.pushEnabled,
    )

    else -> this
}

/** 启动配置热更新补拉可选模块后，只原地覆盖四个内容位，不动当前影片列表。 */
internal fun HomeUiState.withOptionalModules(draft: HomeDraft): HomeUiState =
    (this as? HomeUiState.Content)?.copy(
        pushCount = draft.pushCount,
        topics = draft.topics,
        lives = draft.lives,
        continueWatching = draft.continueWatching,
    ) ?: this
