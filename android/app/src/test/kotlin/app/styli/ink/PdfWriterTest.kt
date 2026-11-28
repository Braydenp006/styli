package app.styli.ink

import java.io.ByteArrayOutputStream
import java.util.zip.Deflater
import java.util.zip.DeflaterOutputStream
import java.util.zip.InflaterInputStream
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

// The export writes a PDF a page at a time. These check the file is well formed: the cross-reference table points at the
// objects, the pages come in order with their own sizes, and each picture inflates back to exactly the pixels given.
class PdfWriterTest {
    private fun rgb(w: Int, h: Int, seed: Int) = ByteArray(w * h * 3) { ((it * 31 + seed) % 251).toByte() }
    private fun flate(raw: ByteArray) = ByteArrayOutputStream().also { o -> DeflaterOutputStream(o, Deflater()).use { it.write(raw) } }.toByteArray()

    private fun make(vararg pages: Triple<Int, Int, ByteArray>): ByteArray {
        val out = ByteArrayOutputStream(); val w = PdfWriter(out)
        pages.forEachIndexed { i, (wp, hp, raw) -> w.addPage(wp, hp, 4 + i, 3, flate(raw)) }
        w.finish(); return out.toByteArray()
    }

    @Test fun theCrossReferenceTablePointsAtEveryObject() {
        val pdf = make(Triple(595, 842, rgb(4, 3, 1)), Triple(842, 595, rgb(5, 3, 2)), Triple(612, 792, rgb(6, 3, 3)))
        val text = String(pdf, Charsets.ISO_8859_1)
        assertTrue(text.startsWith("%PDF-1.4")); assertTrue(text.trimEnd().endsWith("%%EOF"))
        val start = Regex("startxref\n(\\d+)\n").find(text)!!.groupValues[1].toInt()
        assertEquals("xref", text.substring(start, start + 4))
        val lines = text.substring(start).lines()
        val count = lines[1].removePrefix("0 ").toInt()
        assertEquals(3 + 3 * 3, count)
        for (id in 1 until count) {
            val off = lines[2 + id].substring(0, 10).toInt()
            assertTrue("object $id", text.startsWith("$id 0 obj\n", off))
        }
    }

    @Test fun pagesComeInOrderWithTheirOwnSizes() {
        val text = String(make(Triple(595, 842, rgb(4, 3, 1)), Triple(842, 595, rgb(5, 3, 2))), Charsets.ISO_8859_1)
        assertEquals(listOf("595 842", "842 595"), Regex("/MediaBox \\[0 0 (\\d+ \\d+)\\]").findAll(text).map { it.groupValues[1] }.toList())
        assertTrue(text.contains("/Count 2 /Kids [3 0 R 6 0 R]"))
        assertTrue(text.contains("/Root 1 0 R"))
    }

    @Test fun eachPictureInflatesBackToTheExactPixels() {
        val a = rgb(4, 3, 1); val b = rgb(5, 3, 2)
        val pdf = make(Triple(100, 100, a), Triple(100, 100, b))
        val text = String(pdf, Charsets.ISO_8859_1)
        // the image streams are the ones whose dictionary says /FlateDecode
        val images = Regex("/Filter /FlateDecode /Length (\\d+) >>\nstream\n").findAll(text).toList()
        assertEquals(2, images.size)
        val raws = images.map { m ->
            val from = m.range.last + 1; val len = m.groupValues[1].toInt()
            InflaterInputStream(pdf.copyOfRange(from, from + len).inputStream()).readBytes()
        }
        assertTrue(raws[0].contentEquals(a)); assertTrue(raws[1].contentEquals(b))
    }

    @Test(expected = IllegalArgumentException::class) fun aPdfWithNoPagesIsRefused() { PdfWriter(ByteArrayOutputStream()).finish() }
}

class PdfExportTest {
    private val sizes = listOf(21000 to 29700, 29700 to 21000, 21590 to 27940)

    @Test fun pointsAreSeventyTwoToTheInch() {
        assertEquals(595, PdfExport.points(21000)); assertEquals(842, PdfExport.points(29700)); assertEquals(612, PdfExport.points(21590)); assertEquals(1, PdfExport.points(0))
    }

    @Test fun pagesKeepTheirOwnSizeAndOrientationInReadingOrder() {
        val l = Library { 1L }; val n = l.newPdf(l.root, "Mixed", sizes)
        val nb = n.notebook!!
        val blank = nb.insertAfter(nb.pages[0])!! // a blank page between the first and second
        val order = PdfExport.order(nb)
        assertEquals(listOf(1, 0, 2, 3), order.map { it.page.pdfPage })
        assertEquals(listOf(595 to 842, 595 to 842, 842 to 595, 612 to 792), order.map { PdfExport.sizeOf(it, 10, 10) })
        assertTrue(order[1] === blank)
    }

    @Test fun aCanvasTakesTheShapeOfItsPicture() {
        val nb = Notebook(PageModel(NewFileLook(infinite = true).pageSet()))
        assertEquals(595 to 595, PdfExport.sizeOf(nb.pages[0], 1000, 1000)); assertEquals(595 to 297, PdfExport.sizeOf(nb.pages[0], 2000, 1000))
    }
}
