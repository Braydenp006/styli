import Foundation

/// The outline of a pen stroke, in page units: what is filled to draw ink on the iPad and iPhone.
public enum InkRibbon {
    /// How wide the pen is at pressure [p] (0 to 1), using a gentle organic curve.
    public static func pressureWidth(_ width: Float, _ p: Float) -> Double {
        Double(width) * (0.45 + 0.55 * pow(Double(min(max(p, 0), 1)), 0.85))
    }

    /// The points without the sensor's shake. Points much closer together than the pen is wide say more about the shake
    /// than the hand, so they are thinned and then averaged with their neighbours. Far-apart points (a fast stroke) say what the
    /// hand did and hardly move, and no point moves more than a third of the pen's width, so small loops stay open.
    public static func smooth(_ pts: [Pt], width: Float) -> [Pt] {
        guard pts.count > 2 else { return pts }
        let width = min(width, 60) // the shake is as small with a broad pen or a highlighter
        let gap = max(width * 0.2, 0.5), reach = width * 0.33
        var kept = [pts[0]]
        for p in pts.dropFirst().dropLast() where hypot(p.x - kept[kept.count - 1].x, p.y - kept[kept.count - 1].y) >= gap { kept.append(p) }
        let end = pts[pts.count - 1]
        if kept.count > 1, hypot(end.x - kept[kept.count - 1].x, end.y - kept[kept.count - 1].y) < gap { kept.removeLast() }
        kept.append(end)
        guard kept.count > 2 else { return kept }
        var out = kept
        for _ in 0..<4 {
            let was = out
            for i in 1..<(was.count - 1) {
                let a = was[i - 1], b = was[i], c = was[i + 1], k = kept[i]
                let near = min(1, width * 1.2 / max(hypot(b.x - a.x, b.y - a.y) + hypot(c.x - b.x, c.y - b.y), 0.01)), pull = near * near / 4
                var x = b.x + (a.x + c.x - 2 * b.x) * pull, y = b.y + (a.y + c.y - 2 * b.y) * pull
                let d = hypot(x - k.x, y - k.y)
                if d > reach { x = k.x + (x - k.x) * reach / d; y = k.y + (y - k.y) * reach / d }
                out[i] = Pt(x, y, b.t, a.p * 0.25 + b.p * 0.5 + c.p * 0.25)
            }
        }
        return out
    }

    /// The closed shapes to fill together (nonzero winding, all turning the same way): the stroke's body, and a round join
    /// wherever it turns sharply. [minRadius] keeps a thin pen from vanishing when zoomed out.
    public static func outlines(_ raw: [Pt], width: Float, minRadius: Double = 0) -> [[CGPoint]] {
        guard let first = raw.first else { return [] }
        let pts = smooth(raw, width: width)
        func radius(_ p: Float) -> Double { max(minRadius, pressureWidth(width, p) / 2) }
        // The middle line: curves between the points' midpoints, cut finely enough that no straight piece can be seen.
        var line: [(x: Double, y: Double, r: Double)] = []
        func add(_ x: Double, _ y: Double, _ r: Double) {
            if let l = line.last, hypot(x - l.x, y - l.y) < 0.01 { return }
            line.append((x, y, r))
        }
        add(Double(pts[0].x), Double(pts[0].y), radius(pts[0].p))
        var ax = Double(pts[0].x), ay = Double(pts[0].y), ap = pts[0].p
        for i in 1..<max(pts.count - 1, 1) {
            let c = pts[i], n = pts[i + 1]
            let cx = Double(c.x), cy = Double(c.y), bx = (cx + Double(n.x)) / 2, by = (cy + Double(n.y)) / 2, bp = (c.p + n.p) / 2
            let ux = cx - ax, uy = cy - ay, vx = bx - cx, vy = by - cy
            let turn = abs(atan2(ux * vy - uy * vx, ux * vx + uy * vy))
            let bow = hypot(vx - ux, vy - uy) / 4 // how far the curve strays from a straight line, at the most
            let steps = min(32, max(1, Int(max(turn / 0.2, (bow / (0.01 * Double(max(width, 1)))).squareRoot()).rounded(.up))))
            for s in 1...steps {
                let t = Double(s) / Double(steps), u = 1 - t
                add(u * u * ax + 2 * u * t * cx + t * t * bx, u * u * ay + 2 * u * t * cy + t * t * by, radius(Float(u) * ap + Float(t) * bp))
            }
            ax = bx; ay = by; ap = bp
        }
        if let e = pts.last, pts.count > 1 { add(Double(e.x), Double(e.y), radius(e.p)) }
        /// Part of a circle, clockwise (falling angles), as the body turns.
        func arc(_ c: (x: Double, y: Double, r: Double), from: Double, by sweep: Double) -> [CGPoint] {
            let n = max(4, Int((sweep / 0.26).rounded(.up)))
            return (0...n).map { let a = from - sweep * Double($0) / Double(n); return CGPoint(x: c.x + cos(a) * c.r, y: c.y + sin(a) * c.r) }
        }
        let n = line.count
        if n < 2 { return [arc((Double(first.x), Double(first.y), radius(first.p)), from: 0, by: 2 * .pi)] }
        var left: [CGPoint] = [], right: [CGPoint] = [], out: [[CGPoint]] = []
        var before = 0.0
        for i in 0..<n {
            let s = line[i]
            let next = i < n - 1 ? atan2(line[i + 1].y - s.y, line[i + 1].x - s.x) : before
            if i == 0 { before = next }
            let bend = remainder(next - before, 2 * .pi)
            // Tighter than the pen is wide: the inner edge folds over itself there, so a whole disc covers the turn.
            let room = i > 0 && i < n - 1 ? min(hypot(s.x - line[i - 1].x, s.y - line[i - 1].y), hypot(line[i + 1].x - s.x, line[i + 1].y - s.y)) : .infinity
            if s.r * abs(sin(bend)) > room || abs(bend) > 0.5 { out.append(arc(s, from: 0, by: 2 * .pi)) }
            // A sharp turn gets an edge for each side of it; a gentle one gets the direction between them.
            for a in abs(bend) > 0.5 ? [before, next] : [before + bend / 2] {
                left.append(CGPoint(x: s.x - sin(a) * s.r, y: s.y + cos(a) * s.r))
                right.append(CGPoint(x: s.x + sin(a) * s.r, y: s.y - cos(a) * s.r))
            }
            before = next
        }
        let start = atan2(line[1].y - line[0].y, line[1].x - line[0].x)
        let body = left + arc(line[n - 1], from: before + .pi / 2, by: .pi) + right.reversed() + arc(line[0], from: start - .pi / 2, by: .pi)
        return [body] + out
    }
}
