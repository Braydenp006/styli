package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PairWordsTest {
    @Test fun readsTheCoresAnswer() {
        val r = WordReading.parse("""{"words":["amber","anchor","anvil","apple"],"ready":true,"problem":"","suggest":["apple"]}""")
        assertTrue(r.ready)
        assertEquals(listOf("apple"), r.suggest)
        assertEquals("Reads as: amber anchor anvil apple", r.readsAs("amb anch anv app"))
        assertEquals("", r.readsAs("Amber-anchor, anvil apple"))
        val p = WordReading.parse("""{"words":["",""],"ready":false,"problem":"“arc” could be arch, archer. Type more of it.","suggest":[]}""")
        assertFalse(p.ready)
        assertEquals("", p.readsAs("arc an"))
        assertTrue(p.problem.startsWith("“arc”"))
    }

    @Test fun completesTheWordBeingTyped() {
        assertEquals("amber ", completeLastWord("amb", "amber"))
        assertEquals("Copper otter lantern ", completeLastWord("Copper otter lan", "lantern"))
        assertEquals("copper-otter-lantern ", completeLastWord("copper-otter-lan", "lantern"))
        assertEquals("copper otter ", completeLastWord("copper ", "otter"))
        assertEquals("amber ", completeLastWord("", "amber"))
    }

    @Test fun picksTheOnlyAtriumWhileNothingIsTyped() {
        val one = listOf("styli-ab12" to "192.168.2.178:7879")
        assertEquals("192.168.2.178:7879", loneAtrium(one, ""))
        assertNull(loneAtrium(one, "10.0.0.2:7879"))
        assertNull(loneAtrium(one + ("styli-cd34" to "192.168.2.9:7879"), ""))
        assertNull(loneAtrium(emptyList(), ""))
    }
}
