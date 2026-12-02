package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// The decisions behind the "Related notes" section of the converted-text sheet.
class RelatedStateTest {
    private fun note(id: String, title: String = "Note $id", folder: String = "", reason: String = "") = RelatedNote(id, title, folder, reason)

    @Test fun rowsKeepTheAtriumsOrderAndAreMutedWhenTheNoteIsNotHere() {
        val rows = RelatedState.rows(listOf(note("a"), note("b"), note("c")), local = setOf("b"))
        assertEquals(listOf("a", "b", "c"), rows.map { it.id })
        assertEquals(listOf(false, true, false), rows.map { it.local })
        assertEquals("Note b", rows[1].title)
    }

    @Test fun nothingAtAllWhenTheAtriumHasNoRelatedNotesAndNothingWaiting() {
        assertEquals(RelatedUi.None, RelatedState.section(emptyList(), 0, null))
        assertEquals(RelatedUi.None, RelatedState.section(emptyList(), -1, null))
        assertEquals(RelatedUi.None, RelatedState.section(RelatedState.rows(emptyList(), emptySet()), 0, null))
    }

    @Test fun lookingForRelatedNotesWhilePairsAreStillToCheck() {
        val s = RelatedState.section(emptyList(), 2, null)
        assertTrue(s is RelatedUi.Waiting)
        assertEquals("Looking for related notes: 2 pairs still to check", (s as RelatedUi.Waiting).text)
        assertEquals("Looking for related notes: 1 pair still to check", RelatedState.waitingText(1))
        assertNull(RelatedState.waitingText(0))
        assertNull(RelatedState.waitingText(-1))
    }

    @Test fun rowsCarryWhatIsStillBeingLookedAt() {
        val s = RelatedState.section(RelatedState.rows(listOf(note("a")), setOf("a")), 3, null) as RelatedUi.Rows
        assertEquals(1, s.rows.size)
        assertTrue(s.rows[0].local)
        assertEquals("Looking for related notes: 3 pairs still to check", s.waiting)
        assertNull((RelatedState.section(RelatedState.rows(listOf(note("a")), emptySet()), 0, null) as RelatedUi.Rows).waiting)
    }

    @Test fun anErrorIsShownInWords() {
        val s = RelatedState.section(emptyList(), 0, "the atrium could not be reached")
        assertTrue(s is RelatedUi.Failed)
        assertEquals("the atrium could not be reached", (s as RelatedUi.Failed).message)
    }

    @Test fun askedOnlyWhilePairedSupportedAndOnScreen() {
        assertTrue(RelatedState.shouldLoad(paired = true, supported = true, onScreen = true))
        assertFalse(RelatedState.shouldLoad(paired = false, supported = true, onScreen = true))
        assertFalse(RelatedState.shouldLoad(paired = true, supported = false, onScreen = true))
        assertFalse(RelatedState.shouldLoad(paired = true, supported = true, onScreen = false))
    }

    @Test fun onlyATooOldAtriumHidesTheSection() {
        assertTrue(RelatedState.errorHides("the atrium is too old for this; update Styli on it"))
        assertFalse(RelatedState.errorHides(null))
        assertFalse(RelatedState.errorHides(""))
        assertFalse(RelatedState.errorHides("the atrium couldn't be reached"))
        assertFalse(RelatedState.errorHides("This notebook is not synced yet."))
        assertFalse(RelatedState.errorHides("Sync is not running yet. Try again in a moment."))
    }

    @Test fun theButtonCountsWhatThereIsToSee() {
        assertNull(RelatedState.buttonLabel(null)) // nothing asked yet: nothing shown
        assertNull(RelatedState.buttonLabel(RelatedUi.None))
        assertEquals("Related (2)", RelatedState.buttonLabel(RelatedUi.Rows(RelatedState.rows(listOf(note("a"), note("b")), emptySet()), null)))
        assertEquals("Related", RelatedState.buttonLabel(RelatedUi.Waiting("Looking for related notes")))
        assertEquals("Related", RelatedState.buttonLabel(RelatedUi.Failed("what went wrong")))
    }
}
