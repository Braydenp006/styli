package app.styli.ink

/**
 * Palm rejection: tells a hand resting on the glass apart from a finger that means to move the page.
 *
 * Four rules, all fed by [InkCanvasView] with what the screen reports (times in milliseconds, sizes in pixels):
 * - **Pen nearby.** While the pen hovers over the screen or touches it, and for [GRACE_MS] after it goes, a finger
 *   that lands is taken for the hand holding the pen.
 * - **Size.** A touch wider than [PALM_MM] is a palm at any time (only when the screen reports a size at all).
 * - **Android's own check.** A touch the system cancels as a palm does nothing (handled in the view).
 * - **Undo the slide.** When the pen lands while a finger that landed less than [UNDO_MS] ago is still on the glass,
 *   that finger was a palm after all, and what it moved is put back ([penDown] says so).
 *
 * No Android types, so it is unit tested on its own.
 */
class PalmGuard(
    /** How wide a touch is, in screen pixels, before it counts as a palm (see [palmPx]). */
    private val palmPx: Float,
) {
    private var hovering = false
    private var touching = false
    private var penGoneAt = NEVER // when the pen last stopped hovering or touching
    private var fingerAt = NEVER // when the finger gesture still on the glass began

    /** The pen came into hover range (or moved there): true, or went out of it: false. */
    fun penHover(near: Boolean, at: Long) {
        if (hovering && !near && !touching) penGoneAt = at
        hovering = near
    }

    /** The pen touched down. True if a finger gesture that began just before should be undone (it was the palm). */
    fun penDown(at: Long): Boolean {
        touching = true
        val undo = fingerAt != NEVER && at - fingerAt in 0..UNDO_MS
        fingerAt = NEVER
        return undo
    }

    /** The pen lifted (or its touch was cancelled). */
    fun penUp(at: Long) {
        if (touching && !hovering) penGoneAt = at
        touching = false
    }

    /** Whether the pen is close enough that a finger landing now is taken for the hand holding it. */
    fun penNear(at: Long): Boolean = hovering || touching || (penGoneAt != NEVER && at - penGoneAt in 0 until GRACE_MS)

    /** Whether a touch this wide (the screen's touch major, in pixels; 0 when it reports none) is a palm. */
    fun tooBig(sizePx: Float): Boolean = sizePx > palmPx

    /** A finger lands to start a gesture: true if it is a palm and should be ignored until every finger lifts. */
    fun isPalm(sizePx: Float, at: Long): Boolean = tooBig(sizePx) || penNear(at)

    /** A finger gesture began (it was not taken for a palm). */
    fun fingerDown(at: Long) {
        fingerAt = at
    }

    /** Every finger of the gesture lifted. */
    fun fingersUp() {
        fingerAt = NEVER
    }

    companion object {
        const val PALM_MM = 15f // wider than any fingertip: the side of a hand, or a palm
        const val GRACE_MS = 500L // after the pen goes out of range, the hand is still settling
        const val UNDO_MS = 1000L // a finger the pen lands this soon after, while it is still down, was the palm
        private const val NEVER = Long.MIN_VALUE

        /** [PALM_MM] in screen pixels for a screen of [xdpi] dots per inch. */
        fun palmPx(xdpi: Float): Float = PALM_MM * xdpi / 25.4f
    }
}
