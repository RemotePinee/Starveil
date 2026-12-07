import CoreDesignSystem
import CoreModel
import FeaturePlayer
import Foundation
import SwiftUI

/// 隔离式首页路由状态：使用异构 NavigationPath 兼容跨模块子路由（HomeNavRoute / UserRoute），
/// 仅由首页 NavigationStack 与 TabBar 可见性观察，Push/Pop 时不触发根视图/短剧/搜索整树重算。
@MainActor
final class HomeNavStore: ObservableObject {
    @Published var path = NavigationPath()

    func push(_ route: HomeNavRoute) {
        path.append(route)
    }
}

/// 零重绘路由容器：让 StarveilRootView 持有稳定引用而自身不订阅 path 变更。
@MainActor
final class RootNavContainer: ObservableObject {
    let homeNav = HomeNavStore()
}

/// 独立观察 `HomeNavStore` 的首页导航栈容器：自动同步原生 TabBar 显隐且避免 Push 触发根视图重算。
struct HomeIsolatedNavStack<Root: View, Destination: View>: View {
    @ObservedObject var homeNav: HomeNavStore
    let onReturnToRoot: () -> Void
    @ViewBuilder let root: () -> Root
    @ViewBuilder let destination: (HomeNavRoute) -> Destination

    var body: some View {
        NavigationStack(path: $homeNav.path) {
            root()
                .starveilTabBarHidden(!homeNav.path.isEmpty)
                .navigationDestination(for: HomeNavRoute.self) { route in
                    destination(route)
                }
        }
        .onChange(of: homeNav.path.count) { count in
            if count == 0 { onReturnToRoot() }
        }
    }
}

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
