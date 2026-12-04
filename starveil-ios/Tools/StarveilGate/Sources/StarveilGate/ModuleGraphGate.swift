import Foundation

private struct PackageDump: Decodable {
    let targets: [DumpTarget]
}

private struct DumpTarget: Decodable {
    let name: String
    let type: String
    let dependencies: [DumpDependency]
}

private struct DumpDependency: Decodable {
    let byName: [String?]?
    let target: [String?]?

    var targetName: String? {
        byName?.first ?? target?.first ?? nil
    }
}

enum ModuleGraphGate {
    private static let allowedMatrix: [String: Set<String>] = [
        "CoreCommon": [],
        "CoreModel": ["CoreCommon"],
        "CoreDesignSystem": ["CoreCommon"],
        "CoreHongguo": ["CoreCommon"],
        "CoreNetwork": ["CoreModel", "CoreCommon"],
        "StarveilData": ["CoreNetwork", "CoreModel", "CoreCommon"],
        "FeaturePlayer": ["CoreDesignSystem", "StarveilData", "CoreModel", "CoreCommon", "CoreHongguo"]
    ]

    private static let defaultFeatureAllowed: Set<String> = [
        "CoreDesignSystem", "StarveilData", "CoreModel", "CoreCommon"
    ]

    static func verify(iosRoot: URL) -> [String] {
        guard let jsonData = dumpPackage(at: iosRoot),
              let dump = try? JSONDecoder().decode(PackageDump.self, from: jsonData) else {
            return ["无法执行或解析 swift package dump-package"]
        }

        var errors: [String] = []
        for target in dump.targets where target.type != "test" {
            let deps = target.dependencies.compactMap(\.targetName)
            errors += validateTarget(name: target.name, deps: deps)
        }
        return errors
    }

    private static func validateTarget(name: String, deps: [String]) -> [String] {
        if name == "StarveilAppKit" {
            return []
        }
        let allowed: Set<String>
        if let explicit = allowedMatrix[name] {
            allowed = explicit
        } else if name.hasPrefix("Feature") {
            allowed = defaultFeatureAllowed
        } else {
            return ["未知模块未登记依赖白名单: \(name)"]
        }

        return deps.compactMap { dep in
            allowed.contains(dep) ? nil : "禁止依赖方向: \(name) -> \(dep)"
        }
    }

    private static func dumpPackage(at iosRoot: URL) -> Data? {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/swift")
        process.arguments = ["package", "dump-package"]
        process.currentDirectoryURL = iosRoot
        let pipe = Pipe()
        process.standardOutput = pipe
        process.standardError = Pipe()
        guard (try? process.run()) != nil else {
            return nil
        }
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        process.waitUntilExit()
        return process.terminationStatus == 0 ? data : nil
    }
}
