package app.styli.ink

import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Point
import android.graphics.RectF
import android.graphics.pdf.PdfRenderer
import android.graphics.pdf.models.selection.SelectionBoundary
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.util.LruCache
import java.io.File
import java.util.concurrent.Executors
import kotlin.math.roundToInt

/** The PDFs kept in one note's folder, opened as they are first needed: `source.pdf` is number 0, `source-2.pdf` number 1, and so on. */
class PdfSources(private val dir: File) : AutoCloseable {
    private val open = HashMap<Int, PdfPages>()
    /** Called on the UI thread when a new picture is ready, for any of the PDFs. */
    var onReady: (() -> Unit)? = null
    /** The pages of PDF [source], or null if its file is not there (taken away outside the app: its pages then show blank). */
    fun get(source: Int): PdfPages? {
        open[source]?.let { return it }
        val f = File(dir, name(source)).takeIf { it.isFile } ?: return null
        return PdfPages(f).also { it.onReady = { onReady?.invoke() }; open[source] = it }
    }
    override fun close() { open.values.forEach { it.close() }; open.clear() }
    companion object { fun name(source: Int) = if (source == 0) "source.pdf" else "source-${source + 1}.pdf" }
}

/**
 * The pages of one PDF as pictures, for drawing behind the ink. The PDF is never changed. A page is drawn on a background
 * thread at one of a few widths ([BUCKETS]) and kept; [get] hands back the best picture it has right now and asks for the
 * one that is wanted, and [onReady] (on the UI thread) says when something new arrived. Pages are numbered from 1.
 */
class PdfPages(private val file: File) : AutoCloseable {
    private val worker = Executors.newSingleThreadExecutor { r -> Thread(r, "pdf-pages").apply { isDaemon = true } }
    private val ui = Handler(Looper.getMainLooper())
    private data class Key(val page: Int, val px: Int)
    private val cache = object : LruCache<Key, Bitmap>(CACHE_BYTES) { override fun sizeOf(key: Key, value: Bitmap) = value.byteCount }
    private val asked = HashSet<Key>() // UI thread only
    @Volatile private var closed = false
    private var fd: ParcelFileDescriptor? = null // worker thread only
    private var renderer: PdfRenderer? = null
    @Volatile private var failed = false

    /** True if the PDF cannot be opened or read, so no picture will ever come. */
    val broken: Boolean get() = failed

    // ---- Text: where the words are, and the words between two points (the platform's own PDF text support, see [textSupported]) ----

    /** Text found by [pick]: its lines as boxes (each 0 to 1 across and down the page) and the words. */
    class TextPick(val lines: List<RectF>, val text: String)
    private val textSupported get() = Companion.textSupported

    private val boxes = HashMap<Int, List<RectF>>() // UI thread: each page's text boxes (0 to 1), once fetched
    private val boxesAsked = HashSet<Int>()
    private class Request(val page: Int, val ax: Float, val ay: Float, val bx: Float, val by: Float, val done: (TextPick?) -> Unit)
    private val pending = java.util.concurrent.atomic.AtomicReference<Request?>(null)
    private val picking = java.util.concurrent.atomic.AtomicBoolean(false)

    /** The boxes of the words on [page] (0 to 1 across and down), or null if not known yet: they are asked for, and [onReady] is told when they come. */
    fun textBoxes(page: Int): List<RectF>? {
        boxes[page]?.let { return it }
        if (!textSupported || closed || !boxesAsked.add(page)) return null
        worker.execute {
            val found = synchronized(this) { if (closed) null else fetchBoxes(page) }
            ui.post { if (found != null) boxes[page] = found; onReady?.invoke() }
        }
        return null
    }

    /** The words between two points of [page] (each 0 to 1 across and down), done on the background thread; only the latest request is answered. [done] runs on the UI thread. */
    fun pick(page: Int, ax: Float, ay: Float, bx: Float, by: Float, done: (TextPick?) -> Unit) {
        if (!textSupported || closed) { done(null); return }
        pending.set(Request(page, ax, ay, bx, by, done))
        if (!picking.compareAndSet(false, true)) return
        worker.execute {
            while (true) {
                val r = pending.getAndSet(null)
                if (r == null) {
                    picking.set(false)
                    // a request may have arrived between the check and the flag: take the flag back and carry on
                    if (pending.get() != null && picking.compareAndSet(false, true)) continue
                    break
                }
                val found = synchronized(this) { if (closed) null else select(r) }
                ui.post { r.done(found) }
            }
        }
    }

    private fun fetchBoxes(page: Int): List<RectF>? {
        val r = open() ?: return null
        if (page < 1 || page > r.pageCount) return null
        return try {
            r.openPage(page - 1).use { p ->
                val w = p.width.toFloat(); val h = p.height.toFloat()
                val contents = p.textContents
                var out = contents.flatMap { it.bounds }.map { RectF(it.left / w, it.top / h, it.right / w, it.bottom / h) }
                var via = "text contents"
                if (out.isEmpty()) { // the page's text came without positions: select all of it once, which does give them
                    val all = p.selectContent(SelectionBoundary(Point(0, 0)), SelectionBoundary(Point(p.width, p.height)))
                    out = all?.selectedTextContents?.flatMap { it.bounds }?.map { RectF(it.left / w, it.top / h, it.right / w, it.bottom / h) }.orEmpty()
                    via = "whole-page selection"
                }
                android.util.Log.d("PDFTEXT", "page $page ${p.width}x${p.height}pt: ${contents.size} text parts (${contents.sumOf { it.text.length }} chars), ${out.size} boxes via $via, first ${out.firstOrNull()}") // TEMP
                out
            }
        } catch (e: Throwable) { android.util.Log.e("Pdf", "cannot read the text of page $page", e); null }
    }

