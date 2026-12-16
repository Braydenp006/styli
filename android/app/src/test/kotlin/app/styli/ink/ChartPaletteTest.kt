package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

/** Chart.PALETTE and rising/falling/total colours must match chart-1..8 in design/tokens.json. */
class ChartPaletteTest {
    private val tokens = File("../../design/tokens.json").readText()

    private fun lightArgb(name: String): Int {
        val line = tokens.lines().single { "\"name\": \"$name\"" in it }
        val hex = Regex("\"light\": \"#([0-9A-Fa-f]{6})\"").find(line)!!.groupValues[1]
        return ("FF$hex").toLong(16).toInt()
    }

    @Test fun chartPaletteMatchesTokens() {
        val expected = (1..8).map { lightArgb("chart-$it") }
        assertEquals(expected, Chart.PALETTE)
        assertEquals(lightArgb("chart-4"), Chart.UP)
        assertEquals(lightArgb("chart-3"), Chart.DOWN)
        assertEquals(lightArgb("chart-2"), Chart.TOTAL)
    }
}
