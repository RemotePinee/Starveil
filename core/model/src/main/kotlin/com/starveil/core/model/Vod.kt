package com.starveil.core.model

/**
 * 影片领域模型。
 *
 * 只保留首期需要的字段。后端返回 60+ 字段且直接用列名，
 * 导致 UI 层到处出现 vod_xxx 命名；这里改成 camelCase，映射在 :core:network 完成。
 */
data class Vod(
    val id: Int,
    val name: String,
    val poster: String?,
    /**
     * 横版海报（后端 vod_pic_slide）。详情页顶部是 16:9 横图、继续观看是 1.6 横卡，
     * 用竖图会被裁掉人脸。null 表示源站没给横图，调用方退回 [poster]。
     */
    val backdrop: String? = null,
    val remarks: String?,
    val year: String?,
    val area: String?,
    val score: String?,
    val blurb: String?,
    /**
     * 热度：该时间窗内的播放次数（榜单接口下发；列表/详情里是累计值或 0）。
     * 榜单行用它显示真实热度，而不是拿备注/评分凑一句"暂无热度数据"。
     */
    val hits: Int = 0,
    val playSources: List<PlaySource>,
    /**
     * 后端 `type_id`。详情页拿它拉同类型推荐。
     * 默认 0 表示后端没给类型，此时不请求推荐。
     */
    val typeId: Int = 0,
    /**
     * 后端 `type_name`，分类中文名（剧场页 chips 用它去重）。
     * 后端不下发该字段；空串与 null 同义，都当作"没有分类名"。
     */
    val typeName: String? = null,
    /**
     * 后端 `type_parent_name`，父分类名。`mac_vod.type_id` 指向末级分类，
     * 父分类名由后端按 `mac_type.type_pid` 再查一次下发。
     *
     * 空串与 null 同义：分类本身就是根、父分类已删、或老后端没有该字段。
     * 播放页据此决定显示「父 + 子」两个标签还是一个标签。
     */
    val typeParentName: String? = null,
    /**
     * 付费墙判定降级：服务端算不出"这一集解锁了没有"，只能整片按未解锁下发。
     *
     * 与"真的没买"在数据上无法区分（集都是 locked、url 为空），唯一区别就是这个标记。
     * 它是**本次响应**的性质，不是影片属性：重拉一次判定成功它就消失了，所以详情页
     * 不把它写进任何持久状态，也不据此把页面打成错误页。
     */
    val gateDegraded: Boolean = false,
) {

    /**
     * 是否短剧：分类名里带"短剧"就走竖屏播放器。
     *
     * 判定只此一处，跳转方（观看记录、搜索、榜单）都问它，不各自写字符串比较。
     */
    val isShortPlay: Boolean
        get() = typeName.orEmpty().contains(SHORT_PLAY_KEYWORD)

    private companion object {
        const val SHORT_PLAY_KEYWORD = "短剧"
    }
}

/**
 * 播放源。后端的 vod_play_list 是「源 -> 集」两层结构。
 *
 * [index] 是数组下标（0 起），用来选集、换源、存观看记录；
 * [sid] 是后端线路主键（同一部片内唯一），弹幕、试看、旧购买协议都按它定位线路。
 * 多源同剧合并后服务端保证 sid 在 vod 内稠密、按升序追加，过渡期恰好等于下标，
 * 但二者仍然是两回事：不要拿 [sid] 当列表下标，也不要拿 [index] 当线路 id。
 * 老数据/后端没下发时 [sid] 为 0。
 */
data class PlaySource(
    val index: Int,
    /** 显示名：后端 vodplayer.show_name，空时由 UI 回落显示 [code]。 */
    val name: String,
    val episodes: List<PlayUrl>,
    val playerInfo: PlayerInfo,
    val sid: Int = 0,
    /** 线路标识（vod_play_from 的标签）。匹配播放器配置、拼弹幕参数都要它。 */
    val code: String = "",
    /** 后台「播放器」页配了这条线路：此时 [needParse] 是权威口径，不再按 URL 猜。 */
    val hasPlayer: Boolean = false,
    /** true 表示要把播放地址交给 [parseUrl] 解析后再播；false 直接播。 */
    val needParse: Boolean = false,
    /** 网页型解析地址（Web 端 iframe、App 端 WebView 嗅探），needParse 为 true 时有效。 */
    val parseUrl: String = "",
    /**
     * JSON 解析接口（App 用 HTTP 直取，能拿音轨与官方弹幕）。
     *
     * 与 [parseUrl] 可同时配置：App 优先用它，Web 端用 [parseUrl]。
     * 两者都为空时退回全站 `playerInfo.parseTargets`。
     */
    val parseJsonUrl: String = "",
    /** 线路下方的提示文案，可为空。 */
    val tip: String = "",
)

