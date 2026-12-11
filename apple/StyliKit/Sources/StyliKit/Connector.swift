import Foundation

public enum Arrowhead: CaseIterable, Hashable { case none, open, filled, dot }

public enum Route: CaseIterable, Hashable { case straight, elbow, curve }

/// One end of a connector. With a [shape] it sits on that shape's outline: at the spot ([fx], [fy]), fractions of the
/// shape's box, when [anchor] is [SPOT]; where the line from the shape's centre towards side [anchor] (1 top, 2 right,
/// 3 bottom, 4 left) crosses it; or, with 0, towards the connector's other end. Without a shape it is the free point
/// ([x], [y]), which is also where an attached end was last written.
/// A struct: it never changes and nothing compares ends by identity.
public struct End: Equatable, Hashable {
    public let shape: String?
    public let anchor: Int
    public let x: Float
    public let y: Float
    public let fx: Float
    public let fy: Float

    public init(_ shape: String? = nil, _ anchor: Int = 0, _ x: Float = 0, _ y: Float = 0, _ fx: Float = 0, _ fy: Float = 0) {
        self.shape = shape; self.anchor = anchor; self.x = x; self.y = y; self.fx = fx; self.fy = fy
    }

    public func at(_ p: (Float, Float)) -> End { End(shape, anchor, p.0, p.1, fx, fy) }

    public static let SPOT = 5
}

/// Where a connector's two ends are on the page, and the direction each leaves its shape (null for a free end).
public final class Ends {
    public let a: (Float, Float)
    public let b: (Float, Float)
    public let da: (Float, Float)?
    public let db: (Float, Float)?
    public init(_ a: (Float, Float), _ b: (Float, Float), _ da: (Float, Float)?, _ db: (Float, Float)?) { self.a = a; self.b = b; self.da = da; self.db = db }
}

/// A line between two ends with an optional arrowhead at each, straight, with right angles or curved. Never changes once made. Units are page units.
/// A class: Kotlin compares connectors by identity, and so does this port.
public final class Connector: Equatable {
    public let id: String
    public let from: End
    public let to: End
    public let fromHead: Arrowhead
    public let toHead: Arrowhead
    public let color: UInt32
    public let lineWidth: Float
    public let dashed: Bool
    public let route: Route
    public let bend: Float
    public let via: [(Float, Float)]

    public init(
        _ id: String, _ from: End, _ to: End, fromHead: Arrowhead = .none, toHead: Arrowhead = .filled, color: UInt32 = 0,
        lineWidth: Float = 40, dashed: Bool = false, route: Route = .straight, bend: Float = 0, via: [(Float, Float)] = []
    ) {
        self.id = id; self.from = from; self.to = to; self.fromHead = fromHead; self.toHead = toHead; self.color = color
        self.lineWidth = lineWidth; self.dashed = dashed; self.route = route; self.bend = bend; self.via = via
    }

    /// Kotlin's default equals: the same object.
    public static func == (a: Connector, b: Connector) -> Bool { a === b }

    public func copy(
        from: End? = nil, to: End? = nil, fromHead: Arrowhead? = nil, toHead: Arrowhead? = nil,
        color: UInt32? = nil, lineWidth: Float? = nil, dashed: Bool? = nil, route: Route? = nil, bend: Float? = nil,
        via: [(Float, Float)]? = nil
    ) -> Connector {
        Connector(id, from ?? self.from, to ?? self.to, fromHead: fromHead ?? self.fromHead, toHead: toHead ?? self.toHead,
                  color: color ?? self.color, lineWidth: lineWidth ?? self.lineWidth, dashed: dashed ?? self.dashed,
                  route: route ?? self.route, bend: bend ?? self.bend, via: via ?? self.via)
    }

    /// The ends, following the shapes [shapeOf] finds (an end whose shape is gone stays where it was written).
    public func ends(_ shapeOf: (String) -> Shape?) -> Ends {
        let sa = from.shape.flatMap(shapeOf)
        let sb = to.shape.flatMap(shapeOf)
        // The ends that do not depend on the other one.
        func fixed(_ e: End, _ s: Shape?) -> (Float, Float)? {
            guard let s = s else { return (e.x, e.y) }
            if e.anchor == End.SPOT { return s.spot(e.fx, e.fy) }
            return s.anchorPoint(e.anchor)
        }
        let fa = fixed(from, sa)
        let fb = fixed(to, sb)
        let aimA = fa ?? sa!.center
        let aimB = fb ?? sb!.center
        let pa = fa ?? sa!.outlineToward(aimB.0, aimB.1)
        let pb = fb ?? sb!.outlineToward(aimA.0, aimA.1)
        return Ends(pa, pb, sa?.outwardAt(pa.0, pa.1), sb?.outwardAt(pb.0, pb.1))
    }

