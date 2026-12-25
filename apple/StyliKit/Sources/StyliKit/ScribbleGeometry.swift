import Foundation

/// Scribble to erase: telling a scribble from writing, and which strokes it rubs out. Everything is in page units.
public enum ScribbleGeometry {
    static let passes = 5 // a scribble goes back and forth at least this many times
    static let minAcross: Double = 300 // and its passes are at least 3 mm long
    static let tight = 0.3 // each pass moves on by less than this share of its length; joined-up letters move on by more
    static let covered = 0.6 // this much of a stroke has to be under the scribble for it to go

    /// How far from its line a scribble rubs out, or nil when [pts] is writing. A scribble runs over the same ground again
    /// and again: along some direction it makes several full passes and hardly moves on between them.
    public static func reach(_ pts: [Pt]) -> Double? {
        guard pts.count >= 8 else { return nil }
        for k in 0..<12 {
            let a = Double(k) * .pi / 12, ux = cos(a), uy = sin(a)
            let along = pts.map { Double($0.x) * ux + Double($0.y) * uy }, off = pts.map { Double($0.y) * ux - Double($0.x) * uy }
            let across = along.max()! - along.min()!, drift = off.max()! - off.min()!
            guard across >= minAcross else { continue }
            // Full passes only: a turn counts once the pen has come back a good part of the way.
            var n = 0, dir = 0.0, end = along[0] // the furthest the pass in hand has got
            for v in along {
                if dir == 0 { if abs(v - end) > across * 0.5 { n = 1; dir = v > end ? 1 : -1; end = v } }
                else if (v - end) * dir > 0 { end = v }
                else if (end - v) * dir > across * 0.5 { n += 1; dir = -dir; end = v }
            }
            if n >= passes, drift <= tight * across * Double(n) { return min(150, max(40, drift / Double(n))) }
        }
        return nil
    }

    /// The strokes of [items] that the scribble [pts] rubs out: the ones it runs across and mostly covers. Empty when [pts]
    /// is writing, or a scribble over nothing.
    public static func hits(_ pts: [Pt], _ items: [Item]) -> Set<String> {
        guard let reach = reach(pts) else { return [] }
        let l = pts.map(\.x).min()!, r = pts.map(\.x).max()!, t = pts.map(\.y).min()!, b = pts.map(\.y).max()!
        var out = Set<String>()
        for item in items where !item.pts.isEmpty {
            let near = reach + Double(item.width) / 2, d = Float(near)
            let il = item.pts.map(\.x).min()!, ir = item.pts.map(\.x).max()!, it = item.pts.map(\.y).min()!, ib = item.pts.map(\.y).max()!
            if il > r + d || ir < l - d || it > b + d || ib < t - d { continue }
            let dots = spread(item.pts, 48)
            let under = dots.filter { EraseGeometry.hits(pts, $0.x, $0.y, d) }.count
            guard Double(under) >= covered * Double(dots.count) else { continue }
            if hypot(ir - il, ib - it) < 150 || crosses(pts, item.pts) { out.insert(item.id) } // a dot is too small to run across
        }
        return out
    }

    /// [n] points evenly spaced along the path (a stroke's own points bunch up where the pen was slow).
    private static func spread(_ pts: [Pt], _ n: Int) -> [Pt] {
        var total: Float = 0
        for i in 1..<max(pts.count, 1) { total += hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y) }
        guard total > 0 else { return [pts[0]] }
        var out = [pts[0]], step = total / Float(n), next = step, at: Float = 0
        step = max(step, 0.001)
        for i in 1..<pts.count {
            let a = pts[i - 1], b = pts[i], len = hypot(b.x - a.x, b.y - a.y)
            while len > 0, next <= at + len, out.count <= n {
                let f = (next - at) / len
                out.append(Pt(a.x + (b.x - a.x) * f, a.y + (b.y - a.y) * f, 0, 1))
                next += step
            }
            at += len
        }
        return out
    }

    private static func crosses(_ p: [Pt], _ q: [Pt]) -> Bool {
        func side(_ a: Pt, _ b: Pt, _ c: Pt) -> Float { (b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x) }
        for i in 1..<p.count {
            let a = p[i - 1], b = p[i]
            for j in 1..<max(q.count, 1) {
                let c = q[j - 1], d = q[j]
                if max(a.x, b.x) < min(c.x, d.x) || max(c.x, d.x) < min(a.x, b.x) || max(a.y, b.y) < min(c.y, d.y) || max(c.y, d.y) < min(a.y, b.y) { continue }
                if (side(a, b, c) > 0) != (side(a, b, d) > 0), (side(c, d, a) > 0) != (side(c, d, b) > 0) { return true }
            }
        }
        return false
    }
}
