package app.styli.ink

import java.io.OutputStream

/**
 * Writes a PDF in which every page is one picture, a page at a time, so a long document never has to be in memory at once.
 * (Android's own PdfDocument keeps every picture until the end.) The structure is the plain one: a header, then for each page
 * its page object, a one-line content stream that draws the picture to fill the page, and the picture (raw RGB, Flate
 * compressed, so nothing is lost); at the end the page tree, the catalogue and the cross-reference table. No Android in here.
 *
 *     val w = PdfWriter(out); w.addPage(595, 842, imgW, imgH, deflatedRgb); ...; w.finish()
 */
class PdfWriter(private val out: OutputStream) {
    private var pos = 0L
    private val offsets = HashMap<Int, Long>() // object number to where it starts
    private val pages = ArrayList<Int>()
    private var finished = false

    init { put("%PDF-1.4\n%âãÏÓ\n") }

    private fun put(text: String) = put(text.toByteArray(Charsets.ISO_8859_1))
    private fun put(bytes: ByteArray) { out.write(bytes); pos += bytes.size }
    private fun begin(id: Int) { offsets[id] = pos; put("$id 0 obj\n") }

    /** One page [widthPt] by [heightPt] points (1/72 inch), filled by the picture [imgW] by [imgH] pixels whose Flate-compressed RGB bytes are [flateRgb]. */
    fun addPage(widthPt: Int, heightPt: Int, imgW: Int, imgH: Int, flateRgb: ByteArray) {
        check(!finished) { "already finished" }
        require(widthPt > 0 && heightPt > 0 && imgW > 0 && imgH > 0) { "empty page" }
        val page = FIRST_PAGE + 3 * pages.size; val content = page + 1; val image = page + 2
        pages.add(page)
        begin(page)
        put("<< /Type /Page /Parent $PAGE_TREE 0 R /MediaBox [0 0 $widthPt $heightPt] /Resources << /XObject << /Im0 $image 0 R >> >> /Contents $content 0 R >>\nendobj\n")
        val draw = "q $widthPt 0 0 $heightPt 0 0 cm /Im0 Do Q".toByteArray(Charsets.ISO_8859_1)
        begin(content); put("<< /Length ${draw.size} >>\nstream\n"); put(draw); put("\nendstream\nendobj\n")
        begin(image)
        put("<< /Type /XObject /Subtype /Image /Width $imgW /Height $imgH /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length ${flateRgb.size} >>\nstream\n")
        put(flateRgb); put("\nendstream\nendobj\n")
    }

    /** Writes the page tree, catalogue and cross-reference table. Does not close the stream. At least one page is needed. */
    fun finish() {
        check(!finished) { "already finished" }
        require(pages.isNotEmpty()) { "a PDF needs at least one page" }
        finished = true
        begin(PAGE_TREE); put("<< /Type /Pages /Count ${pages.size} /Kids [${pages.joinToString(" ") { "$it 0 R" }}] >>\nendobj\n")
        begin(CATALOG); put("<< /Type /Catalog /Pages $PAGE_TREE 0 R >>\nendobj\n")
        val count = FIRST_PAGE + 3 * pages.size // objects 0 to count - 1
        val xref = pos
        val table = StringBuilder("xref\n0 $count\n0000000000 65535 f \n")
        for (id in 1 until count) table.append("%010d 00000 n \n".format(offsets.getValue(id)))
        put(table.toString())
        put("trailer\n<< /Size $count /Root $CATALOG 0 R >>\nstartxref\n$xref\n%%EOF\n")
        out.flush()
    }

    private companion object {
        const val CATALOG = 1
        const val PAGE_TREE = 2
        const val FIRST_PAGE = 3
    }
}
