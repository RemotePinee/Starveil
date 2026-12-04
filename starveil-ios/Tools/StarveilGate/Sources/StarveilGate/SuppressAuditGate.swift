import Foundation

enum SuppressAuditGate {
    static func verify(iosRoot: URL) -> [String] {
        var errors: [String] = []
        for fileURL in SourceWalker.swiftMainFiles(under: iosRoot) where !fileURL.path.contains("/Tools/") {
            let relPath = SourceWalker.relativePath(of: fileURL, from: iosRoot)
            guard let content = try? String(contentsOf: fileURL, encoding: .utf8) else {
                continue
            }
            errors += scanSuppressions(relPath: relPath, content: content)
        }
        return errors
    }

    private static func scanSuppressions(relPath: String, content: String) -> [String] {
        let lines = content.components(separatedBy: .newlines)
        var errors: [String] = []
        for (index, line) in lines.enumerated() {
            if let range = line.range(of: "// security-baseline-allow:") {
                let reason = line[range.upperBound...].trimmingCharacters(in: .whitespaces)
                if reason.isEmpty {
                    errors.append("\(relPath):\(index + 1) security-baseline-allow 必须写明理由")
                }
            }
            if line.contains("swiftlint:disable") && !line.contains("//") {
                errors.append("\(relPath):\(index + 1) swiftlint:disable 必须附带 // 说明理由")
            }
        }
        return errors
    }
}
