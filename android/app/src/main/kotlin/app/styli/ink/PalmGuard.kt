package app.styli.ink

/**
 * Palm rejection: tells a hand resting on the glass apart from a finger that means to move the page.
 *
 * Five rules, all fed by [InkCanvasView] with what the screen reports (times in milliseconds, sizes in pixels):
 * - **Pen nearby.** While the pen hovers over the screen or touches it, and for [GRACE_MS] after it goes, a finger
 *   that lands is taken for the hand holding the pen.
 * - **Size.** A touch wider than [PALM_MM] is a palm at any time (only when the screen reports a size at all).
 * - **Android's own check.** A touch the system cancels as a palm does nothing (handled in the view).
 * - **A palm resting among fingers.** A wide touch that lands while fingers are already moving the page is put aside
 *   for as long as the gesture lasts ([rest]), so it neither pans nor pinches.
 * - **Undo the slide.** When the pen lands while a finger that landed less than [UNDO_MS] ago is still on the glass,
 *   and that finger moved the page less than [slidePx] (a slide far enough to mean it, [SLIDE_MM]), it was a palm
 *   after all and what it moved is put back ([penDown] says so).
 *
 * No Android types, so it is unit tested on its own.
 */
class PalmGuard(
    /** How wide a touch is, in screen pixels, before it counts as a palm (see [palmPx]). */
    private val palmPx: Float,
    /** How far a finger may have moved the page, in screen pixels, and still be undone when the pen lands. */
    private val slidePx: Float = Float.MAX_VALUE,
) {
    private var hovering = false
    private var touching = false
    private var penGoneAt = NEVER // when the pen last stopped hovering or touching
    private var fingerAt = NEVER // when the finger gesture still on the glass began
    private val resting = HashSet<Int>() // the pointers taken for a palm while fingers move the page

    /** The pen came into hover range (or moved there): true, or went out of it: false. */
    fun penHover(near: Boolean, at: Long) {
        if (hovering && !near && !touching) penGoneAt = at
        hovering = near
    }

    /**
     * The pen touched down. True if a finger gesture that began just before should be undone (it was the palm),
     * which needs that finger to have moved the page less than [slidePx] since.
     */
    fun penDown(at: Long, movedPx: Float = 0f): Boolean {
        touching = true
        val undo = fingerAt != NEVER && at - fingerAt in 0..UNDO_MS && movedPx <= slidePx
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

    /** A touch this wide joined a gesture that is already moving the page: true if it is a palm put aside. */
    fun rest(id: Int, sizePx: Float): Boolean {
        if (!tooBig(sizePx)) return false
        resting.add(id)
        return true
    }

    /** Whether this pointer was put aside as a palm while the fingers moved the page. */
    fun rests(id: Int): Boolean = resting.contains(id)

    /** Whether any pointer is put aside as a palm right now. */
    fun anyRests(): Boolean = resting.isNotEmpty()

    /** A pointer that was put aside as a palm lifted. */
    fun lifted(id: Int) {
        resting.remove(id)
    }

    /** A finger gesture began (it was not taken for a palm). */
    fun fingerDown(at: Long) {
        fingerAt = at
    }

    /** Every finger of the gesture lifted. */
    fun fingersUp() {
        fingerAt = NEVER
        resting.clear()
    }

    companion object {
        const val PALM_MM = 15f // wider than any fingertip: the side of a hand, or a palm
        const val SLIDE_MM = 10f // a finger that moved the page further than this meant to
        const val GRACE_MS = 500L // after the pen goes out of range, the hand is still settling
        const val UNDO_MS = 1000L // a finger the pen lands this soon after, while it is still down, was the palm
        private const val NEVER = Long.MIN_VALUE

        /** [PALM_MM] in screen pixels for a screen of [xdpi] dots per inch. */
        fun palmPx(xdpi: Float): Float = PALM_MM * xdpi / 25.4f

        /** [SLIDE_MM] in screen pixels for a screen of [xdpi] dots per inch. */
        fun slidePx(xdpi: Float): Float = SLIDE_MM * xdpi / 25.4f
    }
}
