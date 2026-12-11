package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Legend places, long names, free stretching and map charts. The numbers are the core's own (chart_test.go), so both draw alike. */
class ChartLegendTest {
    private fun at(pos: LegendPos, vararg cats: String) = ChartMaths.layout(
        Chart("c", ChartKind.BAR, 0f, 0f, 400f, 300f, categories = cats.toList(), series = listOf(ChartSeries("S", 0, listOf(1000, 2000, 3000, 4000, 5000))), fontSize = 10f, legendPos = pos),
    )

    private fun same(b: Box?, l: Double, t: Double, r: Double, bottom: Double) {
        assertEquals(l, b!!.l, 0.5); assertEquals(t, b.t, 0.5); assertEquals(r, b.r, 0.5); assertEquals(bottom, b.b, 0.5)
    }

    @Test
    fun theLegendGoesWhereItIsPut() {
        var l = at(LegendPos.BOTTOM, "a", "b", "c")
        same(l.legend, 6.0, 278.0, 394.0, 294.0); same(l.plot, 42.0, 6.0, 394.0, 259.0)
        l = at(LegendPos.TOP, "a", "b", "c")
        same(l.legend, 6.0, 6.0, 394.0, 22.0); same(l.plot, 42.0, 25.0, 394.0, 278.0)
        l = at(LegendPos.LEFT, "a", "b", "c") // 31 wide: one letter, a swatch and gaps
        same(l.plot, 79.0, 6.0, 394.0, 278.0); same(l.legend, 6.0, 6.0, 37.0, 278.0)
        assertTrue(l.legendSide)
        l = at(LegendPos.RIGHT, "a", "b", "c")
        same(l.plot, 42.0, 6.0, 357.0, 278.0); same(l.legend, 363.0, 6.0, 394.0, 278.0)
        assertEquals(0.0, l.slant, 0.0)
    }

    @Test
    fun longNamesSlantAndLegendsCutThemToOneLength() {
        val long = "abcdefghijklmnopqrst"
        val l = at(LegendPos.BOTTOM, long, long, long, long, long)
        assertEquals(88 * 0.71 + 9, l.slant, 0.5)
        assertEquals(300 - 6 - 19 - (88 * 0.71 + 9), l.plot.b, 0.5)
        assertEquals(30.0, ChartMaths.legendCap(listOf(10.0, 50.0, 100.0), 100.0, 10.0, 5.0), 1e-9)
        assertTrue(ChartMaths.legendCap(listOf(10.0, 20.0), 100.0, 10.0, 5.0).isInfinite())
    }

    @Test
    fun aChartStretchesByItsCornerWithTheTextKeepingItsSize() {
        val c = Chart("c", ChartKind.BAR, 100f, 200f, 6000f, 4000f)
        val wider = c.stretched(3, 100f + 9000f, 200f + 4000f, 3000f, 2000f) // the bottom right corner dragged to the right
        assertEquals(100f, wider.x, 0.01f); assertEquals(200f, wider.y, 0.01f)
        assertEquals(9000f, wider.width, 0.01f); assertEquals(4000f, wider.height, 0.01f)
        assertEquals(c.textSize, wider.textSize, 0.01f) // the words do not grow
        val left = c.stretched(0, 1100f, 100f, 3000f, 2000f) // the top left corner: the bottom right stays put
        assertEquals(1100f, left.x, 0.01f); assertEquals(100f, left.y, 0.01f)
        assertEquals(5000f, left.width, 0.01f); assertEquals(4100f, left.height, 0.01f)
        val tiny = c.stretched(3, 101f, 201f, 3000f, 2000f) // never smaller than the least
        assertEquals(3000f, tiny.width, 0.01f); assertEquals(2000f, tiny.height, 0.01f)
        val turned = c.copy(angle = (Math.PI / 2).toFloat()).let { t -> // turned a quarter: the far corner follows the turn
            val (fx, fy) = t.toPage(8000f, 4000f)
            t.stretched(3, fx, fy, 3000f, 2000f)
        }
        assertEquals(8000f, turned.width, 0.5f); assertEquals(100f, turned.x, 0.5f); assertEquals(200f, turned.y, 0.5f)
    }

    @Test
    fun mapsMatchNamesAndCodesLikeTheCore() {
        val ca = ChartMaps.named("canada")
        assertTrue(ca.find("Québec") >= 0)
        assertEquals(ca.find("QC"), ca.find("quebec"))
        assertTrue(ca.find("P.E.I.") >= 0)
        assertEquals(-1, ca.find("Narnia"))
        val w = ChartMaps.named("nowhere")
        assertTrue(w === ChartMaps.named("world"))
        assertEquals(w.find("United States of America"), w.find("USA"))
        assertEquals(51, ChartMaps.named("usa").regions.size)
        assertEquals(13, ca.regions.size)
        val c = Chart("c", ChartKind.MAP, 0f, 0f, 1f, 1f, categories = listOf("Ontario", "ON", "Narnia", "QC", "Yukon"), map = "canada",
            series = listOf(ChartSeries("S", 0, listOf(1000, 2000, 3000, 4000, 0), missing = setOf(4))))
        val d = ChartMaps.data(c)
        assertEquals(3.0, d.value[ca.find("ontario")]!!, 1e-9)
        assertEquals(4.0, d.value[ca.find("qc")]!!, 1e-9)
        assertEquals(2, d.value.size)
        assertEquals(listOf(2), d.unknown)
        assertEquals(0.0, d.shadeOf(3.0), 1e-9); assertEquals(1.0, d.shadeOf(4.0), 1e-9)
        assertEquals(setOf(2), ChartMaps.unknownNames(c))
        assertFalse(ChartMaths.hasAxes(ChartKind.MAP))
        assertTrue(ChartMaths.hasLegend(c)) // a colour ramp, though it lists no names
    }
}
