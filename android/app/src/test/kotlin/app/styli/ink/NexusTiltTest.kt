package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NexusTiltTest {
    // Each component on its own: a Pair of floats compares boxes, and -0f is not 0f.
    private fun assertOffset(x: Float, y: Float, gx: Float, gy: Float, bx: Float, by: Float, rotation: Int) {
        val (ax, ay) = NexusTilt.offset(gx, gy, bx, by, rotation)
        assertEquals(x, ax, 1e-4f)
        assertEquals(y, ay, 1e-4f)
    }

    @Test fun levelReadingDoesNotMove() = assertOffset(0f, 0f, 0f, 0f, 0f, 0f, 0)

    @Test fun aGravityTiltedAlongNaturalXLeansUpToTheCap() = assertOffset(-8f, 0f, 9.81f, 0f, 0f, 0f, 0)

    @Test fun aTenthOfAGravityIsFourDp() = assertOffset(0f, 4f, 0f, 0.981f, 0f, 0f, 0)

    @Test fun theScreenRotationSwapsTheAxes() = assertOffset(0f, 4f, 0.981f, 0f, 0f, 0f, 1)

    @Test fun aQuarterDpIsNotWorthDrawing() = assertFalse(NexusTilt.moved(0f to 0f, 0.2f to 0f))

    @Test fun threeQuartersIs() = assertTrue(NexusTilt.moved(0f to 0f, 0.3f to 0f))
}
