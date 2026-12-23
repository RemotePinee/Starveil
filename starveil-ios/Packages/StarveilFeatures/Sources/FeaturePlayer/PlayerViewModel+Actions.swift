import AVFoundation
import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 播放器社区与付费墙解锁扩展（发弹幕、单集积分解锁、直投激励视频三段链路、权限复核）。
public extension PlayerViewModel {
    /// 真实调用 `POST v1.danmu/add`：发送中防连点、未登录 401 返回 `.unauthorized` 绝不假上屏、成功后以待审半透明态本地回显。
    @discardableResult
    func sendDanmu(text: String, colorHex: String, type: Int = DanmuItem.typeScroll) async -> PlayerActionOutcome {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let target = activeTarget else { return .failed("请输入弹幕内容") }
        guard !isSendingDanmu else { return .failed("弹幕发送中") }
        guard let repository else { return .failed("弹幕服务未初始化") }

        setSendingDanmu(true)
        defer { setSendingDanmu(false) }

        let sendTime = currentSeconds
        let payload = DanmuSendPayload(
            vodId: target.vodId,
            sid: target.source.sid,
            nid: target.episode.nid,
            text: trimmed,
            colorHex: colorHex,
            atSeconds: sendTime,
            type: type
        )
        switch await repository.sendDanmu(payload) {
        case .success:
            appendLocalDanmu(DanmuItem(
                id: Int.random(in: 100_000...999_999),
                timeSeconds: sendTime,
                type: type,
                colorHex: colorHex,
                text: trimmed,
                pending: true,
                priority: DanmuItem.priorityUser
            ))
            showToast("弹幕已发送")
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized { return .unauthorized }
            showToast(error.userMessage)
            return .failed(error.userMessage)
        }
    }

    /// 积分单集买断解锁（`POST v1.shortPlay/unlock`，1 起集下标）。
    @discardableResult
    func unlockWithPoints() async -> PlayerActionOutcome {
        guard let target = activeTarget, let repository else { return .failed("解锁服务未就绪") }
        setUnlocking(true)
        let res = await repository.unlockEpisode(vodId: target.vodId, episodeIndex: target.episodeIndex + 1)
        setUnlocking(false)
        switch res {
        case let .success(result):
            if result.unlocked {
                showToast("积分兑换成功，本集已解锁")
                await recheckAccessAndResume()
                return .succeeded
            }
            showToast("未能完成解锁，请稍后重试")
            return .failed("未能完成解锁")
        case let .failure(error):
            if error.isUnauthorized { return .unauthorized }
            showToast(error.userMessage)
            return .failed(error.userMessage)
        }
    }

    /// 领取直投激励视频会话（`POST v1.ad/session`）。
    @discardableResult
    func requestRewardAd() async -> PlayerActionOutcome {
        guard let target = activeTarget, let repository else { return .failed("激励广告未就绪") }
        setUnlocking(true)
        let res = await repository.startAdSession(vodId: target.vodId, episodeNumber: target.episodeIndex + 1)
        setUnlocking(false)
        switch res {
        case let .success(session):
            guard !session.token.isEmpty, !session.videoURL.isEmpty else {
                showToast("暂无可用激励视频素材")
                return .failed("暂无素材")
            }
            pauseForOverlay()
            activeAdSession = session
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized { return .unauthorized }
            showToast(error.userMessage)
            return .failed(error.userMessage)
        }
    }

    func reportRewardAdProgress(token: String, positionSeconds: Int) async {
        _ = await repository?.reportAdProgress(token: token, positionSeconds: positionSeconds)
    }

    func completeRewardAd(token: String) async {
        guard let repository else { return }
        switch await repository.completeAdSession(token: token) {
        case let .success(unlocked):
            activeAdSession = nil
            if unlocked {
                showToast("广告观看完成，本集已解锁")
                await recheckAccessAndResume()
            } else {
                showToast("未满足解锁时长，请完整观看")
            }
        case let .failure(error):
            activeAdSession = nil
            showToast(error.userMessage)
        }
    }

    /// 复核 `checkVodTrySee` 并在服务端放行后恢复播放。
    func recheckAccessAndResume() async {
        guard let target = activeTarget, let repository else { return }
        if case let .success(gate) = await repository.checkTrySee(vodId: target.vodId, nid: target.episode.nid) {
            await applyRecheckedGate(gate, target: target)
        }
    }

