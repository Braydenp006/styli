import Foundation

public enum ShapeKind: CaseIterable, Hashable { case rect, ellipse, polygon }

/// A shape on the page. Never changes once made. It fills the box whose top-left corner is ([x], [y]), [width] by
/// [height], turned by [angle] (radians, clockwise) about that corner, like a text box. Units are page units.
/// [color] (the outline) and [fill] are 0xAARRGGBB as on a light page; a zero alpha means the page's ordinary ink
/// colour for the outline and no fill. [corner] is a rectangle's corner radius. [vertices] are a polygon's corners
/// as fractions of the box (0 to 1), clockwise. The text is centred in the box.
/// A class, not a struct: Kotlin compares shapes by identity, and so does this port.
public final class Shape: Equatable {
    public let id: String
    public let kind: ShapeKind
    public let x: Float
    public let y: Float
    public let width: Float
    public let height: Float
    public let angle: Float
    public let color: UInt32
    public let lineWidth: Float
    public let dashed: Bool
    public let fill: UInt32
    public let corner: Float
    public let vertices: [(Float, Float)]
    public let text: String
    public let textColor: UInt32
    public let fontSize: Float

    public init(
        _ id: String, _ kind: ShapeKind, _ x: Float, _ y: Float, _ width: Float, _ height: Float,
        angle: Float = 0, color: UInt32 = 0, lineWidth: Float = 40, dashed: Bool = false, fill: UInt32 = 0,
        corner: Float = 0, vertices: [(Float, Float)] = [], text: String = "", textColor: UInt32 = 0, fontSize: Float = 400
    ) {
        self.id = id; self.kind = kind; self.x = x; self.y = y; self.width = width; self.height = height
        self.angle = angle; self.color = color; self.lineWidth = lineWidth; self.dashed = dashed; self.fill = fill
        self.corner = corner; self.vertices = vertices; self.text = text; self.textColor = textColor; self.fontSize = fontSize
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: Shape, b: Shape) -> Bool { a === b }

    public func copy(
        x: Float? = nil, y: Float? = nil, width: Float? = nil, height: Float? = nil, angle: Float? = nil,
        color: UInt32? = nil, lineWidth: Float? = nil, dashed: Bool? = nil, fill: UInt32? = nil,
        corner: Float? = nil, vertices: [(Float, Float)]? = nil,
        text: String? = nil, textColor: UInt32? = nil, fontSize: Float? = nil
    ) -> Shape {
        Shape(id, kind, x ?? self.x, y ?? self.y, width ?? self.width, height ?? self.height, angle: angle ?? self.angle,
              color: color ?? self.color, lineWidth: lineWidth ?? self.lineWidth, dashed: dashed ?? self.dashed, fill: fill ?? self.fill,
              corner: corner ?? self.corner, vertices: vertices ?? self.vertices, text: text ?? self.text,
              textColor: textColor ?? self.textColor, fontSize: fontSize ?? self.fontSize)
    }

    /// The shape after a move, resize or turn by [map] (a move, a uniform scale and a turn, as the lasso makes). Line widths are not scaled.
    public func moved(_ map: Affine) -> Shape {
        let scale = Float(abs(map.a * map.d - map.b * map.c).squareRoot())
        let turn = Float(atan2(map.b, map.a))
        return copy(
            x: map.x(x, y), y: map.y(x, y), width: width * scale, height: height * scale, angle: angle + turn,
            corner: corner * scale, fontSize: fontSize * scale
        )
    }

    /// The page point of the point (lx, ly) in the shape's own frame: origin at (x, y), turned by [angle] about it.
    public func toPage(_ lx: Float, _ ly: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        return (x + lx * c - ly * s, y + lx * s + ly * c)
    }

    /// The other way: where a page point is in the shape's own frame.
    public func toLocal(_ px: Float, _ py: Float) -> (Float, Float) {
        let c = cos(angle); let s = sin(angle)
        let dx = px - x; let dy = py - y
        return (dx * c + dy * s, -dx * s + dy * c)
    }