    private fun select(q: Request): TextPick? {
        val r = open() ?: return null
        if (q.page < 1 || q.page > r.pageCount) return null
        return try {
            r.openPage(q.page - 1).use { p ->
                val w = p.width.toFloat(); val h = p.height.toFloat()
                val sel = p.selectContent(SelectionBoundary(Point((q.ax * w).toInt(), (q.ay * h).toInt())), SelectionBoundary(Point((q.bx * w).toInt(), (q.by * h).toInt())))
                    ?: return null
                val parts = sel.selectedTextContents
                val lines = parts.flatMap { it.bounds }.map { RectF(it.left / w, it.top / h, it.right / w, it.bottom / h) }
                if (lines.isEmpty()) null else TextPick(lines, parts.joinToString(" ") { it.text }.trim()).also { android.util.Log.d("PDFTEXT", "picked ${lines.size} boxes: ${it.text.take(60)}") } // TEMP
            }
        } catch (e: Throwable) { android.util.Log.e("Pdf", "cannot select text on page ${q.page}", e); null }
    }

    /** Called on the UI thread when a new picture is ready. */
    var onReady: (() -> Unit)? = null

    /** The best picture of [page] we have (the wanted width, else the nearest bigger one, else a smaller one), and the wanted one is asked for. Null if there is none yet. */
    fun get(page: Int, px: Int): Bitmap? {
        val want = bucketFor(px)
        cache.get(Key(page, want))?.let { return it }
        ask(page, want)
        return BUCKETS.filter { it > want }.firstNotNullOfOrNull { cache.get(Key(page, it)) }
            ?: BUCKETS.filter { it < want }.reversed().firstNotNullOfOrNull { cache.get(Key(page, it)) }
    }

    /** True if the wanted-size picture of [page] is already here. */
    fun has(page: Int, px: Int) = cache.get(Key(page, bucketFor(px))) != null

    /** The picture of [page] made now, on this thread (for a cover, which is made off-screen and waits for it). Null if the PDF cannot be read. */
    fun now(page: Int, px: Int): Bitmap? {
        val want = bucketFor(px)
        cache.get(Key(page, want))?.let { return it }
        return synchronized(this) { render(page, want) }
    }

    private fun ask(page: Int, px: Int) {
        val key = Key(page, px)
        if (closed || !asked.add(key)) return
        worker.execute {
            val done = synchronized(this) { if (closed) null else render(page, px) }
            ui.post { asked.remove(key); if (done != null && !closed) onReady?.invoke() }
        }
    }

    private fun render(page: Int, px: Int): Bitmap? {
        val key = Key(page, px)
        cache.get(key)?.let { return it }
        val r = open() ?: return null
        if (page < 1 || page > r.pageCount) return null
        return try {
            r.openPage(page - 1).use { p ->
                val h = (px.toLong() * p.height / p.width).toInt().coerceAtLeast(1)
                val bmp = Bitmap.createBitmap(px, h, Bitmap.Config.ARGB_8888)
                bmp.eraseColor(Color.WHITE) // a PDF page is drawn without a background of its own
                p.render(bmp, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                cache.put(key, bmp)
                bmp
            }
        } catch (e: Exception) { android.util.Log.e("Pdf", "cannot draw page $page of ${file.name}", e); null }
    }

    private fun open(): PdfRenderer? {
        if (renderer != null || failed) return renderer
        return try {
            val d = ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY)
            fd = d
            // The text calls only work on a renderer made with load parameters; fall back to the plain one if that is refused.
            val r = if (textSupported) try { PdfRenderer(d, android.graphics.pdf.LoadParams.Builder().build()) } catch (e: Throwable) { android.util.Log.w("Pdf", "no text support for ${file.name}", e); PdfRenderer(d) } else PdfRenderer(d)
            r.also { renderer = it }
        } catch (e: Exception) { failed = true; android.util.Log.e("Pdf", "cannot open ${file.name}", e); null }
    }

    override fun close() {
        closed = true
        worker.execute { synchronized(this) { runCatching { renderer?.close() }; runCatching { fd?.close() }; renderer = null; fd = null } }
        worker.shutdown()
    }

    companion object {
        /** Widths a page is drawn at, so zooming does not make a new picture for every step. The biggest is the sharpest it gets. */
        val BUCKETS = listOf(256, 512, 1024, 2048)
        private const val CACHE_BYTES = 96 * 1024 * 1024

        /** True if this device's PDF renderer can say where the words are (Android's PDF extension 13, in Android 15 and on older versions that were updated). */
        val textSupported: Boolean by lazy {
            try { android.os.ext.SdkExtensions.getExtensionVersion(android.os.Build.VERSION_CODES.S) >= 13 } catch (_: Throwable) { false }
        }

        fun bucketFor(px: Int): Int = BUCKETS.firstOrNull { it >= px } ?: BUCKETS.last()

        /** A page's size in the page units of the ink format (0.01 mm), from its size in PDF points (1/72 inch). */
        fun unitsOf(points: Int): Int = (points * 2540.0 / 72.0).roundToInt().coerceAtLeast(1)

        /** The size of every page of the PDF open on [fd], in page units, or null if it cannot be read. Does not close [fd]. */
        fun sizes(fd: ParcelFileDescriptor): List<Pair<Int, Int>>? = try {
            PdfRenderer(fd).use { r -> (0 until r.pageCount).map { i -> r.openPage(i).use { unitsOf(it.width) to unitsOf(it.height) } } }
        } catch (e: Exception) { null } // not a PDF, damaged, or password protected
    }
}
