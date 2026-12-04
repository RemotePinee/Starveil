import Foundation

private struct ExemptionList: Decodable {
    let exemptions: [ExemptionEntry]
}

private struct ExemptionEntry: Decodable {
    let path: String
    let maxLines: Int
    let reviewBy: String
}

enum FileLengthGate {
    private static let hardLimit = 450

    static func verify(repoRoot: URL, iosRoot: URL) -> [String] {
        let exemptions = loadExemptions(repoRoot: repoRoot)
        let today = todayIsoDate()
        var errors = verifyExemptionMetadata(exemptions: exemptions, today: today)

        for fileURL in SourceWalker.swiftMainFiles(under: iosRoot) {
            let relPath = SourceWalker.relativePath(of: fileURL, from: repoRoot)
            guard let content = try? String(contentsOf: fileURL, encoding: .utf8) else {
                errors.append("无法读取文件: \(relPath)")
                continue
            }
            let lineCount = content.split(separator: "\n", omittingEmptySubsequences: false).count
            errors += evaluateFile(relPath: relPath, lineCount: lineCount, exemption: exemptions[relPath])
        }
        return errors
    }

    private static func loadExemptions(repoRoot: URL) -> [String: ExemptionEntry] {
        let fileURL = repoRoot.appendingPathComponent("config/file-size-exemptions.json")
        guard let data = try? Data(contentsOf: fileURL),
              let decoded = try? JSONDecoder().decode(ExemptionList.self, from: data) else {
            return [:]
        }
        var map: [String: ExemptionEntry] = [:]
        for entry in decoded.exemptions where entry.path.hasPrefix("starveil-ios/") {
            map[entry.path] = entry
        }
        return map
    }

    private static func verifyExemptionMetadata(
        exemptions: [String: ExemptionEntry],
        today: String
    ) -> [String] {
        var errors: [String] = []
        for entry in exemptions.values where entry.reviewBy < today {
            errors.append("文件行数豁免已过期(\(entry.reviewBy)): \(entry.path)")
        }
        return errors
    }

    private static func evaluateFile(
        relPath: String,
        lineCount: Int,
        exemption: ExemptionEntry?
    ) -> [String] {
        if let exemption {
            if lineCount <= hardLimit {
                return ["失效豁免必须删除(\(lineCount) <= \(hardLimit)): \(relPath)"]
            }
            if lineCount > exemption.maxLines {
                return ["超出豁免上限(\(lineCount) > \(exemption.maxLines)): \(relPath)"]
            }
            return []
        }
        if lineCount > hardLimit {
            return ["文件行数超过 \(hardLimit)(\(lineCount) 行)，请拆分或登记豁免: \(relPath)"]
        }
        return []
    }

    private static func todayIsoDate() -> String {
        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy-MM-dd"
        formatter.locale = Locale(identifier: "en_US_POSIX")
        return formatter.string(from: Date())
    }
}