/**
 * 这条线路现在有没有可播地址。
 *
 * 退役线路服务端保留行但 `urls=[]`；付费墙打开时地址被清空，那是「要解锁」而不是
 * 「线路退役」，所以选源时先找有地址的，找不到再退回"有剧集"的源（见 [defaultSourceIndex]）。
 */
fun PlaySource.hasPlayableEpisode(): Boolean = episodes.any { it.url.isNotBlank() }

/**
 * 值得出现在界面上的线路：退役线路（剧集为空）不参与 Tab、换源列表与默认选中。
 *
 * 付费墙清空地址的线路**仍然算**：用户要能在解锁后继续用它播。
 */
fun Vod.lineSources(): List<PlaySource> = playSources.filter { it.episodes.isNotEmpty() }

/**
 * 默认要播的线路下标。
 *
 * 优先沿用 [preferred]（观看记录 / 深链带进来的那条）；它退役了就换第一条有地址的线路，
 * 一条有地址的都没有（付费墙把地址全清了）再退回第一条有剧集的线路。
 * 完全没有可播剧集的影片返回 -1，由调用方走空态。
 */
fun Vod.defaultSourceIndex(preferred: Int = 0): Int {
    val usable = playSources.withIndex().filter { it.value.episodes.isNotEmpty() }
    val preferredUsable = playSources.getOrNull(preferred)?.episodes?.isNotEmpty() == true
    return when {
        usable.isEmpty() -> -1
        preferredUsable -> preferred
        else -> (usable.firstOrNull { it.value.hasPlayableEpisode() } ?: usable.first()).index
    }
}

/**
 * 单集。episodeNumber 对应后端 nid（1 起），接口调用需要它；
 * 而数组下标才是 urlIndex（0 起）。两者不可混用。
 *
 * [locked] 是服务端付费墙的结论：为 true 且 [url] 为空表示这一集要买/开会员才能看。
 * 它与 `v1.vod/trySee` 的判定是两套来源（一个看内容、一个看账号），播放前两者都要看。
 */
data class PlayUrl(
    val episodeNumber: Int,
    val title: String,
    val url: String,
    /** 付费墙锁着的集：有试看窗口时 [url] 有值但仍为 true（只能播前 N 分钟）。 */
    val locked: Boolean = false,
)

/**
 * 一条待尝试的解析入口。
 *
 * @param url 解析地址模板（播放地址会拼在后面）
 * @param json true = 接口返回 JSON（App 用 HTTP 直取）；false = 网页型（WebView / iframe）
 */
data class ParseTarget(val url: String, val json: Boolean)

/**
 * 这条线路要尝试的解析入口，**顺序即优先级**：
 *
 * 1. [PlaySource.parseJsonUrl]：显式 JSON 接口。App 优先，能拿音轨与官方弹幕；
 * 2. [PlaySource.parseUrl]：网页型解析站（Web 端 iframe；App 用 WebView 嗅探）；
 * 3. `playerInfo.parseTargets`：全站兜底列表（老的 `parse2`，类型按 URL 标记判断）。
 *
 * App 优先 JSON、Web 优先网页——两端各取所长，不需要在后台二选一。
 * 空串与重复项在这里就去掉，状态机的失败计数才不会被"空地址"占掉一次尝试。
 */
fun PlaySource.parseTargets(): List<ParseTarget> = buildList {
    parseJsonUrl.trim().takeIf { it.isNotEmpty() }?.let { add(ParseTarget(it, json = true)) }
    parseUrl.trim().takeIf { it.isNotEmpty() }?.let {
        add(ParseTarget(it, json = ParseRules.usesJsonEndpoint(it)))
    }
    playerInfo.parseTargets.forEach { url ->
        url.trim().takeIf { it.isNotEmpty() }?.let { add(ParseTarget(it, ParseRules.usesJsonEndpoint(it))) }
    }
}.distinctBy { it.url }
