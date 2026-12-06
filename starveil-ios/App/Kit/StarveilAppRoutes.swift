import CoreModel
import FeaturePlayer
import Foundation

/// 首页导航栈路由枚举。
enum HomeNavRoute: Hashable {
    case detail(vodId: Int)
    case player(title: String, source: PlaySource, episode: EpisodeItem)
    case filter(typeId: Int)
    case assistant
    case topicDetail(topicId: String)
    case profile
    case pay

    static func == (lhs: HomeNavRoute, rhs: HomeNavRoute) -> Bool {
        switch (lhs, rhs) {
        case let (.detail(a), .detail(b)):
            return a == b
        case let (.player(t1, s1, e1), .player(t2, s2, e2)):
            return t1 == t2 && s1.sid == s2.sid && e1.nid == e2.nid
        case let (.filter(a), .filter(b)):
            return a == b
        case let (.topicDetail(a), .topicDetail(b)):
            return a == b
        case (.assistant, .assistant), (.profile, .profile), (.pay, .pay):
            return true
        default:
            return false
        }
    }

    func hash(into hasher: inout Hasher) {
        switch self {
        case let .detail(vodId):
            hasher.combine(0)
            hasher.combine(vodId)
        case let .player(title, source, episode):
            hasher.combine(1)
            hasher.combine(title)
            hasher.combine(source.sid)
            hasher.combine(episode.nid)
        case let .filter(typeId):
            hasher.combine(2)
            hasher.combine(typeId)
        case .assistant:
            hasher.combine(3)
        case let .topicDetail(topicId):
            hasher.combine(4)
            hasher.combine(topicId)
        case .profile:
            hasher.combine(5)
        case .pay:
            hasher.combine(6)
        }
    }
}

/// 短剧导航栈路由枚举。
enum ShortplayNavRoute: Hashable {
    case filter
    case theater(ShortplayTheaterTarget)
}
