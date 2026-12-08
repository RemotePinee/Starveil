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

    func pop() {
        if !path.isEmpty {
            path.removeLast()
        }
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
    case filter(typeId: Int)
    case assistant
    case topicDetail(topicId: String)
    case profile
    case pay(orderCode: String? = nil)
    case shortplayTheater(ShortplayTheaterTarget)
}

/// 短剧导航栈路由枚举。
enum ShortplayNavRoute: Hashable {
    case filter
    case theater(ShortplayTheaterTarget)
}
