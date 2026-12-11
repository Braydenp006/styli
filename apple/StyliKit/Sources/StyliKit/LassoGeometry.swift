import Foundation

/// The map x' = a*x + c*y + e, y' = b*x + d*y + f, as in the ink format's Transformed event.
public struct Affine: Equatable, Hashable {
    public var a: Double
    public var b: Double
    public var c: Double
    public var d: Double
    public var e: Double
    public var f: Double

    public init(_ a: Double = 1.0, _ b: Double = 0.0, _ c: Double = 0.0, _ d: Double = 1.0, _ e: Double = 0.0, _ f: Double = 0.0) {
        self.a = a; self.b = b; self.c = c; self.d = d; self.e = e; self.f = f
    }

    /// Kotlin's named-argument form, Affine(e = dx, f = dy).
    public init(a: Double = 1.0, b: Double = 0.0, c: Double = 0.0, d: Double = 1.0, e: Double = 0.0, f: Double = 0.0) {
        self.init(a, b, c, d, e, f)
    }

    public var isIdentity: Bool { self == Affine.IDENTITY }

    public func x(_ px: Float, _ py: Float) -> Float { Float(a * Double(px) + c * Double(py) + e) }
    public func y(_ px: Float, _ py: Float) -> Float { Float(b * Double(px) + d * Double(py) + f) }

    public func apply(_ p: Pt) -> Pt { p.copy(x: x(p.x, p.y), y: y(p.x, p.y)) }

    /// The map that undoes this one (for the log; an undo in memory restores the old points instead).
    public func inverse() -> Affine {
        let det = a * d - c * b
        precondition(det != 0.0, "a flattened map cannot be undone")
        let ia = d / det
        let ib = -b / det
        let ic = -c / det
        let id = a / det
        return Affine(ia, ib, ic, id, -(ia * e + ic * f), -(ib * e + id * f))
    }

    public static let IDENTITY = Affine()
    public static func translate(_ dx: Double, _ dy: Double) -> Affine { Affine(e: dx, f: dy) }
    /// Turns by [angle] radians (positive is clockwise on screen, where y points down) round (ox, oy).
    public static func rotateAbout(_ angle: Double, _ ox: Double, _ oy: Double) -> Affine {
        let co = cos(angle)
        let si = sin(angle)
        return Affine(co, si, -si, co, ox - (co * ox - si * oy), oy - (si * ox + co * oy))
    }

    public static func scaleAbout(_ s: Double, _ ox: Double, _ oy: Double) -> Affine { Affine(s, 0.0, 0.0, s, ox - s * ox, oy - s * oy) }
}

/// A box in page units.
public struct Box: Equatable, Hashable {
    public var l: Double
    public var t: Double
    public var r: Double
    public var b: Double
    public init(_ l: Double, _ t: Double, _ r: Double, _ b: Double) { self.l = l; self.t = t; self.r = r; self.b = b }
}

/// The frame round a selection: four corners in page units, 0 top left, 1 top right, 2 bottom left, 3 bottom
/// right as seen in the frame's own turn. Level for strokes; turned with the text when only text boxes that share
/// an angle are selected, so the outline hugs them instead of growing as they turn.
public final class Quad {
    public let pts: [(Double, Double)]
    public init(_ pts: [(Double, Double)]) { self.pts = pts }

    public func corner(_ i: Int) -> (Double, Double) { pts[i] }

    public var centre: (Double, Double) { ((pts[0].0 + pts[3].0) / 2, (pts[0].1 + pts[3].1) / 2) }

    public func map(_ m: Affine) -> Quad { Quad(pts.map { (x, y) in (m.a * x + m.c * y + m.e, m.b * x + m.d * y + m.f) }) }

    /// Is the page point inside (the outline included)?
    public func contains(_ x: Double, _ y: Double) -> Bool {
        LassoGeometry.contains([
            Float(pts[0].0), Float(pts[0].1), Float(pts[1].0), Float(pts[1].1),
            Float(pts[3].0), Float(pts[3].1), Float(pts[2].0), Float(pts[2].1),
        ], Float(x), Float(y))
    }

    /// The middle of the top edge.
    public var topMiddle: (Double, Double) { ((pts[0].0 + pts[1].0) / 2, (pts[0].1 + pts[1].1) / 2) }

