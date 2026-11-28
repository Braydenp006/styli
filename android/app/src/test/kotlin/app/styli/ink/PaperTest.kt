package app.styli.ink

import app.styli.ink.proto.Template
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

// The paper styles and sizes to choose from: every style has its own name, and every paper is found again from its size.
class PaperTest {
    @Test fun everyStyleHasItsOwnNameAndNumber() {
        assertEquals(Paper.STYLES.size, Paper.STYLES.map(Paper::label).toSet().size)
        assertEquals(Paper.STYLES.size, Paper.STYLES.map { it.number }.toSet().size)
        assertTrue(Template.TEMPLATE_LINED in Paper.STYLES && Template.TEMPLATE_GRID in Paper.STYLES) // what older notes use can still be chosen
    }

    @Test fun theNewNoteGridIsLooserThanTheOldOne() {
        assertEquals(500, Paper.step(Template.TEMPLATE_GRID)); assertEquals(800, Paper.step(Template.TEMPLATE_LINED)) // as they always were
        assertTrue(Paper.step(Paper.NEW_NOTE) > Paper.step(Template.TEMPLATE_GRID))
    }

    @Test fun everyPaperIsFoundFromItsSizeInEitherOrientation() {
        for (p in PageSizes.Paper.entries) for (land in listOf(false, true)) {
            val (w, h) = PageSizes.of(p, land)
            val set = app.styli.ink.proto.PageSet.newBuilder().setWidth(w).setHeight(h).build()
            assertEquals(p, PageSizes.paperOf(set)); assertEquals(land, PageSizes.isLandscape(set))
            assertEquals(p, PageSizes.paperOf(PageSizes.withPaper(set, p)))
        }
        assertEquals(null, PageSizes.paperOf(app.styli.ink.proto.PageSet.newBuilder().setWidth(12345).setHeight(54321).build()))
    }

    @Test fun anotherPaperKeepsTheWayUp() {
        val land = app.styli.ink.proto.PageSet.newBuilder().setWidth(29700).setHeight(21000).build()
        assertEquals(35560 to 21590, PageSizes.withPaper(land, PageSizes.Paper.LEGAL).let { it.width to it.height })
    }

    @Test fun allPagesTakeTheNewLookButAPdfPageKeepsItsSize() {
        val a = PageModel(); val b = PageModel()
        b.setPage(b.page.toBuilder().setWidth(10000).setHeight(15000).setPdfPage(2).setRow(1).build())
        val nb = Notebook(a).also { it.adopt(b) }
        for (p in nb.pages) {
            val keep = if (p.page.pdfPage > 0) p.page else null
            val ps = app.styli.ink.proto.PageSet.newBuilder().setWidth(14800).setHeight(21000).setTemplate(Template.TEMPLATE_DOTS).build()
            val bld = ps.toBuilder().setCol(p.page.col).setRow(p.page.row).setPdfPage(p.page.pdfPage)
            if (keep != null) bld.setWidth(keep.width).setHeight(keep.height)
            p.setPage(bld.build())
        }
        assertEquals(14800, a.page.width); assertEquals(Template.TEMPLATE_DOTS, b.page.template)
        assertEquals(10000, b.page.width)
    }

    @Test fun paperColourDefaultsFollowTheThemeAndACustomOneWins() {
        assertEquals(0xFFFFFFFF.toInt(), Paper.fill(0, false)); assertEquals(Paper.DARK_PAGE, Paper.fill(0, true))
        assertEquals(0xFFFFF3B0.toInt(), Paper.fill(0xFFFFF3B0.toInt(), true)) // a chosen colour is used in both themes
        assertTrue(Paper.isDark(Paper.DARK_PAGE)); assertTrue(!Paper.isDark(0xFFFFF3B0.toInt())); assertTrue(!Paper.isDark(0xFFFFFFFF.toInt()))
        assertTrue(Paper.isDark(0xFF1B2A49.toInt())) // a dark blue page also turns black ink white
    }

    @Test fun thePaperColourIsKeptInTheLog() {
        val p = CoverPage.blank()
        p.setPage(p.page.toBuilder().setColor(0xFF1B2A49.toInt()).build())
        val back = CoverPage.decode(CoverPage.encode(p, InkLogWriter("a")))
        assertEquals(0xFF1B2A49.toInt(), back.page.color)
        assertEquals(0, CoverPage.decode(CoverPage.encode(CoverPage.blank(), InkLogWriter("a"))).page.color) // older pages read as the default
    }
}
