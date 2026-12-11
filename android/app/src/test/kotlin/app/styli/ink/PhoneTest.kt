package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Phone or tablet is decided by the screen's width alone (Phone.kt), and a phone's covers fit its screen. */
class PhoneTest {
    @Test fun underSixHundredDpIsAPhone() {
        for (w in listOf(320, 360, 411, 480, 599)) assertTrue("$w dp", Phone.isCompact(w))
    }

    @Test fun sixHundredDpAndWiderIsATablet() {
        for (w in listOf(600, 753, 800, 1280, 1920)) assertFalse("$w dp", Phone.isCompact(w))
    }

    @Test fun aWidthNotKnownYetKeepsTheTabletLayout() {
        assertFalse(Phone.isCompact(0)) // Configuration.SCREEN_WIDTH_DP_UNDEFINED
    }

    /** How many cells the Tabularium's grid makes across [screenDp], as GridCells.Adaptive does (16 dp margins, 12 dp gaps). */
    private fun columns(screenDp: Int, size: Size3): Int {
        val cell = maxOf(noteWidth(size, phone = true).value, folderWidth(size, phone = true).value)
        return ((screenDp - 2 * 16 + 12) / (cell + 12)).toInt()
    }

    @Test fun aSmallPhoneFitsThreeSmallOrMediumCoversOrTwoLarge() {
        assertEquals(3, columns(360, Size3.SMALL))
        assertEquals(3, columns(360, Size3.MEDIUM))
        assertEquals(2, columns(360, Size3.LARGE))
    }

    @Test fun aCommonPhoneFitsFourSmallCovers() {
        assertEquals(4, columns(411, Size3.SMALL))
    }

    @Test fun theTabletKeepsItsCoverSizes() {
        assertEquals(listOf(96f, 132f, 180f), Size3.entries.map { noteWidth(it).value })
        assertEquals(listOf(88f, 120f, 168f), Size3.entries.map { folderWidth(it).value })
    }
}
