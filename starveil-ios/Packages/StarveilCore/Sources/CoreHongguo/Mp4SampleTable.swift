import Foundation

/// MP4 sample 文件偏移与对应 CENC IV 索引表条目。
public struct Mp4SampleEntry: Sendable, Equatable {
    public let fileOffset: UInt64
    public let size: UInt32
    public let iv: [UInt8]

    public var endOffset: UInt64 {
        fileOffset + UInt64(size)
    }

    public init(fileOffset: UInt64, size: UInt32, iv: [UInt8]) {
        self.fileOffset = fileOffset
        self.size = size
        self.iv = iv
    }
}

/// MP4 sample 索引表：从 moov 的 stbl（senc/stsz/stco/stsc）解析，用于本地回环代理按 Range 定位加密字节。
public struct Mp4SampleTable: Sendable, Equatable {
    public let entries: [Mp4SampleEntry]

    public init(entries: [Mp4SampleEntry]) {
        self.entries = entries
    }

    /// 查找与 `[rangeStart, rangeEnd)` 有交集的 sample 列表（二分定位起点）。
    public func overlappingSamples(rangeStart: UInt64, rangeEnd: UInt64) -> [Mp4SampleEntry] {
        guard rangeEnd > rangeStart, !entries.isEmpty else {
            return []
        }
        var low = 0
        var high = entries.count - 1
        while low < high {
            let mid = (low + high) / 2
            if entries[mid].endOffset <= rangeStart {
                low = mid + 1
            } else {
                high = mid
            }
        }
        var result: [Mp4SampleEntry] = []
        for idx in low..<entries.count {
            let sample = entries[idx]
            if sample.fileOffset >= rangeEnd {
                break
            }
            if sample.endOffset > rangeStart {
                result.append(sample)
            }
        }
        return result
    }

    /// 从包含完整 `moov` 的 MP4 头部字节解析 sample 索引表（1:1 对齐安卓 `Mp4SampleTable.parse`）。
    public static func parse(_ bytes: [UInt8]) -> Mp4SampleTable? {
        guard let moov = Mp4BoxParser.findBox(bytes, start: 0, end: bytes.count, type: "moov") else {
            return nil
        }
        var entries: [Mp4SampleEntry] = []
        for trak in Mp4BoxParser.findBoxes(bytes, start: moov.start, end: moov.end, type: "trak") {
            Mp4BoxParser.collectTrack(bytes, start: trak.start, end: trak.end, out: &entries)
        }
        guard !entries.isEmpty else { return nil }
        entries.sort { $0.fileOffset < $1.fileOffset }
        return Mp4SampleTable(entries: entries)
    }

    /// 原地剥离 `moov` 中的 CENC 加密标记盒（等长原地覆写 FourCC，零偏移变动）：
    /// - `encv`/`enca` 改回 `sinf -> frma` 里的真实编码（如 `hvc1` / `avc1` / `mp4a`）；
    /// - `sinf` / `senc` / `saio` / `saiz` / `pssh` 改为 `free` 占位盒；
    /// 让 Apple `AVPlayer` 将已解密的流识别为标准明文 HEVC/H.264 + AAC MP4 并正常送解码器出画。
    public static func stripEncryptionBoxes(in bytes: inout [UInt8]) {
        guard let moov = Mp4BoxParser.findBox(bytes, start: 0, end: bytes.count, type: "moov") else {
            return
        }
        Mp4BoxParser.neutralizeBoxes(in: &bytes, start: moov.start, end: moov.end, types: ["pssh"])
        for trak in Mp4BoxParser.findBoxes(bytes, start: moov.start, end: moov.end, type: "trak") {
            Mp4BoxParser.stripTrackEncryption(in: &bytes, start: trak.start, end: trak.end)
        }
    }
}

private enum Mp4BoxParser {
    struct Box {
        let start: Int
        let end: Int
    }

    struct Header {
        let type: String
        let bodyStart: Int
        let bodyEnd: Int
        let total: Int
    }

    static func collectTrack(_ b: [UInt8], start: Int, end: Int, out: inout [Mp4SampleEntry]) {
        guard let mdia = findBox(b, start: start, end: end, type: "mdia"),
              let minf = findBox(b, start: mdia.start, end: mdia.end, type: "minf"),
              let stbl = findBox(b, start: minf.start, end: minf.end, type: "stbl"),
              let senc = findBox(b, start: stbl.start, end: stbl.end, type: "senc"),
              let stsz = findBox(b, start: stbl.start, end: stbl.end, type: "stsz"),
              let stsc = findBox(b, start: stbl.start, end: stbl.end, type: "stsc") else {
            return
        }
        let chunkOffsets: [UInt64]
        if let stco = findBox(b, start: stbl.start, end: stbl.end, type: "stco") {
            chunkOffsets = readChunkOffsets32(b, box: stco)
        } else if let co64 = findBox(b, start: stbl.start, end: stbl.end, type: "co64") {
            chunkOffsets = readChunkOffsets64(b, box: co64)
        } else {
            return
        }
        let sizes = readSizes(b, box: stsz)
        let perChunk = readSamplesPerChunk(b, box: stsc, chunkCount: chunkOffsets.count)
        let ivs = readIvs(b, box: senc)
        expandSamples(sizes: sizes, chunkOffsets: chunkOffsets, perChunk: perChunk, ivs: ivs, out: &out)
    }

