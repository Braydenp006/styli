import Foundation

/// How scrolling works over several pages. SEAMLESS: one surface you scroll freely across, and no pulling to add pages.
/// GRID: while a page is fitted to the screen the scroll is locked to one direction at a time and keeps to the row or
/// column of the page you are on, snapping to pages; pulling past the end of that row or column adds a page.
public enum ScrollMode: CaseIterable { case seamless, grid }

/// What a finished pull does.
public enum Turn: CaseIterable { case none, add }

/// Pure rules for pulling past the end of a row or column of pages with a finger.
public enum PageTurn {
    /// How far a pull must go: 40 mm, in page units (and then it is held for a moment: see the view).
    public static let PULL = 4000.0

    /// What happens when a pull of [pull] page units past the end of a row or column is let go: a short one nothing, a long one adds a page.
    public static func decide(_ pull: Double) -> Turn { pull >= PULL ? .add : .none }

    /// Kotlin's sign(): -1.0, 0.0 or 1.0 (NaN stays NaN).
    private static func sign(_ d: Double) -> Double { d.isNaN ? .nan : (d > 0 ? 1.0 : (d < 0 ? -1.0 : d)) }

    /// The pull on one axis after a finger move of [d] along it, of which [leftover] could not move the page (it
    /// was at its edge). Moving back eases the pull off, and never past zero.
    public static func pull(_ old: Double, _ d: Double, _ leftover: Double) -> Double {
        if old != 0.0 && sign(d) != sign(old) {
            let v = old + d
            return sign(v) == sign(old) ? v : 0.0
        }
        return old + leftover
    }

    /// The part of a pull to show and to act on: only the longer axis. A little sideways drift in a vertical scroll
    /// (a finger is never straight) must neither move the page sideways nor count as a pull.
    public static func dominant(_ x: Double, _ y: Double) -> (Double, Double) { abs(y) >= abs(x) ? (0.0, y) : (x, 0.0) }

    /// Which page a pull is for and how far: the finger offsets (x, y) past the edges, as screen distances. The
    /// longer axis wins. A finger dragged up is for the page below, left for the page to the right, down for
    /// the page above, right for the page to the left. Null when there is no pull.
    public static func direction(_ x: Double, _ y: Double) -> (Dir, Double)? {
        if x == 0.0 && y == 0.0 { return nil }
        if abs(y) >= abs(x) { return (y < 0 ? .down : .up, abs(y)) }
        return (x < 0 ? .right : .left, abs(x))
    }
}
