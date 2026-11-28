package app.styli.ink

import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// Words of a PDF page taken in with the highlighter are kept as a TextHighlight: boxes by line, the colour and the quoted words.
class TextHighlightTest {
    private val yellow = 0x99FFEB3B.toInt()
    private fun line(l: Float, r: Float, t: Float = 100f, b: Float = 120f) = HRect(l, t, r, b)

    @Test fun wordsOnOneLineBecomeOneBarWithTheLinesFullHeight() {
        val words = listOf(line(10f, 40f, 100f, 118f), line(46f, 80f, 102f, 122f), line(86f, 120f, 99f, 119f)) // gaps of 6: a space
        assertEquals(listOf(HRect(10f, 99f, 120f, 122f)), TextLines.merge(words))
    }

    @Test fun twoLinesStayTwoBarsAndAWideGapSplitsAColumn() {
        val out = TextLines.merge(listOf(line(10f, 50f, 100f, 120f), line(10f, 60f, 130f, 150f), line(200f, 250f, 100f, 120f)))
        assertEquals(listOf(HRect(10f, 100f, 50f, 120f), HRect(200f, 100f, 250f, 120f), HRect(10f, 130f, 60f, 150f)), out)
    }

    @Test fun overlappingBoxesDoNotDoubleUpAndEmptyOnesAreDropped() {
        assertEquals(listOf(HRect(10f, 100f, 90f, 120f)), TextLines.merge(listOf(line(10f, 60f), line(40f, 90f), HRect(5f, 5f, 5f, 9f))))
        assertTrue(TextLines.merge(emptyList()).isEmpty())
    }

    @Test fun aHighlightIsOneUndoStepAndGoesAndComesBackWithItsWords() {
        val p = PageModel()
        val h = p.addHighlight(yellow, listOf(line(10f, 90f)), "the quoted words")!!
        assertEquals(listOf(h), p.highlights); assertEquals(listOf<String>(), p.order) // not a layer
        assertTrue(p.undo()); assertTrue(p.highlights.isEmpty())
        assertTrue(p.redo()); assertEquals("the quoted words", p.highlights.single().text)
    }

    @Test fun nothingToHighlightAddsNothing() {
        val p = PageModel(); assertNull(p.addHighlight(yellow, emptyList(), "")); assertFalse(p.canUndo)
    }

    @Test fun theEraserTakesAHighlightOnlyWhereItTouchesAndOnlyIfAllowed() {
        val p = PageModel(); p.addHighlight(yellow, listOf(line(10f, 90f)), "words")
        assertFalse(p.erase(500f, 500f, 5f, false, EraseOnly.HIGHLIGHTS)) // far away
        assertFalse(p.erase(50f, 110f, 5f, false, EraseOnly.INK)) // not the kind it may touch
        assertEquals(1, p.highlights.size)
        assertTrue(p.erase(50f, 125f, 6f, false, EraseOnly.HIGHLIGHTS)) // the disc reaches the bar's edge
        p.endErase()
        assertTrue(p.highlights.isEmpty())
        assertTrue(p.undo()); assertEquals(1, p.highlights.size)
    }

    @Test fun theLogCarriesItAndAReaderRebuildsItExactly() {
        val p = PageModel(); val h = p.addHighlight(yellow, listOf(line(10f, 90f), line(10f, 40f, 130f, 150f)), "two lines of words")!!
        val w = InkLogWriter("a", 0, { 1L })
        val read = InkLogReader.read(w.header() + w.encode(listOf(Ev.PageChanged(p.page)) + p.log.toList())).page
        assertEquals(listOf(h.copy(id = h.id)), read.highlights)
        // and a removal
        p.undo()
        val w2 = InkLogWriter("a", 10, { 1L })
        val gone = InkLogReader.read(w2.header() + w2.encode(listOf(Ev.PageChanged(p.page)) + p.log.toList())).page
        assertTrue(gone.highlights.isEmpty())
    }
}

class TextHighlightLassoTest {
    private val yellow = 0x99FFEB3B.toInt()
    private fun square(l: Float, t: Float, r: Float, b: Float) = floatArrayOf(l, t, r, t, r, b, l, b)

