import Foundation

/// Pure maths for auto-straightening. The pen is held still at the end of a stroke ([HoldTracker]); if the stroke
/// then looks like a straight line, an ellipse, a rectangle or a triangle, [snap] gives clean points to draw
/// instead. Units are page units (0.01 mm).
public enum ShapeGeometry {
    fileprivate typealias P = (Float, Float)

    public static let HOLD_MS = 500

    /// The pen counts as still while it stays within 1 mm of where it stopped.
    public static let HOLD_RADIUS: Float = 100

    /// A line shorter than this, or a shape smaller than this across, is writing, not a drawing (5 mm).
    public static let MIN_SIZE: Float = 500

    private static let LINE_TOL: Float = 0.06 // furthest point from the straight line, as a share of its length
    private static let SHAPE_TOL: Float = 0.07 // average distance from the outline, as a share of the shape's diagonal
    private static let CLOSE_GAP: Float = 0.2 // the ends of a closed shape are at most this share of the path apart
    private static let LEVEL_DEG = 5.0 // a line this close to level or upright is made so
    private static let SAMPLES = 64
    private static let ELLIPSE_POINTS = 72
    private static let SNAP_DEG = 8.0 // a shape this close to level is made level
    private static let CIRCLE_RATIO: Float = 0.1 // an ellipse this close to round is made round

    /// Follows where the pen stopped. The caller waits [HOLD_MS] and starts the wait again whenever [move] says so.
    public final class HoldTracker {
        private var ax: Float = 0
        private var ay: Float = 0

        public init() {}

        public func start(_ x: Float, _ y: Float) { ax = x; ay = y }

        /// True if the pen is now more than [HOLD_RADIUS] from where it stopped (and that is its new stopping place).
        public func move(_ x: Float, _ y: Float) -> Bool {
            if hypot(x - ax, y - ay) <= HOLD_RADIUS { return false }
            start(x, y)
            return true
        }
    }

    /// The person's penmanship settings, each separate. [lines] and [shapes] say how forgiving to be about what
    /// counts as a line or a shape (0 turns it off, 1 is normal, less asks for a neater drawing, more takes a
    /// sloppier one); [level] the same for snapping to level and upright; [holdMs] how long the pen is held.
    public struct Settings: Equatable, Hashable {
        public var lines: Float
        public var shapes: Float
        public var level: Float
        public var holdMs: Int
        public init(lines: Float = 1, shapes: Float = 1, level: Float = 1, holdMs: Int = ShapeGeometry.HOLD_MS) {
            self.lines = lines; self.shapes = shapes; self.level = level; self.holdMs = holdMs
        }
        public init(_ lines: Float, _ shapes: Float, _ level: Float, _ holdMs: Int = ShapeGeometry.HOLD_MS) {
            self.init(lines: lines, shapes: shapes, level: level, holdMs: holdMs)
        }
    }

    /// The clean points for [pts], or null if the stroke is not a line or a shape (or is too small).
    public static func snap(_ pts: [Pt], _ k: Float) -> [Pt]? { snap(pts, Settings(k, k, k)) }

    public static func snap(_ pts: [Pt], _ s: Settings = Settings()) -> [Pt]? {
        if pts.count < 3 { return nil }
        let poly: [P] = pts.map { ($0.x, $0.y) }
        let path = length(poly)
        let gap = hypot(poly.last!.0 - poly.first!.0, poly.last!.1 - poly.first!.1)
        let closed = gap <= min(CLOSE_GAP * s.shapes, 0.35) * path
        guard let xy = closed ? shape(poly, s) : line(poly, path, s) else { return nil }
        let end = pts.last!.t
        return xy.enumerated().map { (i, p) in Pt(p.0, p.1, end * i / max(1, xy.count - 1), 1) }
    }

    private static func line(_ poly: [P], _ path: Float, _ s: Settings) -> [P]? {
        let k = s.lines
        if k <= 0 { return nil }
        let (sx, sy) = poly.first!
        let (ex, ey) = poly.last!
        let chord = hypot(ex - sx, ey - sy)
        if chord < MIN_SIZE || path > chord * (1 + 0.4 * k) { return nil }
        for (x, y) in poly where abs((ex - sx) * (y - sy) - (ey - sy) * (x - sx)) / chord > LINE_TOL * k * chord { return nil }
        return [(sx, sy), LineGeometry.end(sx, sy, ex, ey, tolDeg: LEVEL_DEG * Double(s.level))]
    }

