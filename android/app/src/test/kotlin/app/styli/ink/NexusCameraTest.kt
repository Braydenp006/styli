package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.math.sqrt

class NexusCameraTest {
    @Test
    fun easeInOutClampsItsEnds() {
        assertEquals(0.0, NexusCamera.easeInOut(-1.0), 1e-12)
        assertEquals(0.0, NexusCamera.easeInOut(0.0), 1e-12)
        assertEquals(0.5, NexusCamera.easeInOut(0.5), 1e-12)
        assertEquals(1.0, NexusCamera.easeInOut(1.0), 1e-12)
        assertEquals(1.0, NexusCamera.easeInOut(2.0), 1e-12)
        assertEquals(0.0625, NexusCamera.easeInOut(0.25), 1e-12)
    }

    @Test
    fun tweenViewReturnsItsEnds() {
        val from = NexusView(1.0, 20.0, -30.0)
        val to = NexusView(4.0, -80.0, 60.0)
        assertEquals(from, NexusCamera.tweenView(from, to, 0.0))
        assertEquals(to, NexusCamera.tweenView(from, to, 1.0))
    }

    @Test
    fun tweenViewMovesTheScaleGeometrically() {
        val mid = NexusCamera.tweenView(NexusView(1.0, 0.0, 0.0), NexusView(4.0, 0.0, 0.0), 0.5)
        assertEquals(2.0, mid.scale, 1e-12)
    }

    @Test
    fun focusViewOffsetsTheCentre() {
        assertEquals(NexusView(2.0, -50.0, -40.0), NexusCamera.focusView(10.0, 20.0, 2.0, 30.0))
    }

    @Test
    fun speckFieldScattersWithinItsReach() {
        val specks = NexusSky.speckField(7, 5, 100.0)
        assertEquals(5, specks.size)
        for (s in specks) {
            assertTrue(sqrt(s.x * s.x + s.y * s.y) <= 100.0)
            assertTrue(s.r in 0.5..1.6)
            assertTrue(s.a in 0.18..0.55)
        }
        assertEquals(specks, NexusSky.speckField(7, 5, 100.0))
        assertTrue(NexusSky.speckField(7, 0, 100.0).isEmpty())
        assertTrue(NexusSky.speckField(7, -3, 100.0).isEmpty())
    }

    @Test
    fun dotsShrinkAsTheMapIsZoomedOutAndNeverGrow() {
        assertEquals(6f, nexusDots(6f, 1.0), 1e-6f)
        assertEquals(6f, nexusDots(6f, 4.0), 1e-6f)
        assertEquals(3f, nexusDots(6f, 0.25), 1e-6f)
        assertEquals(6f * 0.33f, nexusDots(6f, 0.001), 1e-4f)
    }
}
