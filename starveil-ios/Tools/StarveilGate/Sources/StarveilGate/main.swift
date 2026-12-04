import Foundation

/// Starveil iOS 工程闸门 CLI：校验文件行数、模块依赖、安全基线、View.body 行数与豁免审计。
enum StarveilGateCLI {
    static func run() -> Int32 {
        let iosRoot = URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
        let repoRoot = iosRoot.deletingLastPathComponent()

        var violations: [String] = []
        violations += FileLengthGate.verify(repoRoot: repoRoot, iosRoot: iosRoot)
        violations += ModuleGraphGate.verify(iosRoot: iosRoot)
        violations += SecurityBaselineGate.verify(iosRoot: iosRoot)
        violations += ViewBodyLengthGate.verify(iosRoot: iosRoot)
        violations += SuppressAuditGate.verify(iosRoot: iosRoot)

        if violations.isEmpty {
            print("[StarveilGate] 全部 5 项结构与安全闸门通过")
            return 0
        }

        for item in violations {
            fputs("[StarveilGate][FAIL] \(item)\n", stderr)
        }
        return 1
    }
}

exit(StarveilGateCLI.run())
