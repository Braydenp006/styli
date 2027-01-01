package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

/** A recording starts before its note is made: what is written beside it, so none is lost and none goes in two notes. */
class AudireSessionTest {
    @get:Rule val tmp = TemporaryFolder()

    @Test fun aRecordingGetsItsNoteOnceItIsMade() {
        val dir = tmp.newFolder()
        Session("", "Audire/Work", "Meeting").write(dir)
        assertEquals(Session("", "Audire/Work", "Meeting"), Session.read(dir)) // cut off here, the next start still makes its note there
        assertTrue(Session.give(dir, "made"))
        assertEquals("made", Session.read(dir)?.note)
    }

    @Test fun oneAttachedElsewhereOrThrownAwayKeepsItsOwn() {
        val dir = tmp.newFolder()
        Session("").write(dir)
        Session("mine").write(dir)
        assertFalse(Session.give(dir, "made"))
        assertEquals("mine", Session.read(dir)?.note)
        Session.drop(dir)
        assertFalse(Session.give(dir, "made"))
        assertNull(Session.read(dir))
    }

    @Test fun oneAnOlderVersionLeftIsRead() {
        val dir = tmp.newFolder()
        File(dir, "note.txt").writeText("abc\n")
        assertEquals(Session("abc"), Session.read(dir))
    }
}
