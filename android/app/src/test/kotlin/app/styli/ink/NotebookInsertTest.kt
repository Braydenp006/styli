package app.styli.ink

import app.styli.ink.proto.Tool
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

// A blank page can be put anywhere in a column, which is how a PDF gets extra pages between its own.
class NotebookInsertTest {
    private val sizes = listOf(21000 to 29700, 29700 to 21000, 21590 to 27940)
    private fun pdfNote(): Notebook = Library { 1L }.let { it.newPdf(it.root, "Slides", sizes).notebook!! }
    private fun order(nb: Notebook) = nb.readingOrder().map { it.page.pdfPage }

    @Test fun aBlankPageGoesBetweenAndPushesTheOnesBelowDown() {
        val nb = pdfNote()
        val made = nb.insertAfter(nb.pages[0])!!
        assertEquals(listOf(1, 0, 2, 3), order(nb))
        assertEquals(listOf(0, 1, 2, 3), nb.readingOrder().map { it.page.row })
        assertEquals(sizes[0], made.page.width to made.page.height) // the size of the page it follows
        assertSame(made, nb.current)
    }

    @Test fun afterTheLastPageItJustAddsOne() {
        val nb = pdfNote()
        nb.insertAfter(nb.pages.last())
        assertEquals(listOf(1, 2, 3, 0), order(nb))
    }

    @Test fun pagesInOtherColumnsStayWhereTheyAre() {
        val nb = pdfNote()
        val side = nb.addAt(nb.pages[1], 1, 2)!! // beside the second page
        nb.insertAfter(nb.pages[0])
        assertEquals(1 to 2, side.page.col to side.page.row)
    }

    @Test fun anInfiniteCanvasIsRefused() {
        val nb = Notebook(PageModel(NewFileLook(infinite = true).pageSet()))
        assertNull(nb.insertAfter(nb.pages[0])); assertEquals(1, nb.pages.size)
    }

    @Test fun takingTheBlankPageBackMovesThePagesUpAgain() {
        val nb = pdfNote()
        nb.insertAfter(nb.pages[0])
        assertTrue(nb.removeMade())
        assertEquals(listOf(1, 2, 3), order(nb)); assertEquals(listOf(0, 1, 2), nb.readingOrder().map { it.page.row })
    }

    @Test fun twoInsertsInARowComeBackOutInOrder() {
        val nb = pdfNote()
        nb.insertAfter(nb.pages[0]); nb.insertAfter(nb.pages.first { it.page.pdfPage == 2 })
        assertEquals(listOf(1, 0, 2, 0, 3), order(nb))
        assertTrue(nb.removeMade()); assertTrue(nb.removeMade())
        assertEquals(listOf(1, 2, 3), order(nb)); assertEquals(listOf(0, 1, 2), nb.readingOrder().map { it.page.row })
    }

    private val extra = listOf(21000 to 29700, 29700 to 21000)

    @Test fun aPdfAddedToANoteGoesBelowTheRunOfTheCurrentPage() {
        val nb = pdfNote()
        val added = nb.appendPdf(nb.pages[0], extra, 1) // from the first page: below the whole run, not right after it
        assertEquals(listOf(1, 2, 3, 1, 2), order(nb))
        assertEquals(listOf(0, 0, 0, 1, 1), nb.readingOrder().map { it.page.pdfSource })
        assertEquals(listOf(3, 4), added.map { it.page.row }); assertEquals(extra, added.map { it.page.width to it.page.height })
        assertSame(added[0], nb.current)
    }

    @Test fun aPageInTheWayIsSkippedPast() {
        val nb = pdfNote()
        nb.addAt(nb.pages[2], 0, 4)!! // a page two cells below the run, with a gap between
        val added = nb.appendPdf(nb.pages[0], extra, 1)
        assertEquals(listOf(3, 5), added.map { it.page.row })
    }

