import Foundation

// Pure camera maths for the Nexus canvas. A view draws a world point (wx, wy) at
// screen (width/2 + x + wx*scale, height/2 + y + wy*scale), so x and y are the
// world offset of the screen centre.

public struct NexusView: Equatable {
    public var scale: Double
    public var x: Double
    public var y: Double
    public init(_ scale: Double, _ x: Double, _ y: Double) { self.scale = scale; self.x = x; self.y = y }
}

public enum NexusCamera {
    // Focus animations run a little under the label fade so the label lands with the view.
    public static let FOCUS_MS = 650
    public static let LABEL_MS = 220

    // Cubic ease-in-out. Values outside 0..1 are clamped so a tween can be driven
    // past its ends without overshooting.
    public static func easeInOut(_ t: Double) -> Double {
        let c = t <= 0.0 ? 0.0 : (t >= 1.0 ? 1.0 : t)
        return c < 0.5 ? 4 * c * c * c : 1 - pow(-2 * c + 2, 3.0) / 2
    }

    // Tweens between two views. The scale moves geometrically so a zoom feels even
    // all the way through, and the world point under the screen centre moves in a
    // straight line, which keeps the pan linear in world space.
    public static func tweenView(_ from: NexusView, _ to: NexusView, _ t: Double) -> NexusView {
        let e = easeInOut(t)
        if e <= 0.0 { return NexusView(from.scale, from.x, from.y) }
        if e >= 1.0 { return NexusView(to.scale, to.x, to.y) }
        let scale = from.scale * pow(to.scale / from.scale, e)
        let fromX = -from.x / from.scale
        let fromY = -from.y / from.scale
        let toX = -to.x / to.scale
        let toY = -to.y / to.scale
        let cx = fromX + (toX - fromX) * e
        let cy = fromY + (toY - fromY) * e
        return NexusView(scale, -cx * scale, -cy * scale)
    }

    // The view that puts world point (px, py) at `scale`, `offsetX` pixels left of
    // the screen centre.
    public static func focusView(_ px: Double, _ py: Double, _ scale: Double, _ offsetX: Double = 0.0) -> NexusView {
        NexusView(scale, -offsetX - px * scale, -py * scale)
    }
}

/// The view that fits the world points [xs], [ys] into a stage w by h (points) with [pad] round them, centred [offsetX] left of
/// the stage's middle: how the Nexus shows a whole path when it is picked. One point is shown at scale 2; no points, nil.
public func fitPoints(_ xs: [Double], _ ys: [Double], _ w: Double, _ h: Double, _ pad: Double, offsetX: Double = 0.0) -> NexusView? {
    guard let x0 = xs.min(), let x1 = xs.max(), let y0 = ys.min(), let y1 = ys.max(), xs.count == ys.count, w > 0, h > 0 else { return nil }
    let room = max(w - 2 * pad - 2 * abs(offsetX), 1.0)
    let s = xs.count == 1 ? 2.0 : (0.85 * min(room / max(x1 - x0, 1.0), max(h - 2 * pad, 1.0) / max(y1 - y0, 1.0))).coerceIn(0.15, 3.0)
    return NexusCamera.focusView((x0 + x1) / 2, (y0 + y1) / 2, s, offsetX)
}
