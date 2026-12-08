import AVFoundation
import CoreCommon
import CoreModel
import Foundation
import StarveilData

public extension ShortplayTheaterViewModel {
    func toggleFavorite() async -> PlayerActionOutcome {
        guard let target = activeTarget, let playbackRepository else { return .failed("暂不支持收藏") }
        let res = await playbackRepository.toggleFavorite(vodId: target.id, currentlyFavorited: isFavorited)
        switch res {
        case let .success(next):
            isFavorited = next
            showToast(next ? "已加入追剧收藏" : "已取消收藏")
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized { return .unauthorized }
            showToast(error.userMessage)
            return .failed(error.userMessage)
        }
    }

    func unlockWithPoints() async -> PlayerActionOutcome {
        guard !isUnlocking else { return .failed("正在解锁中") }
        guard let target = activeTarget, let ep = currentEpisode, let playbackRepository else {
            return .failed("暂不支持积分解锁")
        }
        isUnlocking = true
        let res = await playbackRepository.unlockEpisode(vodId: target.id, episodeIndex: max(1, ep.nid))
        isUnlocking = false
        switch res {
        case let .success(unlock):
            guard unlock.unlocked else {
                let msg = "本集尚未解锁，请重试"
                showToast(msg)
                return .failed(msg)
            }
            showToast("积分已解锁本集")
            await playEpisode(at: currentIndex, resumeSeconds: currentSeconds)
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized { return .unauthorized }
            showToast(error.userMessage)
            return .failed(error.userMessage)
        }
    }

    func stop() {
        deactivate()
        toastTask?.cancel()
    }
}

extension ShortplayTheaterViewModel {
    func nextGeneration() -> Int {
        loadGeneration += 1
        return loadGeneration
    }

    func isCurrent(_ generation: Int) -> Bool {
        isCardActive && playback.owns(ownershipToken) && generation == loadGeneration && !Task.isCancelled
    }

    func resumeIfPaused() {
        engine.player.defaultRate = playbackSpeed
        engine.play()
        isPlaying = true
        if !hasVideoFrame {
            isBuffering = true
            loadingPhase = .waitingFrame
        } else if engine.player.timeControlStatus == .playing {
            isBuffering = false
            if loadingPhase == .buffering { loadingPhase = nil }
        }
    }

    func finishWithError(_ message: String, generation: Int) {
        guard generation == loadGeneration else { return }
        isLoading = false
        isBuffering = false
        loadingPhase = nil
        isPlaying = false
        errorMessage = message
    }

    func fetchDetailWithCache(vodId: Int, repository: VodFeedRepository) async -> AppResult<VodDetail> {
        if let cached = await ShortplayPrefetcher.shared.cachedDetail(vodId: vodId) {
            return .success(cached)
        }
        let result = await repository.fetchDetail(vodId: vodId)
        if case let .success(loaded) = result {
            await ShortplayPrefetcher.shared.storeDetail(loaded)
        }
        return result
    }

    func resolveInitialPlayback(
        target: ShortplayTheaterTarget,
        saved: VideoProgressSnapshot?,
        count: Int
    ) -> (index: Int, seconds: Double) {
        if let idx = target.initialEpisodeIndex, (0..<count).contains(idx) {
            if let saved, saved.episodeIndex == idx, Double(saved.progressSeconds) > target.initialSeconds {
                return (idx, Double(saved.progressSeconds))
            }
            return (idx, max(0, target.initialSeconds))
        }
        if target.initialSeconds > 2 {
            return (0, target.initialSeconds)
        }
        if let saved, (0..<count).contains(saved.episodeIndex) {
            return (saved.episodeIndex, Double(saved.progressSeconds))
        }
        return (0, 0)
    }

    func playEpisode(at index: Int, resumeSeconds: Double) async {
        guard let target = activeTarget,
              let source = activeSource,
              episodes.indices.contains(index) else { return }
        let gen = nextGeneration()
        prepareEpisodeState(index: index)
        let episode = episodes[index]

        if let repo = playbackRepository {
            let vodId = target.id
            Task.detached(priority: .utility) { await repo.reportPlay(vodId: vodId) }
        }
        loadingPhase = .access
        async let gateRes = playbackRepository?.checkTrySee(vodId: target.id, nid: episode.nid)
        async let resolvedURL = ShortplayStreamResolver.resolve(source: source, rawURL: episode.url)

        if let gateResult = await gateRes, case let .success(gate) = gateResult {
            guard isCurrent(gen) else { return }
            trySeeGate = gate
            if gate.access != .free && gate.trySeeSeconds <= 0 {
                blockByPaywall()
                return
            }
        }
        guard isCurrent(gen) else { return }
        loadingPhase = .connecting
        guard let url = await resolvedURL else {
            finishWithError("该集暂时没有可播放地址", generation: gen)
            return
        }
        guard isCurrent(gen) else { return }
        startEnginePlayback(url: url, episodeIndex: index, resumeSeconds: resumeSeconds)
        scheduleUpcomingEpisodePrefetch(source: source, currentIndex: index)
    }

