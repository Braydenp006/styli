import Foundation

/// One recorded pen point, in page units. [t] is milliseconds since the stroke's first point, [p] is 0 to 1.
public struct Pt: Equatable, Hashable {
    public var x: Float
    public var y: Float
    public var t: Int
    public var p: Float

    public init(_ x: Float, _ y: Float, _ t: Int, _ p: Float) {
        self.x = x; self.y = y; self.t = t; self.p = p
    }

    public func copy(x: Float? = nil, y: Float? = nil, t: Int? = nil, p: Float? = nil) -> Pt {
        Pt(x ?? self.x, y ?? self.y, t ?? self.t, p ?? self.p)
    }
}

/// What an eraser may touch. ALL is everything on the page; the others pick one kind. A straight line is a stroke of
/// exactly two points (the line tool, the ruler and auto-straightening make those).
public enum EraseOnly: CaseIterable, Hashable {
    case all, ink, highlights, lines, textBoxes, shapes, connectors, tables, fills

    /// May this stroke be erased?
    public func matches(_ item: Item) -> Bool {
        switch self {
        case .all: return true
        case .ink: return item.tool == .pen || item.tool == .dotted
        case .highlights: return item.tool == .highlighter
        case .lines: return item.pts.count == 2
        default: return false
        }
    }

    // Kotlin calls these texts, shapes, connectors, tables, fills and highlights; Swift cannot give a property the name of a case.
    public var takesTexts: Bool { self == .all || self == .textBoxes }
    public var takesShapes: Bool { self == .all || self == .shapes }
    public var takesConnectors: Bool { self == .all || self == .connectors }
    public var takesTables: Bool { self == .all || self == .tables }
    public var takesFills: Bool { self == .all || self == .fills }
    public var takesHighlights: Bool { self == .all || self == .highlights }
}

/// The filter the screen offers: any mix of kinds. Nothing ticked, or [EraseOnly.ALL] ticked, means everything.
extension Set where Element == EraseOnly {
    private func everything() -> Bool { isEmpty || contains(.all) }
    public func matches(_ item: Item) -> Bool { everything() || contains { $0.matches(item) } }
    public var texts: Bool { everything() || contains(.textBoxes) }
    public var shapes: Bool { everything() || contains(.shapes) }
    public var connectors: Bool { everything() || contains(.connectors) }
    public var tables: Bool { everything() || contains(.tables) }
    public var fills: Bool { everything() || contains(.fills) }
    public var highlights: Bool { everything() || contains(.highlights) } // a highlight on a PDF's words counts as a highlight
}

/// Pure maths for the eraser. A "disc" is the eraser: centre (cx, cy), radius r, in page units.
public enum EraseGeometry {

    /// Does the disc touch the path?
    /// Can a disc at (cx, cy) of radius r touch anything inside [box] (left, top, right, bottom)? A quick test before [hits].
    public static func near(_ box: [Float], _ cx: Float, _ cy: Float, _ r: Float) -> Bool {
        cx >= box[0] - r && cx <= box[2] + r && cy >= box[1] - r && cy <= box[3] + r
    }

    public static func hits(_ pts: [Pt], _ cx: Float, _ cy: Float, _ r: Float) -> Bool {
        if pts.count == 1 { return hypot(pts[0].x - cx, pts[0].y - cy) <= r }
        if pts.count < 2 { return false }
        for i in 1..<pts.count where distToSegment(pts[i - 1], pts[i], cx, cy) <= r { return true }
        return false
    }

    /// Cuts the part of the path that is inside the disc away. Returns null when the disc does not touch the
    /// path (nothing to do), otherwise the pieces that are left (maybe none). A piece is at least two points;
    /// a lone leftover point is a dot nobody drew, so it is dropped. Cut ends sit exactly on the disc's edge.
    public static func cut(_ pts: [Pt], _ cx: Float, _ cy: Float, _ r: Float) -> [[Pt]]? {
        if !hits(pts, cx, cy, r) { return nil }
        if pts.count == 1 { return [] } // a dot the disc touched
        var runs: [[Pt]] = []
        var cur: [Pt] = []
        func close() {
            if cur.count >= 2 { runs.append(cur) }
            cur = []
        }
        if !inside(pts[0], cx, cy, r) { cur.append(pts[0]) }
        for i in 1..<pts.count {
            let a = pts[i - 1]
            let b = pts[i]
            guard let span = overlap(a, b, cx, cy, r) else {
                cur.append(b) // a segment outside the disc (a was added already)
                continue
            }
            let (t0, t1) = span
            if t0 > 0 { cur.append(lerp(a, b, t0)); close() } // a is outside: end the piece at the disc's edge
            else { close() } // a is inside
            if t1 < 1 { cur.append(lerp(a, b, t1)); cur.append(b) } // b is outside: a new piece starts at the edge
        }
        close()
        return runs
    }

    private static func inside(_ p: Pt, _ cx: Float, _ cy: Float, _ r: Float) -> Bool { hypot(p.x - cx, p.y - cy) <= r }

    private static func lerp(_ a: Pt, _ b: Pt, _ t: Float) -> Pt {
        Pt(a.x + (b.x - a.x) * t, a.y + (b.y - a.y) * t, a.t + Int(Float(b.t - a.t) * t), a.p + (b.p - a.p) * t)
    }

    private static func distToSegment(_ a: Pt, _ b: Pt, _ cx: Float, _ cy: Float) -> Float {
        let dx = b.x - a.x
        let dy = b.y - a.y
        let len2 = dx * dx + dy * dy
        let t: Float = len2 == 0 ? 0 : (((cx - a.x) * dx + (cy - a.y) * dy) / len2).coerceIn(0, 1)
        return hypot(a.x + t * dx - cx, a.y + t * dy - cy)
    }

    /// The part of segment a-b (as t from 0 to 1) that lies inside the disc, or null if none (or a bare touch).
    private static func overlap(_ a: Pt, _ b: Pt, _ cx: Float, _ cy: Float, _ r: Float) -> (Float, Float)? {
        let dx = Double(b.x - a.x)
        let dy = Double(b.y - a.y)
        let fx = Double(a.x - cx)
        let fy = Double(a.y - cy)
        let qa = dx * dx + dy * dy
        if qa == 0 { return fx * fx + fy * fy <= Double(r) * Double(r) ? (0, 1) : nil }
        let qb = 2 * (fx * dx + fy * dy)
        let qc = fx * fx + fy * fy - Double(r) * Double(r)
        let disc = qb * qb - 4 * qa * qc
        if disc <= 0 { return nil }
        let s = disc.squareRoot()
        let t0 = ((-qb - s) / (2 * qa)).coerceAtLeast(0.0)
        let t1 = ((-qb + s) / (2 * qa)).coerceAtMost(1.0)
        return t0 >= t1 ? nil : (Float(t0), Float(t1))
    }
}