    /// The rotate handle: [stem] beyond the middle of the top edge, straight out from the centre.
    public func handle(_ stem: Double) -> (Double, Double) {
        let (mx, my) = topMiddle
        let (cx, cy) = centre
        let len = hypot(mx - cx, my - cy)
        let (ux, uy) = len == 0.0 ? (0.0, -1.0) : ((mx - cx) / len, (my - cy) / len)
        return (mx + ux * stem, my + uy * stem)
    }

    public static func of(_ b: Box) -> Quad { Quad([(b.l, b.t), (b.r, b.t), (b.l, b.b), (b.r, b.b)]) }
}

/// Pure maths for the lasso: which strokes a loop catches, the box round a selection, and resizing by a corner.
public enum LassoGeometry {

    /// Is (x, y) inside the polygon [poly] (x0, y0, x1, y1, ...)? Even-odd rule; the loop closes itself.
    public static func contains(_ poly: [Float], _ x: Float, _ y: Float) -> Bool {
        let n = poly.count / 2
        var inside = false
        var j = n - 1
        for i in 0..<n {
            let xi = poly[2 * i]; let yi = poly[2 * i + 1]
            let xj = poly[2 * j]; let yj = poly[2 * j + 1]
            if (yi > y) != (yj > y) && x < (xj - xi) * (y - yi) / (yj - yi) + xi { inside = !inside }
            j = i
        }
        return inside
    }

    /// The strokes with more than half of their length inside the loop (so a straight line, which is only two
    /// points, works like any other). A loop under three points catches nothing. The length is judged by
    /// testing the middle of every piece of path up to [STEP] long.
    public static func selected(_ items: [Item], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(items.filter { insideShare($0.pts, poly) > 0.5 }.map { $0.id })
    }

    /// 0 to 1: how much of the path's length is inside the loop. A dot counts as all or nothing.
    public static func insideShare(_ pts: [Pt], _ poly: [Float]) -> Double {
        var total = 0.0
        var inside = 0.0
        if pts.count >= 2 {
            for i in 1..<pts.count {
                let a = pts[i - 1]
                let b = pts[i]
                let len = hypot(Double(b.x - a.x), Double(b.y - a.y))
                let n = Int((len / STEP).rounded(.up)).coerceIn(1, 4000)
                for k in 0..<n {
                    let t = (Float(k) + 0.5) / Float(n)
                    total += len / Double(n)
                    if contains(poly, a.x + (b.x - a.x) * t, a.y + (b.y - a.y) * t) { inside += len / Double(n) }
                }
            }
        }
        if total == 0.0 { return !pts.isEmpty && contains(poly, pts[0].x, pts[0].y) ? 1.0 : 0.0 }
        return inside / total
    }

    private static let STEP = 50.0 // 0.5 mm

    /// The text boxes (each with its laid-out height) that are more than half inside the loop by area. Judged by
    /// testing the middle of a [GRID] by [GRID] grid of cells in the box's own frame, so a turned, tall or wide box
    /// is fair too.
    public static func selectedBoxes(_ boxes: [(TextBox, Float)], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(boxes.filter { (b, h) in
            var inside = 0
            for i in 0..<GRID { for j in 0..<GRID {
                let (x, y) = b.toPage(Float(b.width) * (Float(i) + 0.5) / Float(GRID), h * (Float(j) + 0.5) / Float(GRID))
                if contains(poly, x, y) { inside += 1 }
            } }
            return inside * 2 > GRID * GRID
        }.map { $0.0.id })
    }

    private static let GRID = 10

    /// The tables more than half inside the loop by area, judged like text boxes.
    public static func selectedTables(_ tables: [Table], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(tables.filter { t in
            var inside = 0
            for i in 0..<GRID { for j in 0..<GRID {
                if contains(poly, t.x + Float(t.width) * (Float(i) + 0.5) / Float(GRID), t.y + Float(t.height) * (Float(j) + 0.5) / Float(GRID)) { inside += 1 }
            } }
            return inside * 2 > GRID * GRID
        }.map { $0.id })
    }

    /// The shapes more than half inside the loop by area, judged like text boxes (in the shape's own frame).
    public static func selectedShapes(_ shapes: [Shape], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(shapes.filter { sh in
            var inside = 0
            for i in 0..<GRID { for j in 0..<GRID {
                let (x, y) = sh.toPage(sh.width * (Float(i) + 0.5) / Float(GRID), sh.height * (Float(j) + 0.5) / Float(GRID))
                if contains(poly, x, y) { inside += 1 }
            } }
            return inside * 2 > GRID * GRID
        }.map { $0.id })
    }

