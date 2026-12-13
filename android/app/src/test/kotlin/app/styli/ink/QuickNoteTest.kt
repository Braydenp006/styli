package app.styli.ink

import app.styli.ink.proto.Template
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test
import java.time.ZoneId
import java.time.ZonedDateTime

/** Quick notes (DESIGN.md, "Quick notes"): named by the time, made in the top-level Quick notes folder. */
class QuickNoteTest {
    private val toronto = ZoneId.of("America/Toronto")
    private val at = ZonedDateTime.of(2026, 12, 11, 14, 32, 59, 0, toronto).toInstant().toEpochMilli()

    @Test fun nameIsTheMinuteWithADot() {
        assertEquals("Dec 11 14.32", quickNoteName(at, toronto))
        assertEquals("Jan 3 09.05", quickNoteName(ZonedDateTime.of(2027, 1, 3, 9, 5, 0, 0, toronto).toInstant().toEpochMilli(), toronto))
    }

    @Test fun madeInQuickNotesWhichIsMadeOnce() {
        val lib = Library { at }
        val a = lib.quickNote(NewFileLook(template = Template.TEMPLATE_LINED))
        val b = lib.quickNote()
        val folder = lib.root.folders.single { it.name == QUICK_NOTES_FOLDER }
        assertEquals(listOf(a, b), folder.files.toList())
        assertEquals(FileKind.INK, a.kind)
        assertEquals(Template.TEMPLATE_LINED, a.notebook!!.current.page.template)
        assertEquals(quickNoteName(at) + " 2", b.name) // two in one minute: the second gets the next free name
        assertSame(folder, lib.folderAtPath(QUICK_NOTES_FOLDER))
    }

    @Test fun phoneQuickNoteIsMarkdownBesideTheInkOnes() {
        val lib = Library { at }
        val ink = lib.quickNote()
        val md = lib.quickMarkdown()
        val folder = lib.folderAtPath(QUICK_NOTES_FOLDER)
        assertEquals(FileKind.MARKDOWN, md.kind)
        assertEquals(listOf(ink, md), folder.files.toList())
        assertEquals(quickNoteName(at), ink.name)
        assertEquals(quickNoteName(at) + " 2", md.name) // one name per minute, whatever the kind
    }
}
