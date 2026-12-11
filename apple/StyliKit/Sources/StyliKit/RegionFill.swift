import Foundation

/// Finds the closed area round a point, from the pen strokes that bound it (the paint bucket). The strokes are
/// drawn, a little thicker, onto a coarse grid; whatever the point can reach without crossing one is the area. If it
/// can reach the edge of the grid the area is not closed. The area is handed back as outlines (see [Fill]). Pure
/// maths, no Android.
public enum RegionFill {
    /// A stroke's path and width, in page units.
    public final class Path {
        public let pts: [(Float, Float)]
        public let width: Float
        public init(_ pts: [(Float, Float)], _ width: Float) { self.pts = pts; self.width = width }
    }

    /// [rings] are the outside and any holes; [area] is the area reached, in square page units.
    public final class Region {
        public let rings: [[(Float, Float)]]
        public let area: Double
        public init(_ rings: [[(Float, Float)]], _ area: Double) { self.rings = rings; self.area = area }
    }

    /// The finest grid cell (0.25 mm) and the most cells along a side.
    public static let MIN_CELL: Float = 25
    public static let MAX_CELLS = 1200

    /// The area round ([tapX], [tapY]) inside [bounds] bounded by [paths], or null if the point is on a line, or the
    /// area is open (reaches the edge of [bounds]). Gaps up to [gap] in a line are bridged.
    public static func find(_ paths: [Path], _ tapX: Float, _ tapY: Float, _ bounds: Box, _ gap: Float) -> Region? {
        let w = bounds.r - bounds.l
        let h = bounds.b - bounds.t
        if w <= 0 || h <= 0 || Double(tapX) < bounds.l || Double(tapX) >= bounds.r || Double(tapY) < bounds.t || Double(tapY) >= bounds.b { return nil }
        let cell = max(MIN_CELL, Float(max(w, h) / Double(MAX_CELLS)))
        let bx = Float(bounds.l)
        let by = Float(bounds.t)
        let nx = Int((w / Double(cell)).rounded(.up))
        let ny = Int((h / Double(cell)).rounded(.up))
        var blocked = [Bool](repeating: false, count: nx * ny) // within the gap allowance of a line: the paint may not cross
        var ink = [Bool](repeating: false, count: nx * ny) // on the line itself (made at least a cell thick so it has no holes)
        var widest: Float = 0
        for p in paths {
            widest = max(widest, p.width)
            block(&blocked, nx, ny, bx, by, cell, p.pts, p.width / 2 + gap / 2)
            block(&ink, nx, ny, bx, by, cell, p.pts, max(p.width / 2, cell * 0.71))
        }
        let ti = Int(((tapX - bx) / cell).rounded(.down))
        let tj = Int(((tapY - by) / cell).rounded(.down))
        if blocked[tj * nx + ti] { return nil }

        // Flood from the tap.
        var filled = [Bool](repeating: false, count: nx * ny)
        var queue = [Int](repeating: 0, count: nx * ny)
        var head = 0
        var tail = 0
        queue[tail] = tj * nx + ti; tail += 1
        filled[tj * nx + ti] = true
        while head < tail {
            let c = queue[head]; head += 1
            let i = c % nx
            let j = c / nx
            if i == 0 || j == 0 || i == nx - 1 || j == ny - 1 { return nil } // reached the edge: not closed
            for n in [c - 1, c + 1, c - nx, c + nx] where !blocked[n] && !filled[n] { filled[n] = true; queue[tail] = n; tail += 1 }
        }
        let area = Double(tail) * Double(cell) * Double(cell)

        // The flood stops a gap's allowance short of every line. Fill the space left up to the ink itself, a few cells at
        // most (so paint does not run out through a gap and along the far side), so the fill goes right under the line
        // and nothing shows beside it, and nothing spills over it.
        var mask = filled
        var front: [Int] = []
        for c in 0..<(nx * ny) {
            if !mask[c] { continue }
            let i = c % nx
            let j = c / nx
            if i == 0 || j == 0 || i == nx - 1 || j == ny - 1 { continue }
            if !mask[c - 1] || !mask[c + 1] || !mask[c - nx] || !mask[c + nx] { front.append(c) }
        }
        let rounds = Int(((gap / 2 + widest / 2) / cell).rounded(.up)).coerceIn(1, 8) + 1
        for _ in 0..<rounds {
            var next: [Int] = []
            for c in front {
                let i = c % nx
                let j = c / nx
                for dj in -1...1 { for di in -1...1 {
                    if !(0..<nx).contains(i + di) || !(0..<ny).contains(j + dj) { continue }
                    let n = (j + dj) * nx + i + di
                    if mask[n] || ink[n] || !blocked[n] { continue }
                    mask[n] = true
                    next.append(n)
                } }
            }
            front = next
        }
        // The outlines are in grid cells here; three quarters of a cell is how far a corner may be pulled in to straighten the staircase.
        let traced = trace(mask, nx, ny).map { r in simplify(r, 0.75).map { (x, y) in (bx + x * cell, by + y * cell) } }
            .filter { $0.count >= 3 }
        // Kotlin's sortedByDescending is stable; Swift's sort is not, so the index breaks ties.
        let sized = traced.enumerated().map { e in (e.offset, abs(areaOf(e.element)), e.element) }
        let rings = sized.sorted { (a, b) -> Bool in a.1 != b.1 ? a.1 > b.1 : a.0 < b.0 }.map { $0.2 }
        return rings.isEmpty ? nil : Region(rings, area)
    }

