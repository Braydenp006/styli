package app.styli.ink

import app.styli.ink.proto.Tool
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** A PDF's handwriting made editable (E3): the page moves onto the cleaned PDF and gains the strokes in one undo step. */
class LiftInkTest {
    @Test
    fun liftingIsOneUndoStep() {
        val m = PageModel()
        val pdfPage = m.page.toBuilder().setPdfPage(1).setPdfSource(0).build()
        assertTrue(m.setPage(pdfPage))
        val s = LiftedStroke(Tool.TOOL_PEN, 0xFFFF0000.toInt(), 35, listOf(Pt(10f, 20f, 0, 1f), Pt(30f, 40f, 0, 1f)))
        assertTrue(m.liftInk(pdfPage.toBuilder().setPdfSource(1).build(), listOf(s)))
        assertEquals(1, m.page.pdfSource)
        assertEquals(1, m.items.size)
        assertEquals(35, m.items[0].width)
        assertTrue(m.undo()) // the page is back on the PDF with the handwriting printed on it, and has no strokes
        assertEquals(0, m.page.pdfSource)
        assertEquals(0, m.items.size)
        assertTrue(m.redo())
        assertEquals(1, m.page.pdfSource)
        assertEquals(1, m.items.size)
        assertFalse(m.liftInk(m.page, emptyList())) // nothing found: nothing changes
    }
}
