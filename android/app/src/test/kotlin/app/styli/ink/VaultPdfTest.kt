package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.ByteArrayInputStream
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// A PDF is an ink note with the PDF beside it: one page for each PDF page, each naming the page drawn behind its ink.
// (Drawing the PDF needs Android's renderer and is tried on the tablet; this is the model, the files and the saving.)
class VaultPdfTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ })
    private val sizes = listOf(21000 to 29700, 29700 to 21000, 21590 to 27940) // portrait A4, landscape A4, letter
    private val pdfBytes = ByteArray(5000) { (it * 7).toByte() } // not a real PDF: storing never reads it

    @Before fun setUp() { dir = Files.createTempDirectory("pdf").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    private fun pts() = listOf(Pt(5f, 5f, 0, 0.5f), Pt(9f, 9f, 10, 0.5f))

    @Test fun aPdfNoteHasOnePageForEachPdfPageInAColumnWithTheirOwnSizes() {
        val l = Library { now++ }
        val n = l.newPdf(l.root, "Slides", sizes)
        assertEquals(FileKind.PDF, n.kind); assertTrue(n.hasPages)
        val pages = n.notebook!!.pages
        assertEquals(listOf(1, 2, 3), pages.map { it.page.pdfPage })
        assertEquals(sizes, pages.map { it.page.width to it.page.height })
        assertEquals(listOf(0, 1, 2), pages.map { it.page.row }); assertTrue(pages.all { it.page.col == 0 })
    }

    @Test fun aPageAddedBesideAPdfPageIsBlank() {
        val l = Library { now++ }
        val nb = l.newPdf(l.root, "Slides", sizes).notebook!!
        val added = nb.add(nb.pages.last(), Dir.DOWN)!!
        assertEquals(0, added.page.pdfPage)
    }

    @Test fun pointsBecomeHundredthsOfAMillimetre() {
        assertEquals(20990, PdfPages.unitsOf(595)) // A4 is 595.28 points wide, which a PDF reader reports as 595
        assertEquals(1, PdfPages.unitsOf(0))
        assertEquals(256, PdfPages.bucketFor(100)); assertEquals(1024, PdfPages.bucketFor(600)); assertEquals(2048, PdfPages.bucketFor(99999))
    }

    @Test fun theNoteTheFileAndTheInkSurviveSavingAndReloading() {
        val v = vault(); val l = v.load()
        val f = l.newFolder("Course")
        val n = l.newPdf(f, "Lecture 1", sizes)
        v.storePdf(n, ByteArrayInputStream(pdfBytes))
        n.notebook!!.pages[1].add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, pts())
        assertTrue(v.save(l).isEmpty())
        assertArrayEquals(pdfBytes, File(dir, "Course/Lecture 1.ink/source.pdf").readBytes()) // unchanged, byte for byte

        val v2 = vault(); val again = v2.load(pages = false)
        val back = again.root.folders.single().files.single()
        assertEquals(FileKind.PDF, back.kind); assertTrue(back.hasPages)
        assertEquals(File(dir, "Course/Lecture 1.ink/source.pdf"), back.pdfFile())
        v2.attachPages(back, back.disk!!, v2.readPages(back.disk!!))
        val pages = back.notebook!!.pages
        assertEquals(listOf(1, 2, 3), pages.map { it.page.pdfPage })
        assertEquals(sizes, pages.map { it.page.width to it.page.height })
        assertEquals(1, pages[1].items.size)
        assertNull(v2.autosave(again, null)) // loading is not a change to write
    }

    @Test fun anInkNoteStaysInk() {
        val v = vault(); val l = v.load()
        l.newFile(l.root, "Plain"); assertTrue(v.save(l).isEmpty())
        val back = vault().load(pages = false).root.files.single()
        assertEquals(FileKind.INK, back.kind); assertFalse(back.pdfFile()!!.exists())
    }

    @Test fun aCopyThatFailsLeavesNothingBehind() {
        val v = vault(); val l = v.load()
        val n = l.newPdf(l.root, "Broken", sizes)
        val folder = n.disk!!
        assertTrue(folder.isDirectory)
        val bad = object : java.io.InputStream() { override fun read(): Int = throw java.io.IOException("the card was pulled out") }
        try { v.storePdf(n, bad); org.junit.Assert.fail("should have thrown") } catch (_: java.io.IOException) {}
        assertFalse(File(folder, "source.pdf").exists()); assertFalse(File(folder, ".source.pdf.tmp").exists())
        v.discardNew(l, n)
        assertTrue(l.root.files.isEmpty()); assertFalse(folder.exists())
    }

    @Test fun aPdfNoteGoesToTheTrashAndComesBackWithItsPdf() {
        val v = vault(); val l = v.load()
        val n = l.newPdf(l.root, "Slides", sizes); v.storePdf(n, ByteArrayInputStream(pdfBytes)); assertTrue(v.save(l).isEmpty())
        l.delete(l.root, n)
        assertTrue(File(n.disk, "source.pdf").exists()) // in .trash, still whole
        l.restore(l.trash.single())
        assertArrayEquals(pdfBytes, File(dir, "Slides.ink/source.pdf").readBytes())
        assertEquals(FileKind.PDF, vault().load(pages = false).root.files.single().kind)
    }
}