    private static func shape(_ poly: [P], _ set: Settings) -> [P]? {
        let k = set.shapes
        if k <= 0 { return nil }
        let s = resample(poly + [poly.first!], SAMPLES)
        let w = s.map { $0.0 }.max()! - s.map { $0.0 }.min()!
        let h = s.map { $0.1 }.max()! - s.map { $0.1 }.min()!
        let diag = hypot(w, h)
        if diag < MIN_SIZE { return nil }
        let candidates = [ellipse(s, k, set.level), rectangle(s, set.level), triangle(s)].compactMap { $0 }
        // Kotlin's minBy throws on an empty list; so does this.
        var best = candidates.first!
        for c in candidates.dropFirst() where c.0 < best.0 { best = c }
        return best.0 / Float(s.count) / diag <= SHAPE_TOL * k ? best.1 : nil
    }

    /// Samples seen in a frame turned by [deg]: u and v, the box round them and its middle.
    private struct Frame { let us: [Float]; let vs: [Float]; let cu: Float; let cv: Float; let a: Float; let b: Float }

    private static func frame(_ s: [P], _ deg: Int) -> Frame {
        let c = Float(cos(Double(deg) * (Double.pi / 180)))
        let n = Float(sin(Double(deg) * (Double.pi / 180)))
        let us = s.map { $0.0 * c + $0.1 * n }
        let vs = s.map { -$0.0 * n + $0.1 * c }
        let a = (us.max()! - us.min()!) / 2
        let b = (vs.max()! - vs.min()!) / 2
        return Frame(us: us, vs: vs, cu: (us.max()! + us.min()!) / 2, cv: (vs.max()! + vs.min()!) / 2, a: a, b: b)
    }

    /// Back from a frame turned by [deg] to the page.
    private static func unturn(_ u: Float, _ v: Float, _ deg: Int) -> P {
        let c = Float(cos(Double(deg) * (Double.pi / 180)))
        let n = Float(sin(Double(deg) * (Double.pi / 180)))
        return (u * c - v * n, u * n + v * c)
    }

    /// Level, or upright, if within [SNAP_DEG] of it. Not wrapped (90 stays 90, 180 stays 180): the box's two
    /// half-sizes belong to the frame's own axes, so snapping 88 to 0 would swap width and height.
    private static func levelled(_ deg: Int, _ level: Float) -> Int {
        let r = deg % 90
        return Double(min(r, 90 - r)) <= SNAP_DEG * Double(level) ? (Double(deg) / 90.0).roundToLong() * 90 : deg
    }

    private static func ellipse(_ s: [P], _ k: Float, _ level: Float) -> (Float, [P])? {
        var best: (Float, Int, Frame)? = nil
        for deg in stride(from: 0, to: 180, by: 3) {
            let f = frame(s, deg)
            if f.a < 1 || f.b < 1 { continue }
            var sum: Float = 0
            for i in s.indices {
                let du = f.us[i] - f.cu
                let dv = f.vs[i] - f.cv
                let r = hypot(du / f.a, dv / f.b)
                sum += hypot(du, dv) * abs(1 - 1 / max(r, 1e-3))
            }
            if best == nil || sum < best!.0 { best = (sum, deg, f) }
        }
        guard let (sum, deg0, f) = best else { return nil }
        var a = f.a
        var b = f.b
        var deg = deg0
        if abs(a - b) <= CIRCLE_RATIO * k * max(a, b) { a = (a + b) / 2; b = a } else { deg = levelled(deg, level) }
        // Turn the box's middle with the new angle: the middle is fixed in the page, not in the frame.
        let mid = unturn(f.cu, f.cv, deg0)
        let pts: [P] = (0..<ELLIPSE_POINTS).map {
            let t = 2 * Double.pi * Double($0) / Double(ELLIPSE_POINTS)
            let (x, y) = unturn(Float(Double(a) * cos(t)), Float(Double(b) * sin(t)), deg)
            return (mid.0 + x, mid.1 + y)
        }
        return (sum, pts + [pts.first!])
    }

