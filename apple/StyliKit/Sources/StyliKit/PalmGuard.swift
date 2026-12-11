import Foundation

/// Palm rejection: tells a hand resting on the glass apart from a finger that means to move the page.
///
/// Four rules, all fed by [InkCanvasView] with what the screen reports (times in milliseconds, sizes in pixels):
/// - **Pen nearby.** While the pen hovers over the screen or touches it, and for [GRACE_MS] after it goes, a finger
///   that lands is taken for the hand holding the pen.
/// - **Size.** A touch wider than [PALM_MM] is a palm at any time (only when the screen reports a size at all).
/// - **Android's own check.** A touch the system cancels as a palm does nothing (handled in the view).
/// - **Undo the slide.** When the pen lands while a finger that landed less than [UNDO_MS] ago is still on the glass,
///   that finger was a palm after all, and what it moved is put back ([penDown] says so).
///
/// No Android types, so it is unit tested on its own.
public final class PalmGuard {
    /// How wide a touch is, in screen pixels, before it counts as a palm (see [palmPx]).
    private let palmPx: Float
    private var hovering = false
    private var touching = false
    private var penGoneAt = PalmGuard.NEVER // when the pen last stopped hovering or touching
    private var fingerAt = PalmGuard.NEVER // when the finger gesture still on the glass began

    public init(_ palmPx: Float) { self.palmPx = palmPx }

    /// The pen came into hover range (or moved there): true, or went out of it: false.
    public func penHover(_ near: Bool, _ at: Int) {
        if hovering && !near && !touching { penGoneAt = at }
        hovering = near
    }

    /// The pen touched down. True if a finger gesture that began just before should be undone (it was the palm).
    public func penDown(_ at: Int) -> Bool {
        touching = true
        let undo = fingerAt != PalmGuard.NEVER && (0...PalmGuard.UNDO_MS).contains(at - fingerAt)
        fingerAt = PalmGuard.NEVER
        return undo
    }

    /// The pen lifted (or its touch was cancelled).
    public func penUp(_ at: Int) {
        if touching && !hovering { penGoneAt = at }
        touching = false
    }

    /// Whether the pen is close enough that a finger landing now is taken for the hand holding it.
    public func penNear(_ at: Int) -> Bool {
        hovering || touching || (penGoneAt != PalmGuard.NEVER && (0..<PalmGuard.GRACE_MS).contains(at - penGoneAt))
    }

    /// Whether a touch this wide (the screen's touch major, in pixels; 0 when it reports none) is a palm.
    public func tooBig(_ sizePx: Float) -> Bool { sizePx > palmPx }

    /// A finger lands to start a gesture: true if it is a palm and should be ignored until every finger lifts.
    public func isPalm(_ sizePx: Float, _ at: Int) -> Bool { tooBig(sizePx) || penNear(at) }

    /// A finger gesture began (it was not taken for a palm).
    public func fingerDown(_ at: Int) { fingerAt = at }

    /// Every finger of the gesture lifted.
    public func fingersUp() { fingerAt = PalmGuard.NEVER }

    public static let PALM_MM: Float = 15 // wider than any fingertip: the side of a hand, or a palm
    public static let GRACE_MS = 500 // after the pen goes out of range, the hand is still settling
    public static let UNDO_MS = 1000 // a finger the pen lands this soon after, while it is still down, was the palm
    private static let NEVER = Int.min

    /// [PALM_MM] in screen pixels for a screen of [xdpi] dots per inch.
    public static func palmPx(_ xdpi: Float) -> Float { PALM_MM * xdpi / 25.4 }
}
