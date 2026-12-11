package app.styli.ink

import kotlin.math.hypot

/**
 * What a finger tap does in the overview (the pages seen from afar). No Android types, so it can be unit tested.
 *
 * Adding a page takes two taps, so a stray tap adds nothing: the first tap on an empty cell shows a plus in it, and a
 * tap on that plus adds the page. While pages are being chosen for a PDF, a tap on a page ticks or unticks it.
 */
object OverviewTaps {
    enum class EmptyTap { SHOW_PLUS, ADD_PAGE }

    /**
     * A tap at ([x], [y]) on the empty cell [cell], whose box on the screen is [x0], [y0] to [x1], [y1]. [armed] is the
     * cell already showing a plus, if any. Only a tap on that plus adds a page; any other tap on an empty cell shows the
     * plus there (and takes it away from the cell that had it).
     */
    fun emptyCell(armed: Pair<Int, Int>?, cell: Pair<Int, Int>, x0: Float, y0: Float, x1: Float, y1: Float, x: Float, y: Float, minRadius: Float): EmptyTap =
        if (armed == cell && onPlus(x0, y0, x1, y1, x, y, minRadius)) EmptyTap.ADD_PAGE else EmptyTap.SHOW_PLUS

    /** The radius of the round plus button in a cell's box: a third of its shorter side, but never smaller than [minRadius] (about a fingertip). */
    fun plusRadius(x0: Float, y0: Float, x1: Float, y1: Float, minRadius: Float): Float = maxOf(minOf(x1 - x0, y1 - y0) / 3f, minRadius)

    /** Whether ([x], [y]) is on the plus button in the middle of the box [x0], [y0] to [x1], [y1]. */
    fun onPlus(x0: Float, y0: Float, x1: Float, y1: Float, x: Float, y: Float, minRadius: Float): Boolean =
        hypot(x - (x0 + x1) / 2f, y - (y0 + y1) / 2f) <= plusRadius(x0, y0, x1, y1, minRadius)

    /** [chosen] with [page] ticked if it was not, or unticked if it was. */
    fun <T> toggle(chosen: Set<T>, page: T): Set<T> = if (page in chosen) chosen - page else chosen + page

    /** The chosen pages in the order they are exported (the note's reading order, [order]), whatever order they were tapped in. */
    fun <T> inOrder(order: List<T>, chosen: Set<T>): List<T> = order.filter { it in chosen }
}