    /// The two end points on the page.
    public func resolve(_ shapeOf: (String) -> Shape?) -> ((Float, Float), (Float, Float)) { let e = ends(shapeOf); return (e.a, e.b) }

    /// The route as a polyline from the first end to the second (a curve is sampled finely).
    public func path(_ shapeOf: (String) -> Shape?) -> [(Float, Float)] { let e = ends(shapeOf); return Routes.path(route, e.a, e.da, e.b, e.db, bend, via) }

    /// The connector with one more bend point where [p] is, put on the nearest spot of the line, and which number it is
    /// (they run in order from the first end). The old single bend is used up by it.
    public func withPointAt(_ shapeOf: (String) -> Shape?, _ p: (Float, Float)) -> (Connector, Int) {
        let e = ends(shapeOf)
        let route = Routes.path(self.route, e.a, e.da, e.b, e.db, bend, via)
        let at = Routes.nearestOn(route, p)
        let s = Routes.arcAt(route, at)
        // Where it goes among the points there already: after the ones that lie earlier along the line.
        let k = via.filter { Routes.arcAt(route, Routes.nearestOn(route, $0)) < s }.count
        var v = via
        v.insert(at, at: k)
        return (copy(bend: 0, via: v), k)
    }

    /// The connector without bend point number [index].
    public func withoutPoint(_ index: Int) -> Connector { copy(bend: 0, via: via.enumerated().filter { $0.offset != index }.map { $0.element }) }
}

/// The maths of arrowheads.
public enum Arrow {
    /// How big a head is for a line [lineWidth] wide: five line widths, never under 3 mm.
    public static func size(_ lineWidth: Float) -> Float { max(lineWidth * 5, 300) }

    /// The two back corners of a head at [tip] on a line coming from [other]: [size] back, 25 degrees to either side.
    public static func wings(_ tip: (Float, Float), _ other: (Float, Float), _ size: Float) -> ((Float, Float), (Float, Float)) {
        let dx = other.0 - tip.0
        let dy = other.1 - tip.1
        let len = hypot(dx, dy)
        if len == 0 { return (tip, tip) }
        let ux = dx / len; let uy = dy / len // from the tip back along the line
        let c = Float(cos(25.0 * (Double.pi / 180))); let s = Float(sin(25.0 * (Double.pi / 180)))
        func turned(_ sign: Float) -> (Float, Float) { (tip.0 + size * (ux * c - sign * uy * s), tip.1 + size * (sign * ux * s + uy * c)) }
        return (turned(1), turned(-1))
    }
}

/// How a connector gets from one end to the other. Each end has a direction it leaves its shape in (null for a free
/// end, which leaves towards the other end). [bend] is how far the middle of the route is pushed from where it
/// would be: sideways for a curve, along the span for the middle segment of an elbow.
public enum Routes {
    /// How far an elbow runs straight out of a shape before it may turn (3 mm, less for a short span).
    private static let STUB: Float = 300
    private static let CURVE_STEPS = 48
    private static let LEG_STEPS = 24

    public typealias P = (Float, Float)

    private static func unit(_ from: P, _ to: P) -> P {
        let d = hypot(to.0 - from.0, to.1 - from.1)
        return d == 0 ? (1, 0) : ((to.0 - from.0) / d, (to.1 - from.1) / d)
    }

    /// The nearest of right, left, down and up.
    private static func axis(_ d: P) -> P { abs(d.0) >= abs(d.1) ? (d.0 >= 0 ? 1 : -1, 0) : (0, d.1 >= 0 ? 1 : -1) }

    public static func path(_ route: Route, _ a: P, _ da: P?, _ b: P, _ db: P?, _ bend: Float, _ via: [P] = []) -> [P] {
        if !via.isEmpty {
            switch route {
            case .straight: return [a] + via + [b]
            case .curve: return curveVia([a] + via + [b], da, db)
            case .elbow: return elbowVia([a] + via + [b], da, db)
            }
        }
        if route == .straight { return [a, b] }
        if route == .curve { return curve(a, da, b, db, bend) }
        return elbow(a, da, b, db, bend)
    }