    static func findBox(_ b: [UInt8], start: Int, end: Int, type: String) -> Box? {
        findBoxes(b, start: start, end: end, type: type).first
    }

    static func findBoxes(_ b: [UInt8], start: Int, end: Int, type: String) -> [Box] {
        var result: [Box] = []
        var offset = start
        while offset + 8 <= end {
            guard let header = readHeader(b, at: offset, end: end) else { break }
            if header.type == type {
                result.append(Box(start: header.bodyStart, end: header.bodyEnd))
            }
            offset += header.total
        }
        return result
    }

    static func readHeader(_ b: [UInt8], at offset: Int, end: Int) -> Header? {
        guard offset + 8 <= end,
              let type = String(bytes: b[(offset + 4)..<(offset + 8)], encoding: .isoLatin1) else {
            return nil
        }
        let raw = u32(b, at: offset)
        let isLarge = raw == 1
        if isLarge && offset + 16 > end { return nil }
        let declared64 = isLarge ? u64(b, at: offset + 8) : UInt64(raw)
        let remaining = UInt64(max(0, end - offset))
        guard declared64 <= remaining else { return nil }
        let total = raw == 0 ? (end - offset) : Int(declared64)
        let headerLen = isLarge ? 16 : 8
        guard total >= headerLen, offset + total <= end else { return nil }
        return Header(type: type, bodyStart: offset + headerLen, bodyEnd: offset + total, total: total)
    }

    static func readSizes(_ b: [UInt8], box: Box) -> [UInt32] {
        guard box.start + 12 <= box.end else { return [] }
        let fixed = u32(b, at: box.start + 4)
        let rawCount = Int(u32(b, at: box.start + 8))
        guard rawCount > 0 else { return [] }
        if fixed != 0 {
            let safeCount = min(rawCount, 1_000_000)
            return Array(repeating: fixed, count: safeCount)
        }
        let maxEntries = max(0, (box.end - box.start - 12) / 4)
        let count = min(rawCount, maxEntries)
        var out: [UInt32] = []
        out.reserveCapacity(count)
        for idx in 0..<count {
            let at = box.start + 12 + idx * 4
            out.append(u32(b, at: at))
        }
        return out
    }

    static func readChunkOffsets32(_ b: [UInt8], box: Box) -> [UInt64] {
        guard box.start + 8 <= box.end else { return [] }
        let count = min(Int(u32(b, at: box.start + 4)), max(0, (box.end - box.start - 8) / 4))
        var out: [UInt64] = []
        out.reserveCapacity(count)
        for idx in 0..<count {
            let at = box.start + 8 + idx * 4
            out.append(UInt64(u32(b, at: at)))
        }
        return out
    }

    static func readChunkOffsets64(_ b: [UInt8], box: Box) -> [UInt64] {
        guard box.start + 8 <= box.end else { return [] }
        let count = min(Int(u32(b, at: box.start + 4)), max(0, (box.end - box.start - 8) / 8))
        var out: [UInt64] = []
        out.reserveCapacity(count)
        for idx in 0..<count {
            let at = box.start + 8 + idx * 8
            out.append(u64(b, at: at))
        }
        return out
    }

    static func readSamplesPerChunk(_ b: [UInt8], box: Box, chunkCount: Int) -> [Int] {
        var out = Array(repeating: 1, count: chunkCount)
        guard box.start + 8 <= box.end else { return out }
        let count = min(Int(u32(b, at: box.start + 4)), max(0, (box.end - box.start - 8) / 12))
        guard count > 0 else { return out }
        var rows: [(firstChunk: Int, perChunk: Int)] = []
        rows.reserveCapacity(count)
        for idx in 0..<count {
            let base = box.start + 8 + idx * 12
            rows.append((Int(u32(b, at: base)), Int(u32(b, at: base + 4))))
        }
        for idx in rows.indices {
            let nextChunk = (idx + 1 < rows.count) ? rows[idx + 1].firstChunk : (chunkCount + 1)
            let lower = max(0, rows[idx].firstChunk - 1)
            let upper = min(chunkCount, nextChunk - 1)
            if lower < upper {
                for ci in lower..<upper {
                    out[ci] = rows[idx].perChunk
                }
            }
        }
        return out
    }

