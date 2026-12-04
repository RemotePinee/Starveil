import Foundation

enum SecurityBaselineGate {
    private static let allowMarker = "// security-baseline-allow:"
    private static let allowedPermissionKeys: Set<String> = [
        "NSLocalNetworkUsageDescription",
        "NSPhotoLibraryAddUsageDescription"
    ]
    private static let forbiddenLineSnippets: [(snippet: String, reason: String)] = [
        ("http://", "禁止明文 HTTP 字面量"),
        ("allowsAnyHTTPSCertificate", "禁止跳过 HTTPS 证书校验"),
        ("WKScriptMessageHandler", "禁止随意注册 JS 桥接"),
        ("exit(", "禁止主动终止进程")
    ]

    static func verify(iosRoot: URL) -> [String] {
        var errors = verifyInfoPlist(iosRoot: iosRoot)
        for fileURL in SourceWalker.swiftMainFiles(under: iosRoot) where !fileURL.path.contains("/Tools/") {
            let relPath = SourceWalker.relativePath(of: fileURL, from: iosRoot)
            guard let content = try? String(contentsOf: fileURL, encoding: .utf8) else {
                continue
            }
            errors += scanSource(relPath: relPath, content: content)
        }
        return errors
    }

    private static func scanSource(relPath: String, content: String) -> [String] {
        var errors: [String] = []
        let lines = content.components(separatedBy: .newlines)
        for (index, line) in lines.enumerated() {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("//") || line.contains(allowMarker) {
                continue
            }
            for rule in forbiddenLineSnippets where line.contains(rule.snippet) {
                errors.append("\(relPath):\(index + 1) \(rule.reason) [\(rule.snippet)]")
            }
        }
        return errors
    }

    private static func verifyInfoPlist(iosRoot: URL) -> [String] {
        let plistURL = iosRoot.appendingPathComponent("App/Config/Info.plist")
        guard let data = try? Data(contentsOf: plistURL),
              let plist = try? PropertyListSerialization.propertyList(from: data, format: nil) as? [String: Any] else {
            return ["无法读取或解析 App/Config/Info.plist"]
        }

        var errors: [String] = []
        if let ats = plist["NSAppTransportSecurity"] as? [String: Any],
           let arbitrary = ats["NSAllowsArbitraryLoads"] as? Bool,
           arbitrary {
            errors.append("Info.plist 禁止开启 NSAllowsArbitraryLoads")
        }
        for key in plist.keys where key.hasPrefix("NS") && key.hasSuffix("UsageDescription") {
            if !allowedPermissionKeys.contains(key) {
                errors.append("Info.plist 包含未授权权限键: \(key)")
            }
        }
        return errors
    }
}
