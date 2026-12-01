package app.styli.ink

import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// The decisions behind "Convert now" on the tablet.
class ConvertStateTest {
    private lateinit var dir: File
    @Before fun setUp() { dir = Files.createTempDirectory("conv").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }
    private fun c(reader: Boolean = true, converting: Boolean = false, waiting: Boolean = false, done: Int = 0, total: Int = 0, failed: Int = 0) = Conversion(reader, converting, waiting, done, total, failed)

    @Test fun pollsEveryTwoSecondsWhileConvertingAndEveryFifteenOtherwise() {
        assertEquals(2_000L, ConvertState.pollDelayMs(c(converting = true)))
        assertEquals(15_000L, ConvertState.pollDelayMs(c()))
        assertEquals(15_000L, ConvertState.pollDelayMs(null))
        assertEquals(15_000L, ConvertState.pollDelayMs(c(waiting = true)))
    }

    @Test fun pollsOnlyWhenPairedAndTheAtriumIsNotTooOld() {
        assertTrue(ConvertState.shouldPoll(paired = true, supported = true))
        assertFalse(ConvertState.shouldPoll(paired = false, supported = true))
        assertFalse(ConvertState.shouldPoll(paired = true, supported = false))
    }

    @Test fun onlyAnErrorFromTheAtriumStopsThePoll() {
        assertTrue(ConvertState.pollErrorStops("the atrium is too old for this; update Styli on it"))
        assertFalse(ConvertState.pollErrorStops(null)); assertFalse(ConvertState.pollErrorStops("a file in the folder is still being written; try again in a moment")); assertFalse(ConvertState.pollErrorStops("the atrium doesn't have this notebook yet"))
        assertFalse(ConvertState.pollErrorStops("the atrium couldn't be reached"))
        assertFalse(ConvertState.pollErrorStops("this device is not paired with an atrium yet"))
        assertFalse(ConvertState.pollErrorStops("This notebook is not synced yet."))
        assertFalse(ConvertState.pollErrorStops("Sync is not running yet. Try again in a moment."))
    }

    @Test fun anAnswerAskedForBeforeAPressIsDropped() {
        val s = Stale()
        val asked = s.now
        assertTrue(s.fresh(asked))
        s.mark() // Convert now or Cancel pressed while the poll was out
        assertFalse(s.fresh(asked))
        assertTrue(s.fresh(s.now)) // a poll asked for after the press is used
    }

    @Test fun theButtonSaysWhyItCannotBeUsed() {
        assertNull(ConvertState.whyNot(paired = true, c = null, pdf = false, busy = false)) // before the first answer it is allowed
        assertNull(ConvertState.whyNot(true, c(), false, false))
        assertNotNull(ConvertState.whyNot(false, c(), false, false))
        assertTrue(ConvertState.whyNot(true, c(reader = false), false, false)!!.contains("reader"))
        assertTrue(ConvertState.whyNot(true, c(), pdf = true, busy = false)!!.contains("PDF"))
        assertTrue(ConvertState.whyNot(true, c(converting = true), false, false)!!.contains("already converting"))
        assertNotNull(ConvertState.whyNot(true, c(), false, busy = true)) // a double tap sends one
        assertTrue(ConvertState.whyNot(false, null, pdf = true, busy = false)!!.contains("PDF")) // the PDF reason comes first
    }

    @Test fun theHeaderShowsTheStateOrNothing() {
        assertNull(ConvertState.headerStatus(null))
        assertNull(ConvertState.headerStatus(c()))
        assertNull(ConvertState.headerStatus(c(reader = false, converting = true)))
        assertEquals("Converting", ConvertState.headerStatus(c(converting = true)))
        assertEquals("Waiting for you to leave this notebook", ConvertState.headerStatus(c(waiting = true)))
        assertEquals("1 page could not be read", ConvertState.headerStatus(c(failed = 1)))
        assertEquals("3 pages could not be read", ConvertState.headerStatus(c(failed = 3)))
    }

