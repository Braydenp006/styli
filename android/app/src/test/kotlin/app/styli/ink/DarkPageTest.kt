package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

// On a dark page only black ink is drawn another way (white); nothing else changes, and light pages change nothing.
class DarkPageTest {
    @Test fun blackBecomesWhiteKeepingAlpha() {
        assertEquals(0xFFFFFFFF.toInt(), TextRender.tone(0xFF000000.toInt(), true))
        assertEquals(0x99FFFFFF.toInt(), TextRender.tone(0x99000000.toInt(), true))
    }
    @Test fun otherColoursAndLightPagesAreLeftAlone() {
        assertEquals(0xFF2F4FA8.toInt(), TextRender.tone(0xFF2F4FA8.toInt(), true))
        assertEquals(0xFF000000.toInt(), TextRender.tone(0xFF000000.toInt(), false))
    }
    @Test fun defaultInkIsBlackOnLightAndWhiteOnDark() {
        assertEquals(0xFF000000.toInt(), TextRender.ink(0, false))
        assertEquals(0xFFFFFFFF.toInt(), TextRender.ink(0, true))
    }
}
