package app.styli.ink

import app.styli.ink.proto.Tool
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin

/** Page units: 100 is a millimetre. Ordinary handwriting has letters 2.5 to 4 mm high. */
class ScribbleTest {
    private val pi = PI.toFloat()
    private fun path(n: Int, f: (Float) -> Pair<Float, Float>) = (0..n).map { val p = f(it / n.toFloat()); Pt(p.first, p.second, it * 8L, 0.5f) }
    /** [n] joined-up loops ("eeee", "llll"), [step] apart and [high] tall, starting at (x, y). */
    private fun loops(n: Int, step: Float, high: Float, x: Float = 0f, y: Float = 0f) =
        path(n * 24) { u -> val a = u * n * 2 * pi; (x + u * n * step - step * 0.45f * sin(a)) to (y + high / 2 - high / 2 * cos(a)) }
    /** Back and forth [n] times across the box. */
    private fun scribble(n: Int, x: Float, y: Float, w: Float, h: Float) =
        path(n * 16) { u -> val k = u * n; val i = k.toInt(); val f = k - i; (x + w * (if (i % 2 == 0) f else 1 - f)) to (y + h * u) }
    private fun item(id: String, pts: List<Pt>) = Item(id, Tool.TOOL_PEN, 0xFF000000.toInt(), 40, pts)

    @Test fun joinedUpWritingIsNotAScribble() {
        assertNull(ScribbleGeometry.reach(loops(4, 260f, 300f))) // eeee
        assertNull(ScribbleGeometry.reach(loops(10, 200f, 300f))) // a long word of small letters
        assertNull(ScribbleGeometry.reach(path(80) { u -> u * 1500 to 150 * abs(sin(u * 6 * pi)) })) // mmm
        assertNull(ScribbleGeometry.reach(path(8) { u -> u * 300 to u * 300 }))
    }

    @Test fun writingOverOrBesideInkLeavesIt() {
        val before = item("word", loops(5, 260f, 300f)); val line = item("underline", path(20) { u -> u * 4000 to 320f })
        assertEquals(emptySet<String>(), ScribbleGeometry.hits(loops(5, 260f, 700f, 1250f, -400f), listOf(before, line))) // "lllll" right after a word, on a line
        assertEquals(emptySet<String>(), ScribbleGeometry.hits(loops(6, 260f, 300f, 100f, 20f), listOf(before, line)))
    }

    @Test fun aScribbleErasesWhatItCoversAndNothingBeside() {
        val word = item("word", loops(5, 260f, 300f)); val dot = item("dot", listOf(Pt(700f, -60f, 0, 1f)))
        val next = item("next", loops(5, 260f, 300f, 1700f)); val below = item("below", loops(5, 260f, 300f, 0f, 800f)); val line = item("line", path(20) { u -> u * 8000 to 150f })
        val all = listOf(word, dot, next, below, line)
        assertEquals(setOf("word", "dot"), ScribbleGeometry.hits(scribble(9, -50f, -80f, 1500f, 460f), all)) // side to side
        val up = scribble(17, -80f, -80f, 460f, 1500f).map { Pt(it.y, it.x, it.t, it.p) } // up and down along the word
        assertEquals(setOf("word", "dot"), ScribbleGeometry.hits(up, all))
        assertEquals(emptySet<String>(), ScribbleGeometry.hits(scribble(9, 0f, 5000f, 1500f, 460f), all)) // over nothing: it stays as ink
    }

    @Test fun aScribbleErasesADashAlongIt() {
        assertEquals(setOf("dash"), ScribbleGeometry.hits(scribble(7, 0f, 0f, 900f, 300f), listOf(item("dash", path(10) { u -> (100 + u * 700) to 150f }))))
    }
}