    /// Is the page point inside the shape or within about [tol] of it? (Sampled round the point, which is close enough for aiming.)
    public func near(_ px: Float, _ py: Float, _ tol: Float) -> Bool {
        if contains(px, py) { return true }
        let d = tol * 0.7
        let around: [(Float, Float)] = [(tol, 0), (-tol, 0), (0, tol), (0, -tol), (d, d), (d, -d), (-d, d), (-d, -d)]
        return around.contains { contains(px + $0.0, py + $0.1) }
    }

    public var center: (Float, Float) { toPage(width / 2, height / 2) }

    /// The four corners of the box on the page, clockwise from the top left.
    public func corners() -> [(Float, Float)] { [toPage(0, 0), toPage(width, 0), toPage(width, height), toPage(0, height)] }

    /// A polygon's corners in the shape's own frame.
    private func local() -> [(Float, Float)] { vertices.map { ($0.0 * width, $0.1 * height) } }

    /// Is the page point inside the shape (its outline included)?
    public func contains(_ px: Float, _ py: Float) -> Bool {
        let (lx, ly) = toLocal(px, py)
        switch kind {
        case .rect: return lx >= 0 && lx <= width && ly >= 0 && ly <= height
        case .ellipse:
            let a = (lx - width / 2) / (width / 2); let b = (ly - height / 2) / (height / 2)
            return a * a + b * b <= 1
        case .polygon: return Fill.insideRing(local(), lx, ly)
        }
    }

    /// Where the outline is along the line from the shape's centre towards the page point (tx, ty): the farthest
    /// place the line crosses it. The centre itself if the point is the centre (or a polygon has no corners).
    public func outlineToward(_ tx: Float, _ ty: Float) -> (Float, Float) {
        let (cx, cy) = center
        let (lx, ly) = toLocal(tx, ty)
        let hw = width / 2; let hh = height / 2
        let dx = lx - hw; let dy = ly - hh
        if dx == 0 && dy == 0 { return (cx, cy) }
        let t: Float
        switch kind {
        case .rect: t = 1 / max(abs(dx) / hw, abs(dy) / hh)
        case .ellipse: t = 1 / ((dx / hw) * (dx / hw) + (dy / hh) * (dy / hh)).squareRoot()
        case .polygon:
            guard let f = farthestCrossing(dx, dy) else { return (cx, cy) }
            t = f
        }
        return toPage(hw + dx * t, hh + dy * t)
    }

    /// t so the point (hw + dx*t, hh + dy*t) is on the polygon, the largest such t, or null.
    private func farthestCrossing(_ dx: Float, _ dy: Float) -> Float? {
        let pts = local()
        let ox = width / 2; let oy = height / 2
        var best: Float? = nil
        for i in pts.indices {
            let (ax, ay) = pts[i]
            let (bx, by) = pts[(i + 1) % pts.count]
            let ex = bx - ax; let ey = by - ay
            let den = dx * ey - dy * ex
            if den == 0 { continue } // parallel
            let t = ((ax - ox) * ey - (ay - oy) * ex) / den
            let u = ((ax - ox) * dy - (ay - oy) * dx) / den
            if t > 0 && u >= 0 && u <= 1 && (best == nil || t > best!) { best = t }
        }
        return best
    }

    /// Index of the smallest value, the first on a tie (Kotlin's withIndex().minByOrNull).
    private static func minIndex(_ v: [Float]) -> Int {
        var bi = 0
        for i in 1..<v.count where v[i] < v[bi] { bi = i }
        return bi
    }

    /// The nearest point of the outline to a point in the shape's own frame (the point itself if it is on it).
    private func nearestLocal(_ lx: Float, _ ly: Float) -> (Float, Float) {
        let w = width; let h = height
        switch kind {
        case .rect:
            let cx = lx.coerceIn(0, w); let cy = ly.coerceIn(0, h)
            if cx != lx || cy != ly { return (cx, cy) } // outside: the nearest point of the box is on its edge
            switch Shape.minIndex([lx, w - lx, ly, h - ly]) { case 0: return (0, ly); case 1: return (w, ly); case 2: return (lx, 0); default: return (lx, h) }
        case .ellipse:
            let dx = lx - w / 2; let dy = ly - h / 2
            let k = ((dx / (w / 2)) * (dx / (w / 2)) + (dy / (h / 2)) * (dy / (h / 2))).squareRoot()
            return k == 0 ? (w / 2, 0) : (w / 2 + dx / k, h / 2 + dy / k)
        case .polygon:
            let pts = local()
            if pts.isEmpty { return (w / 2, h / 2) }
            var best = pts[0]; var bestD = Float.greatestFiniteMagnitude
            for i in pts.indices {
                let (ax, ay) = pts[i]; let (bx, by) = pts[(i + 1) % pts.count]
                let dx = bx - ax; let dy = by - ay
                let len2 = dx * dx + dy * dy
                let t: Float = len2 == 0 ? 0 : (((lx - ax) * dx + (ly - ay) * dy) / len2).coerceIn(0, 1)
                let qx = ax + t * dx; let qy = ay + t * dy
                let d = (qx - lx) * (qx - lx) + (qy - ly) * (qy - ly)
                if d < bestD { bestD = d; best = (qx, qy) }
            }
            return best
        }
    }