    func ensurePlayerObserversAttached() {
        if timeObserver == nil {
            let interval = CMTime(seconds: 0.25, preferredTimescale: 600)
            timeObserver = engine.player.addPeriodicTimeObserver(
                forInterval: interval,
                queue: .main
            ) { [weak self] time in
                Task { @MainActor [weak self] in self?.handleTick(seconds: time.seconds) }
            }
        }
        if statusObserver == nil {
            statusObserver = engine.player.observe(\.timeControlStatus, options: [.new]) { [weak self] player, _ in
                let status = player.timeControlStatus
                Task { @MainActor [weak self] in self?.handleTimeControlStatus(status) }
            }
        }
        attachItemNotifications()
    }

    func detachObservers() {
        if let timeObserver {
            engine.player.removeTimeObserver(timeObserver)
            self.timeObserver = nil
        }
        statusObserver?.invalidate()
        statusObserver = nil
        itemStatusObserver?.invalidate()
        itemStatusObserver = nil
        if let endObserver {
            NotificationCenter.default.removeObserver(endObserver)
            self.endObserver = nil
        }
        if let failedEndObserver {
            NotificationCenter.default.removeObserver(failedEndObserver)
            self.failedEndObserver = nil
        }
    }

    func persistProgressNow() async {
        guard let target = activeTarget, Int(currentSeconds) > 0 else { return }
        let payload = ProgressSavePayload(
            vodId: target.id,
            sourceIndex: 0,
            episodeIndex: currentIndex,
            positionSeconds: Int(currentSeconds),
            vodName: detail?.name ?? target.title,
            vodPic: detail?.coverURL ?? target.coverURL
        )
        await playbackRepository?.saveProgress(payload)
    }

    func showToast(_ text: String) {
        toastMessage = text
        toastTask?.cancel()
        toastTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(2))
            guard !Task.isCancelled else { return }
            self?.toastMessage = nil
        }
    }

    func blockByPaywall() {
        isPaywallBlocked = true
        isBuffering = false
        loadingPhase = nil
        playback.stopIfOwned(by: ownershipToken)
        isPlaying = false
    }
}

private extension ShortplayTheaterViewModel {
    func prepareEpisodeState(index: Int) {
        currentIndex = index
        preparedEpisodeIndex = nil
        errorMessage = nil
        isPaywallBlocked = false
        revealTask?.cancel()
        revealTask = nil
        readyHideTask?.cancel()
        readyHideTask = nil
        hasVideoFrame = false
        hasRevealedFrame = false
        isLoading = false
        isBuffering = true
        loadingPhase = .access
        clock.reset()
        pendingSeekTarget = nil
    }

    func startEnginePlayback(url: String, episodeIndex: Int, resumeSeconds: Double) {
        ensurePlayerObserversAttached()
        loadingPhase = .waitingFrame
        isBuffering = true
        let safeResume = clampSeekForTrySee(resumeSeconds)
        pendingInitialSeek = safeResume > 2 ? safeResume : nil
        preparedEpisodeIndex = episodeIndex
        engine.load(stream: PlayStream(videoURL: url))
        observeCurrentItemStatus()
        engine.player.defaultRate = playbackSpeed
        engine.play()
        isPlaying = true
    }

    /// 对齐安卓 `prefetchAhead`：头部预取后 2 集，轻量材料预取后 5 集，切集瞬间起播。
    func scheduleUpcomingEpisodePrefetch(source: PlaySource, currentIndex: Int) {
        episodePrefetchTask?.cancel()
        let upcoming = Array(episodes.dropFirst(currentIndex + 1).prefix(5))
        guard !upcoming.isEmpty, source.hongguoEnabled else { return }
        episodePrefetchTask = Task.detached(priority: .utility) {
            for (offset, ep) in upcoming.enumerated() {
                if Task.isCancelled { return }
                guard let normalized = ParseRules.normalizePlayURL(ep.url) else { continue }
                if offset < 2 {
                    _ = await HongguoLoopbackProxy.shared.prepareProxyURL(
                        relayURL: normalized,
                        hongguoEnabled: source.hongguoEnabled,
                        hongguoMatch: source.hongguoMatch
                    )
                } else {
                    await HongguoLoopbackProxy.shared.prefetchMaterial(
                        relayURL: normalized,
                        hongguoEnabled: source.hongguoEnabled,
                        hongguoMatch: source.hongguoMatch
                    )
                }
            }
        }
    }

    func observeCurrentItemStatus() {
        itemStatusObserver?.invalidate()
        guard let item = engine.player.currentItem else { return }
        itemStatusObserver = item.observe(\.status, options: [.initial, .new]) { [weak self] observed, _ in
            let status = observed.status
            Task { @MainActor [weak self] in
                guard let self,
                      self.playback.owns(self.ownershipToken),
                      self.engine.player.currentItem === observed else { return }
                switch status {
                case .readyToPlay:
                    self.applyPendingInitialSeekIfNeeded()
                    self.handleTimeControlStatus(self.engine.player.timeControlStatus)
                case .failed:
                    self.isBuffering = false
                    self.loadingPhase = nil
                    self.isPlaying = false
                    self.errorMessage = "视频加载失败，请重试"
                default:
                    break
                }
            }
        }
    }