    /// A smooth curve through every point of [q]: it leaves the first and enters the last along their directions.
    private static func curveVia(_ q: [P], _ da: P?, _ db: P?) -> [P] {
        let n = q.count
        func dist(_ i: Int, _ j: Int) -> Float { hypot(q[j].0 - q[i].0, q[j].1 - q[i].1) }
        let ua = da ?? unit(q[0], q[1])
        let ub = db ?? unit(q[n - 1], q[n - 2])
        var m: [P] = []
        m.append((ua.0 * 1.2 * dist(0, 1), ua.1 * 1.2 * dist(0, 1)))
        for i in 1..<(n - 1) { m.append((0.5 * (q[i + 1].0 - q[i - 1].0), 0.5 * (q[i + 1].1 - q[i - 1].1))) }
        m.append((-ub.0 * 1.2 * dist(n - 2, n - 1), -ub.1 * 1.2 * dist(n - 2, n - 1)))
        var out: [P] = []
        out.append(q[0])
        for i in 0..<(n - 1) { for s in 1...LEG_STEPS {
            let t = Float(s) / Float(LEG_STEPS); let t2 = t * t; let t3 = t2 * t
            let h00 = 2 * t3 - 3 * t2 + 1; let h10 = t3 - 2 * t2 + t; let h01 = -2 * t3 + 3 * t2; let h11 = t3 - t2
            let x = h00 * q[i].0 + h10 * m[i].0 + h01 * q[i + 1].0 + h11 * m[i + 1].0
            let y = h00 * q[i].1 + h10 * m[i].1 + h01 * q[i + 1].1 + h11 * m[i + 1].1
            out.append((x, y))
        } }
        return out
    }

    /// Right angles through the points of [q]: each bend point is a corner of the route. It leaves the first end
    /// straight out (a stub), then runs along that same direction to line up with the next point and turns to reach it,
    /// and so on, so the route is a staircase of corners and no bend point lies in the middle of a straight run. The
    /// last stretch comes in to the other end the way it faces.
    private static func elbowVia(_ q: [P], _ da: P?, _ db: P?) -> [P] {
        let a = q.first!; let b = q.last!
        let qa = axis(da ?? unit(a, q[1]))
        let alongX = qa.0 != 0 // the direction every run starts in
        func stub(_ from: P, _ to: P) -> Float { min(STUB, max(hypot(to.0 - from.0, to.1 - from.1) * 0.25, 100)) }
        let s0 = stub(a, q[1])
        var cur: P = (a.0 + qa.0 * s0, a.1 + qa.1 * s0)
        var pts: [P] = []
        pts.append(a); pts.append(cur)
        for i in 1..<(q.count - 1) {
            let v = q[i]
            pts.append(alongX ? (v.0, cur.1) : (cur.0, v.1)) // along, to line up with it...
            pts.append(v) // ...then across to it: a corner
            cur = v
        }
        let qb = axis(db ?? unit(b, cur))
        let s1 = stub(cur, b)
        let b1: P = (b.0 + qb.0 * s1, b.1 + qb.1 * s1)
        if (qb.0 != 0) != alongX { // it faces across our runs: along to line up, then straight in
            pts.append(alongX ? (b1.0, cur.1) : (cur.0, b1.1))
        } else if alongX { // it faces along them: along, across, along
            let xm = (cur.0 + b1.0) / 2
            pts.append((xm, cur.1)); pts.append((xm, b1.1))
        } else {
            let ym = (cur.1 + b1.1) / 2
            pts.append((cur.0, ym)); pts.append((b1.0, ym))
        }
        pts.append(b1); pts.append(b)
        return tidy(pts)
    }

    /// [p] with its x pulled onto the x of any of [others] within [tol], and likewise its y: so right-angle runs line up.
    public static func snapPoint(_ p: P, _ others: [P], _ tol: Float) -> P { snapPointWith(p, others, tol).p }

    /// The snapped point, and the points whose x and y it lined up with (for a guide line); null where it did not snap.
    public final class Snap {
        public let p: P
        public let xFrom: P?
        public let yFrom: P?
        public init(_ p: P, _ xFrom: P?, _ yFrom: P?) { self.p = p; self.xFrom = xFrom; self.yFrom = yFrom }
    }

    /// The first of [list] with the least [key] (Kotlin's minByOrNull).
    private static func minBy<T>(_ list: [T], _ key: (T) -> Float) -> T? {
        guard var best = list.first else { return nil }
        var bk = key(best)
        for x in list.dropFirst() { let k = key(x); if k < bk { best = x; bk = k } }
        return best
    }