    /// The spot on the outline nearest the page point, as fractions of the box (0 to 1 each way).
    public func nearestOutline(_ px: Float, _ py: Float) -> (Float, Float) {
        let (lx, ly) = toLocal(px, py)
        let (x, y) = nearestLocal(lx, ly)
        return (width == 0 ? 0 : x / width, height == 0 ? 0 : y / height)
    }

    /// The page point at fractions ([fx], [fy]) of the box.
    public func spot(_ fx: Float, _ fy: Float) -> (Float, Float) { toPage(fx * width, fy * height) }

    /// The spots on the outline that a connector snaps to, as box fractions: the middle of each side (of a polygon, each edge).
    public func snapSpots() -> [(Float, Float)] {
        switch kind {
        case .rect, .ellipse: return [(0.5, 0), (1, 0.5), (0.5, 1), (0, 0.5)]
        case .polygon:
            return vertices.indices.map { i in
                let (ax, ay) = vertices[i]; let (bx, by) = vertices[(i + 1) % vertices.count]
                return ((ax + bx) / 2, (ay + by) / 2)
            }
        }
    }

    /// The unit direction pointing out of the shape at the outline spot nearest the page point, on the page.
    public func outwardAt(_ px: Float, _ py: Float) -> (Float, Float) {
        let (lx0, ly0) = toLocal(px, py)
        let (lx, ly) = nearestLocal(lx0, ly0)
        let w = width; let h = height
        var nx: Float; var ny: Float
        switch kind {
        case .rect:
            let d = [lx, w - lx, ly, h - ly].map { abs($0) }
            switch Shape.minIndex(d) { case 0: nx = -1; ny = 0; case 1: nx = 1; ny = 0; case 2: nx = 0; ny = -1; default: nx = 0; ny = 1 }
        case .ellipse:
            nx = (lx - w / 2) / ((w / 2) * (w / 2)); ny = (ly - h / 2) / ((h / 2) * (h / 2))
        case .polygon:
            let pts = local()
            nx = 0; ny = -1
            var bestD = Float.greatestFiniteMagnitude
            for i in pts.indices {
                let (ax, ay) = pts[i]; let (bx, by) = pts[(i + 1) % pts.count]
                let dx = bx - ax; let dy = by - ay
                let len2 = dx * dx + dy * dy
                if len2 == 0 { continue }
                let t = (((lx - ax) * dx + (ly - ay) * dy) / len2).coerceIn(0, 1)
                let d = (ax + t * dx - lx) * (ax + t * dx - lx) + (ay + t * dy - ly) * (ay + t * dy - ly)
                if d >= bestD { continue }
                bestD = d
                let len = len2.squareRoot()
                var ex = dy / len; var ey = -dx / len
                if Fill.insideRing(pts, lx + ex * 2, ly + ey * 2) { ex = -ex; ey = -ey } // point away from the inside
                nx = ex; ny = ey
            }
        }
        let len = (nx * nx + ny * ny).squareRoot()
        if len == 0 { return (0, -1) }
        nx /= len; ny /= len
        let c = cos(angle); let s = sin(angle)
        return (nx * c - ny * s, nx * s + ny * c)
    }

    /// The middle of side [anchor] of the box (1 top, 2 right, 3 bottom, 4 left), on the page.
    public func sideMiddle(_ anchor: Int) -> (Float, Float) {
        switch anchor {
        case 1: return toPage(width / 2, 0)
        case 2: return toPage(width, height / 2)
        case 3: return toPage(width / 2, height)
        default: return toPage(0, height / 2)
        }
    }