    /// 长按临时 2× 倍速（仅在正常播放且非缓冲态生效；松手恢复用户设定倍速）。
    @discardableResult
    func setTemporarySpeedBoost(_ active: Bool) -> Bool {
        if active {
            guard isPlaying, !isBuffering else { return false }
            engine.player.defaultRate = 2.0
            engine.player.rate = 2.0
            lastTickDate = Date()
            return true
        }
        engine.player.defaultRate = playbackSpeed
        if isPlaying {
            engine.player.rate = playbackSpeed
        }
        lastTickDate = Date()
        return false
    }
}

extension PlayerViewModel {
    func showToast(_ text: String) {
        toastMessage = text
        toastTask?.cancel()
        toastTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(2))
            guard !Task.isCancelled else { return }
            self?.toastMessage = nil
        }
    }

    func appendLocalDanmu(_ item: DanmuItem) {
        danmuList.append(item)
    }

    func setSendingDanmu(_ sending: Bool) {
        isSendingDanmu = sending
    }

    func setUnlocking(_ unlocking: Bool) {
        isUnlocking = unlocking
    }

    func setPlaybackFailure(_ message: String) {
        isBuffering = false
        isPlaying = false
        errorMessage = message
    }

    func syncPlaybackStatus(fallbackBuffering: Bool = false) {
        switch engine.player.timeControlStatus {
        case .playing:
            isBuffering = false
            isPlaying = true
        case .waitingToPlayAtSpecifiedRate:
            isBuffering = true
            isPlaying = false
        case .paused:
            isBuffering = fallbackBuffering
            isPlaying = false
        @unknown default:
            isBuffering = false
            isPlaying = false
        }
    }

    func observeCurrentItem() {
        itemStatusObserver?.invalidate()
        guard let item = engine.player.currentItem else { return }
        itemStatusObserver = item.observe(\.status, options: [.new]) { [weak self] observed, _ in
            Task { @MainActor [weak self] in
                guard let self, observed === self.engine.player.currentItem else { return }
                if observed.status == .failed {
                    self.setPlaybackFailure("视频加载失败，请切换线路或重试")
                } else if observed.status == .readyToPlay {
                    self.syncPlaybackStatus()
                }
            }
        }
    }

    func attachObservers() {
        if timeObserver == nil {
            let interval = CMTime(seconds: 0.5, preferredTimescale: 600)
            timeObserver = engine.player.addPeriodicTimeObserver(
                forInterval: interval,
                queue: .main
            ) { [weak self] tm in
                Task { @MainActor [weak self] in
                    self?.handlePeriodicTick(tm.seconds)
                }
            }
        }
        if statusObserver == nil {
            statusObserver = engine.player.observe(
                \.timeControlStatus,
                options: [.initial, .new]
            ) { [weak self] _, _ in
                Task { @MainActor [weak self] in
                    guard let self, self.engine.player.currentItem != nil else { return }
                    self.syncPlaybackStatus()
                }
            }
        }
        attachEndObservers()
    }

    func attachEndObservers() {
        if endObserver == nil {
            endObserver = NotificationCenter.default.addObserver(
                forName: .AVPlayerItemDidPlayToEndTime, object: nil, queue: .main
            ) { [weak self] note in
                let finishedItem = note.object as? AVPlayerItem
                Task { @MainActor [weak self] in
                    guard let self, finishedItem === self.engine.player.currentItem else { return }
                    await self.handleItemFinished()
                }
            }
        }
        if failedEndObserver == nil {
            failedEndObserver = NotificationCenter.default.addObserver(
                forName: .AVPlayerItemFailedToPlayToEndTime, object: nil, queue: .main
            ) { [weak self] note in
                let failedItem = note.object as? AVPlayerItem
                Task { @MainActor [weak self] in
                    guard let self, failedItem === self.engine.player.currentItem else { return }
                    self.setPlaybackFailure("播放中断，请稍后重试")
                }
            }
        }
    }

    func detachObservers() {
        if let observer = timeObserver {
            engine.player.removeTimeObserver(observer)
            timeObserver = nil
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
}
