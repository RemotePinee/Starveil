package com.starveil.feature.player

import com.starveil.core.model.ParseRules
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.PlaybackSession
import com.starveil.core.model.defaultSourceIndex
import com.starveil.core.model.lineSources
import com.starveil.core.model.parseTargets
import com.starveil.core.model.PlaySource
import com.starveil.core.model.PlayUrl
import com.starveil.core.model.TrySeeAccess
import com.starveil.core.model.TrySeeCopy
import com.starveil.core.model.Vod

/**
 * 会话 → UI 状态的映射。
 *
 * 单独成文件有两个原因：ViewModel 的类行数上限（detekt LargeClass 200 行），
 * 以及"展示文案只在这里拼"——把提示语散在 Activity 里，改一句要全局搜。
 */

/** 初始会话。请求的线路退役（剧集为空）时落回第一条可播线路；集数越界时夹到最后一集。 */
internal fun initialSessionOf(vod: Vod, sourceIndex: Int, episodeIndex: Int): PlaybackSession {
    val index = vod.defaultSourceIndex(sourceIndex).coerceAtLeast(0)
    val source = vod.playSources.getOrNull(index)
    val lastEpisode = (source?.episodes.orEmpty().size - 1).coerceAtLeast(0)
    return PlaybackSession(
        sourceIndex = index,
        episodeIndex = episodeIndex.coerceIn(0, lastEpisode),
        parseTargets = source?.parseTargets()?.map { it.url }.orEmpty(),
        playerInfo = source?.playerInfo,
    )
}

/** 用会话覆盖展示字段，播放时序字段（位置/倍速/全屏）沿用 base。 */
internal fun sessionStateOf(
    vod: Vod,
    session: PlaybackSession,
    base: PlayerUiState,
): PlayerUiState = PlayerUiState(
    phase = session.phase,
    sourceIndex = session.sourceIndex,
    episodeIndex = session.episodeIndex,
    episodeTitle = episodeOf(vod, session)?.title.orEmpty(),
    episodes = episodesOf(vod, session),
    qualities = qualitiesOf(vod),
    sourceCount = vod.lineSources().size,
    trySeeNotice = trySeeNoticeOf(session.phase),
    errorMessage = errorMessageOf(session.phase),
    durationMs = base.durationMs,
    speed = base.speed,
    isPlaying = base.isPlaying,
    isFullscreen = base.isFullscreen,
    isPauseAdEligible = base.isPauseAdEligible,
    isBuffering = base.isBuffering,
    // 断点续播：待定位标记要跟着状态一起搬。漏了会被 publish 抹成 0，
    // 表现是"进度读到了、参数也传了，就是没有 seek"
    pendingSeekMs = base.pendingSeekMs,
)

/**
 * 换源列表。退役线路（剧集为空）不进列表：点进去只会是一屏空选集。
 * 付费墙清空地址的线路照旧保留，解锁后还要用。
 */
internal fun qualitiesOf(vod: Vod): List<QualityOption> = vod.lineSources().map { source ->
    QualityOption(sourceIndex = source.index, label = source.name.ifBlank { "线路 ${source.index + 1}" })
}

internal fun sourceOf(vod: Vod, session: PlaybackSession): PlaySource? =
    vod.playSources.getOrNull(session.sourceIndex)

internal fun episodeOf(vod: Vod, session: PlaybackSession): PlayUrl? =
    sourceOf(vod, session)?.episodes?.getOrNull(session.episodeIndex)

/**
 * 真正交给播放器的地址。
 *
 * 苹果CMS 的线路分两类：ps=0 直链直接播，ps=1 要把地址交给解析接口。
 * 后端「播放器」页的 need_parse / parse_url 就是这两个口径，缺配置时按直链处理。
 *
 * 解析前缀是**直接拼**而不是 URL 编码：各家解析站（如 ?url=）都期望原样拿到
 * 播放地址，编码之后对方解析不了。这一点与苹果CMS 的 MacPlayer 行为一致。
 */
internal fun playableUrl(vod: Vod, session: PlaybackSession): String {
    val raw = episodeOf(vod, session)?.url.orEmpty()
    val source = sourceOf(vod, session)
    val parsePrefix = source
        ?.takeIf { it.needParse && it.parseUrl.isNotEmpty() }
        ?.parseUrl
        .orEmpty()
    return if (raw.isEmpty()) "" else parsePrefix + raw
}

/**
 * 这次起播要不要送解析站。
 *
 * 判据按"有没有权威配置"分两层：
 *  1. 后台「播放器」页配了这条线路（[PlaySource.hasPlayer]）→ 按配置走：
 *     `need_parse=1` 解析，`need_parse=0` 直链。这是苹果CMS 的口径，
 *     也是运营在后台关掉解析时期望的结果。
 *  2. 没有配置（老后端 / 新线路）→ 沿用「直链正则」兜底：命中就直接播，否则解析。
 *
 * 以前只认第 2 条：后台把解析关掉也没用，地址不在正则里就仍被送去解析，
 * 表现是"关了解析还一直在解析"。
 */
internal fun needsParse(vod: Vod, session: PlaybackSession): Boolean {
    val source = sourceOf(vod, session)
    val patterns = session.playerInfo?.directLinkPatterns.orEmpty()
    val directByPattern = ParseRules.isDirectLink(playableUrl(vod, session), patterns)
    return when {
        source == null -> false
        // 开了解析但一个解析地址都没配：走解析等于"零目标"，播放页只会报
        // 「全部 0 条线路解析失败」。按直链播，让这条线路至少能用；
        // 后台列表会把这种行标成「缺解析地址」，该补配置的是运营，不是用户。
        source.hasPlayer -> source.needParse && source.parseTargets().isNotEmpty()
        else -> !directByPattern
    }
}

/** 当前源的选集标题；选集弹层的宫格按下标高亮，不在这里做过滤。 */
internal fun episodesOf(vod: Vod, session: PlaybackSession): List<String> =
    sourceOf(vod, session)?.episodes?.map { it.title }.orEmpty()

/**
 * 换源后当前集在新源里的下标。
 *
 * 在找不到同一集时**递归**换下一个源，没有深度上限（PlaybackMachine.selectSource
 * 注释）；这里只做区间夹取，把"该源没有这一集"变成明确的可用下标。
 */
internal fun episodeIndexFor(vod: Vod, session: PlaybackSession, source: PlaySource): Int {
    val number = episodeOf(vod, session)?.episodeNumber
    val matched = source.episodes.indexOfFirst { it.episodeNumber == number }
    if (matched >= 0) return matched
    return session.episodeIndex.coerceIn(0, (source.episodes.size - 1).coerceAtLeast(0))
}

/** 付费墙说明文案（TrySeeRules 判定后的展示层）。 */
internal fun trySeeNoticeOf(phase: PlaybackPhase): String? = when (phase) {
    // NEED_VIP / NEED_PAY 只是历史取值：服务端已改成单开关，两档共用一套文案
    is PlaybackPhase.Blocked -> if (phase.access == TrySeeAccess.FREE) null else TrySeeCopy.HINT
    else -> null
}

/** 失败文案。线路全败与播放器报错是两回事，前者由状态机给出，后者走事件。 */
internal fun errorMessageOf(phase: PlaybackPhase): String? = when (phase) {
    is PlaybackPhase.Failed -> "全部 ${phase.triedTargets} 条线路解析失败，请换线路或稍后重试"
    else -> null
}
