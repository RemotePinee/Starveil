import CoreModel
import Foundation

/// 首页模块编排规则（1:1 对齐后台「首页编排」与安卓 `homeSections`）：
/// - 按 `home_modules` 的**顺序**铺，写了什么出什么，没写的模块不出现；
/// - `banner` 为 iOS 全出血 Hero，固定在最顶部，仅在配置里出现时展示；
/// - `trailer`（仅 Web）、`live`（iOS 暂未实现）在 iOS 端丢弃。
public enum HomeModuleOrder {
    /// 启动配置尚未下发（极端冷启动且无缓存）时的兜底顺序。
    public static let defaultModules = ["banner", "links", "continue", "featured", "hot", "blocks", "guess"]

    private static let unsupported: Set<String> = ["trailer", "live"]

    /// 规范化：去空白、`category` 归一为 `blocks`、去重保序；为空时用兜底顺序。
    public static func resolve(_ modules: [String]) -> [String] {
        var seen = Set<String>()
        var out: [String] = []
        for raw in modules {
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
            let key = trimmed == "category" ? "blocks" : trimmed
            guard !key.isEmpty, !unsupported.contains(key), seen.insert(key).inserted else { continue }
            out.append(key)
        }
        return out.isEmpty ? defaultModules : out
    }

    /// Hero 之下的正文模块（去掉 `banner`）。
    public static func feedKeys(_ resolved: [String]) -> [String] {
        resolved.filter { $0 != "banner" }
    }

    /// 某个模块 key 对应的已拉取分区。
    public static func sections(for key: String, in sections: [HomeSection]) -> [HomeSection] {
        let kind = key == "blocks" ? "block" : key
        return sections.filter { $0.kind == kind }
    }
}
