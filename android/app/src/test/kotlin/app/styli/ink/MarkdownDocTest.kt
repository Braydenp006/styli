package app.styli.ink

import java.io.File
import java.io.IOException
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Test

// The editor's saves must never write over text it has not seen.
class MarkdownDocTest {
    private lateinit var dir: File
    private lateinit var f: File
    @Before fun setUp() { dir = Files.createTempDirectory("doc").toFile(); f = File(dir, "N.md"); f.writeText("one") }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun savesWhatWasLoadedAndNothingElse() {
        val d = MarkdownDoc(f); assertEquals("one", d.load())
        assertEquals(MarkdownDoc.OK, d.save("one two")); assertEquals("one two", f.readText())
        assertEquals(MarkdownDoc.OK, d.save("three")); assertEquals("three", f.readText())
        assertEquals(listOf("N.md"), dir.listFiles()!!.map { it.name }) // no temp file or copy left
    }

    @Test fun refusesToOverwriteATextChangedElsewhereAndForceKeepsTheirs() {
        val d = MarkdownDoc(f); d.load()
        f.writeText("theirs, from a computer")
        assertEquals(MarkdownDoc.CHANGED, d.save("mine")); assertEquals("theirs, from a computer", f.readText())
        assertEquals("theirs, from a computer", d.theirs())
        assertEquals(MarkdownDoc.OK, d.save("mine", force = true))
        assertEquals("mine", f.readText())
        assertEquals("theirs, from a computer", File(dir, "N (other version).md").readText()) // theirs is not lost
    }

    @Test fun usingTheirsMakesTheNextSaveGoThrough() {
        val d = MarkdownDoc(f); d.load(); f.writeText("theirs")
        assertEquals("theirs", d.useTheirs())
        assertEquals(MarkdownDoc.OK, d.save("theirs and then mine")); assertEquals("theirs and then mine", f.readText())
        assertEquals(1, dir.listFiles()!!.size)
    }

    @Test fun aFileThatWentAwayIsNotMadeAgainBehindTheBack() {
        val d = MarkdownDoc(f); d.load(); f.delete()
        assertNull(d.theirs())
        assertEquals(MarkdownDoc.CHANGED, d.save("mine")); assertTrue(!f.exists())
        assertEquals(MarkdownDoc.OK, d.save("mine", force = true)); assertEquals("mine", f.readText())
    }

    @Test fun twoKeptCopiesDoNotOverwriteEachOther() {
        val d = MarkdownDoc(f); d.load()
        f.writeText("a"); d.save("x", force = true)
        f.writeText("b"); d.save("y", force = true)
        assertEquals(setOf("N.md", "N (other version).md", "N (other version 2).md"), dir.listFiles()!!.map { it.name }.toSet())
        assertEquals("y", f.readText())
    }

    @Test fun aFileThatIsNotTextIsRefusedNotDamaged() {
        f.writeBytes(byteArrayOf(0x89.toByte(), 0x50, 0x4e, 0x47, 0xff.toByte(), 0xfe.toByte()))
        try { MarkdownDoc(f).load(); fail() } catch (e: IOException) { assertTrue(e.message!!.contains("not plain text")) }
        assertEquals(6, f.length())
    }

    @Test fun aByteOrderMarkIsDroppedAndTextWithAccentsRoundTrips() {
        f.writeBytes("﻿café ✓".toByteArray())
        val d = MarkdownDoc(f); assertEquals("café ✓", d.load())
        d.save("café ✓!"); assertEquals("café ✓!", f.readText())
    }

    // A note's sticky notes and to-dos are a block at its end that the editor never shows; saves keep the file's block.
    @Test fun theCardsBlockIsKeptOutOfTheEditorAndPutBackOnSave() {
        f.writeText("one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        val d = MarkdownDoc(f); assertEquals("one\n", d.load())
        assertEquals("one\n", d.theirs())
        assertEquals(MarkdownDoc.OK, d.save("one two"))
        assertEquals("one two\n\n<!-- styli:cards -->\n- [ ] eggs\n", f.readText())
    }

    @Test fun aChangeToTheCardsAloneElsewhereIsTakenInQuietly() {
        f.writeText("one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        val d = MarkdownDoc(f); d.load()
        f.writeText("one\n\n<!-- styli:cards -->\n- [x] eggs\n") // ticked in the Nexus
        assertEquals(MarkdownDoc.OK, d.save("one two"))
        assertEquals("one two\n\n<!-- styli:cards -->\n- [x] eggs\n", f.readText())
        assertEquals(listOf("N.md"), dir.listFiles()!!.map { it.name }) // nothing kept beside it: nothing of theirs was lost
    }

    @Test fun cardsAddedElsewhereToANoteWithNoneAreKept() {
        val d = MarkdownDoc(f); d.load()
        f.writeText("one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        assertEquals(MarkdownDoc.OK, d.save("one two"))
        assertEquals("one two\n\n<!-- styli:cards -->\n- [ ] eggs\n", f.readText())
    }

    @Test fun aChangeToTheTextElsewhereIsStillRefusedWhenItHasCards() {
        f.writeText("one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        val d = MarkdownDoc(f); d.load()
        f.writeText("theirs\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        assertEquals(MarkdownDoc.CHANGED, d.save("mine"))
        assertEquals("theirs\n", d.useTheirs())
        assertEquals(MarkdownDoc.OK, d.save("mine"))
        assertEquals("mine\n\n<!-- styli:cards -->\n- [ ] eggs\n", f.readText())
    }
}
