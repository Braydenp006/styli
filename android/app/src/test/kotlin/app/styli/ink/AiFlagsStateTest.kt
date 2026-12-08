package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AiFlagsStateTest {
    @Test fun eachSwitchSendsItsOwnWord() {
        assertEquals("lock", AiFlagsState.word(lock = true, on = true))
        assertEquals("unlock", AiFlagsState.word(lock = true, on = false))
        assertEquals("pin", AiFlagsState.word(lock = false, on = true))
        assertEquals("unpin", AiFlagsState.word(lock = false, on = false))
    }

    @Test fun anAtriumWithoutTheSwitchesHidesThemOtherErrorsAreSaid() {
        assertTrue(AiFlagsState.errorHides("the atrium is too old for this; update Styli on it"))
        assertTrue(AiFlagsState.errorHides("no reader is set up on the atrium"))
        assertFalse(AiFlagsState.errorHides("the atrium couldn't be reached"))
        assertFalse(AiFlagsState.errorHides(null))
    }

    @Test fun theSwitchesWaitForTheAtrium() {
        assertEquals("Asking the atrium…", AiFlagsState.whyNot(null, null))
        assertEquals("Needs the atrium: the atrium couldn't be reached", AiFlagsState.whyNot(AiFlags(true, false), "the atrium couldn't be reached"))
        assertNull(AiFlagsState.whyNot(AiFlags(false, true), null))
    }

    @Test fun aDismissedRowGoesAtOnce() {
        val a = RelatedRow("a", "A", "", "", true)
        val b = RelatedRow("b", "B", "", "", false)
        val two = RelatedUi.Rows(listOf(a, b), null)
        val one = RelatedState.without(two, "a") as RelatedUi.Rows
        assertEquals(listOf(b), one.rows)
        assertEquals(RelatedUi.None, RelatedState.without(RelatedUi.Rows(listOf(a), null), "a"))
        val waiting = RelatedState.without(RelatedUi.Rows(listOf(a), "Looking for related notes: 2 pairs still to check"), "a")
        assertEquals("Looking for related notes: 2 pairs still to check", (waiting as RelatedUi.Waiting).text)
    }
}
