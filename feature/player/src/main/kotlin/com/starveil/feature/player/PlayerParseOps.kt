package com.starveil.feature.player

import com.starveil.core.common.getOrNull
import com.starveil.core.model.PlaybackMachine
import com.starveil.core.model.parseTargets
import com.starveil.core.model.PlaybackPhase
import com.starveil.core.model.PlayStream
import com.starveil.core.model.Vod
import com.starveil.core.model.TrySeeAccess
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * 解析（线路探测 / 8 秒超时 / 落地）的驱动。
 *
 * 与 [PlaybackSessionOps] 同一思路：函数只做状态迁移，状态本身留在 VM 上。
 * 单独成文件是为了让 [PlayerViewModel] 不突破 200 行的类上限（AGENTS.md 第 2 节）。
 */

/** 探测单条线路；探测抛异常按"没拿到地址"处理，不让线路把页面带崩。 */
internal fun PlayerViewModel.launchProbe(targetIndex: Int) {
    val session = readSession()
    val target = session.parseTargets.getOrNull(targetIndex).orEmpty()
    // 类型取自线路配置而不是 URL 字符串：显式配了 JSON 接口就必须直取
    val json = sourceOf(vod, session)?.parseTargets()?.getOrNull(targetIndex)?.json == true
    // 解析站要的是"这一集的原始地址"，不同集数必须分开探测
    val vodUrl = episodeOf(vod, session)?.url.orEmpty()
    val generation = parseGeneration
    val job = scope.launch {
        val stream = runCatching { deps.probe.probe(targetIndex, target, vodUrl, json) }.getOrNull()
        // 被取消或被新一轮解析取代的结果一律丢弃
        if (generation == parseGeneration) onProbeResult(targetIndex, stream)
    }
    probeJobs = probeJobs + (targetIndex to job)
}

internal fun PlayerViewModel.onProbeResult(targetIndex: Int, stream: PlayStream?) {
    val pending = (readSession().phase as? PlaybackPhase.Parsing)?.pendingTargets.orEmpty()
    // 迟到结果：该线路已失败、或已经拿到别的地址，丢弃
    if (targetIndex !in pending) return
    writeSession(PlaybackMachine.onParsed(readSession(), targetIndex, stream))
    if (readSession().phase is PlaybackPhase.Playing) {
        timeoutJob?.cancel()
        cancelProbes()
        onPlaybackStarted()
    } else {
        // 失败也要先 publish：只更新 session 不推状态，UI 会一直停在 Parsing
        publish()
        settleParse()
    }
}

/** 8 秒到点：在途线路全部记失败并取消在途探测。 */
internal fun PlayerViewModel.launchTimeout() {
    timeoutJob?.cancel()
    timeoutJob = scope.launch {
        delay(PlaybackMachine.LINE_TIMEOUT_MS)
        val pending = (readSession().phase as? PlaybackPhase.Parsing)?.pendingTargets.orEmpty()
        if (pending.isEmpty()) return@launch
        writeSession(PlaybackMachine.onTimeout(readSession()))
        cancelProbes()
        publish()
        settleParse()
    }
}

/** 状态机停在"空 Parsing"时重新驱动一轮，避免卡死。 */
internal fun PlayerViewModel.settleParse() {
    val phase = readSession().phase as? PlaybackPhase.Parsing ?: return
    if (phase.pendingTargets.isNotEmpty()) return
    start()
}

/**
 * 起播前的付费墙拦截。
 *
 * 付费墙打开时服务端把这一集的 `urls[].url` 全部置空、只留 `play_locked`。空地址送进
 * 引擎只会得到"解析失败"——用户看到的是故障，实际语义是"需要解锁"。所以在探测之前
 * 就落 [PlaybackPhase.Blocked]：线路一条都不探，引擎拿不到 url 也就不会 prepare。
 *
 * 解锁后不新造链路：app 的 `GateRefresh`（广告 / 积分 / 支付回来）与前台重查都会
 * `updateAccess` → [applyAccess] → [retryPlayback]，从 [PlayerViewModel.start] 重新走一遍，
 * 那时 access 已是 FREE。
 *
 * @return true 表示已拦下，调用方不要再探测
 */
