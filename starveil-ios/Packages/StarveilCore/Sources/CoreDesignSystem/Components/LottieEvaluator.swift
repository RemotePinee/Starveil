import CoreGraphics
import Foundation
import SwiftUI

/// Lottie 关键帧插值与路径求值器。
enum LottieEvaluator {
    static func worldTransform(
        layer: LottieLayer,
        byId: [Int: LottieLayer],
        frame: Double
    ) -> CGAffineTransform {
        var result = localTransform(layer.ks, frame: frame)
        var parentId = layer.parent
        var guardDepth = 0
        while let pid = parentId, let parent = byId[pid], guardDepth < 16 {
            result = result.concatenating(localTransform(parent.ks, frame: frame))
            parentId = parent.parent
            guardDepth += 1
        }
        return result
    }

    static func layerOpacity(layer: LottieLayer, byId: [Int: LottieLayer], frame: Double) -> Double {
        var opacity = evalScalar(layer.ks?.o, frame: frame, defaultValue: 100) / 100
        var parentId = layer.parent
        var guardDepth = 0
        while let pid = parentId, let parent = byId[pid], guardDepth < 16 {
            opacity *= evalScalar(parent.ks?.o, frame: frame, defaultValue: 100) / 100
            parentId = parent.parent
            guardDepth += 1
        }
        return opacity
    }

    static func localTransform(_ ks: LottieTransform?, frame: Double) -> CGAffineTransform {
        guard let ks else { return .identity }
        let pos = evalArray(ks.p, frame: frame)
        let anchor = evalArray(ks.a, frame: frame)
        let scale = evalArray(ks.s, frame: frame)
        let rot = evalScalar(ks.r, frame: frame, defaultValue: 0) * .pi / 180
        let sx = (scale.first ?? 100) / 100
        let sy = (scale.dropFirst().first ?? 100) / 100
        let px = pos.first ?? 0
        let py = pos.dropFirst().first ?? 0
        let ax = anchor.first ?? 0
        let ay = anchor.dropFirst().first ?? 0

        return CGAffineTransform(translationX: px, y: py)
            .rotated(by: rot)
            .scaledBy(x: sx, y: sy)
            .translatedBy(x: -ax, y: -ay)
    }

    static func evaluateShape(_ prop: LottieShapeProperty?, frame: Double) -> Path? {
        guard let prop, let val = prop.k else { return nil }
        switch val {
        case let .single(bezier):
            return buildPath(bezier)
        case let .keyframes(frames):
            guard !frames.isEmpty else { return nil }
            if frame <= frames[0].t, let first = frames[0].s?.first { return buildPath(first) }
            if let last = frames.last, frame >= last.t, let endPath = (last.s?.first ?? last.e?.first) {
                return buildPath(endPath)
            }
            return interpolateBezier(frames: frames, frame: frame)
        }
    }

    static func evalScalar(_ prop: LottieProperty?, frame: Double, defaultValue: Double) -> Double {
        evalArray(prop, frame: frame).first ?? defaultValue
    }

    static func evalArray(_ prop: LottieProperty?, frame: Double) -> [Double] {
        guard let val = prop?.k else { return [] }
        switch val {
        case let .number(num):
            return [num]
        case let .numbers(nums):
            return nums
        case let .keyframes(frames):
            guard !frames.isEmpty else { return [] }
            if frame <= frames[0].t { return frames[0].s ?? [] }
            if let last = frames.last, frame >= last.t { return last.s ?? last.e ?? [] }
            for idx in 0..<(frames.count - 1) {
                let cur = frames[idx]
                let next = frames[idx + 1]
                if frame >= cur.t && frame <= next.t {
                    let s = cur.s ?? []
                    if cur.h == 1 { return s }
                    let e = cur.e ?? next.s ?? s
                    let t = easedProgress(frame: frame, t0: cur.t, t1: next.t, o: cur.o, i: cur.i)
                    return lerpVec(s, e, t: t)
                }
            }
            return frames.last?.s ?? []
        }
    }