    public static func snapPointWith(_ p: P, _ others: [P], _ tol: Float) -> Snap {
        let bx = minBy(others) { abs($0.0 - p.0) }.flatMap { abs($0.0 - p.0) <= tol ? $0 : nil }
        let by = minBy(others) { abs($0.1 - p.1) }.flatMap { abs($0.1 - p.1) <= tol ? $0 : nil }
        return Snap((bx?.0 ?? p.0, by?.1 ?? p.1), bx, by)
    }

    /// An elbow's [bend] pulled to centre the middle run, or to line it up with either end, when within [tol], and the coordinate it snapped to (x if the middle run is vertical, else y; null if it did not snap). Other routes are left alone.
    public static func snappedBend(_ route: Route, _ a: P, _ da: P?, _ b: P, _ db: P?, _ bend: Float, _ tol: Float) -> (Float, Float?) {
        if route != .elbow { return (bend, nil) }
        let p = plan(a, da, b, db)
        guard let onX = p.middleOnX else { return (bend, nil) }
        let targets = onX ? [p.base, a.0, b.0] : [p.base, a.1, b.1]
        let t = minBy(targets) { abs(p.base + bend - $0) }!
        return abs(p.base + bend - t) <= tol ? (t - p.base, t) : (bend, nil)
    }

    /// How far along [path] (its length up to there) the point [at], taken to be on it, is.
    public static func arcAt(_ path: [P], _ at: P) -> Float {
        var best = Float.greatestFiniteMagnitude; var along: Float = 0; var run: Float = 0
        if path.count < 2 { return 0 }
        for i in 1..<path.count {
            let (ax, ay) = path[i - 1]; let (bx, by) = path[i]
            let dx = bx - ax; let dy = by - ay
            let len = hypot(dx, dy)
            let t: Float = len == 0 ? 0 : (((at.0 - ax) * dx + (at.1 - ay) * dy) / (len * len)).coerceIn(0, 1)
            let d = hypot(ax + t * dx - at.0, ay + t * dy - at.1)
            if d < best { best = d; along = run + t * len }
            run += len
        }
        return along
    }

    /// The point of [path] nearest to [to].
    public static func nearestOn(_ path: [P], _ to: P) -> P {
        var best = path.first!; var bestD = Float.greatestFiniteMagnitude
        if path.count < 2 { return best }
        for i in 1..<path.count {
            let (ax, ay) = path[i - 1]; let (bx, by) = path[i]
            let dx = bx - ax; let dy = by - ay
            let len2 = dx * dx + dy * dy
            let t: Float = len2 == 0 ? 0 : (((to.0 - ax) * dx + (to.1 - ay) * dy) / len2).coerceIn(0, 1)
            let q: P = (ax + t * dx, ay + t * dy)
            let d = hypot(q.0 - to.0, q.1 - to.1)
            if d < bestD { bestD = d; best = q }
        }
        return best
    }

    private static func curve(_ a: P, _ da: P?, _ b: P, _ db: P?, _ bend: Float) -> [P] {
        let dist = hypot(b.0 - a.0, b.1 - a.1)
        if dist == 0 { return [a, b] }
        let ua = da ?? unit(a, b)
        let ub = db ?? unit(b, a)
        let k = dist * 0.4
        let px = -(b.1 - a.1) / dist; let py = (b.0 - a.0) / dist // across the chord
        let h = bend * 4 / 3 // a bend of h on both control points moves the middle of the curve by 3/4 of it
        let c1: P = (a.0 + ua.0 * k + px * h, a.1 + ua.1 * k + py * h)
        let c2: P = (b.0 + ub.0 * k + px * h, b.1 + ub.1 * k + py * h)
        return (0...CURVE_STEPS).map { i in
            let t = Float(i) / Float(CURVE_STEPS); let u = 1 - t
            let w0 = u * u * u; let w1 = 3 * u * u * t; let w2 = 3 * u * t * t; let w3 = t * t * t
            let x = w0 * a.0 + w1 * c1.0 + w2 * c2.0 + w3 * b.0
            let y = w0 * a.1 + w1 * c1.1 + w2 * c2.1 + w3 * b.1
            return (x, y)
        }
    }

    /// What an elbow is made of: the points after the stubs, the directions they leave in, and where the middle segment would sit.
    private struct Plan { let qa: P; let qb: P; let a1: P; let b1: P; let middleOnX: Bool?; let base: Float }

