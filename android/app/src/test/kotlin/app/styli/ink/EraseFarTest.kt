package app.styli.ink

import app.styli.ink.proto.Tool
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

// The eraser skips strokes whose box it cannot reach, and still takes exactly the ones it touches.
class EraseFarTest {
    @Test fun aBoxIsNearOnlyWithinReach() {
        val box = floatArrayOf(100f, 100f, 200f, 200f)
        assertTrue(EraseGeometry.near(box, 150f, 150f, 0f))
        assertTrue(EraseGeometry.near(box, 95f, 150f, 10f))
        assertFalse(EraseGeometry.near(box, 80f, 150f, 10f))
        assertFalse(EraseGeometry.near(box, 150f, 215f, 10f))
    }

    @Test fun onAFullPageOnlyTheTouchedStrokesGo() {
        val m = PageModel()
        // 600 short strokes in a 30 by 20 grid, 500 units apart, as on a written page.
        for (row in 0 until 20) for (col in 0 until 30) {
            val x = col * 500f; val y = row * 500f
            m.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, (0..20).map { Pt(x + it * 10f, y, it.toLong(), 1f) })
        }
        // A stroke whose points are far apart: its middle passes the eraser though none of its points is near.
        val long = m.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(-5000f, 250f, 0, 1f), Pt(20000f, 250f, 1, 1f))).id
        assertTrue(m.erase(2600f, 250f, 20f, partial = false))
        assertEquals(600, m.items.size) // only the long one went
        assertFalse(m.items.any { it.id == long })
        assertTrue(m.erase(1100f, 1000f, 20f, partial = true)) // the middle of the stroke at column 2, row 2
        assertEquals(601, m.items.size) // cut in two
        m.endErase()
    }
}
