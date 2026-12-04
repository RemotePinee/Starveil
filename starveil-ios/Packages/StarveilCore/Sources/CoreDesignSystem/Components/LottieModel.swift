import Foundation

/// Lottie 矢量 JSON 数据模型（覆盖 shape/null 图层、路径、填充、渐变填充、描边与修剪路径）。
struct LottieComposition: Decodable, Sendable {
    let w: Double
    let h: Double
    let fr: Double
    let ip: Double
    let op: Double
    let layers: [LottieLayer]
}

struct LottieLayer: Decodable, Sendable {
    let ind: Int?
    let ty: Int
    let parent: Int?
    let ip: Double
    let op: Double
    let ks: LottieTransform?
    let shapes: [LottieShapeItem]?
}

struct LottieTransform: Decodable, Sendable {
    let a: LottieProperty?
    let p: LottieProperty?
    let s: LottieProperty?
    let r: LottieProperty?
    let o: LottieProperty?
}

struct LottieShapeItem: Decodable, Sendable {
    let ty: String
    let hd: Bool?
    let it: [LottieShapeItem]?
    let ks: LottieShapeProperty?
    let c: LottieProperty?
    let o: LottieProperty?
    let w: LottieProperty?
    let lc: Int?
    let lj: Int?
    let t: Int?
    let s: LottieProperty?
    let e: LottieProperty?
    let g: LottieGradient?
    let a: LottieProperty?
    let p: LottieProperty?
    let r: LottieProperty?
}

struct LottieGradient: Decodable, Sendable {
    let p: Int
    let k: LottieProperty
}

struct LottieProperty: Decodable, Sendable {
    let a: Int?
    let k: LottieValue?

    private enum CodingKeys: String, CodingKey {
        case a, k
    }

    init(from decoder: Decoder) throws {
        if let container = try? decoder.container(keyedBy: CodingKeys.self) {
            self.a = try container.decodeIfPresent(Int.self, forKey: .a)
            self.k = try container.decodeIfPresent(LottieValue.self, forKey: .k)
        } else if let single = try? decoder.singleValueContainer(),
                  let num = try? single.decode(Double.self) {
            self.a = 0
            self.k = .number(num)
        } else {
            self.a = nil
            self.k = nil
        }
    }
}

enum LottieValue: Decodable, Sendable {
    case number(Double)
    case numbers([Double])
    case keyframes([LottieKeyframe])

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if let num = try? container.decode(Double.self) {
            self = .number(num)
        } else if let nums = try? container.decode([Double].self) {
            self = .numbers(nums)
        } else if let frames = try? container.decode([LottieKeyframe].self) {
            self = .keyframes(frames)
        } else {
            self = .numbers([])
        }
    }
}

struct LottieKeyframe: Decodable, Sendable {
    let t: Double
    let s: [Double]?
    let e: [Double]?
    let h: Int?
    let o: LottieEasing?
    let i: LottieEasing?
}

struct LottieEasing: Decodable, Sendable {
    let x: [Double]
    let y: [Double]

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        x = Self.decodeAxis(container: container, key: .x)
        y = Self.decodeAxis(container: container, key: .y)
    }

    private enum CodingKeys: String, CodingKey {
        case x, y
    }

    private static func decodeAxis(
        container: KeyedDecodingContainer<CodingKeys>,
        key: CodingKeys
    ) -> [Double] {
        if let arr = try? container.decode([Double].self, forKey: key) { return arr }
        if let single = try? container.decode(Double.self, forKey: key) { return [single] }
        return [0]
    }
}

struct LottieShapeProperty: Decodable, Sendable {
    let a: Int?
    let k: LottieBezierValue?
}

enum LottieBezierValue: Decodable, Sendable {
    case single(LottieBezierPath)
    case keyframes([LottieBezierKeyframe])

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if let path = try? container.decode(LottieBezierPath.self) {
            self = .single(path)
        } else if let frames = try? container.decode([LottieBezierKeyframe].self) {
            self = .keyframes(frames)
        } else {
            self = .keyframes([])
        }
    }
}

struct LottieBezierKeyframe: Decodable, Sendable {
    let t: Double
    let s: [LottieBezierPath]?
    let e: [LottieBezierPath]?
    let h: Int?
    let o: LottieEasing?
    let i: LottieEasing?
}

struct LottieBezierPath: Decodable, Sendable {
    let c: Bool?
    let v: [[Double]]
    let i: [[Double]]
    let o: [[Double]]
}