    @Test fun onePageChangeUndoTakesTheWholePdfBackAndRedoBringsItBackWithItsInk() {
        val nb = pdfNote()
        val added = nb.appendPdf(nb.pages[0], extra, 1)
        added[1].add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(5f, 5f, 0, 0.5f), Pt(9f, 9f, 10, 0.5f)))
        assertTrue(nb.undoPage())
        assertEquals(listOf(1, 2, 3), order(nb))
        assertTrue(nb.redoPage())
        assertEquals(listOf(1, 2, 3, 1, 2), order(nb))
        assertEquals(1, nb.readingOrder().last().items.size) // the ink is still on its page
        assertFalse(nb.canRedoPage)
    }

    @Test fun addingNothingChangesNothing() {
        val nb = pdfNote()
        assertTrue(nb.appendPdf(nb.pages[0], emptyList(), 1).isEmpty()); assertFalse(nb.canUndoPage)
    }

    private fun assertSame(a: Any?, b: Any?) = org.junit.Assert.assertSame(a, b)
}

class NotebookInsertSavedTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ })
    @Before fun setUp() { dir = Files.createTempDirectory("insert").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun theNewOrderAndTheBlankPageSurviveSavingAndReloading() {
        val v = vault(); val l = v.load()
        val n = l.newPdf(l.root, "Slides", listOf(21000 to 29700, 21000 to 29700, 21000 to 29700))
        v.storePdf(n, java.io.ByteArrayInputStream(ByteArray(10)))
        assertTrue(v.save(l).isEmpty())
        val blank = n.notebook!!.insertAfter(n.notebook!!.pages[1])!!
        blank.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(5f, 5f, 0, 0.5f), Pt(9f, 9f, 10, 0.5f)))
        assertTrue(v.save(l).isEmpty())

        val v2 = vault(); val l2 = v2.load(pages = false)
        val back = l2.root.files.single()
        v2.attachPages(back, back.disk!!, v2.readPages(back.disk!!))
        val ordered = back.notebook!!.readingOrder()
        assertEquals(listOf(1, 2, 0, 3), ordered.map { it.page.pdfPage })
        assertEquals(listOf(0, 1, 2, 3), ordered.map { it.page.row })
        assertEquals(1, ordered[2].items.size)
        assertNull(v2.autosave(l2, null))
    }

    @Test fun aSecondPdfIsKeptBesideTheFirstAndItsPagesNameIt() {
        val v = vault(); val l = v.load()
        val n = l.newPdf(l.root, "Slides", listOf(21000 to 29700))
        v.storePdf(n, java.io.ByteArrayInputStream(byteArrayOf(1, 2, 3)))
        assertEquals(1, v.nextPdfSource(n))
        v.storePdf(n, java.io.ByteArrayInputStream(byteArrayOf(4, 5, 6)), 1)
        assertEquals(2, v.nextPdfSource(n))
        assertEquals(File(n.disk, "source-2.pdf"), n.pdfFile(1))
        n.notebook!!.appendPdf(n.notebook!!.pages[0], listOf(21000 to 29700, 21000 to 29700), 1)
        assertTrue(v.save(l).isEmpty())
        assertEquals(listOf<Byte>(1, 2, 3), File(n.disk, "source.pdf").readBytes().toList()) // the first one untouched
        assertEquals(listOf<Byte>(4, 5, 6), File(n.disk, "source-2.pdf").readBytes().toList())

        val v2 = vault(); val l2 = v2.load(pages = false); val back = l2.root.files.single()
        v2.attachPages(back, back.disk!!, v2.readPages(back.disk!!))
        val pages = back.notebook!!.readingOrder()
        assertEquals(listOf(1 to 0, 1 to 1, 2 to 1), pages.map { it.page.pdfPage to it.page.pdfSource }.let { listOf(it[0], it[1], it[2]) })
        assertNull(v2.autosave(l2, null))
    }

    @Test fun anInkNoteWithNoPdfYetGetsItsFirstAsSourceDotPdf() {
        val v = vault(); val l = v.load()
        val n = l.newFile(l.root, "Plain")
        assertEquals(0, v.nextPdfSource(n))
    }

    @Test fun aCopyThatCannotBeKeptIsDroppedAndNeverReplacesAnother() {
        val v = vault(); val l = v.load()
        val n = l.newFile(l.root, "Plain")
        v.storePdf(n, java.io.ByteArrayInputStream(byteArrayOf(1)), 0)
        try { v.storePdf(n, java.io.ByteArrayInputStream(byteArrayOf(9)), 0); org.junit.Assert.fail("should refuse") } catch (_: java.io.IOException) {}
        assertEquals(listOf<Byte>(1), File(n.disk, "source.pdf").readBytes().toList())
        v.dropPdf(n, 1); assertTrue(File(n.disk, "source.pdf").exists()) // dropping another number leaves it alone
    }
}