    @Test fun aLoopTakesAHighlightMostlyInsideItAndNotOneMostlyOutside() {
        val p = PageModel()
        val a = p.addHighlight(yellow, listOf(HRect(100f, 100f, 500f, 140f)), "a")!!
        val b = p.addHighlight(yellow, listOf(HRect(100f, 300f, 500f, 340f)), "b")!!
        assertEquals(setOf(a.id), LassoGeometry.selectedHighlights(p.highlights, square(50f, 80f, 520f, 160f)))
        assertEquals(setOf(a.id), LassoGeometry.selectedHighlights(p.highlights, square(50f, 80f, 330f, 160f))) // the left 57% of a counts
        assertTrue(LassoGeometry.selectedHighlights(p.highlights, square(300f, 80f, 520f, 160f)).isEmpty()) // under half
        assertEquals(setOf(a.id, b.id), LassoGeometry.selectedHighlights(p.highlights, square(0f, 0f, 600f, 400f)))
        assertTrue(LassoGeometry.selectedHighlights(p.highlights, floatArrayOf(1f, 1f, 2f, 2f)).isEmpty()) // not a loop
    }

    @Test fun deletingAndRecolouringAreOneUndoStepEach() {
        val p = PageModel()
        val a = p.addHighlight(yellow, listOf(HRect(100f, 100f, 500f, 140f)), "a")!!
        val b = p.addHighlight(yellow, listOf(HRect(100f, 300f, 500f, 340f)), "b")!!
        val green = 0x9976FF03.toInt()
        assertTrue(p.recolorHighlights(setOf(a.id), green))
        assertEquals(listOf(green, yellow), p.highlights.map { it.color })
        assertFalse(p.recolorHighlights(setOf(a.id), green)) // already that colour: no step
        assertTrue(p.undo()); assertEquals(listOf(yellow, yellow), p.highlights.map { it.color })
        assertTrue(p.delete(setOf(a.id, b.id))); assertTrue(p.highlights.isEmpty())
        assertTrue(p.undo()); assertEquals(listOf(a.id, b.id), p.highlights.map { it.id })
    }
}

class TextHighlightSavedTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ })
    @Before fun setUp() { dir = Files.createTempDirectory("hl").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun aHighlightSurvivesSavingReloadingAndBeingPutBack() {
        val v = vault(); val l = v.load()
        val n = l.newPdf(l.root, "Slides", listOf(21000 to 29700))
        v.storePdf(n, java.io.ByteArrayInputStream(ByteArray(10)))
        val page = n.notebook!!.pages[0]
        val h = page.addHighlight(0x99FFEB3B.toInt(), listOf(HRect(100f, 200f, 900f, 260f)), "kept words")!!
        assertTrue(v.save(l).isEmpty())

        val v2 = vault(); val l2 = v2.load(pages = false); val back = l2.root.files.single()
        v2.attachPages(back, back.disk!!, v2.readPages(back.disk!!))
        assertEquals(listOf(h), back.notebook!!.pages[0].highlights)
        assertNull(v2.autosave(l2, null))

        // written whole again (a missing note put back from memory) it is still there
        File(dir, "Slides.ink").deleteRecursively()
        v2.rescan(l2, v2.look(), null)
        val folder = l2.root
        assertTrue(back.missing)
        assertNull(v2.putBack(l2, folder, back))
        val v3 = vault(); val l3 = v3.load(pages = false); val again = l3.root.files.single()
        v3.attachPages(again, again.disk!!, v3.readPages(again.disk!!))
        assertEquals("kept words", again.notebook!!.pages[0].highlights.single().text)
    }
}

// The list of a note's highlights: PDF page numbers, reading order, top to bottom on a page.
class HighlightListTest {
    @Test fun listsByPdfPageNumberThenTopToBottom() {
        val a = PageModel(); val b = PageModel()
        a.setPage(a.page.toBuilder().setPdfPage(5).build()); b.setPage(b.page.toBuilder().setPdfPage(2).setRow(1).build())
        a.addHighlight(1, listOf(HRect(0f, 200f, 9f, 210f)), "lower"); a.addHighlight(2, listOf(HRect(0f, 50f, 9f, 60f)), "upper")
        b.addHighlight(3, listOf(HRect(0f, 10f, 9f, 20f)), "second sheet")
        val nb = Notebook(a).also { it.adopt(b) }
        assertEquals(listOf(5 to "upper", 5 to "lower", 2 to "second sheet"), nb.highlightList().map { it.number to it.text })
    }
}
