import Foundation

enum SourceWalker {
    /// 遍历 starveil-ios 下的 .swift 源码文件（排除 .build 与 Tests）。
    static func swiftMainFiles(under iosRoot: URL) -> [URL] {
        guard let enumerator = FileManager.default.enumerator(
            at: iosRoot,
            includingPropertiesForKeys: [.isRegularFileKey],
            options: [.skipsHiddenFiles]
        ) else {
            return []
        }

        var files: [URL] = []
        for case let fileURL as URL in enumerator {
            let path = fileURL.path
            if path.contains("/.build/") || path.contains("/Tests/") {
                continue
            }
            if fileURL.pathExtension == "swift" {
                files.append(fileURL)
            }
        }
        return files.sorted { $0.path < $1.path }
    }

    static func relativePath(of fileURL: URL, from root: URL) -> String {
        let prefix = root.path.hasSuffix("/") ? root.path : root.path + "/"
        if fileURL.path.hasPrefix(prefix) {
            return String(fileURL.path.dropFirst(prefix.count))
        }
        return fileURL.path
    }
}
