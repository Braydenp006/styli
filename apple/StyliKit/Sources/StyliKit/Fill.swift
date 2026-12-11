import Foundation

/// Paint poured into a closed area: filled [rings] (the first is the outside, any others are holes; a point is
/// inside if it is inside an odd number of rings). Only colour: it does not follow the lines that closed it.
/// [color] is 0xAARRGGBB as on a light page. Never changes once made. Units are page units.
/// A class: Kotlin compares fills by identity, and so does this port.
public final class Fill: Equatable {
    public let id: String
    public let color: UInt32
    public let rings: [[(Float, Float)]]

    public init(_ id: String, _ color: UInt32, _ rings: [[(Float, Float)]]) { self.id = id; self.color = color; self.rings = rings }

    /// Kotlin's default equals: the same object.
    public static func == (a: Fill, b: Fill) -> Bool { a === b }

    public func copy(color: UInt32? = nil) -> Fill { Fill(id, color ?? self.color, rings) }

    public func map(_ m: Affine) -> Fill { Fill(id, color, rings.map { r in r.map { (x, y) in (m.x(x, y), m.y(x, y)) } }) }

    public func contains(_ px: Float, _ py: Float) -> Bool { rings.filter { Fill.insideRing($0, px, py) }.count % 2 == 1 }

    /// The box round all the rings.
    public func box() -> Box? {
        let all = rings.flatMap { $0 }
        if all.isEmpty { return nil }
        return Box(Double(all.map { $0.0 }.min()!), Double(all.map { $0.1 }.min()!), Double(all.map { $0.0 }.max()!), Double(all.map { $0.1 }.max()!))
    }

    /// Is (px, py) inside the closed ring (the last point joins the first)?
    public static func insideRing(_ ring: [(Float, Float)], _ px: Float, _ py: Float) -> Bool {
        var inside = false
        var j = ring.count - 1
        for i in ring.indices {
            let (xi, yi) = ring[i]
            let (xj, yj) = ring[j]
            if (yi > py) != (yj > py) && px < (xj - xi) * (py - yi) / (yj - yi) + xi { inside = !inside }
            j = i
        }
        return inside
    }
}
