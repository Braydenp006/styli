package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PalmGuardTest {
    private val px = PalmGuard.palmPx(254f) // 10 pixels a millimetre: a palm is over 150 px
    private val slide = PalmGuard.slidePx(254f) // 10 pixels a millimetre: a slide of 100 px
    private fun guard() = PalmGuard(px)
    private fun slidingGuard() = PalmGuard(px, slide)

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
    fun aWideTouchJoiningTheFingersRestsAndAFingertipDoesNot() {
        val g = guard()
        assertTrue(g.rest(1, 400f))
        assertTrue(g.rests(1))
        assertTrue(g.anyRests())
        assertFalse(g.rest(2, 60f))
        assertFalse(g.rests(2))
    }

    @Test
    fun aLiftedPalmStopsResting() {
        val g = guard()
        g.rest(1, 400f)
        g.rest(2, 400f)
        g.lifted(1)
        assertFalse(g.rests(1))
        assertTrue(g.anyRests())
        g.lifted(2)
        assertFalse(g.anyRests())
    }

    @Test
    fun everyFingerLiftingStopsTheRestingToo() {
        val g = guard()
        g.rest(1, 400f)
        g.fingersUp()
        assertFalse(g.anyRests())
        assertFalse(g.rests(1))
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

    @Test
    fun aPenLanding300msAfterAFingerThatBarelyMovedUndoesIt() {
        val g = slidingGuard()
        assertEquals(100f, slide, 0.01f)
        g.fingerDown(1_000)
        assertTrue(g.penDown(1_300, 4f)) // a touch that went nowhere was the hand holding the pen
        g.penUp(2_000)
        g.fingerDown(2_500)
        assertTrue(g.penDown(2_800, slide)) // right up to the slide it still means the palm
    }

    @Test
    fun aFingerThatMovedThePageFurtherThanTheSlideIsNotUndone() {
        val g = slidingGuard()
        g.fingerDown(1_000)
        assertFalse(g.penDown(1_300, slide + 1f)) // it meant to scroll: leave the page where it is
        g.penUp(2_000)
        g.fingerDown(2_500)
        assertFalse(g.penDown(2_800, 900f))
    }

    @Test
    fun withTheDefaultSlideAFingerThatMovedAnywhereIsStillUndone() {
        val g = guard() // no slide given: the old rule, undoing what the finger moved
        g.fingerDown(1_000)
        assertTrue(g.penDown(1_300, 0f))
        g.penUp(2_000)
        g.fingerDown(2_500)
        assertTrue(g.penDown(2_800, 5_000f))
        assertFalse(g.penDown(3_000, 5_000f)) // and still once only
    }
}
