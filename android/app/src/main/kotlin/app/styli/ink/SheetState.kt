package app.styli.ink

/** How far the sheet under a notebook's page is open: folded to its bar, half (the converted text under the page), or tall (most of the screen). */
enum class SheetHeight { CLOSED, HALF, TALL }

/** The sheet's heights and where a drag lands, as plain functions so they can be tested without a device. */
object SheetState {
    const val CLOSED_DP = 56f
    const val HALF_DP = 216f
    const val TALL_SHARE = 0.8f // of the screen's height
    const val FLING_DP = 600f // dp per second: a quicker flick goes on to the next height in its direction

    fun dp(h: SheetHeight, screenDp: Float): Float = when (h) {
        SheetHeight.CLOSED -> CLOSED_DP
        SheetHeight.HALF -> HALF_DP
        SheetHeight.TALL -> maxOf(HALF_DP, screenDp * TALL_SHARE)
    }

    /** The arrow button only opens (to half) and folds; taller is a drag of the bar. */
    fun next(h: SheetHeight): SheetHeight = if (h == SheetHeight.CLOSED) SheetHeight.HALF else SheetHeight.CLOSED

    /**
     * Where a drag of the bar ends: a flick ([upDps] dp per second, upwards positive) goes on to the next height that way from where it was
     * let go ([atDp]), a slow drag to the nearest height.
     */
    fun settle(atDp: Float, upDps: Float, screenDp: Float): SheetHeight {
        val all = SheetHeight.entries
        return when {
            upDps > FLING_DP -> all.firstOrNull { dp(it, screenDp) > atDp } ?: SheetHeight.TALL
            upDps < -FLING_DP -> all.lastOrNull { dp(it, screenDp) < atDp } ?: SheetHeight.CLOSED
            else -> all.minBy { kotlin.math.abs(dp(it, screenDp) - atDp) }
        }
    }
}
