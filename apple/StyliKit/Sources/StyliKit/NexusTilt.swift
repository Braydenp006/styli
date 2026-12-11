import Foundation

/// The tablet's tilt, as how far the notes, links and titles sit from where they would be level: at most [MAX_DP] against the
/// star chart, which stays put. The readings are TYPE_GRAVITY in m/s² on the device's natural axes, so [offset] turns them by
/// the screen's rotation before clamping.
public enum NexusTilt {
    static let MAX_DP: Float = 8
    static let DP_PER_G: Float = 40
    static let STEP_DP: Float = 0.25

    /// The screen offset in dp of the reading [gx], [gy] against the level reading [bx], [by] on a screen turned [rotation].
    public static func offset(_ gx: Float, _ gy: Float, _ bx: Float, _ by: Float, _ rotation: Int) -> (Float, Float) {
        let dx0 = (gx - bx) / 9.81 * DP_PER_G
        let dy0 = (gy - by) / 9.81 * DP_PER_G
        let (x, y): (Float, Float)
        switch rotation {
        case 1: (x, y) = (dy0, dx0)
        case 2: (x, y) = (dx0, -dy0)
        case 3: (x, y) = (-dy0, -dx0)
        default: (x, y) = (-dx0, dy0)
        }
        return (x.coerceIn(-MAX_DP, MAX_DP), y.coerceIn(-MAX_DP, MAX_DP))
    }

    /// Whether the offset [b] is far enough from [a] to be worth drawing: below [STEP_DP] a frame would look the same.
    public static func moved(_ a: (Float, Float), _ b: (Float, Float)) -> Bool {
        abs(a.0 - b.0) >= STEP_DP || abs(a.1 - b.1) >= STEP_DP
    }
}
