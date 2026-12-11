package app.styli.ink

import android.content.Context
import android.graphics.Bitmap
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.OutputStream
import java.util.zip.Deflater
import java.util.zip.DeflaterOutputStream
import kotlin.math.roundToInt
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext

/**
 * Exports a note as one PDF. Every page of the note (or only the pages chosen), in reading order (row by row), becomes one PDF page of its own size and
 * orientation, drawn the way the screen draws it (the PDF behind it, template, ink, text, tables, shapes, charts, pictures) as a
 * picture of [EXPORT_PX] pixels across. A canvas (an infinite page) is exported as the square it shows by default.
 * Nothing in the note changes. See [PdfWriter] for why it is written a page at a time.
 */
object PdfExport {
    /** How many pixels across each page picture is: about 250 dpi on an A4 page, and as sharp as a PDF behind it is drawn. */
    const val EXPORT_PX = 2048
    private const val CANVAS_WIDTH_PT = 595

    /** The pages of [nb] in the order they are exported: all of them, or only those in [only] (in reading order all the same). */
    fun order(nb: Notebook, only: Collection<PageModel>? = null): List<PageModel> =
        if (only == null) nb.readingOrder() else OverviewTaps.inOrder(nb.readingOrder(), only.toSet())

    /** A length in the ink format's page units (0.01 mm) as PDF points (1/72 inch). */
    fun points(units: Int): Int = (units * 72.0 / 2540.0).roundToInt().coerceAtLeast(1)

    /** The size of [p]'s PDF page in points. A canvas has none of its own: it takes the shape of its picture ([imgW] by [imgH]). */
    fun sizeOf(p: PageModel, imgW: Int, imgH: Int): Pair<Int, Int> =
        if (p.page.infinite) CANVAS_WIDTH_PT to (CANVAS_WIDTH_PT.toLong() * imgH / imgW).toInt().coerceAtLeast(1)
        else points(p.page.width) to points(p.page.height)

    /**
     * Writes [file]'s pages to [out] (only the pages in [only], when given), reporting [onProgress] (pages done, total) as it goes. Call on
     * the main thread (the page views are made there); the slow parts run elsewhere. Cancelling the coroutine stops it between pages.
     * Throws [IOException] if it cannot write, or if none of the pages asked for is in the note any more.
     */
    suspend fun write(context: Context, file: NoteFile, out: OutputStream, only: Collection<PageModel>? = null, onProgress: (Int, Int) -> Unit) {
        val nb = file.notebook ?: throw IOException("the note has not been read yet")
        val pages = order(nb, only)
        if (pages.isEmpty()) throw IOException("none of the pages chosen is in the note any more")
        val sources = file.disk?.let { PdfSources(it) }
        val writer = PdfWriter(out)
        try {
            pages.forEachIndexed { i, p ->
                currentCoroutineContext().ensureActive()
                onProgress(i, pages.size)
                // The PDF page behind this one is drawn first, away from the main thread, so the view below finds it ready.
                if (p.page.pdfPage > 0) withContext(Dispatchers.Default) { sources?.get(p.page.pdfSource)?.now(p.page.pdfPage, EXPORT_PX) }
                // A notebook of just this page, so the note's own place in it is untouched (as the covers do).
                val view = InkCanvasView(context, Notebook(p)).also { it.pdf = sources; it.pdfMaxPx = EXPORT_PX }
                val bmp = view.snapshot(EXPORT_PX + 2 * PageGeometry.MARGIN.toInt())
                try {
                    val (w, h) = sizeOf(p, bmp.width, bmp.height)
                    val flate = withContext(Dispatchers.Default) { flateRgb(bmp) }
                    writer.addPage(w, h, bmp.width, bmp.height, flate)
                } finally { if (!bmp.isRecycled) bmp.recycle() }
            }
            onProgress(pages.size, pages.size)
            writer.finish()
        } finally { sources?.close() }
    }

    /** [bmp]'s pixels as raw RGB (no transparency), Flate compressed, a few rows at a time so the raw bytes are never all in memory. */
    private fun flateRgb(bmp: Bitmap): ByteArray {
        val w = bmp.width
        val packed = ByteArrayOutputStream(maxOf(4096, w * bmp.height / 8))
        DeflaterOutputStream(packed, Deflater(Deflater.BEST_SPEED)).use { z ->
            val rows = 16
            val px = IntArray(w * rows); val raw = ByteArray(w * rows * 3)
            var y = 0
            while (y < bmp.height) {
                val n = minOf(rows, bmp.height - y)
                bmp.getPixels(px, 0, w, 0, y, w, n)
                for (i in 0 until w * n) { val c = px[i]; raw[i * 3] = (c shr 16).toByte(); raw[i * 3 + 1] = (c shr 8).toByte(); raw[i * 3 + 2] = c.toByte() }
                z.write(raw, 0, w * n * 3)
                y += n
            }
        }
        return packed.toByteArray()
    }
}
