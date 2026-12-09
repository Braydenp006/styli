package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

/** Where a dragged step of a path lands. */
class ItinDragTest {

    @Test
    fun aStepThatIsNotMovedStaysWhereItIs() {
        assertEquals(1, dragTarget(1, 0f, 100f, 4))
    }

    @Test
    fun aDragDownLandsOnTheNextRows() {
        assertEquals(3, dragTarget(1, 160f, 100f, 4))
    }

    @Test
    fun aDragUpLandsOnTheRowsAbove() {
        assertEquals(0, dragTarget(1, -140f, 100f, 4))
    }

    @Test
    fun aDragPastTheEndStopsAtTheLastStep() {
        assertEquals(3, dragTarget(2, 900f, 100f, 4))
    }

    @Test
    fun aDragPastTheStartStopsAtTheFirstStep() {
        assertEquals(0, dragTarget(0, -500f, 100f, 4))
    }

    @Test
    fun withoutAHeightTheStepStaysWhereItIs() {
        assertEquals(2, dragTarget(2, 50f, 0f, 4))
    }
}
