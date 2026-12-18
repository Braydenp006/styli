package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Phone or tablet is decided by the screen's width, and a short height (a phone on its side) (Phone.kt), and a phone's covers fit its screen. */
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

    /** How many cells the Tabularium's grid makes across [screenDp], as GridCells.Adaptive does (16 dp margins, [gridGap] gaps). */
    private fun columns(screenDp: Int, size: Size3): Int {
        val cell = maxOf(noteWidth(size, phone = true, screenDp = screenDp).value, folderWidth(size, phone = true, screenDp = screenDp).value)
        val gap = gridGap(size).value
        return ((screenDp - 2 * 16 + gap) / (cell + gap)).toInt()
    }

    @Test fun everyPhoneFitsFourSmallCovers() {
        for (w in listOf(320, 360, 393, 411, 480)) assertEquals("$w dp", 4, columns(w, Size3.SMALL))
    }

    @Test fun aSmallPhoneFitsThreeMediumCoversOrTwoLarge() {
        assertEquals(3, columns(360, Size3.MEDIUM))
        assertEquals(2, columns(360, Size3.LARGE))
    }

    @Test fun theTabletCoversAreSmallerAndSmallIsTheDefault() {
        assertEquals(listOf(92f, 124f, 172f), Size3.entries.map { noteWidth(it).value })
        assertEquals(listOf(84f, 112f, 160f), Size3.entries.map { folderWidth(it).value })
        assertEquals(Size3.SMALL, LibUi().noteSize)
        assertEquals(Size3.SMALL, LibUi().folderSize)
    }

    @Test fun foldablesAndPhonesOnTheirSide() {
        assertTrue(Phone.isCompact(423, 820)) // a passport-style outer screen
        assertFalse(Phone.isCompact(841, 701)) // its inner screen, unfolded
        assertFalse(Phone.isCompact(673, 841)) // a book-style inner screen, upright
        assertTrue(Phone.isCompact(820, 423)) // a phone on its side
        assertTrue(Phone.isCompact(360, 330)) // a flip's cover screen
    }
}
