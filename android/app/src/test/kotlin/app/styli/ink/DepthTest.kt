package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test
import java.io.File

/** The shadows in Depth.kt must match design/tokens.json, the single source for them. */
class DepthTest {
    private val tokens = File("../../design/tokens.json").readText()

    /** A token's CSS shadow for light or dark, as written in tokens.json. */
    private fun css(name: String, mode: String): String {
        val line = tokens.lines().single { "\"name\": \"$name\"" in it }
        return Regex("\"$mode\": \"([^\"]+)\"").find(line)!!.groupValues[1]
    }

    /** CSS (0 dy blur #RRGGBBAA, ...) as Depth.kt writes it: layers, and an inset line kept apart. */
    private fun parse(cssValue: String): DepthSpec {
        var top: Long? = null
        val layers = cssValue.split(", ").mapNotNull { part ->
            val m = Regex("(inset )?0 (\\d+)px (\\d+)?p?x? ?#([0-9A-Fa-f]{8})").find(part)!!
            val (inset, dy, blur, hex) = m.destructured
            val argb = (hex.substring(6, 8) + hex.substring(0, 6)).toLong(16)
            if (inset.isNotEmpty()) { top = argb; null } else ShadowLayer(dy.toFloat(), blur.toFloat(), argb)
        }
        return DepthSpec(layers, top)
    }

    @Test fun theShadowsAreTheTokens() {
        for ((depth, name) in listOf(Depth.Raised to "shadow-raised", Depth.Card to "shadow-card", Depth.Focal to "shadow-focal")) {
            assertEquals("$name, light", parse(css(name, "light")), StyDepth.spec(depth, dark = false))
            assertEquals("$name, dark", parse(css(name, "dark")), StyDepth.spec(depth, dark = true))
        }
    }

    @Test fun aCssBlurBecomesTheSameGaussianOnAndroid() {
        // CSS: sigma = blur / 2. Skia: sigma = 0.57735 r + 0.5. A blur of 8 is sigma 4, so r is about 6.06.
        assertEquals(6.06f, StyDepth.blurRadius(8f), 0.01f)
        assertEquals(0.1f, StyDepth.blurRadius(0f), 0f) // never zero, which Android refuses
    }
}
