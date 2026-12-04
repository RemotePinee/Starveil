import Foundation

enum ViewBodyLengthGate {
    private static let maxBodyLines = 80

    static func verify(iosRoot: URL) -> [String] {
        var errors: [String] = []
        for fileURL in SourceWalker.swiftMainFiles(under: iosRoot) where !fileURL.path.contains("/Tools/") {
            let relPath = SourceWalker.relativePath(of: fileURL, from: iosRoot)
            guard let content = try? String(contentsOf: fileURL, encoding: .utf8) else {
                continue
            }
            errors += checkViewBodies(relPath: relPath, content: content)
        }
        return errors
    }

    private static func checkViewBodies(relPath: String, content: String) -> [String] {
        let lines = content.components(separatedBy: .newlines)
        var errors: [String] = []
        var index = 0
        while index < lines.count {
            let line = lines[index]
            if line.contains("var body: some View") && line.contains("{") {
                let endLine = findClosingBrace(lines: lines, start: index)
                let length = endLine - index + 1
                if length > maxBodyLines {
                    errors.append("\(relPath):\(index + 1) View.body 超过 \(maxBodyLines) 行(\(length) 行)")
                }
                index = max(index + 1, endLine + 1)
            } else {
                index += 1
            }
        }
        return errors
    }

    private static func findClosingBrace(lines: [String], start: Int) -> Int {
        var depth = 0
        for idx in start..<lines.count {
            for char in lines[idx] {
                if char == "{" { depth += 1 }
                if char == "}" { depth -= 1 }
            }
            if depth <= 0 {
                return idx
            }
        }
        return lines.count - 1
    }
}