    /// Marks the grid cells whose middle is within [r] of the path.
    private static func block(_ blocked: inout [Bool], _ nx: Int, _ ny: Int, _ bx: Float, _ by: Float, _ cell: Float, _ pts: [(Float, Float)], _ r: Float) {
        for k in pts.indices {
            let (ax, ay) = pts[k]
            let (cx, cy) = pts[k + 1 < pts.count ? k + 1 : k]
            let i0 = Int(((min(ax, cx) - r - bx) / cell).rounded(.down)).coerceAtLeast(0)
            let i1 = Int(((max(ax, cx) + r - bx) / cell).rounded(.down)).coerceAtMost(nx - 1)
            let j0 = Int(((min(ay, cy) - r - by) / cell).rounded(.down)).coerceAtLeast(0)
            let j1 = Int(((max(ay, cy) + r - by) / cell).rounded(.down)).coerceAtMost(ny - 1)
            if j0 > j1 || i0 > i1 { continue }
            for j in j0...j1 { for i in i0...i1 {
                if distToSegment(bx + (Float(i) + 0.5) * cell, by + (Float(j) + 0.5) * cell, ax, ay, cx, cy) <= r { blocked[j * nx + i] = true }
            } }
        }
    }

    private static func distToSegment(_ px: Float, _ py: Float, _ ax: Float, _ ay: Float, _ bx: Float, _ by: Float) -> Float {
        let dx = bx - ax; let dy = by - ay
        let len2 = dx * dx + dy * dy
        let t: Float = len2 == 0 ? 0 : (((px - ax) * dx + (py - ay) * dy) / len2).coerceIn(0, 1)
        return hypot(px - (ax + t * dx), py - (ay + t * dy))
    }

