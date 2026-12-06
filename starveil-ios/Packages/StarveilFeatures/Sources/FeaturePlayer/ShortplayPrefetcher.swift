import CoreModel
import Foundation
import StarveilData

/// 生产级短剧邻近剧目预取与详情内存缓存：
/// 当用户停留在第 i 部短剧时，延迟 220ms 在后台预热第 i+1 部的详情与红果 moov 头部，实现下滑秒开。
public actor ShortplayPrefetcher {
    public static let shared = ShortplayPrefetcher()

    private struct CachedDetailEntry: Sendable {
        let detail: VodDetail
        let savedAt: Date
    }

    private var detailCache: [Int: CachedDetailEntry] = [:]
    private var prefetchTask: Task<Void, Never>?
    private let ttl: TimeInterval = 300
    private let maxEntries = 24

    public func cachedDetail(vodId: Int) -> VodDetail? {
        guard let entry = detailCache[vodId],
              Date().timeIntervalSince(entry.savedAt) < ttl else {
            detailCache.removeValue(forKey: vodId)
            return nil
        }
        return entry.detail
    }

    public func storeDetail(_ detail: VodDetail) {
        if detailCache.count >= maxEntries,
           let oldest = detailCache.min(by: { $0.value.savedAt < $1.value.savedAt })?.key {
            detailCache.removeValue(forKey: oldest)
        }
        detailCache[detail.id] = CachedDetailEntry(detail: detail, savedAt: Date())
    }

    /// 预热相邻下一部短剧的详情 + 第 1 集红果流头部（带 220ms 去抖，快速连滑不浪费带宽）。
    public func schedulePrefetch(vodIds: [Int], vodRepository: VodFeedRepository) {
        prefetchTask?.cancel()
        let targets = Array(vodIds.prefix(2))
        guard !targets.isEmpty else { return }

        prefetchTask = Task(priority: .utility) { [weak self] in
            try? await Task.sleep(for: .milliseconds(220))
            guard !Task.isCancelled, let self else { return }
            for vodId in targets {
                if Task.isCancelled { return }
                await self.warmSingle(vodId: vodId, vodRepository: vodRepository)
            }
        }
    }

    public func cancelPending() {
        prefetchTask?.cancel()
        prefetchTask = nil
    }

    private func warmSingle(vodId: Int, vodRepository: VodFeedRepository) async {
        let detail: VodDetail
        if let cached = cachedDetail(vodId: vodId) {
            detail = cached
        } else {
            guard case let .success(fetched) = await vodRepository.fetchDetail(vodId: vodId),
                  !Task.isCancelled else {
                return
            }
            storeDetail(fetched)
            detail = fetched
        }
        guard !Task.isCancelled,
              let source = detail.defaultPlaySource,
              let firstEp = source.episodes.first else {
            return
        }
        _ = await ShortplayStreamResolver.resolve(source: source, rawURL: firstEp.url)
    }
}