    private static func rectangle(_ s: [P], _ level: Float) -> (Float, [P])? {
        var best: (Float, Int, Frame)? = nil
        for deg in stride(from: 0, to: 90, by: 3) {
            let f = frame(s, deg)
            if f.a < 1 || f.b < 1 { continue }
            var sum: Float = 0
            for i in s.indices {
                let dx = abs(f.us[i] - f.cu) - f.a
                let dy = abs(f.vs[i] - f.cv) - f.b
                sum += (dx <= 0 && dy <= 0) ? -max(dx, dy) : hypot(max(dx, 0), max(dy, 0))
            }
            if best == nil || sum < best!.0 { best = (sum, deg, f) }
        }
        guard let (sum, deg0, f) = best else { return nil }
        let deg = levelled(deg0, level)
        let mid = unturn(f.cu, f.cv, deg0)
        let signs: [P] = [(-1, -1), (1, -1), (1, 1), (-1, 1)]
        let corners: [P] = signs.map { (sx, sy) in
            let (x, y) = unturn(sx * f.a, sy * f.b, deg)
            return (mid.0 + x, mid.1 + y)
        }
        return (sum, corners + [corners.first!])
    }

    private static func triangle(_ s: [P]) -> (Float, [P])? {
        var hull = hull(s)
        if hull.count < 3 { return nil }
        // Drop the corner that matters least until three are left.
        while hull.count > 3 {
            var i = 0
            var least = Float.infinity
            for j in hull.indices {
                let a = area(hull[(j + hull.count - 1) % hull.count], hull[j], hull[(j + 1) % hull.count])
                if j == 0 || a < least { least = a; i = j }
            }
            hull.remove(at: i)
        }
        let closed = hull + [hull.first!]
        let sum = Float(s.reduce(0.0) { acc, p in acc + (0..<3).map { Double(toSegment(p, closed[$0], closed[$0 + 1])) }.min()! })
        return (sum, closed)
    }

    private static func length(_ poly: [P]) -> Float {
        if poly.count < 2 { return 0 }
        return Float((1..<poly.count).reduce(0.0) { $0 + Double(seg(poly, $1 - 1)) })
    }

    private static func seg(_ poly: [P], _ i: Int) -> Float { hypot(poly[i + 1].0 - poly[i].0, poly[i + 1].1 - poly[i].1) }

    /// [n] points spread evenly along the polyline (the end is not repeated).
    private static func resample(_ poly: [P], _ n: Int) -> [P] {
        let total = length(poly)
        var at = 0
        var start: Float = 0
        return (0..<n).map { k in
            let target = total * Float(k) / Float(n)
            while at < poly.count - 2 && start + seg(poly, at) < target { start += seg(poly, at); at += 1 }
            let l = seg(poly, at)
            let f: Float = l == 0 ? 0 : ((target - start) / l).coerceIn(0, 1)
            let (ax, ay) = poly[at]
            let (bx, by) = poly[at + 1]
            return (ax + (bx - ax) * f, ay + (by - ay) * f)
        }
    }

    /// Convex hull, Andrew's monotone chain.
    private static func hull(_ points: [P]) -> [P] {
        var seen: [P] = []
        for q in points where !seen.contains(where: { $0 == q }) { seen.append(q) }
        let p = seen.sorted { $0.0 != $1.0 ? $0.0 < $1.0 : $0.1 < $1.1 }
        if p.count < 3 { return p }
        func cross(_ o: P, _ a: P, _ b: P) -> Float { (a.0 - o.0) * (b.1 - o.1) - (a.1 - o.1) * (b.0 - o.0) }
        func half(_ src: [P]) -> [P] {
            var h: [P] = []
            for q in src {
                while h.count >= 2 && cross(h[h.count - 2], h[h.count - 1], q) <= 0 { h.removeLast() }
                h.append(q)
            }
            h.removeLast()
            return h
        }
        return half(p) + half(p.reversed())
    }

    private static func area(_ a: P, _ b: P, _ c: P) -> Float { abs((b.0 - a.0) * (c.1 - a.1) - (c.0 - a.0) * (b.1 - a.1)) / 2 }

    private static func toSegment(_ p: P, _ a: P, _ b: P) -> Float {
        let dx = b.0 - a.0
        let dy = b.1 - a.1
        let l2 = dx * dx + dy * dy
        let f: Float = l2 == 0 ? 0 : (((p.0 - a.0) * dx + (p.1 - a.1) * dy) / l2).coerceIn(0, 1)
        return hypot(p.0 - (a.0 + f * dx), p.1 - (a.1 + f * dy))
    }
}