    /// The outlines of the filled cells, as lists of grid corners (x, y), the filled side on the right of the way round.
    /// Kotlin keeps the edges in a java.util.HashMap and starts each ring at `out.keys.first()`. Swift's Dictionary has no
    /// fixed order, so the keys are visited in HashMap's own order: by bucket (the spread hash masked by the table size,
    /// which never shrinks), then by insertion within a bucket. Bins HashMap would turn into trees (8 or more keys in a
    /// bucket) are not copied; with whole-number keys spread over a table at most three quarters full that does not happen here.
    private static func trace(_ mask: [Bool], _ nx: Int, _ ny: Int) -> [[(Float, Float)]] {
        func on(_ i: Int, _ j: Int) -> Bool { i >= 0 && i < nx && j >= 0 && j < ny && mask[j * nx + i] }
        let stride = nx + 1
        var out: [Int: [Int]] = [:] // corner -> corners the edges leaving it go to
        var order: [Int] = [] // keys in the order they were first put in
        func edge(_ x0: Int, _ y0: Int, _ x1: Int, _ y1: Int) {
            let k = y0 * stride + x0
            if out[k] == nil { out[k] = []; order.append(k) }
            out[k]!.append(y1 * stride + x1)
        }
        for j in 0..<ny { for i in 0..<nx {
            if !mask[j * nx + i] { continue }
            if !on(i, j - 1) { edge(i, j, i + 1, j) }
            if !on(i + 1, j) { edge(i + 1, j, i + 1, j + 1) }
            if !on(i, j + 1) { edge(i + 1, j + 1, i, j + 1) }
            if !on(i - 1, j) { edge(i, j + 1, i, j) }
        }
        }
        var cap = 16
        while Double(order.count) > Double(cap) * 0.75 { cap *= 2 }
        func bucket(_ k: Int) -> Int { let h = UInt32(truncatingIfNeeded: k); return Int((h ^ (h >> 16)) & UInt32(cap - 1)) }
        let visit = order.enumerated().sorted { (a, b) in
            let ba = bucket(a.element), bb = bucket(b.element)
            return ba != bb ? ba < bb : a.offset < b.offset
        }.map { $0.element }
        var at = 0
        var rings: [[(Float, Float)]] = []
        while !out.isEmpty {
            while out[visit[at]] == nil { at += 1 }
            let start = visit[at]
            var ring: [(Float, Float)] = []
            var cur = start
            repeat {
                ring.append((Float(cur % stride), Float(cur / stride)))
                let next = out[cur]!.removeLast()
                if out[cur]!.isEmpty { out[cur] = nil }
                cur = next
            } while cur != start
            rings.append(ring)
        }
        return rings
    }

    /// Fewer points for a closed outline: a point stays only if it is more than [tol] from the line its neighbours make.
    private static func simplify(_ ring: [(Float, Float)], _ tol: Float) -> [(Float, Float)] {
        // Splitting a closed outline at its two farthest-apart corners gives two open lines to simplify.
        if ring.count < 4 { return ring }
        var far = 1
        var best: Float = -1
        for k in 1..<ring.count {
            let d = hypot(ring[k].0 - ring[0].0, ring[k].1 - ring[0].1)
            if d > best { best = d; far = k }
        }
        let a = douglasPeucker(Array(ring[0...far]), tol)
        let b = douglasPeucker(Array(ring[far...]) + [ring[0]], tol)
        return a.dropLast(1) + b.dropLast(1)
    }

    private static func douglasPeucker(_ p: [(Float, Float)], _ tol: Float) -> [(Float, Float)] {
        if p.count < 3 { return p }
        var idx = 0
        var worst: Float = -1
        for k in 1..<(p.count - 1) {
            let d = distToSegment(p[k].0, p[k].1, p[0].0, p[0].1, p.last!.0, p.last!.1)
            if d > worst { worst = d; idx = k }
        }
        if worst <= tol { return [p.first!, p.last!] }
        return douglasPeucker(Array(p[0...idx]), tol).dropLast(1) + douglasPeucker(Array(p[idx...]), tol)
    }

    /// The signed area of a ring (shoelace).
    public static func areaOf(_ ring: [(Float, Float)]) -> Double {
        var s = 0.0
        for k in ring.indices {
            let (x0, y0) = ring[k]
            let (x1, y1) = ring[(k + 1) % ring.count]
            s += Double(x0) * Double(y1) - Double(x1) * Double(y0)
        }
        return s / 2
    }
}
