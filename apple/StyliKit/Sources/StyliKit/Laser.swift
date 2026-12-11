import Foundation

/// One dot of the laser's trail. [joined] means a line runs to it from the dot before (same drag). [alpha] is 0 to 1.
public struct LaserDot: Equatable, Hashable {
    public let x: Float
    public let y: Float
    public let alpha: Float
    public let joined: Bool
    public init(_ x: Float, _ y: Float, _ alpha: Float, _ joined: Bool) { self.x = x; self.y = y; self.alpha = alpha; self.joined = joined }
}

/// The laser pointer's trail: points that fade out after [FADE_MS]. Nothing here is saved.
public final class LaserTrail {
    private struct P { let x: Float; let y: Float; let t: Int; let joined: Bool }
    private var pts: [P] = []
    private var fresh = true // the next point starts a new drag

    public init() {}

    public func add(_ x: Float, _ y: Float, _ now: Int) { pts.append(P(x: x, y: y, t: now, joined: !fresh)); fresh = false }

    /// The pen lifted: the next point is not joined to the last.
    public func lift() { fresh = true }

    /// Drops the points that have faded out.
    public func prune(_ now: Int) { pts.removeAll { now - $0.t >= LaserTrail.FADE_MS } }

    public var isEmpty: Bool { pts.isEmpty }

    public func alive(_ now: Int) -> [LaserDot] {
        pts.filter { now - $0.t < LaserTrail.FADE_MS }.map { LaserDot($0.x, $0.y, 1 - Float(now - $0.t) / Float(LaserTrail.FADE_MS), $0.joined) }
    }

    public static let FADE_MS = 1000
}
