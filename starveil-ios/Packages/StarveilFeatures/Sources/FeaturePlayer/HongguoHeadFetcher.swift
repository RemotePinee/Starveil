import CoreHongguo
import Foundation

private struct HongguoMaterialResponse: Decodable {
    let spadeA: String?
    let mainURL: String?

    private enum CodingKeys: String, CodingKey {
        case spadeA = "spade_a"
        case mainURL = "main_url"
    }
}

private struct HeadPartChunk: Sendable {
    let index: Int
    let data: Data
    let totalLength: UInt64?
}

/// 红果材料与头部并行下载器（1:1 对齐安卓 `HongguoHeadFetcher` + `HongguoPlaying` 材料缓存）：
/// - 材料 JSON 64 条 LRU 5 分钟缓存，隐藏 500ms 跨境往返；
/// - 3 路并发 Range 分段拉取 800KB 头部（moov 实测 190KB~782KB），不足兜底 2MB。
enum HongguoHeadFetcher {
    static func resolveMaterial(
        relayURL: String,
        cacheKey: String,
        store: HongguoStreamStore
    ) async -> CachedHongguoMaterial? {
        if let cached = store.freshMaterial(for: cacheKey) {
            return cached
        }
        guard let materialStr = HongguoRelay.materialURL(relayURL),
              let materialURL = URL(string: materialStr) else {
            return nil
        }
        var request = URLRequest(url: materialURL)
        request.timeoutInterval = 15
        guard let (data, resp) = try? await URLSession.shared.data(for: request),
              let http = resp as? HTTPURLResponse,
              (200...299).contains(http.statusCode),
              let material = try? JSONDecoder().decode(HongguoMaterialResponse.self, from: data),
              let key = SpadeKey.derive(material.spadeA),
              let mainStr = material.mainURL,
              let mainURL = URL(string: mainStr) else {
            return nil
        }
        let entry = CachedHongguoMaterial(key: key, mainURL: mainURL, savedAt: Date())
        store.storeMaterial(entry, for: cacheKey)
        return entry
    }

    static func prepareStream(
        relayURL: String,
        cacheKey: String,
        store: HongguoStreamStore
    ) async -> PreparedHongguoStream? {
        guard let material = await resolveMaterial(relayURL: relayURL, cacheKey: cacheKey, store: store) else {
            return nil
        }
        for headSize in [800 * 1024, 2 * 1024 * 1024] {
            if Task.isCancelled { return nil }
            if let fetched = await fetchHeadParallel(mainURL: material.mainURL, size: headSize),
               let table = Mp4SampleTable.parse(fetched.bytes) {
                var patchedHead = fetched.bytes
                Mp4SampleTable.stripEncryptionBoxes(in: &patchedHead)
                return PreparedHongguoStream(
                    mainURL: material.mainURL,
                    key: material.key,
                    table: table,
                    headBytes: patchedHead,
                    totalLength: fetched.totalLength,
                    savedAt: Date()
                )
            }
        }
        return nil
    }

    private static func fetchHeadParallel(mainURL: URL, size: Int) async -> (bytes: [UInt8], totalLength: UInt64)? {
        let parts = 3
        let partSize = (size + parts - 1) / parts
        let results: [HeadPartChunk] = await withTaskGroup(of: HeadPartChunk?.self) { group in
            for idx in 0..<parts {
                let start = idx * partSize
                let end = min(start + partSize, size) - 1
                group.addTask {
                    await fetchRangePart(mainURL: mainURL, index: idx, start: start, end: end)
                }
            }
            var collected: [HeadPartChunk] = []
            for await item in group {
                if let item { collected.append(item) }
            }
            return collected.sorted { $0.index < $1.index }
        }
        guard results.count == parts else { return nil }
        var combined = Data()
        combined.reserveCapacity(size)
        var detectedTotal: UInt64?
        for chunk in results {
            if detectedTotal == nil { detectedTotal = chunk.totalLength }
            if chunk.index < parts - 1, chunk.data.count < partSize { return nil }
            combined.append(chunk.data)
        }
        guard !combined.isEmpty else { return nil }
        return (Array(combined), detectedTotal ?? UInt64(combined.count))
    }

    private static func fetchRangePart(
        mainURL: URL,
        index: Int,
        start: Int,
        end: Int
    ) async -> HeadPartChunk? {
        var req = URLRequest(url: mainURL)
        req.setValue("bytes=\(start)-\(end)", forHTTPHeaderField: "Range")
        req.timeoutInterval = 15
        let expectedSize = max(0, end - start + 1)
        guard let (data, resp) = try? await URLSession.shared.data(for: req),
              let http = resp as? HTTPURLResponse,
              http.statusCode == 206 || (http.statusCode == 200 && index == 0 && data.count <= expectedSize) else {
            return nil
        }
        return HeadPartChunk(index: index, data: data, totalLength: parseTotalLength(from: http))
    }

    private static func parseTotalLength(from response: HTTPURLResponse) -> UInt64? {
        if let contentRange = response.value(forHTTPHeaderField: "Content-Range"),
           let slash = contentRange.lastIndex(of: "/"),
           let total = UInt64(contentRange[contentRange.index(after: slash)...].trimmingCharacters(in: .whitespaces)) {
            return total
        }
        if response.expectedContentLength > 0 {
            return UInt64(response.expectedContentLength)
        }
        return nil
    }
}