internal fun PlayerViewModel.blockOnPaywall(): Boolean {
    val session = readSession()
    /*
     * 两道闸门，来源不同、都要看：
     *
     *  1. trySeeAccess 来自 `v1.vod/trySee`（按账号算：会员/已购/试看剩余）；
     *  2. 这一集的 locked 来自详情接口（按内容算：服务端付费墙把 url 置空了）。
     *
     * 只信第 1 条不够：那个接口失败、未登录、或后端付费墙刚打开而客户端拿的是旧详情时，
     * access 可能回 FREE，而 url 已经是空串——空地址进引擎只会报"解析失败"，
     * 把付费墙说成了故障。所以 locked 且无地址时按"需要购买"兜底拦下。
     */
    val lockedOut = episodeOf(vod, session)?.let { it.locked && it.url.isBlank() } == true
    val access = if (lockedOut && trySeeAccess == TrySeeAccess.FREE) TrySeeAccess.NEED_PAY else trySeeAccess
    // 兜底分支按"没有试看"算：lockedOut 说明服务端连试看地址都没给
    val window = if (lockedOut) 0 else trySeeSeconds
    val next = PlaybackMachine.blockBeforePlay(session, access, window)
    // 按"这次是否真拦下"判定，不看 phase：解锁后用旧详情重来时 phase 还停在上一轮的
    // Blocked，看 phase 会误报已拦下，start() 直接返回，解锁后的重试永远起不来
    if (next === session) return false
    writeSession(next)
    // 覆盖层要的是"需要解锁"而不是转圈：把上一个状态留下的缓冲与播放标记清掉
    edit { it.copy(isBuffering = false, isPlaying = false) }
    publish()
    return true
}

internal fun PlayerViewModel.onPlaybackStarted() {
    reporter.onPlaybackStarted()
    // 榜单热度：一次进播放页只记一次。切线路/重试都会再走到这里，
    // 但那还是"同一次观看"，重复计数只会让热度失真
    if (!playReported) {
        playReported = true
        deps.playCount?.let { sink -> scope.launch { runCatching { sink.record(vod.id) } } }
    }
    // 未解锁且有试看限额时，若断点已超出限额，从头开始试看，避免首帧直接撞上闸门
    val trialLimit = if (trySeeAccess != TrySeeAccess.FREE && trySeeSeconds > 0) {
        trySeeSeconds.toLong() * 1000L
    } else {
        Long.MAX_VALUE
    }
    val rawResume = maxOf(resumePositionMs.coerceAtLeast(0L), lastKnownPositionMs)
    val resume = if (rawResume >= (trialLimit - 5000L).coerceAtLeast(0L)) 0L else rawResume
    lastKnownPositionMs = 0L
    // 位置走独立那条流（UiState 里没有它了），否则进度条会先显示 0 再被 seek 拉回断点
    currentPositionMs = resume
    edit {
        it.copy(
            isPlaying = true,
            isBuffering = true,
            isPauseAdEligible = false,
            pendingSeekMs = resume,
        )
    }
    publish()
}

/** 签名地址过期后最多重拉一次；再失败就走原来的错误处理，避免地址真失效时无限循环。 */
private const val URL_REFRESH_LIMIT = 1

/** 403 最终落到错误态时用的文案键：和播放器给的 errorCodeName 是同一套映射。 */
private const val HTTP_FORBIDDEN_CODE = "ERROR_CODE_IO_BAD_HTTP_STATUS"

/**
 * 签名播放地址过期（CDN 403）后重拉一次地址。
 *
 * 复用 [launchProbe] 那条链路（[PlayerDeps.probe] → 解析站 → `PlaybackMachine.onParsed`），
 * 只重探**当前线路**。不能走 [PlayerViewModel.start]：那里会把位置、记账、解析代次一起清零，
 * "地址过期重拉"就变成了"从片头重播"。
 *
 * 位置靠 [PlayerUiState.pendingSeekMs] 续上：新地址换进 phase 后，`PlayerWiring` 的 seek
 * effect 会在 prepare 之后定位回 [PlayerViewModel.currentPositionMs]，与断点续播是同一条路径。
 *
 * @return true 表示已发起重拉，调用方不必落错误态；false 表示名额用尽或当前不在播放。
 */
