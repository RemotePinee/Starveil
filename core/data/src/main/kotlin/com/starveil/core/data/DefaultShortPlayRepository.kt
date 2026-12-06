package com.starveil.core.data

import com.starveil.core.common.AppResult
import com.starveil.core.common.map
import com.starveil.core.model.ShortPlay
import com.starveil.core.model.Vod
import kotlinx.serialization.Serializable
import kotlinx.serialization.serializer

/**
 * 短剧仓库。短剧没有独立接口：它就是 `v1.vod` 里某个 `type_id` 的那一批，
 * 所以这里只做"影片 → 短剧"的字段映射与原样转发，网络路径常量一个都不新增。
 *
 * 分类号由启动配置 `shortplay_type_id` 下发（后台「基础」页维护）。macCMS 的
 * `type_id` 是站点自增的，联调站是 30、另一个站可能是 11，写死在代码里就会变成
 * "每换一个站都得改代码发版"——所以**没配就不请求**，页面走空态，
 * 绝不拿某个"兜底分类"充数（兜底号在新站里往往指向完全无关的分类，
 * 最终表现是短剧页里混进别的内容，而运营以为是自己配错了）。
 *
 * 注意 `Vod.name` 在短剧场景下是剧名而不是文件名，`remarks`（"更新至 80 集"）不参与映射：
 * 集数以播放源为准，文案不作为数据。
 */
class DefaultShortPlayRepository(
    private val vodRepository: VodRepository,
    /**
     * 首帧快照；为 null 时不落盘（测试与其它入口构造本类时不必提供）。
     *
     * 必须排在 [configuredTypeId] **之前**：测试里用尾随 lambda 传分类号
     * （`DefaultShortPlayRepository(vodRepository) { 11 }`），末位参数得留成函数类型。
     */
    private val snapshot: PageSnapshotStore? = null,
    private val configuredTypeId: () -> Int = { 0 },
) : ShortPlayRepository {

    override fun cachedShortPlay(typeId: Int?): List<ShortPlay>? = readSnapshot(keyOf(typeId))

    override fun cachedShortPlayByTypes(typeIds: List<Int>): List<ShortPlay>? =
        readSnapshot(keyOfTypes(aggregateIds(typeIds)))

    override suspend fun feed(typeId: Int?, page: Int, limit: Int): AppResult<List<ShortPlay>> {
        val resolved = resolveTypeId(typeId)
        // 后台没配短剧分类：一个请求都不发。type=0 在后端是"不限分类"，
        // 配上兜底号又会指向无关分类——两种都比空态更糟。
        if (resolved <= 0) return AppResult.Success(emptyList())
        return vodRepository.list(type = resolved, page = page, limit = limit)
            .map { vods -> vods.asPage(keyOf(resolved), page) }
    }

    /**
     * 聚合档：多个父分类的并集（后端 `type_ids`），分类页一级选「全部」时走这条。
     *
     * id 先去非正数、去重、排序：排序只为让快照键稳定——同一批分类换个顺序不该读不到自己
     * 的首帧。列表顺序仍由后端决定，客户端不重排。`page` 与 limit 的含义与 [feed] 一致。
     */
    override suspend fun feedByTypes(
        typeIds: List<Int>,
        page: Int,
        limit: Int,
    ): AppResult<List<ShortPlay>> {
        val ids = aggregateIds(typeIds)
        if (ids.isEmpty()) return feed(typeId = null, page = page, limit = limit)
        return vodRepository.listByTypes(ids, page = page, limit = limit)
            .map { vods -> vods.asPage(keyOfTypes(ids), page) }
    }

    /** 一次快照读取：空列表也当"没有快照"，否则首帧会铺出一屏空气。 */
    private fun readSnapshot(key: String): List<ShortPlay>? =
        snapshot?.read(key, serializer<List<ShortPlayCacheDto>>())
            ?.map { play -> play.toDomain() }
            ?.takeIf { plays -> plays.isNotEmpty() }

    /** 一页影片 → 短剧，顺带写快照；[feed] 与 [feedByTypes] 共用这一份，别写两遍。 */
    private fun List<Vod>.asPage(key: String, page: Int): List<ShortPlay> {
        val plays = map { vod -> vod.toShortPlay() }
        saveFirstPage(key, plays, page = page)
        return plays
    }

    /** 聚合档的 id 列表：正整数、去重、升序；空列表表示"没有可用分类"。 */
    private fun aggregateIds(typeIds: List<Int>): List<Int> =
        typeIds.filter { it > 0 }.distinct().sorted()

    /**
     * 搜索结果不写快照：快照服务的是分类 [feed] 的首帧，搜索是一次性的临时结果，
     * 落盘只会让下次进剧场页看到上一次搜过的内容。
     *
     * [page] 暂不下发：[VodRepository.search] 没有分页参数，搜索只取第一页；
     * 留在签名里是为了后续接搜索翻页时不必再改 ViewModel 的调用点。
     */
    override suspend fun search(
        keyword: String,
        typeId: Int?,
        page: Int,
        limit: Int,
    ): AppResult<List<ShortPlay>> {
        val resolved = resolveTypeId(typeId)
        // 没配短剧分类就没有"短剧范围内"可搜，直接空结果，不去全站捞
        if (resolved <= 0) return AppResult.Success(emptyList())
        return vodRepository.search(keyword = keyword, limit = limit, typeId = resolved)
            .map { vods -> vods.map { vod -> vod.toShortPlay() } }
    }

    /** 每个分类单独存一份首帧快照：切回某个分类时能立刻铺出它上次的内容。 */
    private fun keyOf(typeId: Int?): String =
        "${PageSnapshotStore.KEY_SHORT_PLAY}_${resolveTypeId(typeId)}"

    /** 聚合档的键：`shortplay_all_21-31`。与单分类的键分开，两种档位互不覆盖。 */
    private fun keyOfTypes(typeIds: List<Int>): String =
        "${PageSnapshotStore.KEY_SHORT_PLAY}_all_${typeIds.joinToString("-")}"

    /**
     * 只存第一页：翻页拿到的只是同一份列表的续集，单独存也铺不出完整首屏。
     * 写入非 suspend，[SnapshotStore] 内部切 IO 线程。
     */
    private fun saveFirstPage(key: String, plays: List<ShortPlay>, page: Int) {
        if (page != 1) return
        // 这个分类被清空了：删掉旧快照，否则切回来还是上一次的海报墙
        if (plays.isEmpty()) {
            snapshot?.remove(key)
            return
        }
        snapshot?.write(key, serializer<List<ShortPlayCacheDto>>(), plays.toCache())
    }

    /**
     * 后台配置优先，0 或负数一律视为**没配**（返回 0，调用方据此走空态）。
     *
     * 不能把 0 透给后端：`Vods::filteredQuery()` 只在 `type > 0` 时加条件，
     * `type=0` 的含义是"不限分类"，剧场页会退化成全站影片混排。
     * 也不能配一个写死的兜底分类号：macCMS 的 type_id 是站点自增的，
     * 同一个号在另一个站可能是完全无关的分类（联调站的 30 在这里是"动画"）。
     */
    private fun resolveTypeId(typeId: Int?): Int =
        (typeId ?: configuredTypeId()).takeIf { it > 0 } ?: 0
}