    /// Where a connector end with [anchor] (see ink.proto) sits: for 1 to 4 on the outline towards that side; otherwise null.
    public func anchorPoint(_ anchor: Int) -> (Float, Float)? {
        if (1...4).contains(anchor) { let m = sideMiddle(anchor); return outlineToward(m.0, m.1) }
        return nil
    }
}

/// The premade shapes. Each is a kind and, for a polygon, its corners as fractions of the box.
public enum ShapePreset: CaseIterable, Hashable {
    case rectangle, square, rounded, ellipse, circle, triangle, diamond, parallelogram, pentagon, hexagon, star, arrow

    public var kind: ShapeKind {
        switch self {
        case .rectangle, .square, .rounded: return .rect
        case .ellipse, .circle: return .ellipse
        default: return .polygon
        }
    }

    public var vertices: [(Float, Float)] {
        switch self {
        case .triangle: return [(0.5, 0), (1, 1), (0, 1)]
        case .diamond: return [(0.5, 0), (1, 0.5), (0.5, 1), (0, 0.5)]
        case .parallelogram: return [(0.25, 0), (1, 0), (0.75, 1), (0, 1)]
        case .pentagon: return ShapePreset.PENTAGON
        case .hexagon: return ShapePreset.HEXAGON
        case .star: return ShapePreset.STAR
        case .arrow: return [(0, 0.3), (0.6, 0.3), (0.6, 0), (1, 0.5), (0.6, 1), (0.6, 0.7), (0, 0.7)]
        default: return []
        }
    }

    public var rounded: Bool { self == .rounded }
    public var locked: Bool { self == .square || self == .circle }

    /// A new shape of this kind filling the box at (x, y), [width] by [height] ([locked] presets, a square and a circle, are made equal by the caller).
    public func make(_ id: String, _ x: Float, _ y: Float, _ width: Float, _ height: Float, lineWidth: Float = 40, color: UInt32 = 0, fill: UInt32 = 0) -> Shape {
        Shape(id, kind, x, y, width, height, angle: 0, color: color, lineWidth: lineWidth, dashed: false, fill: fill,
              corner: rounded ? min(width, height) * 0.2 : 0, vertices: vertices)
    }

    // Kotlin builds these once, as the enum's entries are made; static lets do the same.
    private static let PENTAGON = regular(5, -Double.pi / 2)
    private static let HEXAGON = regular(6, 0.0)
    private static let STAR = star()

    /// A regular polygon with [n] corners, starting at [start] radians, stretched to fill the box (0 to 1 each way).
    private static func regular(_ n: Int, _ start: Double) -> [(Float, Float)] {
        fit((0..<n).map { (k: Int) -> (Double, Double) in let a: Double = start + 2 * Double.pi * Double(k) / Double(n); return (cos(a), sin(a)) })
    }

    /// A five-pointed star, point up.
    private static func star() -> [(Float, Float)] {
        fit((0..<10).map { k in
            let r = k % 2 == 0 ? 1.0 : 0.38
            let a = -Double.pi / 2 + Double.pi * Double(k) / 5
            return (r * cos(a), r * sin(a))
        })
    }

    private static func fit(_ p: [(Double, Double)]) -> [(Float, Float)] {
        let x0 = p.map { $0.0 }.min()!; let x1 = p.map { $0.0 }.max()!
        let y0 = p.map { $0.1 }.min()!; let y1 = p.map { $0.1 }.max()!
        return p.map { (Float(($0.0 - x0) / (x1 - x0)), Float(($0.1 - y0) / (y1 - y0))) }
    }
}

/// Editing a shape's geometry with handles: a polygon's corners, a rectangle's corner radius. Pure maths.
public enum ShapeEdit {
    /// A line to draw while something snaps, in page units.
    public final class Guide {
        public let x1: Float, y1: Float, x2: Float, y2: Float
        public init(_ x1: Float, _ y1: Float, _ x2: Float, _ y2: Float) { self.x1 = x1; self.y1 = y1; self.x2 = x2; self.y2 = y2 }
    }

    public final class Edited {
        public let shape: Shape
        public let guides: [Guide]
        public init(_ shape: Shape, _ guides: [Guide]) { self.shape = shape; self.guides = guides }
    }