    static func readIvs(_ b: [UInt8], box: Box) -> [[UInt8]] {
        guard box.start + 8 <= box.end else { return [] }
        let count = min(Int(u32(b, at: box.start + 4)), max(0, (box.end - box.start - 8) / 8))
        var out: [[UInt8]] = []
        out.reserveCapacity(count)
        for idx in 0..<count {
            let at = box.start + 8 + idx * 8
            out.append(Array(b[at..<(at + 8)]))
        }
        return out
    }

    static func expandSamples(
        sizes: [UInt32],
        chunkOffsets: [UInt64],
        perChunk: [Int],
        ivs: [[UInt8]],
        out: inout [Mp4SampleEntry]
    ) {
        var sampleIdx = 0
        for ci in chunkOffsets.indices {
            var off = chunkOffsets[ci]
            var taken = 0
            while taken < perChunk[ci] && sampleIdx < sizes.count {
                if sampleIdx < ivs.count {
                    out.append(Mp4SampleEntry(fileOffset: off, size: sizes[sampleIdx], iv: ivs[sampleIdx]))
                }
                off += UInt64(sizes[sampleIdx])
                sampleIdx += 1
                taken += 1
            }
        }
    }

    static func u32(_ b: [UInt8], at offset: Int) -> UInt32 {
        (UInt32(b[offset]) << 24)
            | (UInt32(b[offset + 1]) << 16)
            | (UInt32(b[offset + 2]) << 8)
            | UInt32(b[offset + 3])
    }

    static func u64(_ b: [UInt8], at offset: Int) -> UInt64 {
        (UInt64(u32(b, at: offset)) << 32) | UInt64(u32(b, at: offset + 4))
    }
}

private extension Mp4BoxParser {
    static func stripTrackEncryption(in b: inout [UInt8], start: Int, end: Int) {
        guard let mdia = findBox(b, start: start, end: end, type: "mdia"),
              let minf = findBox(b, start: mdia.start, end: mdia.end, type: "minf"),
              let stbl = findBox(b, start: minf.start, end: minf.end, type: "stbl") else {
            return
        }
        if let stsd = findBox(b, start: stbl.start, end: stbl.end, type: "stsd"), stsd.start + 8 <= stsd.end {
            patchSampleEntries(in: &b, start: stsd.start + 8, end: stsd.end)
        }
        neutralizeBoxes(in: &b, start: stbl.start, end: stbl.end, types: ["senc", "saio", "saiz"])
    }

    static func patchSampleEntries(in b: inout [UInt8], start: Int, end: Int) {
        var offset = start
        while offset + 8 <= end {
            guard let header = readHeader(b, at: offset, end: end) else { break }
            let childStart: Int?
            if header.type == "encv" {
                childStart = header.bodyStart + 78
            } else if header.type == "enca" {
                childStart = header.bodyStart + 28
            } else {
                childStart = nil
            }
            if let childStart, childStart < header.bodyEnd {
                patchEncryptedEntry(in: &b, entryOffset: offset, childStart: childStart, childEnd: header.bodyEnd)
            }
            offset += header.total
        }
    }

    static func patchEncryptedEntry(in b: inout [UInt8], entryOffset: Int, childStart: Int, childEnd: Int) {
        var offset = childStart
        while offset + 8 <= childEnd {
            guard let header = readHeader(b, at: offset, end: childEnd) else { break }
            if header.type == "sinf" {
                if let frma = findBox(b, start: header.bodyStart, end: header.bodyEnd, type: "frma"),
                   frma.start + 4 <= frma.end {
                    for idx in 0..<4 {
                        b[entryOffset + 4 + idx] = b[frma.start + idx]
                    }
                }
                writeFourCC("free", into: &b, at: offset + 4)
            }
            offset += header.total
        }
    }

    static func neutralizeBoxes(in b: inout [UInt8], start: Int, end: Int, types: Set<String>) {
        var offset = start
        while offset + 8 <= end {
            guard let header = readHeader(b, at: offset, end: end) else { break }
            if types.contains(header.type) {
                writeFourCC("free", into: &b, at: offset + 4)
            }
            offset += header.total
        }
    }

    static func writeFourCC(_ code: String, into b: inout [UInt8], at offset: Int) {
        let ascii = Array(code.utf8)
        guard ascii.count == 4, offset + 4 <= b.count else { return }
        for idx in 0..<4 {
            b[offset + idx] = ascii[idx]
        }
    }
}
