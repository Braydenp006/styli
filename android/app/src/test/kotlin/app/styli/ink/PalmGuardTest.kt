package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PalmGuardTest {
    private val px = PalmGuard.palmPx(254f) // 10 pixels a millimetre: a palm is over 150 px
    private fun guard() = PalmGuard(px)

    @Test
    fun aFingerWithNoPenAroundMovesThePage() {
        val g = guard()
        assertFalse(g.isPalm(60f, 1_000))
        assertFalse(g.isPalm(0f, 1_000)) // a screen that reports no size
    }

    @Test
    fun aTouchAsWideAsAPalmIsAPalmEvenWithNoPen() {
        val g = guard()
        assertEquals(150f, px, 0.01f)
        assertTrue(g.isPalm(151f, 1_000))
        assertFalse(g.isPalm(150f, 1_000))
        assertTrue(g.tooBig(400f))
    }

    @Test
    fun aFingerLandingWhileThePenHoversIsThePalm() {
        val g = guard()
        g.penHover(true, 1_000)
        assertTrue(g.isPalm(40f, 1_100))
        assertTrue(g.isPalm(40f, 60_000)) // however long it hovers
    }

    @Test
    fun theHandIsStillSettlingJustAfterThePenGoes() {
        val g = guard()
        g.penHover(true, 1_000)
        g.penHover(false, 2_000)
        assertTrue(g.isPalm(40f, 2_000))
        assertTrue(g.isPalm(40f, 2_000 + PalmGuard.GRACE_MS - 1))
        assertFalse(g.isPalm(40f, 2_000 + PalmGuard.GRACE_MS))
    }

    @Test
    fun whileThePenTouchesFingersAreThePalmAndTheGraceStartsWhenItLifts() {
        val g = guard()
        // Android ends the hover just before the pen touches, and starts it again after it lifts if the pen stays near.
        g.penHover(true, 1_000)
        g.penHover(false, 1_500)
        g.penDown(1_501)
        assertTrue(g.isPalm(40f, 5_000)) // still writing
        g.penUp(5_000)
        assertTrue(g.isPalm(40f, 5_200))
        assertFalse(g.isPalm(40f, 5_000 + PalmGuard.GRACE_MS))
        g.penDown(6_000)
        g.penUp(6_100)
        g.penHover(true, 6_110) // lifted but still in range
        assertTrue(g.isPalm(40f, 9_000))
    }

    @Test
    fun aPenLandingSoonAfterAFingerUndoesWhatTheFingerMoved() {
        val g = guard()
        g.fingerDown(1_000)
        assertTrue(g.penDown(1_000 + PalmGuard.UNDO_MS))
        g.penUp(3_000)
        assertFalse(g.penDown(3_100)) // only once: the finger was already dealt with
    }

    @Test
    fun aPenLandingLongAfterAFingerUndoesNothing() {
        val g = guard()
        g.fingerDown(1_000)
        assertFalse(g.penDown(1_000 + PalmGuard.UNDO_MS + 1))
    }

    @Test
    fun aFingerThatLiftedBeforeThePenLandsWasAScrollAndStays() {
        val g = guard()
        g.fingerDown(1_000)
        g.fingersUp()
        assertFalse(g.penDown(1_200))
    }

    @Test
    fun aPenWithNoFingerBeforeItUndoesNothing() {
        assertFalse(guard().penDown(1_000))
    }
}
