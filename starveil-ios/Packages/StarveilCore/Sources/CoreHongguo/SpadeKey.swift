import Foundation

/// 红果 spade_a -> 16 字节 AES-128 key 派生器。
public enum SpadeKey {
    private static let minBytes = 3
    private static let hexLen = 32
    private static let b64Bytes = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/".utf8)

    public static func derive(_ spadeA: String?) -> [UInt8]? {
        guard let spadeA, !spadeA.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }
        return keyOf(decodeBase64(spadeA))
    }

    private static func keyOf(_ buf: [UInt8]) -> [UInt8]? {
        guard let len = bodyLength(of: buf) else {
            return nil
        }
        let body = scramble(buf, length: len)
        guard let head = hexValue(body[0]) else {
            return nil
        }
        return hexToKey(body: body, length: len - head)
    }

    private static func bodyLength(of buf: [UInt8]) -> Int? {
        guard buf.count >= minBytes else {
            return nil
        }
        let key0 = Int(buf[0] ^ buf[1] ^ buf[2])
        let len = buf.count - key0 + 0x2F
        guard key0 - 0x30 >= 2, (2...(buf.count - 1)).contains(len) else {
            return nil
        }
        return len
    }

    private static func scramble(_ buf: [UInt8], length: Int) -> [UInt8] {
        var body = Array(buf[1..<(1 + length)])
        var w11: UInt8 = 0x55
        var w12: UInt8 = 0xFA
        for idx in body.indices {
            let cur = body[idx]
            let prev = (idx & 1) == 0 ? w12 : w11
            if (idx & 1) == 1 {
                w11 = cur
            } else {
                w12 = cur
            }
            let sum = (0xEB - idx.nonzeroBitCount) + Int(prev ^ cur)
            body[idx] = UInt8(sum & 0xFF)
        }
        return body
    }

    private static func hexValue(_ byte: UInt8) -> Int? {
        if (0x30...0x39).contains(byte) {
            return Int(byte) - 0x30
        }
        if (0x61...0x7A).contains(byte) {
            return Int(byte) - 0x57
        }
        return nil
    }

    private static func hexToKey(body: [UInt8], length: Int) -> [UInt8]? {
        guard length >= 2 else {
            return nil
        }
        let slice = body[1..<length]
        guard slice.count == hexLen, let hex = String(bytes: slice, encoding: .ascii) else {
            return nil
        }
        var key: [UInt8] = []
        key.reserveCapacity(16)
        var index = hex.startIndex
        for _ in 0..<16 {
            let next = hex.index(index, offsetBy: 2)
            guard let byte = UInt8(hex[index..<next], radix: 16) else {
                return nil
            }
            key.append(byte)
            index = next
        }
        return key
    }

    private static func decodeBase64(_ input: String) -> [UInt8] {
        let table = makeBase64Table()
        let bytes = Array(input.utf8)
        var out: [UInt8] = []
        var idx = 0
        while idx + 4 <= bytes.count {
            let vals = decodeGroup(bytes: bytes, at: idx, table: table)
            if vals.count < 4 {
                writeTail(out: &out, vals: vals)
                return out
            }
            writeGroup(out: &out, vals: vals)
            idx += 4
        }
        return out
    }

    private static func makeBase64Table() -> [Int] {
        var table = Array(repeating: -1, count: 128)
        for (index, byte) in b64Bytes.enumerated() {
            table[Int(byte)] = index
        }
        return table
    }

    private static func decodeGroup(bytes: [UInt8], at offset: Int, table: [Int]) -> [Int] {
        var vals: [Int] = []
        vals.reserveCapacity(4)
        for step in 0..<4 {
            let code = Int(bytes[offset + step])
            guard code < 128, table[code] >= 0 else {
                break
            }
            vals.append(table[code])
        }
        return vals
    }

    private static func writeGroup(out: inout [UInt8], vals: [Int]) {
        let combined = (vals[0] << 18) | (vals[1] << 12) | (vals[2] << 6) | vals[3]
        out.append(UInt8((combined >> 16) & 0xFF))
        out.append(UInt8((combined >> 8) & 0xFF))
        out.append(UInt8(combined & 0xFF))
    }

    private static func writeTail(out: inout [UInt8], vals: [Int]) {
        var combined = 0
        for val in vals {
            combined = (combined << 6) | val
        }
        if vals.count == 3 {
            out.append(UInt8((combined >> 10) & 0xFF))
            out.append(UInt8((combined >> 2) & 0xFF))
        } else if vals.count == 2 {
            out.append(UInt8((combined >> 4) & 0xFF))
        }
    }
}