internal fun PlayerViewModel.refreshExpiredUrl(): Boolean {
    val session = readSession()
    val playing = session.phase as? PlaybackPhase.Playing
    // 直链起播没有解析线路可重谈（targetIndex 只是占位 0），这种地址过期只能落错误态
    val target = playing?.let { session.parseTargets.getOrNull(it.targetIndex) }
    // 三件事都交回调用方落错误态：不在播放 / 没有可重谈的线路 / 重拉名额已用尽
    val canRefresh = playing != null && target != null
    if (!canRefresh || urlRefreshAttempts >= URL_REFRESH_LIMIT) return false
    urlRefreshAttempts += 1
    val vodUrl = episodeOf(vod, session)?.url.orEmpty()
    val resumeMs = currentPositionMs
    val generation = parseGeneration
    // 重拉期间先撤掉错误覆盖层：否则地址换成功了，用户还盯着"播放失败"看
    edit { it.copy(errorMessage = null, isBuffering = true) }
    scope.launch {
        val json = sourceOf(vod, session)?.parseTargets()?.getOrNull(playing.targetIndex)?.json == true
        val stream = runCatching { deps.probe.probe(playing.targetIndex, target, vodUrl, json) }.getOrNull()
        // 期间换了集 / 换了线 / 被试看闸门拦下：迟到的地址一律丢弃，不能拿它把状态盖回去
        if (generation != parseGeneration || readSession().phase != playing) return@launch
        if (stream == null || !applyRefreshedStream(playing, stream, resumeMs)) {
            onPlaybackError(HTTP_FORBIDDEN_CODE)
        }
    }
    return true
}

/**
 * 新地址换进 Playing，并把播放位置交给待定位标记（见 [refreshExpiredUrl]）。
 *
 * @return false 表示这份结果换不上去（归一化失败，或地址与原来一模一样），调用方按错误处理。
 */
private fun PlayerViewModel.applyRefreshedStream(
    playing: PlaybackPhase.Playing,
    stream: PlayStream,
    resumeMs: Long,
): Boolean {
    val parsed = PlaybackMachine.onParsed(readSession(), playing.targetIndex, stream)
    val fresh = parsed.phase as? PlaybackPhase.Playing
    // 归一化失败，或者解析站回了一份一模一样的地址（连签名都没变）：这两种都换不上去，
    // 落回错误处理，别让页面停在"缓冲中"转圈——url 不变，PlayerWiring 不会重新 prepare。
    if (fresh == null || fresh.url == playing.url) {
        writeSession(parsed)
        publish()
        return false
    }
    // 这次没带官方弹幕地址就沿用旧的：只换地址，不该把已经拉起来的弹幕关掉
    writeSession(parsed.copy(phase = fresh.copy(danmuUrl = fresh.danmuUrl ?: playing.danmuUrl)))
    // 位置两条路都写：进度流给 UI，pendingSeekMs 给播放器（seek effect 等在 prepare 之后）
    currentPositionMs = resumeMs
    edit { it.copy(pendingSeekMs = resumeMs, isBuffering = true) }
    publish()
    return true
}

/**
 * 解锁后重取详情，把新地址换进来再重走一遍起播。
 *
 * 付费墙打开时服务端把这一集的 `urls[].url` 全置空（`mode=none`）：进入页面拿到的那份
 * 详情里地址是空的，[retryPlayback] 拿它重试只会立刻"全线解析失败"。所以非 FREE → FREE
 * 的那一次先重取详情。调用点只有 [PlayerViewModel.updateAccess]：重组与进度 tick 都到不了这里。
 *
 * 位置不丢：[retryPlayback] → [PlayerViewModel.start] 之后，[onPlaybackStarted] 用
 * `lastKnownPositionMs` 把播放点定回原位，与回页续播走同一条 pendingSeek 路径。
 */
internal fun PlayerViewModel.reloadDetailAfterUnlock() {
    // 只有"被付费墙拦下"需要换地址：正在播的集本来就有地址，已失败的重取也救不回来
    if (readSession().phase !is PlaybackPhase.Blocked) return
    val loader = deps.detailLoader
    if (loader == null) {
        // 没注入详情入口（测试与旧装配）：保持原来的"直接重试"
        retryPlayback()
        return
    }
    scope.launch {
        val fresh = loader.load(vod.id).getOrNull()
        if (fresh == null) {
            // 网络错不卡死：退回原来的错误态，用户还能点「重试」
            retryPlayback()
            return@launch
        }
        adoptDetail(fresh)
        retryPlayback()
    }
}

/**
 * 把重取的详情换进 VM。
 *
 * 整份 `vod` 换新（起播读的是它里面的地址）；当前源同时换成新详情里的同一源——
 * 解析线路与红果开关都在 `playerInfo` 里，只换 vod 不换它会拿旧线路解析新地址。
 */
private fun PlayerViewModel.adoptDetail(fresh: Vod) {
    vod = fresh
    val source = fresh.playSources.getOrNull(readSession().sourceIndex) ?: return
    writeSession(
        readSession().copy(
            parseTargets = source.parseTargets().map { it.url },
            playerInfo = source.playerInfo,
        ),
    )
}
