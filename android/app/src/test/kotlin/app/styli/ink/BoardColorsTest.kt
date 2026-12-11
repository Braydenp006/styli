package app.styli.ink

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

/** The board's wax tablet colours in StyliTheme.kt must match design/tokens.json, the single source for them. */
class BoardColorsTest {
    private val tokens = File("../../design/tokens.json").readText()

    /** A token's colour for light or dark as ARGB; tokens.json writes #RRGGBB or #RRGGBBAA. */
    private fun argb(name: String, mode: String): Int {
        val line = tokens.lines().single { "\"name\": \"$name\"" in it }
        val hex = Regex("\"$mode\": \"#([0-9A-Fa-f]{6,8})\"").find(line)!!.groupValues[1]
        val alpha = if (hex.length == 8) hex.substring(6, 8) else "FF"
        return (alpha + hex.substring(0, 6)).toLong(16).toInt()
    }

    @Test fun theBoardColoursAreTheTokens() {
        for ((mode, c) in listOf("light" to StyLight, "dark" to StyDark)) {
            val pairs = listOf<Pair<String, Color>>(
                "board-wax" to c.boardWax, "board-frame" to c.boardFrame, "board-groove" to c.boardGroove,
                "board-groove-light" to c.boardGrooveLight, "board-link" to c.boardLink,
            )
            for ((name, colour) in pairs) assertEquals("$name, $mode", argb(name, mode), colour.toArgb())
        }
    }
}
