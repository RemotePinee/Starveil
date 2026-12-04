import CoreGraphics
import Foundation
import SwiftUI

private struct LottieTrimRange {
    let start: Double
    let end: Double
    let offset: Double
}

/// Lottie SwiftUI GraphicsContext 绘制引擎。
enum LottieRenderer {
    static func draw(
        composition: LottieComposition,
        frame: Double,
        in context: inout GraphicsContext,
        size: CGSize
    ) {
        let scale = min(size.width / max(composition.w, 1), size.height / max(composition.h, 1))
        let offsetX = (size.width - composition.w * scale) / 2
        let offsetY = (size.height - composition.h * scale) / 2
        var rootContext = context
        rootContext.translateBy(x: offsetX, y: offsetY)
        rootContext.scaleBy(x: scale, y: scale)

        let byId = Dictionary(
            uniqueKeysWithValues: composition.layers.compactMap { layer in
                layer.ind.map { ($0, layer) }
            }
        )
        for layer in composition.layers.reversed() {
            guard layer.ty == 4, frame >= layer.ip, frame <= layer.op else { continue }
            var layerContext = rootContext
            layerContext.opacity *= LottieEvaluator.layerOpacity(layer: layer, byId: byId, frame: frame)
            layerContext.concatenate(LottieEvaluator.worldTransform(layer: layer, byId: byId, frame: frame))
            if let shapes = layer.shapes {
                drawItems(shapes, frame: frame, in: &layerContext)
            }
        }
    }

    private static func drawItems(_ items: [LottieShapeItem], frame: Double, in context: inout GraphicsContext) {
        var paths: [Path] = []
        var trim: LottieTrimRange?
        for item in items where item.hd != true {
            switch item.ty {
            case "gr":
                drawGroup(item, frame: frame, in: &context)
            case "sh":
                if let path = LottieEvaluator.evaluateShape(item.ks, frame: frame) { paths.append(path) }
            case "tm":
                trim = LottieTrimRange(
                    start: LottieEvaluator.evalScalar(item.s, frame: frame, defaultValue: 0) / 100,
                    end: LottieEvaluator.evalScalar(item.e, frame: frame, defaultValue: 100) / 100,
                    offset: LottieEvaluator.evalScalar(item.o, frame: frame, defaultValue: 0) / 360
                )
            case "fl":
                fillPaths(paths, item: item, frame: frame, in: &context)
            case "gf":
                gradientFillPaths(paths, item: item, frame: frame, in: &context)
            case "st":
                strokePaths(paths, trim: trim, item: item, frame: frame, in: &context)
            default:
                break
            }
        }
    }

    private static func drawGroup(_ group: LottieShapeItem, frame: Double, in context: inout GraphicsContext) {
        guard let children = group.it else { return }
        var groupContext = context
        if let trItem = children.first(where: { $0.ty == "tr" }) {
            let ks = LottieTransform(a: trItem.a, p: trItem.p, s: trItem.s, r: trItem.r, o: trItem.o)
            groupContext.opacity *= LottieEvaluator.evalScalar(trItem.o, frame: frame, defaultValue: 100) / 100
            groupContext.concatenate(LottieEvaluator.localTransform(ks, frame: frame))
        }
        drawItems(children, frame: frame, in: &groupContext)
    }

    private static func fillPaths(
        _ paths: [Path],
        item: LottieShapeItem,
        frame: Double,
        in context: inout GraphicsContext
    ) {
        let colorNums = LottieEvaluator.evalArray(item.c, frame: frame)
        let opacity = LottieEvaluator.evalScalar(item.o, frame: frame, defaultValue: 100) / 100
        let color = makeColor(colorNums, alpha: opacity)
        for path in paths {
            context.fill(path, with: .color(color))
        }
    }

    private static func gradientFillPaths(
        _ paths: [Path],
        item: LottieShapeItem,
        frame: Double,
        in context: inout GraphicsContext
    ) {
        guard let grad = item.g else { return }
        let raw = LottieEvaluator.evalArray(grad.k, frame: frame)
        var stops: [Gradient.Stop] = []
        for idx in 0..<max(1, grad.p) {
            let base = idx * 4
            guard base + 3 < raw.count else { break }
            let color = makeColor([raw[base + 1], raw[base + 2], raw[base + 3]], alpha: 1)
            stops.append(Gradient.Stop(color: color, location: raw[base]))
        }
        let startArr = LottieEvaluator.evalArray(item.s, frame: frame)
        let endArr = LottieEvaluator.evalArray(item.e, frame: frame)
        let start = CGPoint(x: startArr.first ?? 0, y: startArr.dropFirst().first ?? 0)
        let end = CGPoint(x: endArr.first ?? 0, y: endArr.dropFirst().first ?? 0)
        var gradContext = context
        gradContext.opacity *= LottieEvaluator.evalScalar(item.o, frame: frame, defaultValue: 100) / 100
        let shading: GraphicsContext.Shading = item.t == 2
            ? .radialGradient(
                Gradient(stops: stops),
                center: start,
                startRadius: 0,
                endRadius: hypot(end.x - start.x, end.y - start.y)
            )
            : .linearGradient(Gradient(stops: stops), startPoint: start, endPoint: end)
        for path in paths {
            gradContext.fill(path, with: shading)
        }
    }

    private static func strokePaths(
        _ paths: [Path],
        trim: LottieTrimRange?,
        item: LottieShapeItem,
        frame: Double,
        in context: inout GraphicsContext
    ) {
        let colorNums = LottieEvaluator.evalArray(item.c, frame: frame)
        let opacity = LottieEvaluator.evalScalar(item.o, frame: frame, defaultValue: 100) / 100
        let width = LottieEvaluator.evalScalar(item.w, frame: frame, defaultValue: 1)
        let cap: CGLineCap = item.lc == 2 ? .round : (item.lc == 3 ? .square : .butt)
        let join: CGLineJoin = item.lj == 2 ? .round : (item.lj == 3 ? .bevel : .miter)
        let style = StrokeStyle(lineWidth: width, lineCap: cap, lineJoin: join)
        let color = makeColor(colorNums, alpha: opacity)

        for path in paths {
            let rendered = trim.map { trimmedPath(path, range: $0) } ?? path
            context.stroke(rendered, with: .color(color), style: style)
        }
    }

    private static func trimmedPath(_ path: Path, range: LottieTrimRange) -> Path {
        let lo = min(range.start, range.end)
        let hi = max(range.start, range.end)
        if hi - lo >= 0.999 { return path }
        if hi - lo <= 0.001 { return Path() }
        let s = (lo + range.offset).truncatingRemainder(dividingBy: 1)
        let e = (hi + range.offset).truncatingRemainder(dividingBy: 1)
        let normS = s < 0 ? s + 1 : s
        let normE = e < 0 ? e + 1 : e
        if normS <= normE {
            return path.trimmedPath(from: normS, to: normE)
        }
        var combined = path.trimmedPath(from: normS, to: 1)
        combined.addPath(path.trimmedPath(from: 0, to: normE))
        return combined
    }

    private static func makeColor(_ rgb: [Double], alpha: Double) -> Color {
        let r = rgb.first ?? 1
        let g = rgb.dropFirst().first ?? 1
        let b = rgb.dropFirst(2).first ?? 1
        let maxC = max(r, g, b)
        let norm = maxC > 1 ? 255.0 : 1.0
        return Color(cgColor: CGColor(srgbRed: r / norm, green: g / norm, blue: b / norm, alpha: alpha))
    }
}