    func applyPendingInitialSeekIfNeeded() {
        guard let target = pendingInitialSeek else { return }
        pendingInitialSeek = nil
        let time = CMTime(seconds: max(0, target), preferredTimescale: 600)
        let tolerance = CMTime(seconds: 0.5, preferredTimescale: 600)
        engine.player.seek(to: time, toleranceBefore: tolerance, toleranceAfter: tolerance)
    }

    func attachItemNotifications() {
        if endObserver == nil {
            endObserver = NotificationCenter.default.addObserver(
                forName: .AVPlayerItemDidPlayToEndTime,
                object: nil,
                queue: .main
            ) { [weak self] note in
                let endedId = (note.object as AnyObject?).map(ObjectIdentifier.init)
                Task { @MainActor [weak self] in self?.handlePlaybackEnded(itemId: endedId) }
            }
        }
        if failedEndObserver == nil {
            failedEndObserver = NotificationCenter.default.addObserver(
                forName: .AVPlayerItemFailedToPlayToEndTime,
                object: nil,
                queue: .main
            ) { [weak self] note in
                let failedId = (note.object as AnyObject?).map(ObjectIdentifier.init)
                Task { @MainActor [weak self] in self?.handlePlaybackFailed(itemId: failedId) }
            }
        }
    }

    func markFirstFrameRendered() {
        guard !hasVideoFrame else { return }
        hasVideoFrame = true
        isBuffering = false
        // 1:1 对齐安卓 `VerticalFrameReveal`：首帧后延 80ms 撤遮挡，杜绝黑闪；同时滚出「画面已就绪」750ms 后自动收起。
        revealTask?.cancel()
        revealTask = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(80))
            guard !Task.isCancelled, let self, self.hasVideoFrame else { return }
            self.hasRevealedFrame = true
        }
        loadingPhase = .ready
        readyHideTask?.cancel()
        readyHideTask = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(750))
            guard !Task.isCancelled, let self, self.loadingPhase == .ready else { return }
            self.loadingPhase = nil
        }
    }

    func handleTimeControlStatus(_ status: AVPlayer.TimeControlStatus) {
        guard isCardActive, playback.owns(ownershipToken), !isPaywallBlocked else { return }
        switch status {
        case .waitingToPlayAtSpecifiedRate:
            if isPlaying {
                readyHideTask?.cancel()
                isBuffering = true
                loadingPhase = hasVideoFrame ? .buffering : .waitingFrame
            }
        case .playing:
            isBuffering = false
            if !hasVideoFrame {
                if engine.player.currentItem?.status == .readyToPlay {
                    markFirstFrameRendered()
                }
            } else if loadingPhase == .buffering || loadingPhase == .waitingFrame {
                loadingPhase = nil
            }
        case .paused:
            // 仅在非加载/非起播意图（用户主动暂停）时清理缓冲态；绝不允许 `engine.stop()` 的延迟 .paused KVO 误抹掉切剧/切集的加载阶段。
            if !isPlaying, !isLoading, loadingPhase == .buffering {
                isBuffering = false
                loadingPhase = nil
            }
        @unknown default:
            break
        }
    }

    func handlePlaybackEnded(itemId: ObjectIdentifier?) {
        guard isCardActive,
              playback.owns(ownershipToken),
              let current = engine.player.currentItem,
              itemId == ObjectIdentifier(current),
              !isPaywallBlocked else { return }
        if canGoNext {
            playNext()
        } else {
            isPlaying = false
        }
    }

    func handlePlaybackFailed(itemId: ObjectIdentifier?) {
        guard isCardActive,
              playback.owns(ownershipToken),
              let current = engine.player.currentItem,
              itemId == ObjectIdentifier(current) else { return }
        isBuffering = false
        loadingPhase = nil
        isPlaying = false
        errorMessage = "视频缓冲中断，请重试"
    }

    func handleTick(seconds: Double) {
        guard isCardActive, playback.owns(ownershipToken), seconds.isFinite else { return }
        if let target = pendingSeekTarget {
            let expired = pendingSeekAt.map { Date().timeIntervalSince($0) > 1.8 } ?? true
            if abs(seconds - target) <= 1.5 || expired {
                pendingSeekTarget = nil
                pendingSeekAt = nil
            } else {
                return
            }
        }
        currentSeconds = seconds
        if !hasVideoFrame,
           engine.player.currentItem?.status == .readyToPlay,
           seconds > 0.02 || engine.player.timeControlStatus == .playing {
            markFirstFrameRendered()
        } else if hasVideoFrame,
                  engine.player.timeControlStatus == .playing,
                  loadingPhase == .buffering || loadingPhase == .waitingFrame {
            isBuffering = false
            loadingPhase = nil
        }
        if let total = engine.player.currentItem?.duration.seconds, total.isFinite, total > 0 {
            durationSeconds = total
        }
        if let gate = trySeeGate, gate.access != .free, gate.trySeeSeconds > 0,
           seconds >= Double(gate.trySeeSeconds) {
            isPaywallBlocked = true
            isBuffering = false
            loadingPhase = nil
            engine.pause()
            isPlaying = false
        }
    }
}
