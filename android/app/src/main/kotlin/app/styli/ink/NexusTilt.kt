package app.styli.ink

import kotlin.math.abs

/**
 * The tablet's tilt, as how far the notes, links and titles sit from where they would be level: at most [MAX_DP] against the
 * star chart, which stays put. The readings are TYPE_GRAVITY in m/s² on the device's natural axes, so [offset] turns them by
 * the screen's rotation before clamping.
 */
internal object NexusTilt {
    const val MAX_DP = 8f
    const val DP_PER_G = 40f
    const val STEP_DP = 0.25f

    /** The screen offset in dp of the reading [gx], [gy] against the level reading [bx], [by] on a screen turned [rotation]. */
    fun offset(gx: Float, gy: Float, bx: Float, by: Float, rotation: Int): Pair<Float, Float> {
        val dx0 = (gx - bx) / 9.81f * DP_PER_G
        val dy0 = (gy - by) / 9.81f * DP_PER_G
        val (x, y) = when (rotation) {
            1 -> dy0 to dx0
            2 -> dx0 to -dy0
            3 -> -dy0 to -dx0
            else -> -dx0 to dy0
        }
        return x.coerceIn(-MAX_DP, MAX_DP) to y.coerceIn(-MAX_DP, MAX_DP)
    }

    /** Whether the offset [b] is far enough from [a] to be worth drawing: below [STEP_DP] a frame would look the same. */
    fun moved(a: Pair<Float, Float>, b: Pair<Float, Float>) =
        abs(a.first - b.first) >= STEP_DP || abs(a.second - b.second) >= STEP_DP
}
