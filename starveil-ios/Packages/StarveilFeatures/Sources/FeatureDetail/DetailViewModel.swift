import CoreCommon
import CoreModel
import Foundation
import StarveilData

/// 需登录交互动作结果（用于区分成功、401 弹登录层与普通提示）。
public enum DetailActionOutcome: Sendable, Equatable {
    case succeeded
    case unauthorized
    case failed(String)
}

/// 详情页仓库依赖集合（控制 init 参数 <= 5）。
public struct DetailRepositories: Sendable {
    public let vod: VodFeedRepository
    public let playback: VodPlaybackRepository?
    public let comments: CommentRepository?
    public let discovery: VodDiscoveryRepository?

    public init(
        vod: VodFeedRepository,
        playback: VodPlaybackRepository? = nil,
        comments: CommentRepository? = nil,
        discovery: VodDiscoveryRepository? = nil
    ) {
        self.vod = vod
        self.playback = playback
        self.comments = comments
        self.discovery = discovery
    }
}

/// 详情页状态协调器：详情 + 云端断点恢复 + 收藏(401 弹登录) + 选集 + 评论(401 弹登录并保留草稿) + 相关推荐。
@MainActor
public final class DetailViewModel: ObservableObject {
    @Published public private(set) var detail: VodDetail?
    @Published public private(set) var isLoading = true
    @Published public private(set) var errorMessage: String?
    @Published public private(set) var actionNotice: String?
    @Published public var selectedSourceIndex = 0
    @Published public var selectedEpisodeIndex = 0
    @Published public private(set) var resumeSeconds = 0
    @Published public private(set) var isFavorited = false
    @Published public private(set) var comments: [CommentItem] = []
    @Published public private(set) var commentTotal = 0
    @Published public private(set) var hasMoreComments = false
    @Published public var commentDraft = ""
    @Published public private(set) var recommendations: [VodSummary] = []

    private let vodId: Int
    private let repos: DetailRepositories
    private var commentPage = 1

    public init(vodId: Int, repos: DetailRepositories) {
        self.vodId = vodId
        self.repos = repos
    }

    public var activeSource: PlaySource? {
        guard let sources = detail?.sources, sources.indices.contains(selectedSourceIndex) else {
            return detail?.sources.first
        }
        return sources[selectedSourceIndex]
    }

    public var activeEpisode: EpisodeItem? {
        guard let episodes = activeSource?.episodes, episodes.indices.contains(selectedEpisodeIndex) else {
            return activeSource?.episodes.first
        }
        return episodes[selectedEpisodeIndex]
    }

    public func load() async {
        isLoading = true
        errorMessage = nil

        async let detailRes = repos.vod.fetchDetail(vodId: vodId)
        async let progressRes = repos.playback?.fetchProgress(vodId: vodId)
        async let favRes = repos.playback?.isFavorited(vodId: vodId) ?? false
        async let commentRes = repos.comments?.fetchComments(vodId: vodId, page: 1)

        switch await detailRes {
        case let .success(loaded):
            detail = loaded
            if let progress = await progressRes, progress.progressSeconds > 0 {
                if loaded.sources.indices.contains(progress.sourceIndex) {
                    selectedSourceIndex = progress.sourceIndex
                }
                if let eps = activeSource?.episodes, eps.indices.contains(progress.episodeIndex) {
                    selectedEpisodeIndex = progress.episodeIndex
                }
                resumeSeconds = progress.progressSeconds
            }
            isFavorited = await favRes
            if case let .success(page) = await commentRes {
                comments = page.list
                commentTotal = page.total
                hasMoreComments = page.list.count >= 20
            }
            isLoading = false
            await loadRecommendations()
        case let .failure(error):
            errorMessage = error.userMessage
            isLoading = false
        }
    }

    public func refreshUserState() async {
        async let favRes = repos.playback?.isFavorited(vodId: vodId)
        async let progressRes = repos.playback?.fetchProgress(vodId: vodId)
        if let fav = await favRes { isFavorited = fav }
        if let progress = await progressRes, progress.progressSeconds > 0, let loaded = detail {
            if loaded.sources.indices.contains(progress.sourceIndex) {
                selectedSourceIndex = progress.sourceIndex
            }
            if let eps = activeSource?.episodes, eps.indices.contains(progress.episodeIndex) {
                selectedEpisodeIndex = progress.episodeIndex
            }
            resumeSeconds = progress.progressSeconds
        }
    }

    public func selectSource(index: Int) {
        guard let sources = detail?.sources, sources.indices.contains(index) else { return }
        selectedSourceIndex = index
        if !sources[index].episodes.indices.contains(selectedEpisodeIndex) {
            selectedEpisodeIndex = 0
        }
        resumeSeconds = 0
    }

    public func selectEpisode(index: Int) {
        guard let eps = activeSource?.episodes, eps.indices.contains(index) else { return }
        selectedEpisodeIndex = index
        resumeSeconds = 0
    }

    @discardableResult
    public func toggleFavorite() async -> DetailActionOutcome {
        guard let playback = repos.playback else { return .failed("收藏服务未就绪") }
        actionNotice = nil
        switch await playback.toggleFavorite(vodId: vodId, currentlyFavorited: isFavorited) {
        case let .success(next):
            isFavorited = next
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized {
                return .unauthorized
            }
            actionNotice = error.userMessage
            return .failed(error.userMessage)
        }
    }

    /// 发布评论：未登录 401 返回 `.unauthorized` 并保留输入框草稿（与安卓 `DetailCommentController` 一致）。
    @discardableResult
    public func submitComment() async -> DetailActionOutcome {
        let trimmed = commentDraft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let repo = repos.comments else { return .failed("请输入评论内容") }
        actionNotice = nil
        switch await repo.postComment(vodId: vodId, content: trimmed) {
        case .success:
            commentDraft = ""
            commentPage = 1
            if case let .success(page) = await repo.fetchComments(vodId: vodId, page: 1) {
                comments = page.list
                commentTotal = page.total
                hasMoreComments = page.list.count >= 20
            }
            return .succeeded
        case let .failure(error):
            if error.isUnauthorized {
                return .unauthorized
            }
            actionNotice = error.userMessage
            return .failed(error.userMessage)
        }
    }

    public func loadMoreComments() async {
        guard hasMoreComments, let repo = repos.comments else { return }
        let nextPage = commentPage + 1
        if case let .success(page) = await repo.fetchComments(vodId: vodId, page: nextPage) {
            commentPage = nextPage
            comments.append(contentsOf: page.list)
            hasMoreComments = page.list.count >= 20
        }
    }

    private func loadRecommendations() async {
        guard let discovery = repos.discovery else { return }
        let res = await discovery.filter(query: VodFilterQuery(order: "hits", page: 1))
        if case let .success(page) = res {
            recommendations = page.list.filter { $0.id != vodId }.prefix(6).map { $0 }
        }
    }
}
