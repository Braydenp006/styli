import Foundation

/// The glide after a finger lets go of a scroll. The speed dies away smoothly (exponentially), and each step moves
/// by the exact distance covered in that time, so the page travels the same total distance at any frame rate.
/// Pure Kotlin; the view feeds it the time between frames.
public final class Fling {
    private var vx: Double
    private var vy: Double
    private let tau: Double

    private init(_ vx: Double, _ vy: Double, _ tau: Double) { self.vx = vx; self.vy = vy; self.tau = tau }

    /// Slow enough to stop.
    public var done: Bool { hypot(vx, vy) < Fling.STOP }

    /// How far to move (in pixels) over the next [dt] seconds.
    public func step(_ dt: Double) -> (Double, Double) {
        let k = exp(-dt / tau)
        let f = tau * (1 - k)
        let move = (vx * f, vy * f)
        vx *= k
        vy *= k
        return move
    }

    /// The page hit an edge sideways, or up and down: that speed is gone.
    public func stopX() { vx = 0.0 }
    public func stopY() { vy = 0.0 }

    /// The speed (pixels per second) falls to 1/e in this many seconds, at the normal intensity.
    public static let TAU = 0.35

    /// A release slower than this (pixels per second) does not glide.
    public static let START = 150.0

    /// A glide slower than this (pixels per second) has ended.
    public static let STOP = 30.0

    /// The release speed that makes a glide from [from] end on [target] instead of wherever it would have: the glide
    /// covers its speed times [tau] in all. Unchanged if there is no target, it lies the other way, or it would need
    /// a very different speed (then the glide is left to end where it ends).
    public static func landing(_ from: Double, _ v: Double, _ tau: Double, _ target: Double?) -> Double {
        guard let target = target, v != 0.0, tau > 0.0 else { return v }
        let d = target - from
        if d * v <= 0.0 { return v }
        let k = d / (v * tau)
        return (0.4...2.2).contains(k) ? v * k : v
    }

    /// The glide for a release at (vx, vy) pixels per second, or null if too slow to glide. [intensity] scales how
    /// far it carries (1 is normal, 2 twice as far, 0 or less does not glide at all).
    public static func start(_ vx: Double, _ vy: Double, _ intensity: Double = 1.0) -> Fling? {
        intensity > 0 && hypot(vx, vy) >= START ? Fling(vx, vy, TAU * intensity) : nil
    }
}