    /// The pictures more than half inside the loop by area, judged like shapes (in the picture's own frame).
    public static func selectedPictures(_ pictures: [Picture], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(pictures.filter { p in
            var inside = 0
            for i in 0..<GRID { for j in 0..<GRID {
                let (x, y) = p.toPage(p.width * (Float(i) + 0.5) / Float(GRID), p.height * (Float(j) + 0.5) / Float(GRID))
                if contains(poly, x, y) { inside += 1 }
            } }
            return inside * 2 > GRID * GRID
        }.map { $0.id })
    }

    /// The charts more than half inside the loop by area, judged like pictures (in the chart's own frame).
    public static func selectedCharts(_ charts: [Chart], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(charts.filter { ch in
            var inside = 0
            for i in 0..<GRID { for j in 0..<GRID {
                let (x, y) = ch.toPage(ch.width * (Float(i) + 0.5) / Float(GRID), ch.height * (Float(j) + 0.5) / Float(GRID))
                if contains(poly, x, y) { inside += 1 }
            } }
            return inside * 2 > GRID * GRID
        }.map { $0.id })
    }

    /// The fills more than half inside the loop by area (judged on a grid over each fill's box, counting only what is painted).
    public static func selectedFills(_ fills: [Fill], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(fills.filter { f in
            guard let b = f.box() else { return false }
            var painted = 0
            var inside = 0
            for i in 0..<FILL_GRID { for j in 0..<FILL_GRID {
                let x = Float(b.l + (b.r - b.l) * (Double(i) + 0.5) / Double(FILL_GRID))
                let y = Float(b.t + (b.b - b.t) * (Double(j) + 0.5) / Double(FILL_GRID))
                if !f.contains(x, y) { continue }
                painted += 1
                if contains(poly, x, y) { inside += 1 }
            } }
            return painted > 0 && inside * 2 > painted
        }.map { $0.id })
    }

    private static let FILL_GRID = 20

    /// The text highlights more than half inside the loop by area (all their line bars together, judged on a grid over each bar).
    public static func selectedHighlights(_ highlights: [TextHighlight], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(highlights.filter { h in
            var all = 0; var inside = 0
            for r in h.rects { for i in 0..<HIGHLIGHT_GRID { for j in 0..<(HIGHLIGHT_GRID / 2) {
                all += 1
                if contains(poly, r.l + (r.r - r.l) * (Float(i) + 0.5) / Float(HIGHLIGHT_GRID), r.t + (r.b - r.t) * (Float(j) + 0.5) / Float(HIGHLIGHT_GRID / 2)) { inside += 1 }
            } } }
            return all > 0 && inside * 2 > all
        }.map { $0.id })
    }

    private static let HIGHLIGHT_GRID = 20

    /// The lines (ID and the points they run through) with more than half their length inside the loop.
    public static func selectedLines(_ lines: [(String, [(Float, Float)])], _ poly: [Float]) -> Set<String> {
        if poly.count < 6 { return [] }
        return Set(lines.filter { (_, p) in insideShare(p.map { Pt($0.0, $0.1, 0, 1) }, poly) > 0.5 }.map { $0.0 })
    }

    /// How far the point is from the line running through [path].
    public static func distToPath(_ px: Float, _ py: Float, _ path: [(Float, Float)]) -> Float {
        if path.count < 2 { return Float.greatestFiniteMagnitude }
        return (1..<path.count).map { distToSegment(px, py, path[$0 - 1], path[$0]) }.min() ?? Float.greatestFiniteMagnitude
    }

    /// How far the point is from the segment a-b.
    public static func distToSegment(_ px: Float, _ py: Float, _ a: (Float, Float), _ b: (Float, Float)) -> Float {
        let dx = b.0 - a.0; let dy = b.1 - a.1
        let len2 = dx * dx + dy * dy
        let t: Float = len2 == 0 ? 0 : (((px - a.0) * dx + (py - a.1) * dy) / len2).coerceIn(0, 1)
        return hypot(px - (a.0 + t * dx), py - (a.1 + t * dy))
    }