    @Test fun theBarCountsPages() {
        assertEquals("2 of 5 pages", ConvertState.barCount(c(done = 2, total = 5)))
        assertEquals(0.4f, ConvertState.barFraction(c(done = 2, total = 5)), 0.001f)
        assertEquals(0f, ConvertState.barFraction(c(total = 0)), 0f)
        assertEquals(1f, ConvertState.barFraction(c(done = 9, total = 5)), 0f)
    }

    @Test fun aConversionThatEndsWhileTheNoteIsOpenAsksToCloseIt() {
        assertTrue(ConvertState.nextEnded(false, c(converting = true), c()))
        assertFalse(ConvertState.nextEnded(false, c(converting = true), c(waiting = true))) // put off: nothing new to bring in
        assertFalse(ConvertState.nextEnded(false, c(), c())) // nothing was running
        assertFalse(ConvertState.nextEnded(false, null, c())) // the first answer
        assertTrue(ConvertState.nextEnded(true, c(), c())) // stays until the note is closed
        assertFalse(ConvertState.nextEnded(true, c(), c(converting = true))) // a new run starts over
    }

    @Test fun theMarkerLinesAreLeftOut() {
        val text = "<!-- styli:page 1 -->\n# Title\n\nbody <!-- not a marker -->\n  <!-- styli:tags a, b -->\nlast\n"
        assertEquals("# Title\n\nbody <!-- not a marker -->\nlast", ConvertState.stripMarkers(text))
        assertEquals("", ConvertState.stripMarkers("<!-- styli:page 1 -->\n"))
        assertEquals("a\nb", ConvertState.stripMarkers("a\r\nb\r\n")) // CRLF shows as plain lines
    }

    @Test fun onlyALineStartingWithTheMarkIsAClash() {
        assertTrue(ConvertState.hasClash(sequenceOf("x", "<<<<<<< this device", "y")))
        assertFalse(ConvertState.hasClash(sequenceOf("x", " <<<<<<< this device", "a <<<<<<< this device", "<<<<<<< atrium")))
    }

    @Test fun markdownIsReadFromTheFileNamedAfterTheFolderAndOnlyThere() {
        val nb = File(dir, "Maths.ink").apply { mkdirs() }
        assertNull(ConvertState.readText(nb)) // no file: the placeholder
        assertNull(ConvertState.readText(null))
        File(nb, "Other.md").writeText("not me")
        assertNull(ConvertState.readText(nb))
        File(nb, "Maths.md").writeText("<!-- styli:page 1 -->\nHello\n")
        assertEquals("Hello", ConvertState.readText(nb))
        assertEquals(File(nb, "Maths.md"), ConvertState.markdownOf(nb))
        File(nb, "Maths.md").writeBytes(byteArrayOf(0xC3.toByte(), 0x28)) // not text
        assertNull(ConvertState.readText(nb))
    }

    @Test fun theStampChangesWhenTheFileDoes() {
        val f = File(dir, "a.md"); assertNull(ConvertState.stampOf(f)); f.writeText("one")
        val a = ConvertState.stampOf(f)!!; f.writeText("three"); f.setLastModified(a.modified + 5000)
        assertTrue(a != ConvertState.stampOf(f))
    }

    @Test fun theRelativePathIsInsideTheNotesFolderWithSlashes() {
        val root = File(dir, "Tabularium")
        assertEquals("Maths/Algebra.ink", ConvertState.relPath(root, File(root, "Maths/Algebra.ink")))
        assertEquals("N.ink", ConvertState.relPath(root, File(root, "N.ink")))
        assertNull(ConvertState.relPath(root, root))
        assertNull(ConvertState.relPath(root, File(dir, "Elsewhere/N.ink")))
    }

    @Test fun aClashFileIsFoundWithoutReadingWhatIsNotAClash() {
        val nb = File(dir, "N.ink").apply { mkdirs() }
        assertFalse(ConvertState.markdownContested(nb))
        File(nb, "N.md").writeText("fine\n"); assertFalse(ConvertState.markdownContested(nb))
        File(nb, "N.md").writeText("fine\n<<<<<<< this device\n"); assertTrue(ConvertState.markdownContested(nb))
    }
}