    /// Where a corner-radius handle sits for radius r: on the way in from the corner, [inset] further so it clears the resize handle.
    public static func cornerHandle(_ s: Shape, _ inset: Float) -> (Float, Float) {
        let k = s.corner * 0.2929 + inset // the middle of the rounded corner is 0.29 of the radius in from each side
        return s.toPage(k, k)
    }

    /// Polygon corner [index] dragged to the page point, which may be outside the box (the box grows to take it in), and snaps (within [tol] page units)
    /// to the sides and middle lines of the box and to the x or y of the other corners, with a guide for each snap.
    public static func moveVertex(_ s: Shape, _ index: Int, _ px: Float, _ py: Float, _ tol: Float) -> Edited {
        if s.kind != .polygon || !s.vertices.indices.contains(index) || s.width <= 0 || s.height <= 0 { return Edited(s, []) }
        let (lx, ly) = s.toLocal(px, py)
        var fx = lx / s.width // may be outside 0 to 1: the box then grows to take the corner in
        var fy = ly / s.height
        let others = s.vertices.enumerated().filter { $0.offset != index }.map { $0.element }
        // Candidates: (the line's value, the other corner it comes from or null for a side or middle line).
        typealias Cand = (Float, (Float, Float)?)
        func pick(_ v: Float, _ size: Float, _ from: [Cand]) -> Cand? {
            guard var best = from.first else { return nil }
            for c in from.dropFirst() where abs(c.0 - v) < abs(best.0 - v) { best = c }
            return abs(best.0 - v) * size <= tol ? best : nil
        }
        let lines: [Float] = [0, 0.5, 1]
        let sx = pick(fx, s.width, others.map { ($0.0, $0) as Cand } + lines.map { ($0, nil) as Cand })
        let sy = pick(fy, s.height, others.map { ($0.1, $0) as Cand } + lines.map { ($0, nil) as Cand })
        if let it = sx { fx = it.0 }
        if let it = sy { fy = it.0 }
        var guides: [Guide] = []
        func line(_ a: (Float, Float), _ b: (Float, Float)) {
            let p = s.spot(a.0, a.1); let q = s.spot(b.0, b.1)
            guides.append(Guide(p.0, p.1, q.0, q.1))
        }
        if let it = sx { line((fx, fy), it.1 != nil ? (fx, it.1!.1) : (fx, fy < 0.5 ? 1 : 0)) }
        if let it = sy { line((fx, fy), it.1 != nil ? (it.1!.0, fy) : (fx < 0.5 ? 1 : 0, fy)) }
        var moved = s.vertices
        moved[index] = (fx, fy)
        return Edited(reframed(s, moved), guides)
    }

    /// The shape with corners [v] (fractions of its box, which may lie outside it), its box grown (never shrunk) to take
    /// them all in. Every corner keeps its place on the page, so the outline is what [v] says.
    private static func reframed(_ s: Shape, _ v: [(Float, Float)]) -> Shape {
        let w = s.width; let h = s.height
        let l = min(0, v.map { $0.0 }.min()! * w); let t = min(0, v.map { $0.1 }.min()! * h)
        let r = max(w, v.map { $0.0 }.max()! * w); let b = max(h, v.map { $0.1 }.max()! * h)
        if l == 0 && t == 0 && r == w && b == h { return s.copy(vertices: v) }
        let (nx, ny) = s.toPage(l, t) // the new top-left corner, turned with the shape
        return s.copy(x: nx, y: ny, width: r - l, height: b - t, vertices: v.map { ((($0.0 * w - l) / (r - l)), (($0.1 * h - t) / (b - t))) })
    }

    /// The rectangle's corner radius for a handle dragged to the page point (0 up to half the shorter side); a tiny one snaps to square.
    public static func setCorner(_ s: Shape, _ px: Float, _ py: Float, _ inset: Float, _ tol: Float) -> Shape {
        if s.kind != .rect { return s }
        let (lx, ly) = s.toLocal(px, py)
        let r = (((lx - inset) + (ly - inset)) / 2 / 0.2929).coerceIn(0, min(s.width, s.height) / 2)
        return s.copy(corner: r <= tol ? 0 : r)
    }
}