    /// Do two angles (radians) point the same way?
    public static func sameTurn(_ a: Float, _ b: Float) -> Bool { abs(sin(Double(a - b))) < 1e-3 && cos(Double(a - b)) > 0 }

    /// The smallest frame turned by [angle] that holds all of [corners] (page points): the points are seen in a
    /// frame turned back by the angle, boxed, and the box's corners are turned forward again.
    public static func orientedQuad(_ corners: [(Float, Float)], _ angle: Float) -> Quad {
        let c = cos(Double(angle)); let s = sin(Double(angle))
        let us = corners.map { Double($0.0) * c + Double($0.1) * s }
        let vs = corners.map { -Double($0.0) * s + Double($0.1) * c }
        let u0 = us.min()!, u1 = us.max()!, v0 = vs.min()!, v1 = vs.max()!
        func back(_ u: Double, _ v: Double) -> (Double, Double) { (u * c - v * s, u * s + v * c) }
        return Quad([back(u0, v0), back(u1, v0), back(u0, v1), back(u1, v1)])
    }

    /// The box round these strokes, padded by half the widest pen so the ink is inside it, joined with the boxes
    /// of any text boxes ([texts], not padded). Null if there is nothing.
    public static func bounds(_ items: [Item], _ texts: [Box] = []) -> Box? {
        if items.isEmpty && texts.isEmpty { return nil }
        var l = Double.greatestFiniteMagnitude; var t = Double.greatestFiniteMagnitude
        var r = -Double.greatestFiniteMagnitude; var b = -Double.greatestFiniteMagnitude
        var pad = 0.0
        for it in items {
            pad = max(pad, Double(it.width) / 2.0)
            for p in it.pts { l = min(l, Double(p.x)); r = max(r, Double(p.x)); t = min(t, Double(p.y)); b = max(b, Double(p.y)) }
        }
        if !items.isEmpty { l -= pad; t -= pad; r += pad; b += pad }
        for x in texts { l = min(l, x.l); t = min(t, x.t); r = max(r, x.r); b = max(b, x.b) }
        return Box(l, t, r, b)
    }

    /// The angle (radians, from -pi to pi) that takes the line centre-to-start round to the line centre-to-now.
    public static func turn(_ cx: Double, _ cy: Double, _ startX: Double, _ startY: Double, _ x: Double, _ y: Double) -> Double {
        var d = atan2(y - cy, x - cx) - atan2(startY - cy, startX - cx)
        while d > Double.pi { d -= 2 * Double.pi }
        while d <= -Double.pi { d += 2 * Double.pi }
        return d
    }

    /// Within [tolDeg] of a multiple of [stepDeg], the angle jumps onto it, so a turn is easy to put back to straight.
    public static func snap(_ angle: Double, stepDeg: Double = 15.0, tolDeg: Double = 3.0) -> Double {
        let step = stepDeg * (Double.pi / 180.0)
        let near = (angle / step).rounded(.toNearestOrEven) * step // kotlin.math.round rounds halves to even
        return abs(angle - near) <= tolDeg * (Double.pi / 180.0) ? near : angle
    }

    /// The corner's position: 0 top left, 1 top right, 2 bottom left, 3 bottom right.
    public static func corner(_ box: Box, _ i: Int) -> (Double, Double) { (i % 2 == 0 ? box.l : box.r, i < 2 ? box.t : box.b) }

    /// Resizing by a corner: the opposite corner stays put and the shape keeps its proportions. The scale is
    /// where the pointer's pull along the diagonal puts the corner (so a flat box, with no width or no height,
    /// still works), kept between 5% and 20 times.
    public static func scaleFromCorner(_ box: Box, _ corner: Int, _ px: Double, _ py: Double) -> Affine { scaleFromCorner(Quad.of(box), corner, px, py) }

    public static func scaleFromCorner(_ frame: Quad, _ corner: Int, _ px: Double, _ py: Double) -> Affine {
        let (hx, hy) = frame.corner(corner)
        let (ax, ay) = frame.corner(3 - corner)
        let dx = hx - ax
        let dy = hy - ay
        let len2 = dx * dx + dy * dy
        if len2 == 0.0 { return Affine.IDENTITY }
        let s = (((px - ax) * dx + (py - ay) * dy) / len2).coerceIn(0.05, 20.0)
        return Affine.scaleAbout(s, ax, ay)
    }
}
