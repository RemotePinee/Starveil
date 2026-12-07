import CoreCommon
import Foundation

private struct SnapshotEnvelope<Value: Codable>: Codable {
    let version: Int
    let savedAtEpochMs: Int64
    let payload: Value
}

private final class GenerationBox: @unchecked Sendable {
    private let lock = NSLock()
    private var value: UInt64 = 0

    func current() -> UInt64 {
        lock.withLock { value }
    }

    func advance() {
        lock.withLock { value &+= 1 }
    }
}

/// SWR 本地首帧快照存储（带版本号自动失效与 generation 代次防登出脏写）。
public actor SnapshotStore {
    public static let version = 4

    private let directory: URL
    private let generationBox = GenerationBox()

    public init(directory: URL? = nil) {
        if let directory {
            self.directory = directory
        } else {
            let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first
                ?? FileManager.default.temporaryDirectory
            self.directory = caches.appendingPathComponent("starveil_snapshots", isDirectory: true)
        }
    }

    /// 供同进程内存缓存同步校验代次（避免登出后内存缓存穿透）。
    public nonisolated func syncGeneration() -> UInt64 {
        generationBox.current()
    }

    /// 在发起网络请求前记录当前代次；登出后会递增代次。
    public func currentGeneration() -> UInt64 {
        generationBox.current()
    }

    public func read<Value: Codable & Sendable>(key: String, as type: Value.Type) -> Value? {
        let fileURL = fileURL(for: key)
        guard let data = try? Data(contentsOf: fileURL),
              let envelope = try? JSONDecoder().decode(SnapshotEnvelope<Value>.self, from: data),
              envelope.version == Self.version else {
            return nil
        }
        return envelope.payload
    }

    /// 仅在成功分支且代次未过期时写入快照；失败分支禁止调用。
    public func write<Value: Codable & Sendable>(
        key: String,
        value: Value,
        expectedGeneration: UInt64? = nil
    ) {
        if let expectedGeneration, expectedGeneration != generationBox.current() {
            return
        }
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let envelope = SnapshotEnvelope(
            version: Self.version,
            savedAtEpochMs: Int64(Date().timeIntervalSince1970 * 1000),
            payload: value
        )
        guard let data = try? JSONEncoder().encode(envelope) else {
            return
        }
        try? data.write(to: fileURL(for: key), options: .atomic)
    }

    /// 登录/登出时清空全部快照并递增代次，拦截在途请求写回旧用户数据。
    public func clearAll() {
        generationBox.advance()
        try? FileManager.default.removeItem(at: directory)
    }

    private func fileURL(for key: String) -> URL {
        let safeKey = key.map { $0.isLetter || $0.isNumber ? String($0) : "_" }.joined()
        return directory.appendingPathComponent("\(safeKey).json")
    }
}
