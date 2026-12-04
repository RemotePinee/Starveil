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

/// MP4 sample 索引表：用于本地回环代理按 Range 定位落入加密区间的字节。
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
}