    private static func plan(_ a: P, _ da: P?, _ b: P, _ db: P?, _ stubA: Bool = true, _ stubB: Bool = true) -> Plan {
        let qa = axis(da ?? unit(a, b))
        let qb = axis(db ?? unit(b, a))
        let stub = min(STUB, max(hypot(b.0 - a.0, b.1 - a.1) * 0.25, 100))
        let a1: P = stubA ? (a.0 + qa.0 * stub, a.1 + qa.1 * stub) : a
        let b1: P = stubB ? (b.0 + qb.0 * stub, b.1 + qb.1 * stub) : b
        let aH = qa.0 != 0
        let bH = qb.0 != 0
        if aH && bH {
            return Plan(qa: qa, qb: qb, a1: a1, b1: b1, middleOnX: true, base: qa.0 == qb.0 ? (qa.0 > 0 ? max(a1.0, b1.0) : min(a1.0, b1.0)) : (a1.0 + b1.0) / 2)
        }
        if !aH && !bH {
            return Plan(qa: qa, qb: qb, a1: a1, b1: b1, middleOnX: false, base: qa.1 == qb.1 ? (qa.1 > 0 ? max(a1.1, b1.1) : min(a1.1, b1.1)) : (a1.1 + b1.1) / 2)
        }
        return Plan(qa: qa, qb: qb, a1: a1, b1: b1, middleOnX: nil, base: 0)
    }

    private static func elbow(_ a: P, _ da: P?, _ b: P, _ db: P?, _ bend: Float, _ stubA: Bool = true, _ stubB: Bool = true) -> [P] {
        let p = plan(a, da, b, db, stubA, stubB)
        var pts: [P] = []
        pts.append(a); pts.append(p.a1)
        switch p.middleOnX {
        case true?: let x = p.base + bend; pts.append((x, p.a1.1)); pts.append((x, p.b1.1))
        case false?: let y = p.base + bend; pts.append((p.a1.0, y)); pts.append((p.b1.0, y))
        case nil: pts.append(p.qa.0 != 0 ? (p.b1.0, p.a1.1) : (p.a1.0, p.b1.1)) // one turn
        }
        pts.append(p.b1); pts.append(b)
        return tidy(pts)
    }

    /// Without repeated points or points in the middle of a straight run.
    private static func tidy(_ p: [P]) -> [P] {
        var out: [P] = []
        for q in p where out.isEmpty || hypot(q.0 - out.last!.0, q.1 - out.last!.1) > 0.5 { out.append(q) }
        var i = 1
        while i < out.count - 1 {
            let (ax, ay) = out[i - 1]; let (bx, by) = out[i]; let (cx, cy) = out[i + 1]
            if abs((bx - ax) * (cy - by) - (by - ay) * (cx - bx)) < 1 { out.remove(at: i) } else { i += 1 }
        }
        return out
    }

    /// The middle of a route by length: where the bend handle sits.
    public static func middle(_ path: [P]) -> P {
        if path.count < 2 { return path.first ?? (0, 0) }
        var sum = 0.0 // in Double, as the Kotlin's sumOf; one step at a time so the type-checker keeps up
        for i in 1..<path.count {
            let dx: Float = path[i].0 - path[i - 1].0, dy: Float = path[i].1 - path[i - 1].1
            sum += Double(hypot(dx, dy))
        }
        let total = Float(sum)
        var left = total / 2
        for i in 1..<path.count {
            let len = hypot(path[i].0 - path[i - 1].0, path[i].1 - path[i - 1].1)
            if len >= left && len > 0 { let t = left / len; return (path[i - 1].0 + (path[i].0 - path[i - 1].0) * t, path[i - 1].1 + (path[i].1 - path[i - 1].1) * t) }
            left -= len
        }
        return path.last!
    }

    /// The [bend] that puts the middle of the route at the dragged point [to] (0 for a straight line, or an elbow with one turn).
    public static func bendFor(_ route: Route, _ a: P, _ da: P?, _ b: P, _ db: P?, _ to: P) -> Float {
        switch route {
        case .straight: return 0
        case .curve:
            let dist = hypot(b.0 - a.0, b.1 - a.1)
            if dist == 0 { return 0 }
            let flat = curve(a, da, b, db, 0)[CURVE_STEPS / 2] // the middle with no bend
            let px = -(b.1 - a.1) / dist; let py = (b.0 - a.0) / dist
            return (to.0 - flat.0) * px + (to.1 - flat.1) * py
        case .elbow:
            let p = plan(a, da, b, db)
            switch p.middleOnX { case true?: return to.0 - p.base; case false?: return to.1 - p.base; case nil: return 0 }
        }
    }
}
