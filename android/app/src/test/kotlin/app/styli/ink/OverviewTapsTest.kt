package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

// Seen from afar, adding a page takes two taps (the first shows a plus in the empty cell, a tap on the plus adds the page),
// and while pages are chosen for a PDF a tap ticks or unticks a page. The PDF has the ticked pages in reading order.
class OverviewTapsTest {
    private val min = 48f
    // A cell 200 by 280 pixels on the screen, at (100, 100): its plus is in the middle, at (200, 240).
    private fun tap(armed: Pair<Int, Int>?, cell: Pair<Int, Int>, x: Float, y: Float) =
        OverviewTaps.emptyCell(armed, cell, 100f, 100f, 300f, 380f, x, y, min)

    @Test fun theFirstTapOnAnEmptyCellOnlyShowsThePlus() {
        assertEquals(OverviewTaps.EmptyTap.SHOW_PLUS, tap(null, 2 to 0, 200f, 240f))
    }

    @Test fun aTapOnThePlusAddsThePage() {
        assertEquals(OverviewTaps.EmptyTap.ADD_PAGE, tap(2 to 0, 2 to 0, 200f, 240f))
        assertEquals(OverviewTaps.EmptyTap.ADD_PAGE, tap(2 to 0, 2 to 0, 250f, 240f)) // 50 px off the middle: within a third of the 200 px side
    }

    @Test fun aTapInTheCellButAwayFromThePlusAddsNothing() {
        assertEquals(OverviewTaps.EmptyTap.SHOW_PLUS, tap(2 to 0, 2 to 0, 110f, 110f)) // the cell's corner
    }

    @Test fun aTapOnAnotherEmptyCellMovesThePlusThere() {
        assertEquals(OverviewTaps.EmptyTap.SHOW_PLUS, tap(2 to 0, 3 to 1, 200f, 240f))
    }

    @Test fun thePlusOfATinyCellIsStillAFingertipWide() {
        assertEquals(min, OverviewTaps.plusRadius(0f, 0f, 30f, 40f, min))
        assertTrue(OverviewTaps.onPlus(0f, 0f, 30f, 40f, 15f + 40f, 20f, min))
        assertFalse(OverviewTaps.onPlus(0f, 0f, 30f, 40f, 15f + 60f, 20f, min))
    }

    @Test fun aTapTicksAPageAndASecondUnticksIt() {
        val ticked = OverviewTaps.toggle(emptySet(), "b")
        assertEquals(setOf("b"), ticked)
        assertEquals(emptySet<String>(), OverviewTaps.toggle(ticked, "b"))
    }

    @Test fun chosenPagesGoOutInReadingOrderWhateverOrderTheyWereTapped() {
        val nb = Notebook()
        val a = nb.current
        val b = nb.add(a, Dir.RIGHT)!!
        val c = nb.add(a, Dir.DOWN)!!
        val d = nb.add(b, Dir.DOWN)!!
        assertEquals(listOf(a, b, c, d), nb.readingOrder())
        val tapped = linkedSetOf(d, a, c) // tapped bottom right first
        assertEquals(listOf(a, c, d), OverviewTaps.inOrder(nb.readingOrder(), tapped))
        assertEquals(emptyList<PageModel>(), OverviewTaps.inOrder(nb.readingOrder(), emptySet()))
    }
}