/**
 * 播放源是"源 → 集"两层：短剧约定单源，多源时只认第一个源，
 * 求和会把同一部剧重复计入。
 */
private fun Vod.toShortPlay(): ShortPlay = ShortPlay(
    id = id,
    title = name,
    cover = poster,
    episodeCount = playSources.firstOrNull()?.episodes?.size ?: 0,
    // 服务端暂未下发"前 N 集免费"，先固定 0；可看性由 TrySeeRules 判定，不要据此推断全付费。
    freeEpisodes = 0,
    // 分类名来自插件按 type_id 批量查的 mac_type.type_name；后端不下发，空白一律当没有，
    // 不拿 remarks 顶替（那是猜，不是映射）。
    category = typeName?.takeIf { it.isNotBlank() },
    categoryParent = typeParentName?.takeIf { it.isNotBlank() },
    blurb = blurb?.takeIf { it.isNotBlank() },
)

/**
 * 剧场页快照的落盘结构。
 *
 * 拿不到 `VodDto`：[feed] 走 [VodRepository.list]，得到的已经是映射后的 [Vod]，
 * 原始 DTO 在 `DefaultVodRepository` 内部就丢了。于是按卡片需要的字段单独存一份；
 * 字段全部带默认值，后端加字段不会让旧快照读不出来（同 [SnapshotStore] 的约定）。
 * 只存领域字段、不存播放源：剧场页卡片只要这七项，存多了等于把无效数据写进磁盘。
 */
@Serializable
private data class ShortPlayCacheDto(
    val id: Int = 0,
    val title: String = "",
    val cover: String? = null,
    val episodeCount: Int = 0,
    val freeEpisodes: Int = 0,
    val category: String? = null,
    val categoryParent: String? = null,
    val blurb: String? = null,
)

private fun List<ShortPlay>.toCache(): List<ShortPlayCacheDto> = map { play ->
    ShortPlayCacheDto(
        id = play.id,
        title = play.title,
        cover = play.cover,
        episodeCount = play.episodeCount,
        freeEpisodes = play.freeEpisodes,
        category = play.category,
        categoryParent = play.categoryParent,
        blurb = play.blurb,
    )
}

private fun ShortPlayCacheDto.toDomain(): ShortPlay = ShortPlay(
    id = id,
    title = title,
    cover = cover,
    episodeCount = episodeCount,
    freeEpisodes = freeEpisodes,
    category = category,
    categoryParent = categoryParent,
    blurb = blurb,
)