    private static func interpolateBezier(frames: [LottieBezierKeyframe], frame: Double) -> Path? {
        for idx in 0..<(frames.count - 1) {
            let cur = frames[idx]
            let next = frames[idx + 1]
            if frame >= cur.t && frame <= next.t {
                guard let start = cur.s?.first else { return nil }
                if cur.h == 1 { return buildPath(start) }
                let end = cur.e?.first ?? next.s?.first ?? start
                let progress = easedProgress(frame: frame, t0: cur.t, t1: next.t, o: cur.o, i: cur.i)
                return buildPath(lerpBezier(start, end, t: progress))
            }
        }
        return frames.last?.s?.first.map(buildPath)
    }

    private static func lerpBezier(_ a: LottieBezierPath, _ b: LottieBezierPath, t: Double) -> LottieBezierPath {
        let count = min(a.v.count, b.v.count)
        let v = (0..<count).map { lerpVec(a.v[$0], b.v[$0], t: t) }
        let i = (0..<count).map { lerpVec(a.i[$0], b.i[$0], t: t) }
        let o = (0..<count).map { lerpVec(a.o[$0], b.o[$0], t: t) }
        return LottieBezierPath(c: a.c ?? b.c, v: v, i: i, o: o)
    }

    private static func buildPath(_ bezier: LottieBezierPath) -> Path {
        var path = Path()
        guard let first = bezier.v.first, first.count >= 2 else { return path }
        path.move(to: CGPoint(x: first[0], y: first[1]))
        let count = bezier.v.count
        for idx in 1..<count {
            addCurve(to: &path, bezier: bezier, prev: idx - 1, next: idx)
        }
        if bezier.c == true && count > 1 {
            addCurve(to: &path, bezier: bezier, prev: count - 1, next: 0)
            path.closeSubpath()
        }
        return path
    }

    private static func addCurve(to path: inout Path, bezier: LottieBezierPath, prev: Int, next: Int) {
        let p0 = bezier.v[prev]
        let p1 = bezier.v[next]
        let o0 = bezier.o[prev]
        let i1 = bezier.i[next]
        let end = CGPoint(x: p1[0], y: p1[1])
        let c1 = CGPoint(x: p0[0] + o0[0], y: p0[1] + o0[1])
        let c2 = CGPoint(x: p1[0] + i1[0], y: p1[1] + i1[1])
        path.addCurve(to: end, control1: c1, control2: c2)
    }

    private static func lerpVec(_ a: [Double], _ b: [Double], t: Double) -> [Double] {
        let count = min(a.count, b.count)
        return (0..<count).map { a[$0] + (b[$0] - a[$0]) * t }
    }

    private static func easedProgress(
        frame: Double,
        t0: Double,
        t1: Double,
        o: LottieEasing?,
        i: LottieEasing?
    ) -> Double {
        let raw = max(0, min(1, (frame - t0) / max(t1 - t0, 0.0001)))
        guard let ox = o?.x.first, let oy = o?.y.first,
              let ix = i?.x.first, let iy = i?.y.first else {
            return raw
        }
        return solveCubicBezier(x: raw, x1: ox, y1: oy, x2: ix, y2: iy)
    }

    private static func solveCubicBezier(x: Double, x1: Double, y1: Double, x2: Double, y2: Double) -> Double {
        var lo = 0.0
        var hi = 1.0
        var t = x
        for _ in 0..<8 {
            let err = cubic(t, x1, x2) - x
            if abs(err) < 1e-6 { break }
            if err < 0 { lo = t } else { hi = t }
            let slope = cubicDeriv(t, x1, x2)
            let newton = abs(slope) > 1e-5 ? t - err / slope : -1
            t = (newton > lo && newton < hi) ? newton : (lo + hi) * 0.5
        }
        return cubic(t, y1, y2)
    }

    private static func cubic(_ t: Double, _ p1: Double, _ p2: Double) -> Double {
        let mt = 1 - t
        return 3 * mt * mt * t * p1 + 3 * mt * t * t * p2 + t * t * t
    }

    private static func cubicDeriv(_ t: Double, _ p1: Double, _ p2: Double) -> Double {
        let mt = 1 - t
        return 3 * mt * mt * p1 + 6 * mt * t * (p2 - p1) + 3 * t * t * (1 - p2)
    }
}
