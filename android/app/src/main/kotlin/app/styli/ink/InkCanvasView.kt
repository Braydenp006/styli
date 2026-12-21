package app.styli.ink

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Typeface
import android.text.InputType
import android.text.StaticLayout
import android.util.TypedValue
import android.view.Gravity
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.view.MotionEvent
import android.view.VelocityTracker
import android.view.ScaleGestureDetector
import android.view.View
import android.widget.FrameLayout
import androidx.ink.authoring.ExperimentalInkHandoffApi
import androidx.ink.authoring.ExperimentalInkLatencyDataApi
import androidx.ink.authoring.InProgressStrokeId
import androidx.ink.authoring.InProgressStrokesFinishedListener
import androidx.ink.authoring.InProgressStrokesView
import androidx.ink.brush.Brush
import kotlin.math.roundToInt
import kotlin.math.cos
import kotlin.math.sin
import androidx.ink.brush.StockBrushes
import androidx.ink.rendering.android.canvas.CanvasStrokeRenderer
import androidx.ink.strokes.Stroke
import androidx.input.motionprediction.MotionEventPredictor
import androidx.ink.brush.BrushFamily
import androidx.ink.brush.InputToolType
import androidx.ink.strokes.MutableStrokeInputBatch
import androidx.ink.strokes.StrokeInput
import app.styli.ink.proto.PageSet
import app.styli.ink.proto.Template
import app.styli.ink.proto.Tool as StrokeTool

/**
 * A page you can draw on with a stylus and move around with your fingers (drag to pan, pinch to zoom).
 *
 * Two layers stack here. While the pen is down, [InProgressStrokesView] draws the live stroke with
 * the library's low-latency path. When the pen lifts, the finished stroke moves to [pageLayer],
 * which is an ordinary view that redraws the page, its template and every finished stroke that is on
 * screen. Strokes are kept in page units (0.01 mm), see [PageGeometry].
 */
@SuppressLint("RestrictedApi") // the latency callback is marked library-internal, fine for a test tool
@OptIn(ExperimentalInkLatencyDataApi::class, ExperimentalInkHandoffApi::class)
class InkCanvasView(context: Context, val notebook: Notebook = Notebook()) : FrameLayout(context) {

    /** Called with a short latency summary while drawing. */
    var onLatency: ((String) -> Unit)? = null

    /** A finished stroke and its box in page units, so a redraw can skip the ones off screen. */
    private class Placed(val item: Item, val stroke: Stroke, val l: Float, val t: Float, val r: Float, val b: Float) {
        var node: android.graphics.RenderNode? = null // the stroke recorded on its own, for a page's recording (see [drawInkNode])
    }

    /** What the pen in your hand does. */
    enum class Tool { PEN, HIGHLIGHTER, ERASER_STROKE, ERASER_PART, LASSO, LINE, LINE_HIGHLIGHTER, DOTTED, LINE_DOTTED, LASER, TEXT, TABLE, SHAPE, BUCKET, CONNECTOR, CHART }

    // The view shows [notebook]'s current page (in memory only for now).

    /** The page the drawing and editing code is working on: the one being drawn, or the one under the pen. */
    private var active: PageModel = notebook.current
    private val model get() = active

    /** The page the pen last went down on; every gesture belongs to it until the pen goes down on another. */
    private var work: PageModel = notebook.current

    /** The paper and orientation last chosen: empty cells are shown in it, and a page added or dropped there gets it. */
    private var emptyLook: PageSet = notebook.current.page

    /** The page being worked on. */
    val page get() = work.page

    /** Called when the page being worked on changes (the pen went down on another, or one was added or taken back). */
    var onPageChanged: (() -> Unit)? = null

    /** Called with the zoom as a percentage of a page fitted to the screen (100 is fitted) whenever it changes. */
    var onZoom: ((Int) -> Unit)? = null
    private var shownZoom = -1

    /** Counts the page layer's redraws. Scrolling, page changes and selections all redraw it, so the screen can skip polling the view while this stands still. */
    var drawCount = 0
        private set
    private var zoomTold = 0L
    private val zoomLater = Runnable { zoomTold = android.os.SystemClock.uptimeMillis(); onZoom?.invoke(shownZoom) }

    /** Tells the screen the zoom, at most every 150 ms (it redraws the whole screen's layout, which would make every frame of a zoom heavy), and always the last value. */
    private fun tellZoom() {
        removeCallbacks(zoomLater)
        val wait = zoomTold + 150 - android.os.SystemClock.uptimeMillis()
        if (wait <= 0) { zoomTold = android.os.SystemClock.uptimeMillis(); onZoom?.invoke(shownZoom) } else postDelayed(zoomLater, wait)
    }

    /** Flies into [p]: fitted to the screen and in the middle of it, as one camera move. It becomes the page being worked on. */
    /** The page being worked on. */
    val workPage: PageModel get() = work

    /** The pages in reading order: row by row from the top, left to right. */
    fun readingOrder(): List<PageModel> = notebook.pages.sortedWith(compareBy({ it.page.row }, { it.page.col }))

    /** A list of the notebook's text highlights, with page numbers (see [Notebook.highlightList]). */
    fun highlightList(): List<HighlightRow> = notebook.highlightList()

    /** The page the view is flying into, if any: it is drawn for real as soon as it is more than a thumbnail, not from its small picture. */
    private var flyTarget: PageModel? = null

    /** Flies to [p] and makes it the page being worked on. */
    fun showPage(p: PageModel) = zoomIntoPage(p)

    private fun zoomIntoPage(p: PageModel) {
        if (p !== work) becomeWork(p)
        flyTo(p)
    }

    /**
     * Moves the view to show [p] fitted to the width of the screen, in one smooth "fly" (the zoom changes by the same
     * factor each moment, so it feels even, while the page glides to its place and lands with a small overshoot). A
     * page shorter than the screen is centred up and down; a taller one has its top at the margin.
     */
    /** Flies to [p]; [edgeToEdge] fills the screen's width with the page, its top against the toolbar, with no margin round it (Fit to screen). */
    private fun flyTo(p: PageModel, edgeToEdge: Boolean = false) {
        val l = layout ?: return
        stopGlide()
        flyTarget = p
        val (ox, oy) = l.origin(p)
        val pw = p.page.width.toDouble(); val ph = p.page.height.toDouble()
        val s1 = if (edgeToEdge) width / maxOf(1.0, pw) else vp.fitScale(maxOf(1, p.page.width))
        fun place(size: Double, view: Int, origin: Double): Double =
            if (size * s1 + 2 * PageGeometry.MARGIN <= view) (view - size * s1) / 2 - origin * s1 else PageGeometry.MARGIN - origin * s1
        val tx1 = if (edgeToEdge) -ox * s1 else place(pw, width, ox)
        val ty1 = if (edgeToEdge) -oy * s1 else place(ph, height, oy)
        // The page's own middle travels from where it is on the screen to the middle of where it will be.
        val cx = ox + pw / 2; val cy = oy + ph / 2
        val s0 = vp.scale
        val px0 = vp.tx + cx * s0; val py0 = vp.ty + cy * s0
        val px1 = tx1 + cx * s1; val py1 = ty1 + cy * s1
        val ease = android.view.animation.AccelerateDecelerateInterpolator()
        val land = android.view.animation.OvershootInterpolator(0.9f)
        snapAnim?.cancel()
        snapAnim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 520
            addUpdateListener {
                val f = it.animatedFraction
                val e = land.getInterpolation(ease.getInterpolation(f)).toDouble()
                val s = s0 * Math.pow(s1 / s0, e)
                vp.viewTo(s, px0 + (px1 - px0) * e - cx * s, py0 + (py1 - py0) * e - cy * s)
                pageLayer.invalidate()
            }
            addListener(object : android.animation.AnimatorListenerAdapter() {
                override fun onAnimationEnd(a: android.animation.Animator) { vp.viewTo(s1, tx1, ty1); pageLayer.invalidate() }
            })
            start()
        }
    }

    /** Zooms out, centred, until every page is in view: one smooth move, with no page becoming the working page. */
    fun overview() {
        val l = layout ?: return
        stopGlide()
        flyTarget = null
        val s1 = vp.overviewScale()
        val cx = l.worldW / 2.0; val cy = l.worldH / 2.0
        val s0 = vp.scale
        // The point of the surface in the middle of the screen travels to the middle of the whole surface, in step with the zoom
        // (as far along as the zoom is, measured in 1/scale), so the page does not slide to the middle before it has zoomed out.
        val c0x = (width / 2.0 - vp.tx) / s0; val c0y = (height / 2.0 - vp.ty) / s0
        val ease = android.view.animation.AccelerateDecelerateInterpolator()
        snapAnim?.cancel()
        snapAnim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 380
            addUpdateListener {
                val e = ease.getInterpolation(it.animatedFraction).toDouble()
                val s = s0 * Math.pow(s1 / s0, e)
                val u = if (s1 == s0) e else (1 / s - 1 / s0) / (1 / s1 - 1 / s0)
                vp.viewTo(s, width / 2.0 - (c0x + (cx - c0x) * u) * s, height / 2.0 - (c0y + (cy - c0y) * u) * s)
                pageLayer.invalidate()
            }
            addListener(object : android.animation.AnimatorListenerAdapter() {
                override fun onAnimationEnd(a: android.animation.Animator) { vp.viewTo(s1, (width - l.worldW * s1) / 2, (height - l.worldH * s1) / 2); pageLayer.invalidate() }
            })
            start()
        }
    }

    /**
     * Fits the page in the middle of the screen to its width and centres it, in one smooth fly (a canvas goes back to
     * real size, about the middle of the screen). It is the page you are looking at, not the one last tapped or drawn on.
     */
    fun fitToScreen() {
        stopGlide()
        if (vp.infinite) { vp.zoomBy(vp.fitScale() / vp.scale, width / 2.0, height / 2.0); pageLayer.invalidate(); return }
        val p = centrePage() ?: return
        if (p !== work) becomeWork(p)
        flyTo(p, edgeToEdge = true)
    }

    /**
     * The working page drawn alone into a bitmap about [width] pixels wide, for a cover in the Library: just the sheet
     * (the whole canvas if it is infinite), with no tools' overlays. Lays the view out at an off-screen size first, so
     * call it on a view that was never shown, over a notebook of one page.
     */
    fun snapshot(width: Int, thicken: Float = 1f): Bitmap {
        this.thicken = thicken
        val m = PageGeometry.MARGIN
        val p = work.page
        val sheetW = width - 2 * m
        val sheetH = if (p.infinite) sheetW else sheetW * p.height / p.width
        val w = width; val h = (sheetH + 2 * m).toInt() + 2
        measure(MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(h, MeasureSpec.EXACTLY))
        layout(0, 0, w, h)
        val full = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        sampling = true
        try { pageLayer.draw(Canvas(full)) } finally { sampling = false }
        if (p.infinite) return full
        val g = geometry
        val l = g.toScreenX(0.0).toInt().coerceIn(0, w - 1); val t = g.toScreenY(0.0).toInt().coerceIn(0, h - 1)
        val r = g.toScreenX(g.pageW.toDouble()).toInt().coerceIn(l + 1, w); val b = g.toScreenY(g.pageH.toDouble()).toInt().coerceIn(t + 1, h)
        return Bitmap.createBitmap(full, l, t, r - l, b - t).also { full.recycle() }
    }

    /** How scrolling goes over several pages: free across them, or locked to the grid (see [ScrollMode]). */
    var scrollMode = ScrollMode.GRID
        set(v) { field = v; stopGlide(); gridCell = null; settle(); pageLayer.invalidate() }

    /** How far a scroll carries on after the finger lets go: 1 is normal, 0 is not at all (see [Fling.start]). */
    var scrollIntensity = 1.0
    private val placed = HashMap<String, Placed>() // drawn strokes by ID, built once (pruned after every change)
    private val renderer = CanvasStrokeRenderer.create()
    // For a page's recording (see [drawInkNode]): outlines, which a recording keeps a copy of. The default draws meshes that the ink library
    // frees once nothing in the app holds them (Android 15 and later), and a recording does not count, so the ink would vanish from it.
    private val pathRenderer = CanvasStrokeRenderer.create(forcePathRendering = true)
    private var recording = false

    /** The tool before the current one (the pen button can go back to it). */
    var previousTool: Tool? = null
        private set

    /** While true, fingers do not scroll or zoom the pages (the pen still writes). */
    var viewLocked = false

    var tool = Tool.PEN
        set(v) {
            if (v != field) previousTool = field
            if (v != Tool.TEXT) finishText()
            tabling = false
            charting = false
            addingBend = false
            field = v
            selection.clear() // a selection only lives while the lasso is the tool
            cropId = null
            dropper = null
            if (pendingClip != null) { pendingClip = null; onPlacing?.invoke(null) }
            pageLayer.invalidate()
        }
    var penColor = Color.BLACK
    var penWidth = 40 // 0.4 mm, in page units
    var highlighterColor = 0x99FFEB3B.toInt() // a see-through yellow, so the writing shows through
    var highlighterWidth = 400 // 4 mm

    /** Hold the pen still at the end of a pen stroke and a line or shape is drawn clean (see [ShapeGeometry.Settings]). */
    var penmanship = ShapeGeometry.Settings()
    private val autoStraighten get() = penmanship.lines > 0f || penmanship.shapes > 0f

    val canUndo get() = model.canUndo
    val canRedo get() = model.canRedo

    // Sizes are in page units; strokes are simplified to within 0.02 mm.
    private val penFamily = StockBrushes.pressurePen()
    private val highlighterFamily = StockBrushes.highlighter()
    private fun brushFor(family: BrushFamily, color: Int, width: Int, dark: Boolean = inkDark) =
        Brush.createWithColorIntArgb(family, TextRender.tone(color, dark), width.toFloat(), 2f)
    private val brush get() = darkFor(work).let { d ->
        if (tool == Tool.HIGHLIGHTER) brushFor(highlighterFamily, highlighterColor, highlighterWidth, d)
        else brushFor(penFamily, penColor, penWidth, d)
    }

    /** What the erasers may touch (all, ink only, highlights only or straight lines only). */
    var eraseOnly: Set<EraseOnly> = emptySet() // which kinds the erasers may touch (none ticked = everything)

    /** The eraser's reach on screen, so it feels the same at any zoom. */
    private val eraserPx = 10f

    private val pxPerUnit = resources.displayMetrics.xdpi / 2540.0

    // All the pages are on one scrolling surface. [vp] is the surface (scroll, zoom, edges); [geometry] is the
    // page being drawn or worked on seen through it, so the code that works on a page needs no idea where it is.
    private var vp = PageGeometry(21000, 29700, false, pxPerUnit)
    private var layout: NotebookLayout? = null // null while a notebook holds an infinite canvas: that page alone
    private var geometry = PageView(vp, 0.0, 0.0, 21000, 29700, false)
    private var shownKey: List<List<Int>> = emptyList()
    private val toScreen = Matrix()
    private val line = Paint().apply { strokeWidth = 1f }
    private val sheetEdge = Paint().apply { color = 0xFFAAAAAA.toInt(); style = Paint.Style.STROKE }

    private val pageLayer =
        object : View(context) {
            override fun onDraw(canvas: Canvas) {
                drawCount++
                if (tool == Tool.HIGHLIGHTER && snapToText && work.page.pdfPage > 0) pdf?.get(work.page.pdfSource)?.textBoxes(work.page.pdfPage) // fetch the words ahead, so the first drag already snaps
                // Room for a picture of every page of the notebook (a long one would otherwise throw pictures out as fast as it made them, and flicker).
                (notebook.pages.size.toLong() * PAGE_PIC_BYTES).coerceIn(PAGE_CACHE_MIN.toLong(), PAGE_CACHE_MAX.toLong()).toInt().let { if (it != pageCache.maxSize()) pageCache.resize(it) }
                activate(work)
                vp.percent(maxOf(1, work.page.width)).let { if (it != shownZoom) { shownZoom = it; tellZoom() } }
                positionEditor()
                canvas.save()
                canvas.translate((pullDrawX * PULL_SHIFT).toFloat(), (pullDrawY * PULL_SHIFT).toFloat()) // the surface follows a pull a little
                canvas.drawColor(if (vp.infinite) paperFill(work) else if (darkPage) Paper.DARK_DESK else 0xFFD9D9D9.toInt())
                val l = layout
                val pages = if (l == null) listOf(work) else vp.visible().let { l.visible(it[0], it[1], it[2], it[3]) }
                val t0 = android.os.SystemClock.uptimeMillis()
                var made = 0
                var waiting = false
                for (p in pages) {
                    activate(p)
                    val g = geometry
                    // Pages seen small (the overview) are drawn from a small picture of each, not stroke by stroke, so panning stays smooth.
                    // While the view is flying (zooming into a page, out to the overview) pages up to a screen wide use their picture too: a little soft for half a second, and smooth.
                    val flying = snapAnim?.isRunning == true
                    if (!sampling && !g.infinite && dragMap == null && g.pageW * g.scale < (if (flying && p !== flyTarget) FLY_PAGE_PX else SMALL_PAGE_PX)) {
                        val old = pageCache.get(p)
                        // Pictures are made until the frame has spent CACHE_MS on them (always at least one), so a first overview fills in over a few frames, not one stall.
                        val pic = old?.takeIf { it.rev == p.revision } ?: if (made == 0 || android.os.SystemClock.uptimeMillis() - t0 < CACHE_MS) { made++; renderCached(p) } else old // an out-of-date picture is better than none
                        val m = PageGeometry.MARGIN.toInt()
                        val sheet = RectF(g.toScreenX(0.0).toFloat(), g.toScreenY(0.0).toFloat(), g.toScreenX(g.pageW.toDouble()).toFloat(), g.toScreenY(g.pageH.toDouble()).toFloat())
                        if (pic != null) canvas.drawBitmap(pic.bmp, android.graphics.Rect(m, m, pic.bmp.width - m, pic.bmp.height - m), sheet, cachePaint)
                        else { canvas.drawRect(sheet, sheetFill); canvas.drawRect(sheet, sheetEdge) } // no picture yet: a plain sheet, not a second full draw
                        if (pic == null || pic.rev != p.revision) waiting = true
                        continue
                    }
                    drawPage(canvas)
                }
                if (waiting) postInvalidateOnAnimation() // some pages still wait for a fresh picture: carry on next frame
                activate(work)
                if (sampling) { canvas.restore(); return } // the page as it is, with none of the tools' overlays
                drawCarried(canvas)
                drawLassoOverlay(canvas)
                drawGuides(canvas)
                drawLinePreview(canvas)
                drawDottedPreview(canvas)
                drawTextSnap(canvas)
                drawSnapPreview(canvas)
                drawTextDragPreview(canvas)
                drawShapeDragPreview(canvas)
                drawConnectorPreview(canvas)
                drawTableDragPreview(canvas)
                drawChartDragPreview(canvas)
                canvas.restore() // the pull's shift
                drawPullHint(canvas)
                drawCarry(canvas)
                drawPlusCells(canvas)
                drawChosen(canvas)
                drawBendHint(canvas)
                drawRuler(canvas)
                drawLaser(canvas)
                drawDropper(canvas)
            }
        }

    // ---- Small pages: a picture of each page, kept until the page changes ----

    private class PageShot(val bmp: Bitmap, val rev: Int)
    private val pageCache = object : android.util.LruCache<PageModel, PageShot>(PAGE_CACHE_MIN) {
        override fun sizeOf(key: PageModel, value: PageShot) = value.bmp.byteCount
    }
    private val cachePaint = Paint(Paint.FILTER_BITMAP_FLAG)
    /** The width of a page's small picture: smaller for a long notebook, so all of its pages fit in the cache. */
    private fun cachePx() = if (notebook.pages.size > 60) CACHE_PX_LONG else CACHE_PX

    // A page with many strokes, drawn small for its picture, uses plain rounded lines instead of the ink renderer: it looks the same
    // at that size and costs a fraction of the time. (No pressure shading; the picture is only seen small.)
    private var cheap = false
    private val cheapPaint = Paint().apply { style = Paint.Style.STROKE; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND; isAntiAlias = true }
    private val cheapPath = android.graphics.Path()

    private fun drawCheap(canvas: Canvas, item: Item) {
        cheapPath.rewind()
        item.pts.forEachIndexed { i, p -> if (i == 0) cheapPath.moveTo(p.x, p.y) else cheapPath.lineTo(p.x, p.y) }
        item.pts.firstOrNull()?.let { cheapPath.lineTo(it.x + 0.01f, it.y) } // a single point still makes a dot
        cheapPaint.color = tone(item.color)
        cheapPaint.strokeWidth = item.width * thicken
        canvas.drawPath(cheapPath, cheapPaint)
    }

    /** Draws page [p] whole into a small bitmap (sheet [CACHE_PX] wide, with the margin round it) and keeps it. Null for an infinite canvas. */
    private fun renderCached(p: PageModel): PageShot? {
        val ps = p.page
        if (ps.infinite) return null
        val m = PageGeometry.MARGIN.toInt()
        val px = cachePx()
        val w = px + 2 * m; val h = (px.toLong() * ps.height / ps.width).toInt() + 2 * m
        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        val tmp = PageGeometry(ps.width, ps.height, false, pxPerUnit).also { it.fit(w, h) } // the page at the bitmap's size, at its top left
        val keepGeometry = geometry; val keepActive = active
        active = p
        geometry = PageView(tmp, 0.0, 0.0, ps.width, ps.height, false)
        cheap = p.items.size > CHEAP_STROKES
        pdfWaiting = false; pdfCapPx = PDF_SMALL_PX
        try { drawPage(Canvas(bmp)) } finally { active = keepActive; geometry = keepGeometry; cheap = false; pdfCapPx = Int.MAX_VALUE }
        return PageShot(bmp, if (pdfWaiting) -1 else p.revision).also { pageCache.put(p, it) } // -1: out of date at once, so it is made again when the PDF page arrives
    }

    /** Draws the active page: its sheet, template, strokes and text boxes, clipped to the sheet. */
    private fun drawPage(canvas: Canvas) {
        val g = geometry
        inkDark.let { d -> if (toneSeen.put(model, d).let { it != null && it != d }) { placed.clear(); layouts.clear(); shapeLayouts.clear(); cellLayouts.clear() } } // the paper went dark or light: strokes and text were made for the other
        canvas.save()
        if (!g.infinite) {
            val sheet = RectF(
                g.toScreenX(0.0).toFloat(), g.toScreenY(0.0).toFloat(),
                g.toScreenX(g.pageW.toDouble()).toFloat(), g.toScreenY(g.pageH.toDouble()).toFloat(),
            )
            canvas.drawRect(sheet, sheetFill)
            drawPdf(canvas, sheet)
            canvas.drawRect(sheet, sheetEdge)
            canvas.clipRect(sheet)
        }
        drawTemplate(canvas)
        toScreen.setScale(g.scale.toFloat(), g.scale.toFloat())
        toScreen.postTranslate(g.tx.toFloat(), g.ty.toFloat())
        val (vl, vt, vr, vb) = g.visible().map { it.toFloat() }
        // The renderer does not apply the matrix, it only uses it to judge quality: apply it here too.
        canvas.save()
        canvas.concat(toScreen)
        for (h in model.highlights) drawTextHighlight(canvas, h.color, h.rects) // above the PDF, below the ink
        val carried = dragMap != null && drag == Drag.MOVE // a dragged selection is drawn last, over every page (see [drawCarried])
        if (!cheap) buildAhead()
        if (!drawInkNode(canvas)) for (id in model.order) if (!(carried && id in selection)) drawObject(canvas, id, vl, vt, vr, vb) // bottom layer first
        canvas.restore()
        canvas.restore()
    }

    // ---- The ink of a page, recorded once as a display list and replayed every frame until something on the page changes ----

    private class InkNode(val node: android.graphics.RenderNode, val key: List<Any?>)
    private val inkNodes = java.util.WeakHashMap<PageModel, InkNode>()

    /** What the active page's recording depends on: the model's lists (replaced, never changed in place, on every edit) by identity, the rest by value. */
    private fun inkKey(): List<Any?> = listOf(
        model.order, model.items, model.texts, model.tables, model.shapes, model.connectors, model.fills, model.pictures, model.charts,
        model.page, inkDark, thicken, editBox?.id, cellSel, tool, pictureBitmaps.size(),
    )

    /**
     * One stroke's own recording, made once: an edit re-records only the strokes it touched. It holds the stroke's outline in page units,
     * which Android draws sharp at any zoom (the outline renderer keeps it in stroke units from Android 9 on), so zooming never re-records.
     */
    private fun strokeNode(p: Placed): android.graphics.RenderNode = p.node?.takeIf { it.hasDisplayList() } ?: record(p, pathRenderer, toScreen)

    /** Records [p] with [with], an outline renderer only this thread uses: [buildAhead] records on its threads. */
    private fun record(p: Placed, with: CanvasStrokeRenderer, quality: Matrix): android.graphics.RenderNode {
        val l = kotlin.math.floor(p.l).toInt() - 1; val t = kotlin.math.floor(p.t).toInt() - 1
        val n = p.node ?: android.graphics.RenderNode("stroke")
        n.setPosition(l, t, kotlin.math.ceil(p.r).toInt() + 1, kotlin.math.ceil(p.b).toInt() + 1)
        val rc = n.beginRecording()
        try { rc.translate(-l.toFloat(), -t.toFloat()); with.draw(rc, p.stroke, quality) } finally { n.endRecording() }
        p.node = n
        return n
    }

    private fun sameKey(a: List<Any?>, b: List<Any?>) = a.size == b.size && a.indices.all { i -> a[i] === b[i] || (a[i] !is List<*> && a[i] == b[i]) }

    /**
     * Draws the active page's objects from its recording, made again first if the page changed. False when they must be drawn one by one instead:
     * a canvas that is not the screen's, an infinite page, or something being dragged or previewed on it.
     */
    private fun drawInkNode(canvas: Canvas): Boolean {
        if (!canvas.isHardwareAccelerated || geometry.infinite || dragMap != null || linePreview != null || cropPreview != null || chartPreview != null || cheap) return false
        val key = inkKey()
        val have = inkNodes[model]
        // Android frees a recording's contents once it is no longer drawn (the overview shows pictures instead): it is made again then.
        val node = if (have != null && have.node.hasDisplayList() && sameKey(have.key, key)) have.node else {
            val n = have?.node ?: android.graphics.RenderNode("page ink")
            n.setPosition(0, 0, model.page.width, model.page.height)
            val rc = n.beginRecording()
            recording = true
            try {
                val big = Float.MAX_VALUE
                for (id in model.order) drawObject(rc, id, -big, -big, big, big) // the whole page: the screen shows what is in view
            } finally { recording = false; n.endRecording() }
            inkNodes[model] = InkNode(n, key)
            n
        }
        canvas.drawRenderNode(node)
        return true
    }

    // ---- Eyedropper: asked for by a colour picker. Touch anywhere (a ring above the touch shows the colour as you go),
    // lift to take it: the colour of what is drawn at that point, as it looks on the screen. ----

    private var dropper: ((Int) -> Unit)? = null // who gets the colour; set while the eyedropper is on
    private var dropX = -1f
    private var dropY = -1f
    private var dropColor = 0
    private var sampling = false // true while the page is drawn just to read one pixel

    /** Turns the eyedropper on: the next touch picks a colour and gives it (opaque) to [onPicked]. */
    fun startEyedropper(onPicked: (Int) -> Unit) {
        finishText()
        dropper = onPicked
        dropX = -1f
        pageLayer.invalidate()
    }

    fun cancelEyedropper() { dropper = null; pageLayer.invalidate() }

    /** The colour drawn at the screen point, with the page drawn alone (no selection frames or other overlays). */
    private fun colourAt(sx: Float, sy: Float): Int {
        val bmp = Bitmap.createBitmap(1, 1, Bitmap.Config.ARGB_8888)
        val c = Canvas(bmp)
        c.translate(-sx, -sy)
        sampling = true
        try { pageLayer.draw(c) } finally { sampling = false }
        return (bmp.getPixel(0, 0) or 0xFF000000.toInt()).also { bmp.recycle() }
    }

    private fun eyedropper(event: MotionEvent): Boolean {
        when (event.actionMasked) {
            MotionEvent.ACTION_DOWN, MotionEvent.ACTION_MOVE -> {
                dropX = event.x; dropY = event.y
                dropColor = colourAt(dropX, dropY)
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP -> {
                val take = dropper
                dropper = null
                if (take != null) take(colourAt(event.x, event.y))
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_CANCEL -> { dropper = null; pageLayer.invalidate() }
        }
        return true
    }

    private val dropFill = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }
    private val dropEdgeDark = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 6f; color = Color.BLACK; isAntiAlias = true }
    private val dropEdgeLight = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 3f; color = Color.WHITE; isAntiAlias = true }

    private fun drawDropper(canvas: Canvas) {
        if (dropper == null) return
        val d = resources.displayMetrics.density
        if (dropX >= 0f) {
            val r = 36 * d
            val cx = dropX.coerceIn(r, width - r)
            val cy = (dropY - 72 * d).coerceAtLeast(r) // above the finger, so it does not hide the colour
            dropFill.color = dropColor
            canvas.drawCircle(cx, cy, r, dropFill)
            canvas.drawCircle(cx, cy, r, dropEdgeDark)
            canvas.drawCircle(cx, cy, r, dropEdgeLight)
            canvas.drawCircle(dropX, dropY, 10f, dropEdgeDark)
            canvas.drawCircle(dropX, dropY, 10f, dropEdgeLight)
        }
        val text = "Touch a colour, then lift to pick it"
        val w = hintText.measureText(text) + 56f
        @Suppress("DEPRECATION") val bottom = rootWindowInsets?.systemWindowInsetBottom ?: 0
        val cy = height - bottom - 64f
        canvas.drawRoundRect(width / 2f - w / 2, cy - 40f, width / 2f + w / 2, cy + 40f, 40f, 40f, hintBg)
        canvas.drawText(text, width / 2f, cy + 14f, hintText)
    }

    // ---- Cropping: with one picture selected, Crop shows the whole file faintly round the part that shows, with a
    // handle on each corner and side; dragging one moves that edge. Each drag is one undo step. ----

    private var cropId: String? = null // the picture being cropped, while crop is on and it is the lone selection
    private var cropBase: Picture? = null // as it was when the drag began
    private var cropPreview: Picture? = null // as it would be now
    private var cropHandle = 0
    private val cropGhost = Paint(Paint.FILTER_BITMAP_FLAG or Paint.ANTI_ALIAS_FLAG).apply { alpha = 80 }

    private fun cropTarget(): Picture? = cropId?.takeIf { selection.size == 1 && it in selection }?.let { model.pictureOf(it) }

    /** Turns crop on for the one selected picture, or off. False if no picture alone is selected. */
    fun toggleCrop(): Boolean {
        if (cropTarget() != null) { cropId = null; pageLayer.invalidate(); return true }
        val pic = selection.singleOrNull()?.let { model.pictureOf(it) } ?: return false
        cropId = pic.id
        pageLayer.invalidate()
        return true
    }

    /** Shows the whole file again in the one selected picture, with what showed kept where it was. One undo step. */
    fun resetCrop(): Boolean {
        val pic = selection.singleOrNull()?.let { model.pictureOf(it) }?.takeIf { it.isCropped } ?: return false
        model.setPicture(pic.uncropped())
        changed(true)
        return true
    }

    /** The eight handles on the part that shows: the corners from the top left clockwise, then the top, right, bottom and left middles (page points). */
    private fun cropHandles(p: Picture): List<Pair<Float, Float>> = listOf(
        p.toPage(0f, 0f), p.toPage(p.width, 0f), p.toPage(p.width, p.height), p.toPage(0f, p.height),
        p.toPage(p.width / 2, 0f), p.toPage(p.width, p.height / 2), p.toPage(p.width / 2, p.height), p.toPage(0f, p.height / 2),
    )

    private fun drawCropOverlay(canvas: Canvas) {
        val pic = cropPreview ?: cropTarget() ?: return
        val g = geometry
        fun screen(p: Pair<Float, Float>) = g.toScreenX(p.first.toDouble()).toFloat() to g.toScreenY(p.second.toDouble()).toFloat()
        fun outline(c: List<Pair<Float, Float>>) = android.graphics.Path().apply {
            c.map(::screen).forEachIndexed { k, (x, y) -> if (k == 0) moveTo(x, y) else lineTo(x, y) }
            close()
        }
        val full = pic.uncropped()
        val bmp = pictureBitmap(pic.sha)
        if (bmp != null) { // the hidden part, faintly, round the part that shows
            canvas.save()
            canvas.clipPath(outline(full.corners()).also { it.op(outline(pic.corners()), android.graphics.Path.Op.DIFFERENCE) })
            toScreen.setScale(g.scale.toFloat(), g.scale.toFloat())
            toScreen.postTranslate(g.tx.toFloat(), g.ty.toFloat())
            canvas.concat(toScreen)
            canvas.translate(full.x, full.y)
            canvas.rotate(Math.toDegrees(full.angle.toDouble()).toFloat())
            canvas.drawBitmap(bmp, null, RectF(0f, 0f, full.width, full.height), cropGhost)
            canvas.restore()
        }
        canvas.drawPath(outline(full.corners()), dashed)
        canvas.drawPath(outline(pic.corners()), dashed)
        for (h in cropHandles(pic)) screen(h).let { (x, y) -> canvas.drawCircle(x, y, 12f, handle) }
    }

    /** The drawable copy of a picture's file, for a preview of it elsewhere (null if it is gone). */
    fun pictureThumb(sha: String): Bitmap? = pictureBitmap(sha)

    private var penSeenAt = -100000L // when the pen last touched down

    /** Called when the tool is changed by the canvas itself (a tap on a picture picks the lasso). */
    var onToolChanged: ((Tool) -> Unit)? = null

    /** Makes the lasso the tool and selects just [id] on the working page. */
    private fun selectOnly(id: String) {
        tool = Tool.LASSO // a selection only lives while the lasso is the tool, and setting it clears the old one
        onToolChanged?.invoke(Tool.LASSO)
        selection.add(id)
        pageLayer.invalidate()
    }

    /** A finger tap at the screen point: if it lands on a picture or chart (the topmost), it is selected with the lasso. */
    private fun tapPicture(sx: Float, sy: Float) {
        val wx = vp.toPageX(sx.toDouble()); val wy = vp.toPageY(sy.toDouble())
        val l = layout
        val page = if (l == null) work else l.pageAt(wx, wy) ?: return
        val (ox, oy) = l?.origin(page) ?: (0.0 to 0.0)
        val px = (wx - ox).toFloat(); val py = (wy - oy).toFloat()
        val id = page.order.asReversed().firstOrNull { page.pictureOf(it)?.contains(px, py) == true || page.chartOf(it)?.contains(px, py) == true } ?: return
        if (page !== work) becomeWork(page)
        selectOnly(id)
    }

    // ---- Pictures: the file's bytes are in the notebook's store; a copy of at most 2048 pixels across is drawn. ----

    private val pictureBitmaps = object : android.util.LruCache<String, Bitmap>(64 * 1024 * 1024) {
        override fun sizeOf(key: String, value: Bitmap) = value.byteCount
    }
    private val picturePaint = Paint(Paint.FILTER_BITMAP_FLAG or Paint.ANTI_ALIAS_FLAG)
    private val pictureMissing = Paint().apply { color = 0xFFE0E0E0.toInt() }

    /** The drawable copy of a picture's file; decoded again if the cache let it go. Null if the file is gone or unreadable. */
    private fun pictureBitmap(sha: String): Bitmap? =
        pictureBitmaps.get(sha) ?: notebook.pictureFiles.get(sha)?.let { PictureDecoder.decode(it)?.bitmap }?.also { pictureBitmaps.put(sha, it) }

    /** Decodes the notebook's pictures on a background thread soon after it opens, so the first overview does not stop to do it. Decoding only turns bytes into a bitmap, so it is safe off the UI thread. */
    private fun predecodePictures() {
        val todo = notebook.pages.flatMap { it.pictures }.map { it.sha }.distinct().filter { pictureBitmaps.get(it) == null }
            .mapNotNull { sha -> notebook.pictureFiles.get(sha)?.let { sha to it } }
        if (todo.isEmpty()) return
        Thread {
            android.os.Process.setThreadPriority(android.os.Process.THREAD_PRIORITY_BACKGROUND)
            for ((sha, bytes) in todo) if (pictureBitmaps.get(sha) == null) PictureDecoder.decode(bytes)?.bitmap?.let { pictureBitmaps.put(sha, it) }
        }.start()
    }

    init { post { predecodePictures() } }

    private fun drawPicture(canvas: Canvas, pic: Picture, vl: Float, vt: Float, vr: Float, vb: Float) {
        val corners = pic.corners()
        if (corners.maxOf { it.first } < vl || corners.minOf { it.first } > vr || corners.maxOf { it.second } < vt || corners.minOf { it.second } > vb) return
        val moved = dragMap?.takeIf { pic.id in selection }
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        canvas.translate(pic.x, pic.y)
        canvas.rotate(Math.toDegrees(pic.angle.toDouble()).toFloat())
        val bmp = pictureBitmap(pic.sha)
        if (bmp == null) canvas.drawRect(0f, 0f, pic.width, pic.height, pictureMissing)
        else {
            val src = android.graphics.Rect(
                Math.round(pic.cropX * bmp.width), Math.round(pic.cropY * bmp.height),
                Math.round((pic.cropX + pic.cropW) * bmp.width), Math.round((pic.cropY + pic.cropH) * bmp.height),
            )
            canvas.drawBitmap(bmp, src, RectF(0f, 0f, pic.width, pic.height), picturePaint)
        }
        canvas.restore()
    }

    /**
     * Puts a picture on the working page from the bytes of a picked file ([extension] names its kind): 60% of the page's
     * width across, centred on the part of the page in view. One undo step. False if the bytes are not a picture or
     * are over [PictureStore.MAX_BYTES]; nothing is added then.
     */
    /** False on a cover, which is one file with no room for pictures. */
    var allowPictures = true

    fun insertPicture(data: ByteArray, extension: String): Boolean {
        if (!allowPictures || data.size > PictureStore.MAX_BYTES) return false
        val d = PictureDecoder.decode(data) ?: return false
        finishText()
        val sha = notebook.pictureFiles.put(data)
        pictureBitmaps.put(sha, d.bitmap)
        val pw = work.page.width.toFloat(); val ph = work.page.height.toFloat()
        // The middle of the screen, kept on the page: where the picture lands when the page is only partly in view.
        val cx = geometry.toPageX(width / 2.0).toFloat().coerceIn(0f, pw)
        val cy = geometry.toPageY(height / 2.0).toFloat().coerceIn(0f, ph)
        val pic = work.addPicture { id ->
            Picture.placed(id, "$sha.$extension", sha, d.width, d.height, pw, ph).let { it.copy(x = cx - it.width / 2, y = cy - it.height / 2) }
        }
        changed(true)
        selectOnly(pic.id) // so it can be moved at once
        return true
    }

    /** Draws one thing of the active page (in page units: the canvas already has the page's matrix). */
    private fun drawObject(canvas: Canvas, id: String, vl: Float, vt: Float, vr: Float, vb: Float) {
        val table = model.tableOf(id)
        if (table != null) { drawTable(canvas, linePreview?.takeIf { it.id == table.id } ?: table, vl, vt, vr, vb); return }
        val item = model.itemOf(id)
        if (item != null && item.tool == StrokeTool.TOOL_DOTTED) { drawDotted(canvas, item, vl, vt, vr, vb); return }
        if (item != null && cheap) { drawCheap(canvas, item); return }
        if (item != null) {
            // A transform makes a new Item under the same ID, so an old picture is not reused.
            val p = placed[item.id]?.takeIf { it.item === item } ?: place(buildStroke(item), item).also { placed[item.id] = it }
            val moved = dragMap?.takeIf { item.id in selection }
            if (moved == null && (p.r < vl || p.l > vr || p.b < vt || p.t > vb)) return
            canvas.save()
            if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
            if (recording && moved == null) canvas.drawRenderNode(strokeNode(p)) else renderer.draw(canvas, p.stroke, toScreen)
            canvas.restore()
            return
        }
        val fill = model.fillOf(id)
        if (fill != null) { drawFill(canvas, fill); return }
        val shape = model.shapeOf(id)
        if (shape != null) { drawShape(canvas, shape); return }
        val chart = model.chartOf(id)
        if (chart != null) { drawChart(canvas, chartPreview?.takeIf { it.id == chart.id } ?: chart, vl, vt, vr, vb); return }
        val pic = model.pictureOf(id)
        if (pic != null) { drawPicture(canvas, cropPreview?.takeIf { it.id == pic.id } ?: pic, vl, vt, vr, vb); return }
        val conn = model.connectorOf(id)
        if (conn != null) { drawConnector(canvas, conn); return }
        val box = model.textOf(id) ?: return
        if (box.id == editBox?.id) return // the editor shows it
        val moved = dragMap?.takeIf { box.id in selection }
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        TextRender.draw(canvas, box, layoutOf(box))
        canvas.restore()
    }

    /** The selection being dragged with the lasso, drawn over all the pages and not cut off at its own sheet, so it can be carried to another page. */
    private fun drawCarried(canvas: Canvas) {
        if (dragMap == null || drag != Drag.MOVE || selection.isEmpty()) return
        val g = geometry
        toScreen.setScale(g.scale.toFloat(), g.scale.toFloat())
        toScreen.postTranslate(g.tx.toFloat(), g.ty.toFloat())
        val (vl, vt, vr, vb) = g.visible().map { it.toFloat() }
        canvas.save()
        canvas.concat(toScreen)
        for (id in model.order) if (id in selection) drawObject(canvas, id, vl, vt, vr, vb)
        canvas.restore()
    }

    private val sheetFill = Paint().apply { color = Color.WHITE }

    /**
     * True when the app is in dark mode: the page is dark and black ink is drawn white (see [TextRender.tone]); stored colours never
     * change. Covers and exports use a view of their own that stays false, so they are white pages with black ink.
     */
    var darkPage = false
        set(v) {
            if (field == v) return
            field = v
            placed.clear(); layouts.clear(); shapeLayouts.clear(); cellLayouts.clear(); pageCache.evictAll() // all drawn with the old colours
            pageLayer.invalidate()
        }
    private fun tone(c: Int) = TextRender.tone(c, inkDark)

    /** The colour of [p]'s paper: the one set in its page settings, or white (the dark page in dark mode). */
    private fun paperFill(p: PageModel) = Paper.fill(p.page.color, darkPage)

    /** Whether black ink is drawn white on [p]: when its paper is dark. A PDF page is a white picture whatever the paper says. */
    private fun darkFor(p: PageModel) = p.page.pdfPage == 0 && Paper.isDark(paperFill(p))

    /** [darkFor] the page being drawn. */
    private val inkDark get() = darkFor(active)

    private val toneSeen = HashMap<PageModel, Boolean>() // how each page was last drawn: the caches below hold colours made for that


    /** The PDF behind the pages of a PDF note (set by the screen that shows it); never changed by anything drawn on it. */
    var pdf: PdfSources? = null
        set(v) { field = v; v?.onReady = { pageLayer.invalidate() }; pageLayer.invalidate() }
    private var pdfWaiting = false // set while no picture at all of a PDF page is here yet, so a small picture of the page is not kept as final
    /** How wide the PDF is drawn when this view makes a picture of a page for something else (a cover keeps it small; the export asks for the sharpest). */
    var pdfMaxPx = 1024
    private var pdfCapPx = Int.MAX_VALUE // the most the PDF is asked to be drawn at: small pictures of pages (the overview) need only a small one

    /** The page's PDF page, if it has one, under the ink: the best picture there is now (a rougher one until the sharp one is made). */
    private fun drawPdf(canvas: Canvas, sheet: RectF) {
        val n = model.page.pdfPage; val src = pdf?.get(model.page.pdfSource)
        if (n == 0 || src == null) return
        val px = minOf(sheet.width().roundToInt(), pdfCapPx)
        val bmp = if (sampling) src.now(n, minOf(px, pdfMaxPx)) else src.get(n, px)
        // Any picture will do for a page's small picture (a rougher one is not made again when the sharp one arrives); only none at all waits.
        if (!sampling && bmp == null && !src.broken) pdfWaiting = true
        bmp?.let { canvas.drawBitmap(it, null, sheet, cachePaint) }
    }

    private fun drawTemplate(canvas: Canvas) {
        val g = geometry
        val (vl, vt, vr, vb) = g.visible()
        Paper.draw(canvas, model.page.template, g.pageW, g.pageH, g.infinite, vl, vt, vr, vb, g.toScreenX(0.0), g.toScreenY(0.0), g.scale, inkDark, line)
    }

    /** Changes the working page's size, template or fixed-or-infinite (one undo step). */
    fun setPage(page: PageSet) {
        // A page's place in the grid is not part of its size and look: keep it.
        work.setPage(page.toBuilder().setCol(work.page.col).setRow(work.page.row).setPdfPage(work.page.pdfPage).build())
        if (!page.infinite) emptyLook = page
        rebuildLayout(false)
    }

    /**
     * Gives every page of the notebook the paper [template] and, unless it is a PDF page (which keeps its own size), the [page]'s size
     * (each page keeps its own orientation unless [page] says otherwise for all). The cells and columns follow; one change for each page.
     */
    fun setAllPages(page: PageSet) {
        for (p in notebook.pages) {
            val b = page.toBuilder().setCol(p.page.col).setRow(p.page.row).setPdfPage(p.page.pdfPage).setPdfSource(p.page.pdfSource)
            if (p.page.pdfPage > 0) b.setWidth(p.page.width).setHeight(p.page.height).setInfinite(p.page.infinite)
            p.setPage(b.build())
        }
        if (!page.infinite) emptyLook = page
        rebuildLayout(false)
    }

    /**
     * Makes the handwriting of this note's PDF number [source] editable (E3): every page drawn on it whose PDF page has some
     * ([found], one entry per PDF page: its size in page units and its strokes) is drawn on PDF number [clean] from now on (the
     * copy without it), with the strokes added, sized to the page. One undo step per page. Returns how many pages changed.
     */
    fun liftPdfInk(source: Int, clean: Int, found: List<Pair<Pair<Int, Int>, List<LiftedStroke>>>): Int {
        var n = 0
        for (p in notebook.pages) {
            val k = p.page.pdfPage
            if (k <= 0 || p.page.pdfSource != source) continue
            val (size, strokes) = found.getOrNull(k - 1) ?: continue
            if (strokes.isEmpty()) continue
            // The PDF page is drawn to fill the page: its strokes are stretched the same way.
            val sx = if (size.first > 0) p.page.width.toFloat() / size.first else 1f
            val sy = if (size.second > 0) p.page.height.toFloat() / size.second else 1f
            val sw = kotlin.math.sqrt(sx * sy)
            val fitted = strokes.map { s -> LiftedStroke(s.tool, s.color, maxOf(1, (s.width * sw).roundToInt()), s.pts.map { Pt(it.x * sx, it.y * sy, it.t, it.p) }) }
            if (p.liftInk(p.page.toBuilder().setPdfSource(clean).build(), fitted)) n++
        }
        if (n > 0) changed(true)
        return n
    }

    /** The PDFs of this note that pages are drawn on (0 is source.pdf). */
    fun pdfSources(): Set<Int> = notebook.pages.filter { it.page.pdfPage > 0 }.mapTo(HashSet()) { it.page.pdfSource }

    /** The pages (from 1) of this note's PDF number [source] that some page is drawn on. */
    fun pdfPagesOf(source: Int): Set<Int> = notebook.pages.filter { it.page.pdfPage > 0 && it.page.pdfSource == source }.mapTo(HashSet()) { it.page.pdfPage }

    private fun layoutKey() = notebook.pages.map { listOf(it.page.col, it.page.row, it.page.width, it.page.height, if (it.page.infinite) 1 else 0) }

    /** Makes [p] the page the code works on, with its place on the surface. */
    private fun activate(p: PageModel) {
        active = p
        sheetFill.color = paperFill(p)
        val (ox, oy) = layout?.origin(p) ?: (0.0 to 0.0)
        geometry = PageView(vp, ox, oy, p.page.width, p.page.height, p.page.infinite)
    }

    /**
     * Lays the pages out again (a page was added, taken back, or changed size). The view stays where it was
     * unless [reset] (the screen's size changed): then the working page is fitted to the width.
     */
    private fun rebuildLayout(reset: Boolean) {
        stopGlide()
        val old = vp
        val pages = notebook.pages
        if (pages.any { it.page.infinite }) {
            // An infinite canvas has no edges to lay pages beside: it is shown alone.
            layout = null
            vp = PageGeometry(work.page.width, work.page.height, work.page.infinite, pxPerUnit)
        } else {
            val l = NotebookLayout(pages, refW = emptyLook.width, refH = emptyLook.height)
            layout = l
            vp = PageGeometry(l.worldW, l.worldH, false, pxPerUnit, l.firstColW, l.lastColW, l.firstRowH, l.lastRowH)
        }
        vp.fit(width, height, maxOf(1, work.page.width))
        if (!reset && old.infinite == vp.infinite) vp.restore(old)
        shownKey = layoutKey()
        activate(work)
        pageLayer.invalidate()
    }

    init { rebuildLayout(true) }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        rebuildLayout(true)
        if (w > 0 && h > 0) {
            startView?.let { applyView(it); startView = null } // the first real size: go where the note was left
            showWorkPageIfLost()
            if (chooseWhenSized) { chooseWhenSized = false; if (choosing != null) overview() } // choosing pages started before the view had a size
        }
    }

    /**
     * A note must not open on bare surface: when nothing is under the middle of the screen (the pages were moved, an old saved
     * view, a first page that is not in the top left corner) the view is put on the page being worked on, fitted, with no animation.
     */
    private fun showWorkPageIfLost() {
        val l = layout ?: return
        if (l.pageAt(vp.toPageX(width / 2.0), vp.toPageY(height / 2.0)) != null) return
        val s = vp.fitScale(maxOf(1, work.page.width))
        val (ox, oy) = l.origin(work)
        fun place(size: Double, view: Int, origin: Double): Double =
            if (size * s + 2 * PageGeometry.MARGIN <= view) (view - size * s) / 2 - origin * s else PageGeometry.MARGIN - origin * s
        vp.viewTo(s, place(work.page.width.toDouble(), width, ox), place(work.page.height.toDouble(), height, oy))
        pageLayer.invalidate()
    }

    /** Where the note should open (set before the view is first laid out); it is used once. */
    var startView: ViewState? = null

    /** How the note is zoomed and scrolled now, to be kept. Null before the view has a size. */
    fun viewState(): ViewState? {
        if (width <= 0 || height <= 0) return null
        val fit = vp.fitScale(maxOf(1, work.page.width))
        if (fit <= 0.0) return null
        if (layout?.pageAt(vp.toPageX(width / 2.0), vp.toPageY(height / 2.0)) == null && layout != null) return null // on bare surface (mid-move): not worth keeping
        return ViewState(vp.scale / fit, vp.toPageX(0.0), vp.toPageY(0.0))
    }

    private fun applyView(v: ViewState) {
        stopGlide()
        val s = vp.fitScale(maxOf(1, work.page.width)) * v.zoom
        vp.viewTo(s, -v.left * s, -v.top * s)
        pageLayer.invalidate()
    }

    /** The pen went down on [p]: it is the working page now, and what belonged to the last one is let go. */
    private fun becomeWork(p: PageModel) {
        selection.clear()
        cellSel = null
        loop.clear()
        dragMap = null
        work = p
        notebook.go(p)
        if (layoutKey() != shownKey) rebuildLayout(false) else activate(p) // a page was added or taken back
        onPageChanged?.invoke()
    }

    /** The page under the pen (or the closest one, in a gap) becomes the working page, unless text is being edited. */
    private fun pickPage(sx: Float, sy: Float) {
        val l = layout ?: return
        val wx = vp.toPageX(sx.toDouble())
        val wy = vp.toPageY(sy.toDouble())
        val p = l.pageAt(wx, wy) ?: l.nearest(wx, wy)
        if (p !== work) becomeWork(p)
    }

    private val liveLayer = InProgressStrokesView(context)
    private val predictor = MotionEventPredictor.newInstance(this)

    // shortcut: tracks one pen pointer only, so a second finger is ignored (palm rejection: see [PalmGuard]).
    private var strokeId: InProgressStrokeId? = null
    private var pointerId = -1

    private val latencySamplesMs = ArrayDeque<Double>()

    init {
        addView(pageLayer)
        addView(liveLayer)
        liveLayer.eagerInit() // set the pen's layer up now: left to the first stroke, it made that stroke lag

        liveLayer.addFinishedStrokesListener(
            object : InProgressStrokesFinishedListener {
                override fun onStrokesFinished(strokes: Map<InProgressStrokeId, Stroke>) {
                    strokes.forEach { (id, it) ->
                        // The stroke belongs to the page it started on, even if the pen has gone to another since.
                        val page = strokePage.remove(id) ?: model
                        val pts = pointsOf(it)
                        if (scribbleErase && liveTool == app.styli.ink.proto.Tool.TOOL_PEN && eraseByScribble(page, pts)) return@forEach
                        val item = page.add(liveTool, liveColor, liveWidth, pts)
                        placed[item.id] = place(it, item)
                    }
                    handoffPending = false
                    pageLayer.invalidate()
                    // Only stop drawing the live copy after the page layer has the stroke, to avoid a flicker.
                    liveLayer.removeFinishedStrokes(strokes.keys)
                }
            }
        )

        // Library timestamps: pen touching the glass to the app finishing its draw calls. Some devices (this
        // tablet) never fill in the "pixels visible" time, so fall back to the draw-finished time, which
        // leaves out the display's own delay (up to one frame).
        liveLayer.setLatencyDataCallback { data ->
            if (!data.isOsDetectsEventSet) return@setLatencyDataCallback
            val none = Long.MIN_VALUE
            val end =
                listOf(
                        data.estimatedPixelPresentationTime,
                        data.canvasFrontBufferStrokesRenderHelperData.finishesDrawCalls,
                        data.hwuiInProgressStrokesRenderHelperData.finishesDrawCalls,
                    )
                    .firstOrNull { it != none } ?: return@setLatencyDataCallback
            val ms = (end - data.osDetectsEvent) / 1e6
            if (ms !in 0.0..200.0) return@setLatencyDataCallback // predicted points can give odd values
            latencySamplesMs.addLast(ms)
            if (latencySamplesMs.size > 60) latencySamplesMs.removeFirst()
            if (latencySamplesMs.size % 10 == 0) {
                onLatency?.invoke(
                    "Input to drawn: avg %.1f ms, max %.1f ms (last %d)".format(
                        latencySamplesMs.average(),
                        latencySamplesMs.max(),
                        latencySamplesMs.size,
                    )
                )
            }
        }
    }

    fun undo() {
        finishText()
        // A page added by a pull and left untouched goes away with the undo; anything else undoes a step.
        val keep = centrePage()
        val before = keep?.let { layout?.origin(it) }
        val (tx, ty) = vp.tx to vp.ty
        if (!model.canUndo && notebook.removeMade()) {
            if (work !in notebook.pages) { becomeWork(notebook.current); layout?.origin(work)?.let { vp.scrollTo(it.first, it.second) } }
            else { notebook.go(work); rebuildLayout(false); keepView(keep, before, tx, ty) }
            pageLayer.invalidate()
        } else changed(model.undo())
    }

    /** After pages came or went, puts the view back where [keep] was on the screen ([before] is its place on the old surface, ([tx], [ty]) the old offset). */
    private fun keepView(keep: PageModel?, before: Pair<Double, Double>?, tx: Double, ty: Double, extraX: Double = 0.0, extraY: Double = 0.0) {
        val after = keep?.takeIf { it in notebook.pages }?.let { layout?.origin(it) }
        if (before == null || after == null) return
        vp.offsetTo(tx - (after.first - before.first) * vp.scale + extraX, ty - (after.second - before.second) * vp.scale + extraY)
    }
    fun redo() { finishText(); changed(model.redo()) }

    private fun changed(did: Boolean) {
        if (!did) return
        val all = notebook.pages
        dottedPaths.keys.retainAll(all.flatMapTo(HashSet()) { p -> p.items.map { it.id } })
        placed.keys.retainAll(all.flatMapTo(HashSet()) { p -> p.items.map { it.id } })
        layouts.keys.retainAll(all.flatMapTo(HashSet()) { p -> p.texts.map { it.id } })
        selection.retainAll(model.items.mapTo(HashSet<String>()) { it.id } + model.texts.map { it.id } + model.tables.map { it.id } + model.shapes.map { it.id } + model.fills.map { it.id } + model.highlights.map { it.id } + model.connectors.map { it.id } + model.pictures.map { it.id } + model.charts.map { it.id })
        fillPaths.keys.retainAll(all.flatMapTo(HashSet()) { p -> p.fills.map { it.id } })
        shapeLayouts.keys.retainAll(all.flatMapTo(HashSet()) { p -> p.shapes.map { it.id } })
        cellSel = cellSel?.takeIf { (r, c) -> lineTable()?.let { r < it.rows && c < it.cols } == true }
        if (layoutKey() != shownKey) rebuildLayout(false) // an undo or redo of a size change
        pageLayer.invalidate()
        onModelChanged?.invoke()
    }

    // What the stroke being drawn was made with, in case the tool is changed before the pen lifts.
    private val strokePage = HashMap<InProgressStrokeId, PageModel>()
    private var liveTool = StrokeTool.TOOL_PEN
    private var liveColor = Color.BLACK
    private var liveWidth = 40

    // Auto-straightening. The pen's path so far (page units), and where it is being held still. After the hold
    // the live stroke is cancelled and [snapped], the clean line or shape, is drawn on the page layer instead;
    // it follows the pen if it moves on, and becomes the stroke when the pen lifts.
    private val drawn = ArrayList<Pt>()
    private var drawStartMs = 0L
    private val hold = ShapeGeometry.HoldTracker()
    private var snapped: List<Pt>? = null

    private val holdCheck = Runnable {
        val id = strokeId ?: return@Runnable
        if (!autoStraighten || liveTool != StrokeTool.TOOL_PEN) return@Runnable
        val clean = ShapeGeometry.snap(drawn, penmanship) ?: return@Runnable
        liveLayer.cancelStroke(id, null)
        strokePage.remove(id)
        strokeId = null
        snapped = clean
        pageLayer.invalidate()
    }

    /** Adds the pen's points from [event] (including the ones batched in it); true if the pen moved on. */
    private fun collect(event: MotionEvent, i: Int): Boolean {
        var moved = false
        fun add(sx: Float, sy: Float, t: Long) {
            val x = geometry.toPageX(sx.toDouble()).toFloat()
            val y = geometry.toPageY(sy.toDouble()).toFloat()
            drawn.add(Pt(x, y, t - drawStartMs, 1f))
            if (hold.move(x, y)) moved = true
        }
        for (h in 0 until event.historySize) add(event.getHistoricalX(i, h), event.getHistoricalY(i, h), event.getHistoricalEventTime(h))
        add(event.getX(i), event.getY(i), event.eventTime)
        return moved
    }

    private fun drawSnapPreview(canvas: Canvas) {
        val pts = snapped ?: return
        val g = geometry
        linePaint.color = tone(liveColor)
        linePaint.strokeWidth = maxOf(1.5f, (liveWidth * g.scale).toFloat())
        linePaint.style = Paint.Style.STROKE
        linePaint.strokeJoin = Paint.Join.ROUND
        val path = android.graphics.Path()
        pts.forEachIndexed { k, p ->
            val x = g.toScreenX(p.x.toDouble()).toFloat()
            val y = g.toScreenY(p.y.toDouble()).toFloat()
            if (k == 0) path.moveTo(x, y) else path.lineTo(x, y)
        }
        canvas.drawPath(path, linePaint)
    }

    private fun snapping(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0 && collect(event, i)) {
                ShapeGeometry.snap(drawn, penmanship)?.let { snapped = it } // moved on: the clean shape follows
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                val pts = snapped
                snapped = null
                if (pts != null && event.actionMasked != MotionEvent.ACTION_CANCEL) model.add(liveTool, liveColor, liveWidth, pts)
                changed(true)
                pageLayer.invalidate()
            }
        }
        return true
    }

    private fun pointsOf(stroke: Stroke): List<Pt> =
        (0 until stroke.inputs.size).map {
            val i = stroke.inputs[it]
            Pt(i.x, i.y, i.elapsedTimeMillis, if (i.hasPressure) i.pressure else 1f)
        }

    /** A stroke the library can draw, rebuilt from recorded points (after an undo or a partial erase). */
    private var thicken = 1f // above 1 only for a cover picture: hairlines would vanish when it is shrunk (see [snapshot])

    private fun buildStroke(item: Item): Stroke = Stroke(brushOf(item), inputsOf(item))

    /** The brush a saved stroke is drawn with. It reads the view's state (the page's darkness), so only on the UI thread. */
    private fun brushOf(item: Item) =
        brushFor(if (item.tool == StrokeTool.TOOL_HIGHLIGHTER) highlighterFamily else penFamily, item.color, (item.width * thicken).toInt())

    /** A saved stroke's points as the ink library takes them. Plain work on the item alone, so any thread. */
    private fun inputsOf(item: Item): MutableStrokeInputBatch {
        val batch = MutableStrokeInputBatch()
        var last: Pt? = null
        for (p in item.pts) {
            if (last != null && last.x == p.x && last.y == p.y && last.t == p.t) continue // the library refuses a repeated point, and one bad stroke must not crash the page
            batch.add(InputToolType.STYLUS, p.x, p.y, p.t, StrokeInput.NO_STROKE_UNIT_LENGTH, p.p); last = p
        }
        return batch
    }

    /**
     * Builds the active page's strokes that are not built yet on several threads at once, and waits for them: a full page took most of a
     * second on one thread when a note opened. The brushes are chosen here, on the UI thread; the threads only turn points into strokes.
     */
    private fun buildAhead() {
        // Not built yet, or built but with a recording Android has freed (see [drawInkNode]): both are made on the threads.
        val todo = model.items.filter { it.tool != StrokeTool.TOOL_DOTTED && placed[it.id].let { p -> p == null || p.item !== it || p.node?.hasDisplayList() != true } }
        if (todo.size < BUILD_AHEAD_FROM) return
        val built = todo.map { placed[it.id]?.takeIf { p -> p.item === it } } // read here: the map is the UI thread's
        val brushes = todo.mapIndexed { i, it -> if (built[i] == null) brushOf(it) else null }
        val quality = Matrix().apply { val g = geometry; setScale(g.scale.toFloat(), g.scale.toFloat()) } // what the renderer judges its detail by
        val jobs = todo.indices.map { i ->
            builders.submit<Placed> { (built[i] ?: place(Stroke(brushes[i]!!, inputsOf(todo[i])), todo[i])).also { record(it, outlines.get()!!, quality) } }
        }
        for (i in todo.indices) placed[todo[i].id] = jobs[i].get()
    }

    private fun place(stroke: Stroke, item: Item): Placed {
        var l = Float.MAX_VALUE; var t = Float.MAX_VALUE; var r = -Float.MAX_VALUE; var b = -Float.MAX_VALUE
        for (i in 0 until stroke.inputs.size) {
            val p = stroke.inputs[i]
            l = minOf(l, p.x); r = maxOf(r, p.x); t = minOf(t, p.y); b = maxOf(b, p.y)
        }
        val pad = stroke.brush.size // the pen is wider than the path it follows
        return Placed(item, stroke, l - pad, t - pad, r + pad, b + pad)
    }

    // The pen draws and fingers move the page. A finger that lands while the pen is near, or that is as wide as a
    // palm, is ignored until every finger lifts; see [PalmGuard] for the rules.
    private var gestureActive = false
    private val palm = PalmGuard(PalmGuard.palmPx(resources.displayMetrics.xdpi))
    private var palmLifted = false // Android cancelled one of the gesture's fingers as a palm: no tap, no glide
    // Where the view was when the finger gesture began, so a palm's slide can be put back.
    private var palmView: PageGeometry? = null
    private var palmScale = 0.0
    private var palmTx = 0.0
    private var palmTy = 0.0

    /** The pen in hover range tells [palm] that a finger landing now is the hand holding it. */
    override fun dispatchHoverEvent(event: MotionEvent): Boolean {
        val tool = event.getToolType(0)
        if (tool == MotionEvent.TOOL_TYPE_STYLUS || tool == MotionEvent.TOOL_TYPE_ERASER) { // not a mouse
            when (event.actionMasked) {
                MotionEvent.ACTION_HOVER_ENTER, MotionEvent.ACTION_HOVER_MOVE -> palm.penHover(true, event.eventTime)
                MotionEvent.ACTION_HOVER_EXIT -> palm.penHover(false, event.eventTime)
            }
        }
        return super.dispatchHoverEvent(event)
    }

    /** Tells [palm] when the pen touches and lifts, and when every finger is off. True if a palm's slide should be undone. */
    private fun trackPen(event: MotionEvent): Boolean {
        val t = event.eventTime
        return when (event.actionMasked) {
            MotionEvent.ACTION_DOWN, MotionEvent.ACTION_POINTER_DOWN -> isPen(event.getToolType(event.actionIndex)) && palm.penDown(t)
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP -> {
                if (isPen(event.getToolType(event.actionIndex))) palm.penUp(t)
                if (event.actionMasked == MotionEvent.ACTION_UP) palm.fingersUp() // nothing is left on the glass
                false
            }
            MotionEvent.ACTION_CANCEL -> { palm.penUp(t); palm.fingersUp(); false }
            else -> false
        }
    }

    /** Puts the view back where it was before a finger that turned out to be the palm moved it. */
    private fun undoPalm() {
        if (palmView !== vp) return // the surface was laid out again since: nothing to go back to
        stopGlide()
        removeCallbacks(carryCheck)
        velocity?.recycle(); velocity = null
        pullX = 0.0; pullY = 0.0; pullDrawX = 0.0; pullDrawY = 0.0; pullReachedAt = 0L
        vp.viewTo(palmScale, palmTx, palmTy)
        pageLayer.invalidate()
    }

    /** Android (13 and later) marks a touch it takes for a palm as cancelled. */
    private fun cancelledAsPalm(event: MotionEvent): Boolean =
        android.os.Build.VERSION.SDK_INT >= 33 && event.flags and MotionEvent.FLAG_CANCELED != 0

    private var lastX = 0f
    private var lastY = 0f

    private val scaleDetector =
        ScaleGestureDetector(
            context,
            object : ScaleGestureDetector.SimpleOnScaleGestureListener() {
                override fun onScale(d: ScaleGestureDetector): Boolean {
                    geometry.zoomBy(d.scaleFactor.toDouble(), d.focusX.toDouble(), d.focusY.toDouble())
                    pageLayer.invalidate()
                    return true
                }
            },
        )

    private fun isPen(toolType: Int) = toolType != MotionEvent.TOOL_TYPE_FINGER

    /** A finger draws as the pen does, and two fingers move the page (Settings, Penmanship). */
    var fingerDraws = false
    private var fingerStrokeAt = -1L // when the finger that is drawing now landed; -1 when no finger draws

    override fun onTouchEvent(event: MotionEvent): Boolean {
        val action = event.actionMasked
        val undoPalmSlide = trackPen(event)
        if (dropper != null) return eyedropper(event)
        if (action == MotionEvent.ACTION_DOWN) stopGlide() // a touch catches the page
        if (rulerGrab(event)) return true
        if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) fingerStrokeAt = -1L
        // A second finger soon after a finger began to draw: the two move or zoom the page, so that was no line.
        if (action == MotionEvent.ACTION_POINTER_DOWN && fingerStrokeAt >= 0 && !isPen(event.getToolType(event.actionIndex)) &&
            event.eventTime - fingerStrokeAt < FINGER_TWO_MS) {
            fingerStrokeAt = -1L
            val cancel = MotionEvent.obtain(event).apply { setAction(MotionEvent.ACTION_CANCEL) }
            if (strokeId != null) drawing(cancel) else { erasing = false; lassoing = false; lining = false; snapped = null }
            cancel.recycle()
            slid = 0.0; moveTotal = 0.0; pinched = false; palmLifted = false
            velocity?.recycle(); velocity = VelocityTracker.obtain(); beginGrid()
            palm.fingerDown(event.eventTime)
            palmView = vp; palmScale = vp.scale; palmTx = vp.tx; palmTy = vp.ty
            gestureActive = true
            return moving(event)
        }
        if (action == MotionEvent.ACTION_DOWN || action == MotionEvent.ACTION_POINTER_DOWN) {
            val i = event.actionIndex
            // Drawing with a finger: one finger that lands alone, and is no palm, takes the pen's part.
            val fingerPen = fingerDraws && action == MotionEvent.ACTION_DOWN && !isPen(event.getToolType(i)) &&
                !palm.isPalm(event.getTouchMajor(i), event.eventTime)
            if (fingerPen) fingerStrokeAt = event.eventTime
            if ((isPen(event.getToolType(i)) || fingerPen) && strokeId == null && snapped == null && !erasing && !lassoing && !lining && !lasering && !shaping && !bucketing && !connecting && !dotting && !textTapping && !tabling && !charting) {
                if (undoPalmSlide && gestureActive && !pinched && carryPage == null) undoPalm() // the finger just before was the palm
                gestureActive = false // a pen landing after a palm takes over
                if (!fingerPen) penSeenAt = event.eventTime // a finger that draws is no pen: the palm rules stay as they are
                pullX = 0.0; pullY = 0.0
                requestUnbufferedDispatch(event) // deliver touch events as they happen, not once per frame
                pointerId = event.getPointerId(i)
                if (editor == null) pickPage(event.getX(i), event.getY(i)) // else the pen finishes the text on its page first
                // The back end of the S Pen always erases whole strokes.
                eraserEnd = event.getToolType(i) == MotionEvent.TOOL_TYPE_ERASER
                if (tool == Tool.ERASER_STROKE || tool == Tool.ERASER_PART || eraserEnd) {
                    erasing = true
                    eraseTo(event, i)
                    return true
                }
                if (tool == Tool.TEXT) {
                    textTapping = true
                    textDown(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                    return true
                }
                if (tool == Tool.CONNECTOR) {
                    connecting = true
                    connectFrom = geometry.toPageX(event.getX(i).toDouble()).toFloat() to geometry.toPageY(event.getY(i).toDouble()).toFloat()
                    connectTo = connectFrom
                    return true
                }
                if (tool == Tool.BUCKET || pendingClip != null) { // a waiting clip uses the bucket's tap
                    bucketing = true
                    bucketX = geometry.toPageX(event.getX(i).toDouble()).toFloat()
                    bucketY = geometry.toPageY(event.getY(i).toDouble()).toFloat()
                    return true
                }
                if (tool == Tool.SHAPE) {
                    shaping = true
                    val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                    shapeFromX = x; shapeFromY = y; shapeToX = x; shapeToY = y
                    return true
                }
                if (tool == Tool.CHART) {
                    charting = true
                    val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                    chartFromX = x; chartFromY = y; chartToX = x; chartToY = y
                    chartPage = work
                    return true
                }
                if (tool == Tool.TABLE) {
                    tabling = true
                    val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                    tableFromX = x; tableFromY = y; tableToX = x; tableToY = y
                    return true
                }
                if (tool == Tool.LASER) {
                    lasering = true
                    laserTo(event, i)
                    return true
                }
                val rl = ruler
                if (rl != null && (tool == Tool.PEN || tool == Tool.HIGHLIGHTER || tool == Tool.DOTTED)) {
                    val side = rl.edgeNear(event.getX(i), event.getY(i), rulerReachPx)
                    if (side != 0) { // the pen is at the ruler's edge: it draws a line along it
                        val (sx, sy) = rl.onEdge(event.getX(i), event.getY(i), side)
                        ruling = true
                        rulerSide = side
                        lineHl = tool == Tool.HIGHLIGHTER
                        lineDotted = tool == Tool.DOTTED
                        lining = true
                        lineStartX = geometry.toPageX(sx.toDouble()).toFloat()
                        lineStartY = geometry.toPageY(sy.toDouble()).toFloat()
                        lineStartMs = event.eventTime
                        lineEnd = lineStartX to lineStartY
                        return true
                    }
                }
                if (tool == Tool.DOTTED) {
                    dotting = true
                    drawn.clear()
                    drawStartMs = event.eventTime
                    collect(event, i)
                    pageLayer.invalidate()
                    return true
                }
                if (tool == Tool.LINE || tool == Tool.LINE_HIGHLIGHTER || tool == Tool.LINE_DOTTED) {
                    lineHl = tool == Tool.LINE_HIGHLIGHTER
                    lineDotted = tool == Tool.LINE_DOTTED
                    lining = true
                    lineStartX = geometry.toPageX(event.getX(i).toDouble()).toFloat()
                    lineStartY = geometry.toPageY(event.getY(i).toDouble()).toFloat()
                    lineStartMs = event.eventTime
                    lineEnd = lineStartX to lineStartY
                    return true
                }
                if (tool == Tool.LASSO) {
                    lassoing = true
                    startLasso(event, i)
                    return true
                }
                if (tool == Tool.HIGHLIGHTER && beginTextSnap(event, i)) return true
                val hl = tool == Tool.HIGHLIGHTER
                liveTool = if (hl) StrokeTool.TOOL_HIGHLIGHTER else StrokeTool.TOOL_PEN
                liveColor = if (hl) highlighterColor else penColor
                liveWidth = if (hl) highlighterWidth else penWidth
                strokeId = liveLayer.startStroke(event, pointerId, brush, screenToPage())
                strokeId?.let { strokePage[it] = work }
                drawn.clear()
                drawStartMs = event.eventTime
                hold.start(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                collect(event, i)
                removeCallbacks(holdCheck)
                if (autoStraighten && liveTool == StrokeTool.TOOL_PEN) postDelayed(holdCheck, penmanship.holdMs)
                return true
            }
            if (!isPen(event.getToolType(i)) && strokeId == null && (action == MotionEvent.ACTION_DOWN || gestureActive) &&
                !(action == MotionEvent.ACTION_DOWN && palm.isPalm(event.getTouchMajor(i), event.eventTime))) { // a palm moves nothing
                if (action == MotionEvent.ACTION_DOWN) {
                    slid = 0.0; moveTotal = 0.0; pinched = false; palmLifted = false
                    velocity?.recycle(); velocity = VelocityTracker.obtain(); beginGrid(); armCarry(event.getX(i), event.getY(i))
                    palm.fingerDown(event.eventTime)
                    palmView = vp; palmScale = vp.scale; palmTx = vp.tx; palmTy = vp.ty
                }
                gestureActive = true
            }
        }
        if (rulerFingers(event)) return true
        if (lasering) return laser(event)
        if (textTapping) return textGesture(event)
        if (tabling) return tableGesture(event)
        if (charting) return chartGesture(event)
        if (shaping) return shapeGesture(event)
        if (bucketing) return bucketGesture(event)
        if (connecting) return connectGesture(event)
        if (textSnapping) return textSnapGesture(event)
        if (dotting) return dotGesture(event)
        return if (erasing) erase(event) else if (lassoing) lasso(event) else if (lining) line(event) else if (snapped != null) snapping(event) else if (strokeId != null) drawing(event) else moving(event)
    }

    // ---- Shapes: pick a premade shape, drag out its box; the lasso then moves, resizes, turns and styles it, and the
    // text tool types inside it. ----

    /** Which premade shape the next one is. */
    var shapePreset = ShapePreset.RECTANGLE

    private var shaping = false
    private var shapeFromX = 0f
    private var shapeFromY = 0f
    private var shapeToX = 0f
    private var shapeToY = 0f
    private val shapePath = android.graphics.Path()
    private val shapeFillPaint = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }
    private val shapeLinePaint = Paint().apply { style = Paint.Style.STROKE; strokeJoin = Paint.Join.ROUND; isAntiAlias = true }
    private val shapeLayouts = HashMap<String, Pair<Shape, StaticLayout>>()
    private var editShape: Shape? = null // the shape whose text is being typed

    /** The shape being reshaped by a handle, as it would be now (saved when the pen lifts), and as it was when the drag began. */
    private var shapePreview: Shape? = null
    private var shapeBase: Shape? = null
    private var geoIndex = 0 // which corner a drag has hold of

    /** Lines to draw while something snaps (page units); empty otherwise. */
    private var guides: List<ShapeEdit.Guide> = emptyList()
    private val guidePaint = Paint().apply {
        style = Paint.Style.STROKE; strokeWidth = 2f; color = 0xFFE91E63.toInt(); isAntiAlias = true
        pathEffect = android.graphics.DashPathEffect(floatArrayOf(10f, 8f), 0f)
    }

    private fun drawGuides(canvas: Canvas) {
        val g = geometry
        for (l in guides) canvas.drawLine(
            g.toScreenX(l.x1.toDouble()).toFloat(), g.toScreenY(l.y1.toDouble()).toFloat(),
            g.toScreenX(l.x2.toDouble()).toFloat(), g.toScreenY(l.y2.toDouble()).toFloat(), guidePaint,
        )
    }

    private fun guide(a: Pair<Float, Float>, b: Pair<Float, Float>) = ShapeEdit.Guide(a.first, a.second, b.first, b.second)

    /** The shape that is selected on its own (as it would be now): its corners or corner radius get handles. */
    private fun shapeAlone(): Shape? {
        if (selection.size != 1) return null
        val s = model.shapeOf(selection.first()) ?: return null
        return shapePreview?.takeIf { it.id == s.id } ?: s
    }

    /** The handles that edit a shape's geometry: (drag, index, where on the page). */
    private fun geometryHandles(s: Shape): List<Triple<Drag, Int, Pair<Float, Float>>> = when (s.kind) {
        ShapeKind.POLYGON -> s.vertices.mapIndexed { k, (fx, fy) -> Triple(Drag.SHAPE_VERTEX, k, s.spot(fx, fy)) }
        ShapeKind.RECT -> listOf(Triple(Drag.SHAPE_CORNER, 0, ShapeEdit.cornerHandle(s, CORNER_INSET_PX / geometry.scale.toFloat())))
        ShapeKind.ELLIPSE -> emptyList()
    }

    private fun shapeGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                shapeToX = x; shapeToY = y
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                shaping = false
                val (l, t, w, h) = draggedBox()
                if (event.actionMasked != MotionEvent.ACTION_CANCEL && w >= SHAPE_MIN && h >= SHAPE_MIN) { // a tap or a sliver makes nothing
                    model.addShape { shapePreset.make(it, l, t, w, h, penWidth.toFloat(), penColor) }
                    changed(true)
                }
                pageLayer.invalidate()
            }
        }
        return true
    }

    /** The box dragged out so far: left, top, width, height. A square or circle takes the longer side both ways, towards where the pen is. */
    private fun draggedBox(): List<Float> {
        var w = Math.abs(shapeToX - shapeFromX); var h = Math.abs(shapeToY - shapeFromY)
        if (shapePreset.locked) { val d = maxOf(w, h); w = d; h = d }
        return listOf(if (shapeToX >= shapeFromX) shapeFromX else shapeFromX - w, if (shapeToY >= shapeFromY) shapeFromY else shapeFromY - h, w, h)
    }

    /** The shape being dragged out, in the drag colour. */
    private fun drawShapeDragPreview(canvas: Canvas) {
        if (!shaping) return
        val g = geometry
        val (l, t, w, h) = draggedBox()
        if (w < 1f || h < 1f) return
        canvas.save()
        canvas.translate(g.toScreenX(l.toDouble()).toFloat(), g.toScreenY(t.toDouble()).toFloat())
        canvas.scale(g.scale.toFloat(), g.scale.toFloat())
        buildShapePath(shapePreset.make("", 0f, 0f, w, h))
        dragPaint.strokeWidth = 2f / g.scale.toFloat()
        canvas.drawPath(shapePath, dragPaint)
        dragPaint.strokeWidth = 2f
        canvas.restore()
    }

    /** The outline of [s] in its own frame (the corner at 0, 0) into [shapePath]. */
    private fun buildShapePath(s: Shape) {
        shapePath.reset()
        when (s.kind) {
            ShapeKind.RECT -> shapePath.addRoundRect(android.graphics.RectF(0f, 0f, s.width, s.height), s.corner, s.corner, android.graphics.Path.Direction.CW)
            ShapeKind.ELLIPSE -> shapePath.addOval(android.graphics.RectF(0f, 0f, s.width, s.height), android.graphics.Path.Direction.CW)
            ShapeKind.POLYGON -> {
                s.vertices.forEachIndexed { k, (fx, fy) -> if (k == 0) shapePath.moveTo(fx * s.width, fy * s.height) else shapePath.lineTo(fx * s.width, fy * s.height) }
                shapePath.close()
            }
        }
    }

    private fun shapeLayout(s: Shape): StaticLayout {
        val c = shapeLayouts[s.id]
        if (c != null && c.first === s) return c.second
        return TextRender.layout(TextBox("", 0f, 0f, maxOf(1f, s.width - 2 * SHAPE_PAD), s.fontSize, s.text, s.textColor), android.text.Layout.Alignment.ALIGN_CENTER, inkDark)
            .also { shapeLayouts[s.id] = s to it }
    }

    /** Draws a shape (in page units; the canvas already has the page matrix): fill, outline, then its text. */
    private fun drawShape(canvas: Canvas, s0: Shape) {
        val s = shapePreview?.takeIf { it.id == s0.id } ?: s0
        val moved = dragMap?.takeIf { s.id in selection }
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        canvas.translate(s.x, s.y)
        canvas.rotate(Math.toDegrees(s.angle.toDouble()).toFloat()) // clockwise on screen, about the corner
        buildShapePath(s)
        if (s.fill ushr 24 != 0) { shapeFillPaint.color = s.fill; canvas.drawPath(shapePath, shapeFillPaint) }
        val w = maxOf(s.lineWidth, (1 / geometry.scale).toFloat())
        shapeLinePaint.color = TextRender.ink(s.color, inkDark)
        shapeLinePaint.strokeWidth = w
        shapeLinePaint.pathEffect = if (s.dashed) android.graphics.DashPathEffect(floatArrayOf(w * 4, w * 3), 0f) else null
        canvas.drawPath(shapePath, shapeLinePaint)
        if (s.text.isNotBlank() && s.id != editShape?.id) {
            val l = shapeLayout(s)
            canvas.translate(SHAPE_PAD, (s.height - l.height) / 2f)
            l.draw(canvas)
        }
        canvas.restore()
    }

    /** The box round a shape's corners on the page (a turned shape is boxed loosely). */
    private fun shapeRect(s: Shape): Box {
        val c = s.corners()
        return Box(c.minOf { it.first }.toDouble(), c.minOf { it.second }.toDouble(), c.maxOf { it.first }.toDouble(), c.maxOf { it.second }.toDouble())
    }

    /** Outline colour, fill, line width and dashing for the selected shapes (null leaves one as it is): one undo step. */
    fun setShapeStyle(color: Int?, fill: Int?, lineWidth: Float?, dashed: Boolean?) {
        val picked = model.shapes.filter { it.id in selection }
        val lines = model.connectors.filter { it.id in selection }
        if (picked.isEmpty() && lines.isEmpty()) return
        val a = model.setShapes(picked.map { it.copy(color = color ?: it.color, fill = fill ?: it.fill, lineWidth = lineWidth ?: it.lineWidth, dashed = dashed ?: it.dashed) })
        val b = model.setConnectors(lines.map { it.copy(color = color ?: it.color, lineWidth = lineWidth ?: it.lineWidth, dashed = dashed ?: it.dashed) })
        if (a || b) changed(true)
    }

    /** Types in a shape: an editor over its box, text centred. Ends like any text (see [finishText]). */
    private fun startShapeEdit(s: Shape) {
        val (x, y) = s.toPage(SHAPE_PAD, 0f)
        editShape = s
        startEdit(TextBox("", x, y, maxOf(1f, s.width - 2 * SHAPE_PAD), s.fontSize, s.text, s.textColor, 0, s.angle), false, s.height)
    }

    // ---- Connectors: drag from one place to another; an end that starts or lands on a shape sticks to it (near the
    // middle of a side it sticks to that side, elsewhere it aims at the other end) and follows it when it moves. ----

    /** The heads of the next connector. */
    var connectorFromHead = Arrowhead.NONE
    var connectorToHead = Arrowhead.FILLED

    private var connecting = false
    private var connectFrom = 0f to 0f
    private var connectTo = 0f to 0f
    private val connectPaint = Paint().apply { style = Paint.Style.STROKE; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND; isAntiAlias = true }
    private val connectFillPaint = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }

    /** How the next connector runs, and whether its ends stick to an exact spot on a shape (false) or aim at the other end (true). */
    var connectorRoute = Route.STRAIGHT
    var connectAuto = false

    /**
     * The end for a pen at the page point: on a shape, or just by one, it sticks to the nearest spot of the outline,
     * snapping to the middle of a side when that is within 5 mm; on nothing it is free.
     */
    /** A free end of a right-angle connector lines up with [other] (the point next to it) when within about 5 mm on screen. */
    private fun snapFree(e: End, route: Route, other: Pair<Float, Float>): End {
        if (e.shape != null || route != Route.ELBOW) return e
        val s = Routes.snapPoint(e.x to e.y, listOf(other), SNAP_PX / geometry.scale.toFloat())
        return End(null, 0, s.first, s.second)
    }

    /** Guide lines from a free end to [other] for the ways it lines up with it. */
    private fun freeGuides(e: End, other: Pair<Float, Float>): List<ShapeEdit.Guide> = when {
        e.shape != null -> emptyList()
        e.x == other.first && e.y == other.second -> emptyList()
        else -> listOfNotNull(
            if (e.x == other.first) guide(e.x to e.y, other) else null,
            if (e.y == other.second) guide(e.x to e.y, other) else null,
        )
    }

    private fun endAt(p: Pair<Float, Float>): End {
        val shape = model.order.asReversed().firstNotNullOfOrNull { model.shapeOf(it)?.takeIf { s -> s.near(p.first, p.second, CONNECT_REACH) } }
            ?: return End(null, 0, p.first, p.second)
        if (connectAuto) return End(shape.id, 0, p.first, p.second)
        var (fx, fy) = shape.nearestOutline(p.first, p.second)
        val (ox, oy) = shape.spot(fx, fy)
        shape.snapSpots().minByOrNull { (sx, sy) -> shape.spot(sx, sy).let { Math.hypot((it.first - ox).toDouble(), (it.second - oy).toDouble()) } }?.let { (sx, sy) ->
            val q = shape.spot(sx, sy)
            if (Math.hypot((q.first - ox).toDouble(), (q.second - oy).toDouble()) <= CONNECT_SNAP) { fx = sx; fy = sy }
        }
        val at = shape.spot(fx, fy)
        return End(shape.id, End.SPOT, at.first, at.second, fx, fy)
    }

    private fun connectGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                connectTo = geometry.toPageX(event.getX(i).toDouble()).toFloat() to geometry.toPageY(event.getY(i).toDouble()).toFloat()
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                val c = if (event.actionMasked == MotionEvent.ACTION_CANCEL) null else previewConnector("")
                connecting = false
                guides = emptyList()
                if (c != null) {
                    val (a, b) = c.resolve(model::shapeOf)
                    // Too short to be a line: a tap makes nothing.
                    if (Math.hypot((b.first - a.first).toDouble(), (b.second - a.second).toDouble()) >= SHAPE_MIN) {
                        model.addConnector { id -> c.copy(from = c.from.at(a), to = c.to.at(b)).let { n -> Connector(id, n.from, n.to, n.fromHead, n.toHead, n.color, n.lineWidth, n.dashed, n.route, n.bend) } }
                        changed(true)
                    }
                }
                pageLayer.invalidate()
            }
        }
        return true
    }

    /** The connector the drag so far would make (its ends not yet fixed up to where they land). */
    private fun previewConnector(id: String): Connector {
        val from = endAt(connectFrom)
        val to = endAt(connectTo)
        // Drawing a right-angle connector, a free end lines up with the start.
        val snapped = snapFree(to, connectorRoute, connectFrom)
        if (connecting) guides = freeGuides(snapped, connectFrom)
        return Connector(id, from, snapped, connectorFromHead, connectorToHead, penColor, penWidth.toFloat(), false, connectorRoute)
    }

    /** The shape as the lasso is moving it, so what is joined to it follows. */
    private fun shapeNow(id: String): Shape? {
        val s = model.shapeOf(id) ?: return null
        val m = dragMap
        return if (m != null && id in selection) s.moved(m) else s
    }

    private fun drawConnectorPreview(canvas: Canvas) {
        if (!connecting) return
        val g = geometry
        val c = previewConnector("")
        val e = c.ends(model::shapeOf)
        canvas.save()
        canvas.translate(g.tx.toFloat(), g.ty.toFloat())
        canvas.scale(g.scale.toFloat(), g.scale.toFloat())
        drawConnectorLine(canvas, c.path(model::shapeOf), c)
        // Ends that will stick to a shape get a ring.
        for ((end, p) in listOf(c.from to e.a, c.to to e.b)) if (end.shape != null) {
            dragPaint.strokeWidth = 2f / g.scale.toFloat()
            canvas.drawCircle(p.first, p.second, 8f / g.scale.toFloat(), dragPaint)
            dragPaint.strokeWidth = 2f
        }
        canvas.restore()
    }

    /** The connector being reshaped by a handle, as it would be now (saved when the pen lifts). */
    private var connPreview: Connector? = null
    private var connBase: Connector? = null
    private var connViaIndex = 0 // which bend point a drag has hold of
    private var lastVia = 0 // the bend point last touched or added, which "remove" takes away

    /** Draws a connector in page units (the canvas has the page matrix); the lasso's moves and handle drags show as they go. */
    private fun drawConnector(canvas: Canvas, c0: Connector) {
        val c = connPreview?.takeIf { it.id == c0.id } ?: c0
        val m = dragMap?.takeIf { c.id in selection }
        fun e(x: End) = if (m != null && x.shape == null) End(null, 0, m.x(x.x, x.y), m.y(x.x, x.y)) else x
        val live = if (m != null) c.copy(from = e(c.from), to = e(c.to)) else c
        drawConnectorLine(canvas, live.path(::shapeNow), live)
    }

    private fun drawConnectorLine(canvas: Canvas, path: List<Pair<Float, Float>>, c: Connector) {
        if (path.size < 2) return
        val color = TextRender.ink(c.color, inkDark)
        val w = maxOf(c.lineWidth, (1 / geometry.scale).toFloat())
        val size = Arrow.size(c.lineWidth)
        connectPaint.color = color; connectPaint.strokeWidth = w
        connectPaint.pathEffect = if (c.dashed) android.graphics.DashPathEffect(floatArrayOf(w * 4, w * 3), 0f) else null
        connectFillPaint.color = color
        val a = path.first(); val afterA = path[1]
        val b = path.last(); val beforeB = path[path.size - 2]
        // A solid head covers the end of the line, so the line stops at its base.
        fun base(tip: Pair<Float, Float>, other: Pair<Float, Float>, head: Arrowhead): Pair<Float, Float> {
            if (head != Arrowhead.FILLED) return tip
            val (l, r) = Arrow.wings(tip, other, size)
            return (l.first + r.first) / 2 to (l.second + r.second) / 2
        }
        val line = android.graphics.Path()
        val start = base(a, afterA, c.fromHead)
        line.moveTo(start.first, start.second)
        for (k in 1 until path.size - 1) line.lineTo(path[k].first, path[k].second)
        val end = base(b, beforeB, c.toHead)
        line.lineTo(end.first, end.second)
        canvas.drawPath(line, connectPaint)
        connectPaint.pathEffect = null
        for ((tip, other, head) in listOf(Triple(a, afterA, c.fromHead), Triple(b, beforeB, c.toHead))) when (head) {
            Arrowhead.NONE -> {}
            Arrowhead.OPEN -> {
                val (l, r) = Arrow.wings(tip, other, size)
                canvas.drawLine(tip.first, tip.second, l.first, l.second, connectPaint)
                canvas.drawLine(tip.first, tip.second, r.first, r.second, connectPaint)
            }
            Arrowhead.FILLED -> {
                val (l, r) = Arrow.wings(tip, other, size)
                val p = android.graphics.Path().apply { moveTo(tip.first, tip.second); lineTo(l.first, l.second); lineTo(r.first, r.second); close() }
                canvas.drawPath(p, connectFillPaint)
            }
            Arrowhead.DOT -> canvas.drawCircle(tip.first, tip.second, size * 0.3f, connectFillPaint)
        }
    }

    /** The connector that is selected on its own (as it would be now): it gets handles on its ends and middle instead of a frame. */
    private fun connectorAlone(): Connector? {
        if (selection.size != 1) return null
        val c = model.connectorOf(selection.first()) ?: return null
        return connPreview?.takeIf { it.id == c.id } ?: c
    }

    /** Is the next tap on the connector (selected on its own) going to add a bend point there? */
    private var addingBend = false

    /** Asks for a bend point: tap the line of the selected connector where it should go. A tap well away from it cancels. */
    fun addBendPoint() {
        addingBend = connectorAlone() != null
        pageLayer.invalidate()
    }

    private fun addBendAt(x: Float, y: Float) {
        val c = connectorAlone()
        addingBend = false
        pageLayer.invalidate()
        if (c == null) return
        if (LassoGeometry.distToPath(x, y, c.path(model::shapeOf)) * geometry.scale > BEND_REACH_PX) return
        val (n, k) = c.withPointAt(model::shapeOf, x to y)
        if (model.setConnector(n)) { lastVia = k; changed(true) }
    }

    private fun drawBendHint(canvas: Canvas) {
        if (!addingBend) return
        val text = "Tap the line where the bend point goes"
        val w = hintText.measureText(text) + 56f
        @Suppress("DEPRECATION") val top = rootWindowInsets?.systemWindowInsetTop ?: 0
        val cy = top + 200f
        canvas.drawRoundRect(width / 2f - w / 2, cy - 40f, width / 2f + w / 2, cy + 40f, 40f, 40f, hintBg)
        canvas.drawText(text, width / 2f, cy + 14f, hintText)
    }

    /** Takes away the bend point last touched or added. */
    fun removeBendPoint() {
        val c = connectorAlone()?.takeIf { it.via.isNotEmpty() } ?: return
        val i = lastVia.coerceIn(0, c.via.lastIndex)
        if (model.setConnector(c.withoutPoint(i))) { lastVia = maxOf(0, i - 1); changed(true) }
    }

    /** The route for the next connector and the selected ones (a changed route starts with no bend). */
    fun routeSelected(route: Route) {
        val picked = model.connectors.filter { it.id in selection }
        if (picked.isEmpty()) return
        if (model.setConnectors(picked.map { it.copy(route = route, bend = 0f) })) changed(true)
    }

    /** Heads for the selected connectors (null leaves one as it is): one undo step. */
    fun setConnectorHeads(from: Arrowhead?, to: Arrowhead?) {
        val picked = model.connectors.filter { it.id in selection }
        if (picked.isEmpty()) return
        if (model.setConnectors(picked.map { it.copy(fromHead = from ?: it.fromHead, toHead = to ?: it.toHead) })) changed(true)
    }

    // ---- Paint bucket: tap to colour the innermost thing there: a text box (its highlight), a shape, a table cell, a
    // fill made before, or the area closed in by pen strokes. ----

    /** The colour poured; zero alpha empties what is tapped. */
    var bucketColor = 0x99FFEB3B.toInt()

    /** Gaps up to this big (page units, 1 mm) in the lines round an area do not let the paint out. */
    var bucketGap = 100f

    private var bucketing = false
    private var bucketX = 0f
    private var bucketY = 0f
    private val fillPaint = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }
    private val fillPaths = HashMap<String, Pair<Fill, android.graphics.Path>>()

    private fun bucketGesture(event: MotionEvent): Boolean {
        when (event.actionMasked) {
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                bucketing = false
                if (event.actionMasked != MotionEvent.ACTION_CANCEL) { if (pendingClip != null) placeAt(bucketX, bucketY) else bucketTap(bucketX, bucketY) }
            }
        }
        return true
    }

    /** One thing a tap could colour: how big it is round the tap (the smallest wins), and doing it. */
    private class Pour(val area: Double, val apply: () -> Boolean)

    private fun bucketTap(px: Float, py: Float) {
        val color = bucketColor
        val empty = color ushr 24 == 0
        val options = ArrayList<Pour>()
        model.texts.lastOrNull { it.contains(px, py, layoutOf(it).height.toFloat()) }?.let { t ->
            options.add(Pour(t.width.toDouble() * layoutOf(t).height) { model.setText(t.copy(highlight = color)) })
        }
        for (s in model.shapes) if (s.contains(px, py)) options.add(Pour(shapeArea(s)) { model.setShape(s.copy(fill = color)) })
        model.tables.lastOrNull { it.contains(px, py) }?.let { t ->
            t.cellAt(px, py)?.let { (r, c) -> options.add(Pour(t.colWidths[c].toDouble() * t.rowHeights[r]) { model.setTable(t.withCellFill(r, c, color)) }) }
        }
        // A fill poured before is recoloured rather than covered; counted a little smaller so it wins over the area it fills.
        for (f in model.fills) if (f.contains(px, py)) {
            val area = Math.abs(f.rings.sumOf { RegionFill.areaOf(it) })
            options.add(Pour(area * 0.8) { if (empty) model.delete(setOf(f.id)) else model.setFills(listOf(f.copy(color = color))) })
        }
        if (!empty) {
            val pens = model.items.filter { it.tool == StrokeTool.TOOL_PEN }
            val bounds = if (!geometry.infinite) Box(0.0, 0.0, geometry.pageW.toDouble(), geometry.pageH.toDouble()) else {
                val l = minOf(px.toDouble(), pens.minOfOrNull { i -> i.pts.minOf { it.x }.toDouble() } ?: px.toDouble()) - 1000
                val t = minOf(py.toDouble(), pens.minOfOrNull { i -> i.pts.minOf { it.y }.toDouble() } ?: py.toDouble()) - 1000
                val r = maxOf(px.toDouble(), pens.maxOfOrNull { i -> i.pts.maxOf { it.x }.toDouble() } ?: px.toDouble()) + 1000
                val b = maxOf(py.toDouble(), pens.maxOfOrNull { i -> i.pts.maxOf { it.y }.toDouble() } ?: py.toDouble()) + 1000
                Box(l, t, r, b)
            }
            RegionFill.find(pens.map { i -> RegionFill.Path(i.pts.map { it.x to it.y }, i.width.toFloat()) }, px, py, bounds, bucketGap)?.let { region ->
                options.add(Pour(region.area) { model.addFill(color, region.rings) != null })
            }
        }
        val best = options.minByOrNull { it.area } ?: return
        if (best.apply()) changed(true)
    }

    private fun shapeArea(s: Shape): Double = when (s.kind) {
        ShapeKind.RECT -> s.width.toDouble() * s.height
        ShapeKind.ELLIPSE -> Math.PI / 4 * s.width * s.height
        ShapeKind.POLYGON -> Math.abs(RegionFill.areaOf(s.vertices.map { it.first * s.width to it.second * s.height }))
    }

    /** Draws a fill (page units, the canvas has the page matrix): its rings, even-odd, so holes stay empty. */
    private fun drawFill(canvas: Canvas, f: Fill) {
        val moved = dragMap?.takeIf { f.id in selection }
        val path = fillPaths[f.id]?.takeIf { it.first === f }?.second ?: android.graphics.Path().also { p ->
            p.fillType = android.graphics.Path.FillType.EVEN_ODD
            for (ring in f.rings) {
                ring.forEachIndexed { k, (x, y) -> if (k == 0) p.moveTo(x, y) else p.lineTo(x, y) }
                p.close()
            }
            fillPaths[f.id] = f to p
        }
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        fillPaint.color = f.color
        canvas.drawPath(path, fillPaint)
        canvas.restore()
    }

    // ---- Tables: choose rows and columns, then drag out the grid like a text box. ----

    /** How many rows and columns the next table has (the dialog sets them; 1 to [Table.MAX_LINES]). */
    var tableRows = 3
        set(v) { field = v.coerceIn(1, Table.MAX_LINES) }
    var tableCols = 3
        set(v) { field = v.coerceIn(1, Table.MAX_LINES) }

    private var tabling = false
    private var tableFromX = 0f
    private var tableFromY = 0f
    private var tableToX = 0f
    private var tableToY = 0f
    private val tablePaint = Paint().apply { style = Paint.Style.STROKE; strokeJoin = Paint.Join.MITER; isAntiAlias = true }
    private val tableFill = Paint().apply { style = Paint.Style.FILL }
    private val cellPaint = Paint().apply { style = Paint.Style.FILL; color = 0x331565C0 }

    /** A point kept on a fixed page (on an infinite canvas it is left alone). */
    private fun onPage(x: Float, y: Float): Pair<Float, Float> =
        if (geometry.infinite) x to y else x.coerceIn(0f, geometry.pageW.toFloat()) to y.coerceIn(0f, geometry.pageH.toFloat())

    // ---- Charts: drag out a box with the Chart tool, then type the data in a grid (the activity shows it). ----

    private var charting = false
    private var chartFromX = 0f
    private var chartFromY = 0f
    private var chartToX = 0f
    private var chartToY = 0f
    private var chartPage: PageModel = work // the page the box was dragged on

    /** Asks for the data grid: the chart to edit, and whether it is new (not on the page yet, so Cancel leaves nothing behind). */
    var onChartEdit: ((Chart, Boolean) -> Unit)? = null

    /** Told after every change to the pages, so an open chart window can follow its chart (see [chartNow]). */
    var onModelChanged: (() -> Unit)? = null

    /** The chart with this ID as it is now, on whichever page it is. */
    fun chartNow(id: String): Chart? = notebook.pages.firstNotNullOfOrNull { it.chartOf(id) }

    /** Puts a chart made in the data grid on the page it was dragged on ([isNew]), or replaces the one with its ID. One undo step. */
    fun commitChart(chart: Chart, isNew: Boolean) {
        finishText()
        val made = if (isNew) chartPage.addChart { chart.copy(id = it) } else null
        if (made == null) {
            // A chart that follows a table takes the table's numbers as they are now, not as they were when its window opened.
            val page = notebook.pages.firstOrNull { it.chartOf(chart.id) != null } ?: model
            val src = chart.source
            val table = src?.let { s -> page.tables.firstOrNull { it.id == s.table } }
            page.setChart(if (src != null && table != null) TableChart.fill(chart, table, src) else chart)
        }
        changed(true)
        if (made != null && chartPage === work) selectOnly(made.id) // so it can be moved at once
    }

    /** Throwaway: adds pages with a sample of every chart kind and subtype (six to a page, new pages to the right), to look through. */
    fun addChartSamples() {
        finishText()
        var page = work
        var col = (notebook.pages.maxOf { it.page.col }) + 1
        val row = work.page.row
        for (group in ChartDemo.all().chunked(6)) {
            val p = notebook.addAt(page, col++, row) ?: continue
            for ((k, c) in group.withIndex()) p.addChart { id -> c.copy(id = id, x = 600f + (k % 2) * 10000f, y = 600f + (k / 2) * 9600f, width = 9800f, height = 9000f) }
            page = p
        }
        notebook.go(work)
        rebuildLayout(false)
        changed(true)
    }

    /** Opens the data window for the one selected chart. False if no chart alone is selected. */
    fun editChart(): Boolean {
        val chart = selection.singleOrNull()?.let { model.chartOf(it) } ?: return false
        onChartEdit?.invoke(chart, false)
        return true
    }

    private fun chartGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                chartToX = x; chartToY = y
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                charting = false
                val w = Math.abs(chartToX - chartFromX); val h = Math.abs(chartToY - chartFromY)
                if (event.actionMasked != MotionEvent.ACTION_CANCEL && w >= MIN_CHART_W && h >= MIN_CHART_H) {
                    onChartEdit?.invoke(
                        Chart("", ChartKind.BAR, minOf(chartFromX, chartToX), minOf(chartFromY, chartToY), w, h, "",
                            listOf("A", "B", "C"), listOf(ChartSeries("Series 1", Chart.colourFor(0), listOf(3000L, 5000L, 2000L)))),
                        true,
                    )
                }
                pageLayer.invalidate()
            }
        }
        return true
    }

    /** The box being dragged out for a chart, dashed (red while it is too small). */
    private fun drawChartDragPreview(canvas: Canvas) {
        if (!charting) return
        val g = geometry
        val ok = Math.abs(chartToX - chartFromX) >= MIN_CHART_W && Math.abs(chartToY - chartFromY) >= MIN_CHART_H
        dragPaint.color = if (ok) 0xFF6750A4.toInt() else 0xFFC62828.toInt()
        canvas.drawRect(
            g.toScreenX(minOf(chartFromX, chartToX).toDouble()).toFloat(), g.toScreenY(minOf(chartFromY, chartToY).toDouble()).toFloat(),
            g.toScreenX(maxOf(chartFromX, chartToX).toDouble()).toFloat(), g.toScreenY(maxOf(chartFromY, chartToY).toDouble()).toFloat(), dragPaint,
        )
        dragPaint.color = 0xFF6750A4.toInt()
    }

    /** Draws a chart (in page units; the canvas already has the page matrix): placed and turned here, painted by [ChartDraw]. */
    private fun drawChart(canvas: Canvas, c: Chart, vl: Float, vt: Float, vr: Float, vb: Float) {
        val corners = c.corners()
        if (corners.maxOf { it.first } < vl || corners.minOf { it.first } > vr || corners.maxOf { it.second } < vt || corners.minOf { it.second } > vb) return
        val moved = dragMap?.takeIf { c.id in selection }
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        canvas.translate(c.x, c.y)
        canvas.rotate(Math.toDegrees(c.angle.toDouble()).toFloat())
        // A chart that cannot be drawn must not take the page down with it.
        try { ChartDraw.draw(canvas, c, (1.5 / geometry.scale).toFloat(), inkDark) } catch (e: Exception) { android.util.Log.e("Chart", "cannot draw ${c.kind}", e) } // a hairline: about a pixel and a half on the screen
        canvas.restore()
    }

    private fun tableGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                val (x, y) = onPage(geometry.toPageX(event.getX(i).toDouble()).toFloat(), geometry.toPageY(event.getY(i).toDouble()).toFloat())
                tableToX = x; tableToY = y
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                tabling = false
                if (event.actionMasked != MotionEvent.ACTION_CANCEL) {
                    // Too small a drag for that many cells makes nothing; the preview was red.
                    model.addTable(
                        minOf(tableFromX, tableToX), minOf(tableFromY, tableToY),
                        Math.abs(tableToX - tableFromX), Math.abs(tableToY - tableFromY), tableRows, tableCols, penWidth.toFloat(), penColor,
                    )
                    changed(true)
                }
                pageLayer.invalidate()
            }
        }
        return true
    }

    /** The grid being dragged out: dashed, with its cell lines, red if the cells would be too small. */
    private fun drawTableDragPreview(canvas: Canvas) {
        if (!tabling) return
        val g = geometry
        val l = minOf(tableFromX, tableToX); val r = maxOf(tableFromX, tableToX)
        val t = minOf(tableFromY, tableToY); val b = maxOf(tableFromY, tableToY)
        val ok = Table.fits(r - l, b - t, tableRows, tableCols)
        dragPaint.color = if (ok) 0xFF6750A4.toInt() else 0xFFC62828.toInt()
        val sl = g.toScreenX(l.toDouble()).toFloat(); val sr = g.toScreenX(r.toDouble()).toFloat()
        val st = g.toScreenY(t.toDouble()).toFloat(); val sb = g.toScreenY(b.toDouble()).toFloat()
        canvas.drawRect(sl, st, sr, sb, dragPaint)
        for (c in 1 until tableCols) { val x = sl + (sr - sl) * c / tableCols; canvas.drawLine(x, st, x, sb, dragPaint) }
        for (rw in 1 until tableRows) { val y = st + (sb - st) * rw / tableRows; canvas.drawLine(sl, y, sr, y, dragPaint) }
        dragPaint.color = 0xFF6750A4.toInt()
    }

    /** Draws a table's grid in page units (the canvas already has the page matrix), a line never thinner than a pixel. */
    private fun drawTable(canvas: Canvas, table: Table, vl: Float, vt: Float, vr: Float, vb: Float) {
        val moved = dragMap?.takeIf { table.id in selection }
        if (moved == null && (table.x > vr || table.x + table.width < vl || table.y > vb || table.y + table.height < vt)) return
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        if (table.fill ushr 24 != 0) {
            tableFill.color = table.fill
            canvas.drawRect(table.x, table.y, table.x + table.width, table.y + table.height, tableFill)
        }
        if (table.cellFills.isNotEmpty()) {
            for (r in 0 until table.rows) for (c in 0 until table.cols) {
                val col = table.cellFill(r, c)
                if (col ushr 24 == 0) continue
                tableFill.color = col
                canvas.drawRect(table.lineX(c), table.lineY(r), table.lineX(c + 1), table.lineY(r + 1), tableFill)
            }
        }
        tablePaint.color = TextRender.ink(table.color, inkDark)
        tablePaint.strokeWidth = maxOf(table.lineWidth, (1 / geometry.scale).toFloat())
        canvas.drawRect(table.x, table.y, table.x + table.width, table.y + table.height, tablePaint)
        for (c in 1 until table.cols) canvas.drawLine(table.lineX(c), table.y, table.lineX(c), table.y + table.height, tablePaint)
        for (r in 1 until table.rows) canvas.drawLine(table.x, table.lineY(r), table.x + table.width, table.lineY(r), tablePaint)
        if (table.hasText || table.headerRow) drawTableText(canvas, table)
        canvas.restore()
    }

    private val cellLayouts = HashMap<String, StaticLayout>()
    private val cellTextPaint = android.text.TextPaint(Paint.ANTI_ALIAS_FLAG)

    /**
     * The typed text of a table's cells, each wrapped to its cell, centred up and down and as large as fits (the table's text
     * size, or about half the row, shrunk until the cell holds it); a header row is bold on a faint tint. Drawn in page units.
     */
    private fun drawTableText(canvas: Canvas, table: Table) {
        val ink = TextRender.ink(if (table.textColor ushr 24 == 0) table.color else table.textColor, inkDark)
        if (table.headerRow) {
            tableFill.color = (ink and 0x00FFFFFF) or 0x1F000000
            canvas.drawRect(table.x, table.y, table.x + table.width, table.lineY(1), tableFill)
        }
        for (r in 0 until table.rows) for (c in 0 until table.cols) {
            val text = table.cellTextAt(r, c)
            if (text.isEmpty()) continue
            val cw = table.colWidths[c]; val ch = table.rowHeights[r]
            val pad = minOf(cw, ch) * 0.08f
            val layout = cellLayout(text, cw - 2 * pad, ch - 2 * pad, if (table.fontSize > 0f) table.fontSize else minOf(ch * 0.5f, 900f), table.headerRow && r == 0, table.alignOf(c), ink)
            canvas.save()
            canvas.clipRect(table.lineX(c), table.lineY(r), table.lineX(c + 1), table.lineY(r + 1))
            canvas.translate(table.lineX(c) + pad, table.lineY(r) + pad + (ch - 2 * pad - layout.height).coerceAtLeast(0f) / 2)
            layout.draw(canvas)
            canvas.restore()
        }
    }

    /** The cell's text laid out in [w] by [h], at [size] or the largest smaller size (down to a tenth) that fits. */
    private fun cellLayout(text: String, w: Float, h: Float, size: Float, bold: Boolean, align: Int, color: Int): StaticLayout {
        val key = "$w|$h|$size|$bold|$align|$color|$text"
        cellLayouts[key]?.let { return it }
        if (cellLayouts.size > 600) cellLayouts.clear()
        var s = size
        var layout: StaticLayout
        while (true) {
            cellTextPaint.textSize = s; cellTextPaint.color = color; cellTextPaint.isFakeBoldText = bold
            layout = StaticLayout.Builder.obtain(text, 0, text.length, cellTextPaint, maxOf(1, w.toInt()))
                .setAlignment(when (align) { 1 -> android.text.Layout.Alignment.ALIGN_CENTER; 2 -> android.text.Layout.Alignment.ALIGN_OPPOSITE; else -> android.text.Layout.Alignment.ALIGN_NORMAL }).build()
            if (layout.height <= h || s <= size * 0.1f) break
            s *= 0.9f
        }
        return layout.also { cellLayouts[key] = it }
    }

    // ---- Typed text in a table's cells: a window with the whole table as a grid (see TableDialog); the text tool opens it on a tap. ----

    /** Asks for the table's data window. */
    var onTableEdit: ((Table) -> Unit)? = null

    /** Opens the data window for the table selected on its own. False if there is none. */
    fun editTableData(): Boolean {
        val t = lineTable() ?: selection.singleOrNull()?.let { model.tableOf(it) } ?: return false
        onTableEdit?.invoke(t)
        return true
    }

    /** Replaces the typed text, header row and alignments of table [id] on the working page: one undo step, and the charts that follow it change in it. */
    fun commitTableData(id: String, grid: List<List<String>>, header: Boolean, align: List<Int>) {
        finishText()
        val t = model.tableOf(id) ?: return
        if (model.setTable(t.withData(grid, header, align))) changed(true)
    }

    /** A new chart (not on the page yet: give it to the data window, then [commitChart]) that follows a block of table [id]'s cells, below the table. Null if the block is under 2 by 2. */
    fun chartFromTable(id: String, row: Int, col: Int, rows: Int, cols: Int, seriesInRows: Boolean): Chart? {
        val t = model.tableOf(id) ?: return null
        val w = maxOf(t.width, 6000f).let { if (geometry.infinite) it else it.coerceAtMost(maxOf(3000f, geometry.pageW - t.x - 200f)) }
        val base = Chart("", ChartKind.BAR, t.x, t.y + t.height + 800f, w, w * 0.62f)
        val chart = TableChart.fill(base, t, ChartSource(id, row, col, rows, cols, seriesInRows))
        if (chart.source == null) return null
        chartPage = work
        return chart
    }

    // ---- Text boxes: tap the page with the text tool to make a box or edit one. An EditText sits over the box
    // while it is edited, so the keyboard, selection and spell-check are the system's. ----

    /** What the next new box gets, and what the picker changes. Zero alpha: ordinary ink, no highlight. */
    var textColor = 0
        private set
    var textHighlight = 0
        private set

    private var textTapping = false
    private var editor: EditText? = null
    private var editBox: TextBox? = null // the box as edited; its ID is empty until it is added
    private var editScale = 1.0 // the page's scale when the editor was made; it is zoomed by the ratio since
    private val layouts = HashMap<String, Pair<TextBox, StaticLayout>>()

    val editingText get() = editor != null

    private fun layoutOf(box: TextBox): StaticLayout {
        val c = layouts[box.id]
        if (c != null && c.first === box) return c.second
        return TextRender.layout(box, dark = inkDark).also { layouts[box.id] = box to it }
    }

    // A pen gesture with the text tool: a tap on a box edits it, a drag over empty page draws the new box's
    // width (and where it starts), a tap on empty page does nothing, and anything while editing only finishes.
    private var textHit: TextBox? = null // the box the pen went down on, if any
    private var shapeHit: Shape? = null // or the shape, if no box
    private var tableHit: Table? = null // or the table, if neither
    private var textDragging = false // going to make a new box
    private var textFromX = 0f
    private var textFromY = 0f
    private var textToX = 0f
    private var textToY = 0f

    private fun textDown(px: Float, py: Float) {
        textHit = null
        textDragging = false
        if (editor != null) { finishText(); return } // tapping away finishes; it does not also start another
        textHit = model.texts.lastOrNull { it.contains(px, py, layoutOf(it).height.toFloat()) }
        if (textHit != null) return
        shapeHit = model.order.asReversed().firstNotNullOfOrNull { model.shapeOf(it)?.takeIf { s -> s.contains(px, py) } }
        if (shapeHit != null) return // a tap in a shape types in it
        tableHit = model.tables.lastOrNull { it.contains(px, py) }
        if (tableHit != null) return // a tap in a table opens its data window
        textDragging = true
        textFromX = px; textFromY = py; textToX = px; textToY = py
    }

    private fun textGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0 && textDragging) {
                textToX = geometry.toPageX(event.getX(i).toDouble()).toFloat()
                textToY = geometry.toPageY(event.getY(i).toDouble()).toFloat()
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                textTapping = false
                val cancelled = event.actionMasked == MotionEvent.ACTION_CANCEL
                val hit = textHit
                textHit = null
                val shape = shapeHit
                shapeHit = null
                val table = tableHit
                tableHit = null
                if (!cancelled && hit != null) startEdit(hit, false)
                else if (!cancelled && shape != null) startShapeEdit(shape)
                else if (!cancelled && table != null) onTableEdit?.invoke(table)
                if (textDragging) {
                    textDragging = false
                    pageLayer.invalidate()
                    if (!cancelled) newTextBox()
                }
            }
        }
        return true
    }

    /** The dragged rectangle becomes a box: its left edge, top and width; the height follows the text. */
    private fun newTextBox() {
        var left = minOf(textFromX, textToX)
        var right = maxOf(textFromX, textToX)
        if (!geometry.infinite) { left = left.coerceIn(0f, geometry.pageW.toFloat()); right = right.coerceIn(0f, geometry.pageW.toFloat()) }
        if (right - left < TEXT_MIN_WIDTH) return // a tap or a sliver: not a box
        startEdit(TextBox("", left, minOf(textFromY, textToY), right - left, TEXT_SIZE, "", textColor, textHighlight), true)
    }

    private val dragDash = android.graphics.DashPathEffect(floatArrayOf(10f, 8f), 0f)
    private val dragPaint = Paint().apply {
        style = Paint.Style.STROKE; strokeWidth = 2f; color = 0xFF6750A4.toInt(); isAntiAlias = true
        pathEffect = dragDash
    }

    private fun drawTextDragPreview(canvas: Canvas) {
        if (!textDragging) return
        val g = geometry
        canvas.drawRect(
            g.toScreenX(minOf(textFromX, textToX).toDouble()).toFloat(), g.toScreenY(minOf(textFromY, textToY).toDouble()).toFloat(),
            g.toScreenX(maxOf(textFromX, textToX).toDouble()).toFloat(), g.toScreenY(maxOf(textFromY, textToY).toDouble()).toFloat(), dragPaint,
        )
    }

    private fun startEdit(box: TextBox, isNew: Boolean, fixedHeight: Float? = null) {
        val s = geometry.scale
        editScale = s
        editBox = box
        editIsNew = isNew
        val ed = EditText(context).apply {
            setText(box.text)
            setSelection(box.text.length)
            setPadding(0, 0, 0, 0)
            includeFontPadding = false
            typeface = Typeface.SANS_SERIF
            TextRender.smooth(paint)
            setTextSize(TypedValue.COMPLEX_UNIT_PX, (box.fontSize * s).toFloat())
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_MULTI_LINE or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
            gravity = if (fixedHeight != null) Gravity.CENTER else Gravity.TOP or Gravity.START // a shape's text is centred
            pivotX = 0f
            pivotY = 0f
            layoutParams = LayoutParams((box.width * s).toInt().coerceAtLeast(1), if (fixedHeight != null) (fixedHeight * s).toInt().coerceAtLeast(1) else LayoutParams.WRAP_CONTENT)
        }
        editor = ed
        styleEditor()
        addView(ed)
        ed.requestFocus()
        ed.post { (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).showSoftInput(ed, 0) }
        pageLayer.invalidate()
    }

    private var editIsNew = false

    private fun styleEditor() {
        val ed = editor ?: return
        val box = editBox ?: return
        ed.setTextColor(TextRender.ink(box.color, inkDark))
        ed.setBackgroundColor(if (TextRender.hasHighlight(box.highlight)) box.highlight else Color.TRANSPARENT)
    }

    /** Puts the editor over the box, following pan and zoom without laying it out again. */
    private fun positionEditor() {
        val ed = editor ?: return
        val box = editBox ?: return
        val g = geometry
        ed.translationX = g.toScreenX(box.x.toDouble()).toFloat()
        ed.translationY = g.toScreenY(box.y.toDouble()).toFloat()
        ed.scaleX = (g.scale / editScale).toFloat()
        ed.scaleY = ed.scaleX
        ed.rotation = Math.toDegrees(box.angle.toDouble()).toFloat() // about the top left, the pivot
    }

    /** Sets the colours for new boxes and for the box being edited (they are saved with the text). */
    fun setTextStyle(color: Int, highlight: Int) {
        textColor = color
        textHighlight = highlight
        editBox = editBox?.copy(color = color, highlight = highlight)
        styleEditor()
        // Not editing: the boxes the lasso holds take the colours, all in one undo step.
        if (editor == null && model.setTexts(model.texts.filter { it.id in selection }.map { it.copy(color = color, highlight = highlight) })) changed(true)
        if (editor == null && model.setShapes(model.shapes.filter { it.id in selection }.map { it.copy(textColor = color) })) changed(true) // and the text in selected shapes
    }

    /** Ends editing: the box is added or changed (one undo step), or removed if its text is empty. */
    fun finishText() {
        val ed = editor ?: return
        val box = editBox ?: return
        val text = ed.text.toString()
        editor = null
        editBox = null
        (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).hideSoftInputFromWindow(ed.windowToken, 0)
        removeView(ed)
        val shape = editShape
        editShape = null
        if (shape != null) { // typing in a shape: blank clears its text
            model.shapeOf(shape.id)?.let { if (it.text != text || it.textColor != box.color) model.setShape(it.copy(text = text, textColor = box.color)) }
            changed(true)
            pageLayer.invalidate()
            return
        }
        val now = box.copy(text = text)
        when {
            text.isBlank() -> if (!editIsNew) model.delete(setOf(box.id))
            editIsNew -> model.addText(box.x, box.y, box.width, box.fontSize, text, box.color, box.highlight)
            else -> model.texts.firstOrNull { it.id == box.id }?.let {
                if (it.text != text || it.color != box.color || it.highlight != box.highlight) model.setText(now)
            }
        }
        changed(true)
        pageLayer.invalidate()
    }

    // ---- Lasso: draw a loop round strokes, then drag inside the box to move or a corner to resize. ----

    private val selection = HashSet<String>()
    private var lassoing = false
    private enum class Drag { LOOP, MOVE, RESIZE, ROTATE, LINE, CONN_FROM, CONN_TO, CONN_BEND, CONN_VIA, ADD, SHAPE_VERTEX, SHAPE_CORNER, CROP, CHART_SIZE }
    private var drag = Drag.LOOP
    private val loop = ArrayList<Float>() // page units: x0, y0, x1, y1, ...
    private var dragStartX = 0.0
    private var dragStartY = 0.0
    private var dragCorner = 0
    // Stretching a chart on its own by a corner: its width and height change apart and its text keeps its size (see Chart.stretched).
    private var chartBase: Chart? = null // as it was when the drag began
    private var chartPreview: Chart? = null // as it would be now
    private var chartCorner = 0 // the chart's own corner being dragged (0 top left, 1 top right, 2 bottom left, 3 bottom right)
    private var dragBox: Quad? = null // the selection's frame when the drag began
    private var dragMap: Affine? = null // the move or resize so far; the strokes are only changed when the pen lifts
    private var lineBase: Table? = null // the table whose line is being dragged, as it was when the drag began
    private var linePreview: Table? = null // and as it would be now (it is only saved when the pen lifts)
    private var lineVertical = false
    private var lineIndex = 0
    private val dashEffect = android.graphics.DashPathEffect(floatArrayOf(14f, 10f), 0f)
    private val dashed = Paint().apply {
        style = Paint.Style.STROKE; strokeWidth = 2f; color = 0xFF1565C0.toInt()
        pathEffect = dashEffect
    }

    /** Draw the selection's outline, the lasso loop and the text box being dragged out as solid lines, not dashed. */
    var solidOutline = false
        set(v) {
            field = v
            dashed.pathEffect = if (v) null else dashEffect
            dragPaint.pathEffect = if (v) null else dragDash
            pageLayer.invalidate()
        }
    private val handle = Paint().apply { color = 0xFF1565C0.toInt() }
    private val geoHandle = Paint().apply { color = 0xFFEF6C00.toInt(); isAntiAlias = true } // geometry handles are orange, frame handles blue

    /** What is selected, for the bar that floats under it: where it is on the screen, and what kinds it holds. Null when nothing is selected or it is being dragged. */
    data class SelectionInfo(
        val rect: RectF, val table: Boolean, val chart: Boolean, val picture: Boolean, val cropped: Boolean,
        val text: Boolean, val shape: Boolean, val connector: Boolean,
        val route: Route? = null, val fromHead: Arrowhead? = null, val toHead: Arrowhead? = null, val hasVia: Boolean = false, // set when one connector is selected alone
        val cell: Boolean = false, // a table cell is chosen (rows and columns can be deleted)
        val highlight: Boolean = false, // text highlights are selected (their colour can be changed)
        val onlyHighlights: Boolean = false, // and nothing else is: no clip or layers for those
    )

    fun selectionInfo(): SelectionInfo? {
        if (tool != Tool.LASSO || selection.isEmpty() || dragMap != null || drag != Drag.LOOP && lassoRun) return null
        val q = selectionQuad() ?: return null
        val g = geometry
        val xs = (0..3).map { g.toScreenX(q.corner(it).first.toDouble()).toFloat() }
        val ys = (0..3).map { g.toScreenY(q.corner(it).second.toDouble()).toFloat() }
        val pic = selection.singleOrNull()?.let { model.pictureOf(it) }
        val alone = connectorAlone()
        return SelectionInfo(
            RectF(xs.min(), ys.min(), xs.max(), ys.max()),
            table = lineTable() != null || selection.singleOrNull()?.let { model.tableOf(it) } != null,
            chart = selection.singleOrNull()?.let { model.chartOf(it) } != null,
            picture = pic != null, cropped = pic?.isCropped == true,
            text = model.texts.any { it.id in selection }, shape = model.shapes.any { it.id in selection }, connector = model.connectors.any { it.id in selection },
            route = alone?.route, fromHead = alone?.fromHead, toHead = alone?.toHead, hasVia = alone?.via?.isNotEmpty() == true,
            cell = lineTable() != null && cellSel != null,
            highlight = model.highlights.any { it.id in selection }, onlyHighlights = onlyHighlights(),
        )
    }

    /** Whether scribbling back and forth over ink erases the strokes underneath. */
    var scribbleErase = true
    private val FINGER_TWO_MS = 250L // a second finger this soon after the first makes the two a pan or pinch, not a line

    /** Called when the user double-taps the page with one finger (page x, page y). */
    var onDoubleTap: ((Float, Float) -> Unit)? = null
    private var lastTapAt = 0L
    private var lastTapX = 0f
    private var lastTapY = 0f

    /** Detects a tight back-and-forth scribble and erases overlapping strokes on [page] instead of keeping it. */
    private fun eraseByScribble(page: PageModel, pts: List<Pt>): Boolean {
        if (pts.size < 10) return false
        var minX = Float.POSITIVE_INFINITY; var maxX = Float.NEGATIVE_INFINITY
        var minY = Float.POSITIVE_INFINITY; var maxY = Float.NEGATIVE_INFINITY
        var totalLen = 0.0
        var prevDx = 0.0; var prevDy = 0.0; var hasDir = false
        var reversals = 0
        var accX = pts[0].x.toDouble(); var accY = pts[0].y.toDouble()
        for (p in pts) {
            if (p.x < minX) minX = p.x; if (p.x > maxX) maxX = p.x
            if (p.y < minY) minY = p.y; if (p.y > maxY) maxY = p.y
            val dx = p.x - accX; val dy = p.y - accY
            val seg = kotlin.math.hypot(dx, dy)
            if (seg >= 30.0) {
                totalLen += seg
                val ux = dx / seg; val uy = dy / seg
                if (hasDir && (ux * prevDx + uy * prevDy) < -0.42) reversals++ // > ~115 deg reversal
                prevDx = ux; prevDy = uy; hasDir = true
                accX = p.x.toDouble(); accY = p.y.toDouble()
            }
        }
        val diag = kotlin.math.hypot((maxX - minX).toDouble(), (maxY - minY).toDouble())
        if (diag < 120.0 || reversals < 4 || totalLen < diag * 2.5) return false
        val hit = page.items.filter { item ->
            val h = item.width / 2f
            val l = item.pts.minOf { it.x } - h; val r = item.pts.maxOf { it.x } + h
            val t = item.pts.minOf { it.y } - h; val b = item.pts.maxOf { it.y } + h
            l <= maxX && r >= minX && t <= maxY && b >= minY
        }.map { it.id }.toSet()
        if (hit.isEmpty()) return false
        if (page.delete(hit)) {
            if (page === model) selection.removeAll(hit)
            changed(true)
            return true
        }
        return false
    }

    /** Copies the current selection to the app-wide clipboard; false if nothing is selected. */
    fun copySelection(): Boolean {
        val c = Clip.of("", model, selection, ::boxOf) ?: return false
        c.pictures.forEach { p -> notebook.pictureFiles.get(p.sha)?.let { shelf.pictures.put(it) } }
        copiedClip = c
        return true
    }

    /** Cuts the current selection to the app-wide clipboard. */
    fun cutSelection(): Boolean {
        if (!copySelection()) return false
        deleteSelection()
        return true
    }

    /** Duplicates the current selection slightly offset on the current page and selects the copy. */
    fun duplicateSelection(): Boolean {
        val c = Clip.of("", model, selection, ::boxOf) ?: return false
        val boxes = selection.mapNotNull(::boxOf)
        if (boxes.isEmpty()) return false
        val x0 = boxes.minOf { it.l }.toFloat() + 280f
        val y0 = boxes.minOf { it.t }.toFloat() + 280f
        val g = geometry
        val x = if (g.infinite) x0 else x0.coerceIn(0f, maxOf(0f, g.pageW - c.width))
        val y = if (g.infinite) y0 else y0.coerceIn(0f, maxOf(0f, g.pageH - c.height))
        val ids = model.paste(c, x, y)
        if (ids.isEmpty()) return false
        selection.clear()
        selection.addAll(ids)
        changed(true)
        return true
    }

    /** Pastes the app-wide clipboard clip at ([px], [py]) or the viewport center, selected for moving. */
    fun pasteClipboard(px: Float? = null, py: Float? = null): Boolean {
        val clip = copiedClip ?: return false
        tool = Tool.LASSO
        val g = geometry
        val cx = px ?: g.toPageX(width / 2.0).toFloat()
        val cy = py ?: g.toPageY(height / 2.0).toFloat()
        var x = cx - clip.width / 2
        var y = cy - clip.height / 2
        if (!g.infinite) {
            x = x.coerceIn(0f, maxOf(0f, g.pageW - clip.width))
            y = y.coerceIn(0f, maxOf(0f, g.pageH - clip.height))
        }
        clip.pictures.forEach { p -> if (notebook.pictureFiles.get(p.sha) == null) shelf.pictures.get(p.sha)?.let { notebook.pictureFiles.put(it) } }
        val ids = model.paste(clip, x, y)
        if (ids.isEmpty()) return false
        selection.clear()
        selection.addAll(ids)
        changed(true)
        return true
    }

    fun deleteSelection() {
        if (model.delete(selection)) {
            selection.clear()
            changed(true)
        }
    }

    /** The clips saved so far. The screen gives every canvas the same shelf, so a clip made in one file can be put down in another. */
    var shelf = ClipShelf()

    /** Saves the selection as a clip; false if nothing is selected. */
    fun saveSelection(): Clip? {
        val c = Clip.of("", model, selection, ::boxOf) ?: return null
        c.pictures.forEach { p -> notebook.pictureFiles.get(p.sha)?.let { shelf.pictures.put(it) } } // the pictures' files go with the clip
        return shelf.add(c)
    }

    /** The clip waiting for a tap to say where it goes (see [placeClip]); [onPlacing] tells the screen. */
    var pendingClip: Clip? = null
        private set
    var onPlacing: ((Clip?) -> Unit)? = null

    /** Gets ready to put [clip] down: the next pen tap, on any page, is where its middle goes. */
    fun placeClip(clip: Clip?) {
        tool = Tool.LASSO // a selection only lives while the lasso is the tool; this also cancels an earlier wait
        pendingClip = clip
        onPlacing?.invoke(clip)
    }

    /** Puts the waiting clip on the working page with its middle at the tapped point (kept on the sheet), selected so it can be moved at once. One undo step. */
    private fun placeAt(px: Float, py: Float) {
        val clip = pendingClip ?: return
        placeClip(null)
        val g = geometry
        var x = px - clip.width / 2
        var y = py - clip.height / 2
        if (!g.infinite) {
            x = x.coerceIn(0f, maxOf(0f, g.pageW - clip.width))
            y = y.coerceIn(0f, maxOf(0f, g.pageH - clip.height))
        }
        clip.pictures.forEach { p -> if (notebook.pictureFiles.get(p.sha) == null) shelf.pictures.get(p.sha)?.let { notebook.pictureFiles.put(it) } }
        val ids = model.paste(clip, x, y)
        selection.addAll(ids)
        changed(ids.isNotEmpty())
    }

    /** Moves the selected things in the layers (front, back, or one step). */
    fun arrange(how: Arrange) {
        if (model.arrange(selection, how, ::boxOf)) changed(true)
    }

    /** The box round a stroke, text box or table on the page, for telling what overlaps. */
    private fun boxOf(id: String): Box? {
        model.itemOf(id)?.let { i ->
            val h = i.width / 2.0
            return Box(i.pts.minOf { it.x } - h, i.pts.minOf { it.y } - h, i.pts.maxOf { it.x } + h, i.pts.maxOf { it.y } + h)
        }
        model.textOf(id)?.let { return textRect(it) }
        model.tableOf(id)?.let { return Box(it.x.toDouble(), it.y.toDouble(), (it.x + it.width).toDouble(), (it.y + it.height).toDouble()) }
        model.shapeOf(id)?.let { return shapeRect(it) }
        model.pictureOf(id)?.let { p -> val c = p.corners(); return Box(c.minOf { it.first }.toDouble(), c.minOf { it.second }.toDouble(), c.maxOf { it.first }.toDouble(), c.maxOf { it.second }.toDouble()) }
        model.chartOf(id)?.let { p -> val c = p.corners(); return Box(c.minOf { it.first }.toDouble(), c.minOf { it.second }.toDouble(), c.maxOf { it.first }.toDouble(), c.maxOf { it.second }.toDouble()) }
        model.fillOf(id)?.let { return it.box() }
        model.connectorOf(id)?.let { c ->
            val p = c.path(model::shapeOf)
            return Box(p.minOf { it.first }.toDouble(), p.minOf { it.second }.toDouble(), p.maxOf { it.first }.toDouble(), p.maxOf { it.second }.toDouble())
        }
        return null
    }

    /** The box round a text box on the page (round its corners, so a turned one is boxed loosely). */
    private fun textRect(b: TextBox): Box {
        val c = b.corners(layoutOf(b).height.toFloat())
        return Box(c.minOf { it.first }.toDouble(), c.minOf { it.second }.toDouble(), c.maxOf { it.first }.toDouble(), c.maxOf { it.second }.toDouble())
    }

    /**
     * The frame round the selection, with the move, resize or turn being dragged applied. Only text boxes that
     * share an angle get a turned frame (it hugs them); strokes, or a mix, get a level one.
     */
    private fun selectionQuad(): Quad? {
        val strokes = model.items.filter { it.id in selection }
        val boxes = model.texts.filter { it.id in selection }
        val tables = model.tables.filter { it.id in selection }.map { linePreview?.takeIf { p -> p.id == it.id } ?: it }
        val shapes = model.shapes.filter { it.id in selection }
        val fills = model.fills.filter { it.id in selection }
        val marks = model.highlights.filter { it.id in selection }.flatMap { h -> h.rects.map { Box(it.l.toDouble(), it.t.toDouble(), it.r.toDouble(), it.b.toDouble()) } }
        val conns = model.connectors.filter { it.id in selection }
        val pics = model.pictures.filter { it.id in selection }
        val charts = model.charts.filter { it.id in selection }.map { chartPreview?.takeIf { p -> p.id == it.id } ?: it }
        val angles = boxes.map { it.angle } + shapes.map { it.angle } + pics.map { it.angle } + charts.map { it.angle }
        val base = if (strokes.isEmpty() && tables.isEmpty() && fills.isEmpty() && conns.isEmpty() && angles.isNotEmpty() && angles.all { LassoGeometry.sameTurn(it, angles[0]) }) {
            LassoGeometry.orientedQuad(boxes.flatMap { it.corners(layoutOf(it).height.toFloat()) } + shapes.flatMap { it.corners() } + pics.flatMap { it.corners() } + charts.flatMap { it.corners() }, angles[0])
        } else {
            Quad.of(LassoGeometry.bounds(strokes, boxes.map(::textRect) + shapes.map(::shapeRect) + pics.mapNotNull { boxOf(it.id) } + charts.mapNotNull { boxOf(it.id) } + fills.mapNotNull { it.box() } + (if (onlyHighlights()) marks else emptyList()) + conns.mapNotNull { boxOf(it.id) } + tables.map { Box(it.x.toDouble(), it.y.toDouble(), (it.x + it.width).toDouble(), (it.y + it.height).toDouble()) }) ?: return null)
        }
        return dragMap?.let { base.map(it) } ?: base
    }

    private fun drawLassoOverlay(canvas: Canvas) {
        val g = geometry
        if (loop.size >= 4) {
            val path = android.graphics.Path()
            for (k in 0 until loop.size / 2) {
                val x = g.toScreenX(loop[2 * k].toDouble()).toFloat()
                val y = g.toScreenY(loop[2 * k + 1].toDouble()).toFloat()
                if (k == 0) path.moveTo(x, y) else path.lineTo(x, y)
            }
            canvas.drawPath(path, dashed)
        }
        connectorAlone()?.let { c ->
            val e = c.ends(::shapeNow)
            val path = c.path(::shapeNow)
            fun sx(p: Pair<Float, Float>) = g.toScreenX(p.first.toDouble()).toFloat()
            fun sy(p: Pair<Float, Float>) = g.toScreenY(p.second.toDouble()).toFloat()
            for (p in listOf(e.a, e.b)) canvas.drawCircle(sx(p), sy(p), 12f, handle) // ends: drag to move or re-attach
            // Bend points (or, with none, the middle) are squares: drag to bend.
            for (m in if (c.via.isEmpty()) listOf(Routes.middle(path)) else c.via) canvas.drawRect(sx(m) - 10f, sy(m) - 10f, sx(m) + 10f, sy(m) + 10f, handle)
            return
        }
        if (cropTarget() != null) { drawCropOverlay(canvas); return }
        val q = selectionQuad() ?: return
        val outline = android.graphics.Path()
        for ((k, c) in listOf(0, 1, 3, 2).withIndex()) {
            val (hx, hy) = q.corner(c)
            val x = g.toScreenX(hx).toFloat()
            val y = g.toScreenY(hy).toFloat()
            if (k == 0) outline.moveTo(x, y) else outline.lineTo(x, y)
        }
        outline.close()
        canvas.drawPath(outline, dashed)
        if (drag == Drag.ROTATE && dragMap != null) return // only the turned outline while turning
        if (onlyHighlights()) return // a highlight stays with its words: no handles to move, resize or turn it
        if (canRotate()) { // a table has no angle, so no turning while one is selected
            val (rx, ry) = q.handle(ROTATE_STEM_PX / g.scale)
            val (tx, ty) = q.topMiddle
            canvas.drawLine(g.toScreenX(tx).toFloat(), g.toScreenY(ty).toFloat(), g.toScreenX(rx).toFloat(), g.toScreenY(ry).toFloat(), dashed)
            canvas.drawCircle(g.toScreenX(rx).toFloat(), g.toScreenY(ry).toFloat(), 12f, handle)
        }
        for (c in 0..3) {
            val (hx, hy) = q.corner(c)
            canvas.drawCircle(g.toScreenX(hx).toFloat(), g.toScreenY(hy).toFloat(), 9f, handle)
        }
        // A shape on its own: diamonds on a polygon's corners, a ring for a rectangle's corner radius.
        shapeAlone()?.takeIf { dragMap == null }?.let { s ->
            for ((d, _, p) in geometryHandles(s)) {
                val x = g.toScreenX(p.first.toDouble()).toFloat(); val y = g.toScreenY(p.second.toDouble()).toFloat()
                if (d == Drag.SHAPE_CORNER) canvas.drawCircle(x, y, 11f, geoHandle)
                else canvas.save().also { canvas.rotate(45f, x, y); canvas.drawRect(x - 8f, y - 8f, x + 8f, y + 8f, geoHandle); canvas.restore() }
            }
        }
        // The cell that was tapped (for the row and column buttons).
        val tbl = lineTable()
        val cell = cellSel
        // While the whole table is being moved or resized, what is drawn for it follows the drag, like the frame does.
        fun sx(x: Float, y: Float) = g.toScreenX((dragMap?.x(x, y) ?: x).toDouble()).toFloat()
        fun sy(x: Float, y: Float) = g.toScreenY((dragMap?.y(x, y) ?: y).toDouble()).toFloat()
        if (tbl != null && cell != null && cell.first < tbl.rows && cell.second < tbl.cols) {
            val l = tbl.lineX(cell.second); val t = tbl.lineY(cell.first)
            val r = tbl.lineX(cell.second + 1); val b = tbl.lineY(cell.first + 1)
            canvas.drawRect(sx(l, t), sy(l, t), sx(r, b), sy(r, b), cellPaint)
        }
        // A table on its own also has a square handle on each of its lines.
        lineTable()?.let { t -> t.lineHandles(anchor = lineBase ?: t) }?.forEach {
            val x = sx(it.x, it.y)
            val y = sy(it.x, it.y)
            canvas.drawRect(x - 9f, y - 9f, x + 9f, y + 9f, handle)
        }
    }

    /** Did the loop that was just drawn stay within a few pixels (a tap)? */
    private fun loopIsTap(): Boolean {
        if (loop.size < 2) return false
        var l = Float.MAX_VALUE; var t = Float.MAX_VALUE; var r = -Float.MAX_VALUE; var b = -Float.MAX_VALUE
        for (k in 0 until loop.size / 2) { l = minOf(l, loop[2 * k]); r = maxOf(r, loop[2 * k]); t = minOf(t, loop[2 * k + 1]); b = maxOf(b, loop[2 * k + 1]) }
        return maxOf(r - l, b - t) * geometry.scale < TAP_PX
    }

    /** The cell last tapped on a table that is selected on its own: (row, column). */
    private var cellSel: Pair<Int, Int>? = null

    /** Adds a row above or below the tapped cell (the top or the bottom of the table if none is tapped). */
    fun insertRow(below: Boolean) {
        val t = lineTable() ?: return
        val r = cellSel?.first
        val at = if (r == null) (if (below) t.rows else 0) else if (below) r + 1 else r
        if (model.insertLine(t.id, false, at, growBack = !below)) { cellSel = at to (cellSel?.second ?: 0); changed(true) }
    }

    /** Adds a column left or right of the tapped cell (the left or right of the table if none is tapped). */
    fun insertColumn(right: Boolean) {
        val t = lineTable() ?: return
        val c = cellSel?.second
        val at = if (c == null) (if (right) t.cols else 0) else if (right) c + 1 else c
        if (model.insertLine(t.id, true, at, growBack = !right)) { cellSel = (cellSel?.first ?: 0) to at; changed(true) }
    }

    /** Deletes the tapped cell's row, with what is written in it. */
    fun deleteRow() {
        val t = lineTable() ?: return
        val (r, c) = cellSel ?: return
        if (model.deleteLine(t.id, false, r)) { cellSel = minOf(r, t.rows - 2) to c; changed(true) }
    }

    /** Deletes the tapped cell's column, with what is written in it. */
    fun deleteColumn() {
        val t = lineTable() ?: return
        val (r, c) = cellSel ?: return
        if (model.deleteLine(t.id, true, c)) { cellSel = r to minOf(c, t.cols - 2); changed(true) }
    }

    /** Colours or thickness for the selected tables (null leaves one as it is): one undo step. */
    fun setTableStyle(color: Int?, fill: Int?, lineWidth: Float?) {
        val picked = model.tables.filter { it.id in selection }
        if (picked.isEmpty()) return
        if (model.setTables(picked.map { it.copy(color = color ?: it.color, fill = fill ?: it.fill, lineWidth = lineWidth ?: it.lineWidth) })) changed(true)
    }

    /** A turn needs strokes and text boxes only. */
    private fun canRotate() = model.tables.none { it.id in selection }

    /** The table that is selected on its own (as it would be now), whose lines can be dragged; null otherwise. */
    private fun lineTable(): Table? {
        if (model.items.any { it.id in selection } || model.texts.any { it.id in selection } || model.shapes.any { it.id in selection } || model.fills.any { it.id in selection } || model.pictures.any { it.id in selection } || model.charts.any { it.id in selection } || model.connectors.any { it.id in selection }) return null
        val t = model.tables.filter { it.id in selection }.singleOrNull() ?: return null
        return linePreview?.takeIf { it.id == t.id } ?: t
    }

    /** True if what the lasso holds is text highlights and nothing else. */
    private fun onlyHighlights() = selection.isNotEmpty() && model.highlights.any { it.id in selection } && selection.all { id -> model.highlights.any { it.id == id } }

    /** The colour of the selected text highlights (the first one's), or 0 if there are none. */
    fun selectedHighlightColor(): Int = model.highlights.firstOrNull { it.id in selection }?.color ?: 0

    /** Gives the selected text highlights [color] (one undo step). */
    fun recolorSelectedHighlights(color: Int) { if (model.recolorHighlights(selection, color)) changed(true) }

    private fun startLasso(event: MotionEvent, i: Int) {
        val g = geometry
        val sx = event.getX(i)
        val sy = event.getY(i)
        val px = g.toPageX(sx.toDouble())
        val py = g.toPageY(sy.toDouble())
        val box = if (onlyHighlights()) null else selectionQuad() // a highlight stays with its words: nothing to move, resize or turn
        dragMap = null
        linePreview = null
        connPreview = null
        connBase = null
        shapePreview = null
        shapeBase = null
        cropPreview = null
        cropBase = null
        chartPreview = null
        chartBase = null
        guides = emptyList()
        val conn = connectorAlone()
        if (conn == null) addingBend = false
        if (conn != null && addingBend) { drag = Drag.ADD; dragStartX = px; dragStartY = py; return } // the tap says where
        if (conn != null) { // a connector on its own: handles on its ends and middle, or drag the line itself
            val e = conn.ends(model::shapeOf)
            val path = conn.path(model::shapeOf)
            // The ends, then each bend point; a connector with none has one handle in the middle to bend it.
            val handles = listOf(Triple(Drag.CONN_FROM, e.a, 0), Triple(Drag.CONN_TO, e.b, 0)) +
                (if (conn.via.isEmpty()) listOf(Triple(Drag.CONN_BEND, Routes.middle(path), 0)) else conn.via.mapIndexed { k, p -> Triple(Drag.CONN_VIA, p, k) })
            val hit = handles.map { (d, p, k) -> listOf<Any>(d, k, kotlin.math.hypot(g.toScreenX(p.first.toDouble()) - sx, g.toScreenY(p.second.toDouble()) - sy)) }
                .filter { (it[2] as Double) < HANDLE_PX }.minByOrNull { it[2] as Double }
            if (hit != null) {
                drag = hit[0] as Drag; connViaIndex = hit[1] as Int; connBase = conn; connPreview = conn
                if (drag == Drag.CONN_VIA) lastVia = connViaIndex
                return
            }
            if (LassoGeometry.distToPath(px.toFloat(), py.toFloat(), path) * g.scale < HANDLE_PX) { drag = Drag.MOVE; dragStartX = px; dragStartY = py; return }
        } else if (box != null) {
            // A shape on its own has handles on its corners (a polygon) or its corner radius (a rectangle). One that is
            // nearer than every frame corner wins (a tie too), so a polygon's corner on the frame's corner can still be had.
            cropTarget()?.let { pic -> // crop handles come first: they sit on the frame's corners
                val hit = cropHandles(pic).mapIndexed { k, p -> k to kotlin.math.hypot(g.toScreenX(p.first.toDouble()) - sx, g.toScreenY(p.second.toDouble()) - sy) }
                    .filter { it.second < HANDLE_PX }.minByOrNull { it.second }
                if (hit != null) { drag = Drag.CROP; cropHandle = hit.first; cropBase = pic; cropPreview = pic; return }
            }
            val shape = shapeAlone()
            if (shape != null) {
                val near = geometryHandles(shape)
                    .map { (d, k, p) -> Triple(d, k, kotlin.math.hypot(g.toScreenX(p.first.toDouble()) - sx, g.toScreenY(p.second.toDouble()) - sy)) }
                    .filter { it.third < HANDLE_PX }.minByOrNull { it.third }
                val frame = (0..3).minOf { c -> box.corner(c).let { kotlin.math.hypot(g.toScreenX(it.first) - sx, g.toScreenY(it.second) - sy) } }
                if (near != null && near.third <= frame) { drag = near.first; geoIndex = near.second; shapeBase = shape; shapePreview = shape; return }
            }
            // A line's handle wins over a corner's only if it is nearer, so neither can hide the other.
            val table = lineTable()
            val lineHit = table?.lineHandles()
                ?.map { it to kotlin.math.hypot(g.toScreenX(it.x.toDouble()) - sx, g.toScreenY(it.y.toDouble()) - sy) }
                ?.filter { it.second < HANDLE_PX }?.minByOrNull { it.second }
            val cornerDist = (0..3).minOf { c -> box.corner(c).let { kotlin.math.hypot(g.toScreenX(it.first) - sx, g.toScreenY(it.second) - sy) } }
            if (table != null && lineHit != null && lineHit.second < cornerDist) {
                drag = Drag.LINE; lineBase = table; lineVertical = lineHit.first.vertical; lineIndex = lineHit.first.index
                dragStartX = px; dragStartY = py
                return
            }
            val (rx, ry) = box.handle(ROTATE_STEM_PX / g.scale)
            if (canRotate() && kotlin.math.hypot(g.toScreenX(rx) - sx, g.toScreenY(ry) - sy) < HANDLE_PX) {
                drag = Drag.ROTATE; dragBox = box; dragStartX = px; dragStartY = py
                return
            }
            // Corners first (a fingertip-sized target), then anywhere inside the box.
            for (c in 0..3) {
                val (hx, hy) = box.corner(c)
                if (kotlin.math.hypot(g.toScreenX(hx) - sx, g.toScreenY(hy) - sy) < HANDLE_PX) {
                    val chart = selection.singleOrNull()?.let { model.chartOf(it) }
                    if (chart != null) { // a chart alone stretches freely: wider, taller or both, its words the same size
                        val (lx, ly) = chart.toLocal(hx.toFloat(), hy.toFloat())
                        chartCorner = (if (lx < chart.width / 2) 0 else 1) + (if (ly < chart.height / 2) 0 else 2)
                        drag = Drag.CHART_SIZE; chartBase = chart; chartPreview = chart
                        return
                    }
                    drag = Drag.RESIZE; dragCorner = c; dragBox = box
                    return
                }
            }
            if (box.contains(px, py)) {
                drag = Drag.MOVE; dragStartX = px; dragStartY = py
                return
            }
        }
        selection.clear() // touching outside lets go of the selection and starts a new loop
        cellSel = null
        drag = Drag.LOOP
        loop.clear()
        loop.add(px.toFloat()); loop.add(py.toFloat())
        pageLayer.invalidate()
    }

    private var lassoX = 0f // where the pen last was, so the edge scroll can keep the drag going while it stands still
    private var lassoY = 0f
    private var lassoTick = 0L
    private var lassoRun = false

    /** While the pen drags a selection (or a lasso loop) near the edge of the screen, the view scrolls that way. */
    private val lassoScroll = object : Runnable {
        override fun run() {
            if (!lassoRun) return
            val now = android.os.SystemClock.uptimeMillis()
            val dt = (now - lassoTick).coerceIn(0L, 50L) / 1000.0
            lassoTick = now
            val d = resources.displayMetrics.density
            val zone = 72 * d
            fun push(pos: Float, size: Float): Double =
                if (pos < zone) (1 - pos / zone).coerceIn(0f, 1f).toDouble() else if (pos > size - zone) -(1 - (size - pos) / zone).coerceIn(0f, 1f).toDouble() else 0.0
            val dx = push(lassoX, width.toFloat())
            val dy = push(lassoY, height.toFloat())
            if (dx != 0.0 || dy != 0.0) { vp.panBy(dx * 900 * d * dt, dy * 900 * d * dt); lassoAt(lassoX, lassoY); pageLayer.invalidate() }
            postOnAnimation(this)
        }
    }

        private fun lassoAt(sx: Float, sy: Float) {
        val g = geometry
            val px = g.toPageX(sx.toDouble())
            val py = g.toPageY(sy.toDouble())
            when (drag) {
                Drag.LOOP -> { loop.add(px.toFloat()); loop.add(py.toFloat()) }
                Drag.MOVE -> dragMap = Affine.translate(px - dragStartX, py - dragStartY)
                Drag.RESIZE -> dragMap = LassoGeometry.scaleFromCorner(dragBox!!, dragCorner, px, py)
                Drag.LINE -> linePreview = lineBase!!.moveLine(lineVertical, lineIndex, (if (lineVertical) px - dragStartX else py - dragStartY).toFloat())
                Drag.CONN_FROM -> connPreview = connBase!!.let { c ->
                    val other = c.via.firstOrNull() ?: c.ends(model::shapeOf).b
                    c.copy(from = snapFree(endAt(px.toFloat() to py.toFloat()), c.route, other)).also { guides = freeGuides(it.from, other) }
                }
                Drag.CONN_TO -> connPreview = connBase!!.let { c ->
                    val other = c.via.lastOrNull() ?: c.ends(model::shapeOf).a
                    c.copy(to = snapFree(endAt(px.toFloat() to py.toFloat()), c.route, other)).also { guides = freeGuides(it.to, other) }
                }
                Drag.ADD -> {}
                Drag.CROP -> cropBase?.let { b -> cropPreview = b.cropDragged(cropHandle, px.toFloat(), py.toFloat()) }
                Drag.CHART_SIZE -> chartBase?.let { b -> chartPreview = b.stretched(chartCorner, px.toFloat(), py.toFloat(), MIN_CHART_W, MIN_CHART_H) }
                Drag.SHAPE_VERTEX -> shapeBase?.let { b ->
                    val e = ShapeEdit.moveVertex(b, geoIndex, px.toFloat(), py.toFloat(), SNAP_PX / geometry.scale.toFloat())
                    shapePreview = e.shape; guides = e.guides
                }
                Drag.SHAPE_CORNER -> shapeBase?.let { b ->
                    shapePreview = ShapeEdit.setCorner(b, px.toFloat(), py.toFloat(), CORNER_INSET_PX / geometry.scale.toFloat(), SNAP_PX / geometry.scale.toFloat())
                }
                Drag.CONN_VIA -> connPreview = connBase!!.let { c ->
                    var at = px.toFloat() to py.toFloat()
                    if (c.route == Route.ELBOW) { // right angles line up with the points on either side
                        val e = c.ends(model::shapeOf)
                        val chain = listOf(e.a) + c.via + listOf(e.b) // only the two points either side of this one count
                        val sn = Routes.snapPointWith(at, listOf(chain[connViaIndex], chain[connViaIndex + 2]), SNAP_PX / geometry.scale.toFloat())
                        at = sn.p
                        guides = listOfNotNull(sn.xFrom?.let { guide(at, it) }, sn.yFrom?.let { guide(at, it) })
                    }
                    c.copy(via = c.via.toMutableList().also { it[connViaIndex] = at })
                }
                Drag.CONN_BEND -> {
                    val c = connBase!!
                    val e = c.ends(model::shapeOf)
                    val route = if (c.route == Route.STRAIGHT) Route.CURVE else c.route // pulling a straight line bends it into a curve
                    val bend = Routes.bendFor(route, e.a, e.da, e.b, e.db, px.toFloat() to py.toFloat())
                    val (snapped, at) = Routes.snappedBend(route, e.a, e.da, e.b, e.db, bend, SNAP_PX / geometry.scale.toFloat())
                    connPreview = c.copy(route = route, bend = snapped)
                    // The line it lined up on, along the span between the ends.
                    guides = if (at == null) emptyList() else {
                        val vertical = Routes.middle(Routes.path(route, e.a, e.da, e.b, e.db, snapped)).let { m -> Math.abs(m.first - at) < Math.abs(m.second - at) }
                        listOf(if (vertical) guide(at to e.a.second, at to e.b.second) else guide(e.a.first to at, e.b.first to at))
                    }
                }
                Drag.ROTATE -> {
                    val (cx, cy) = dragBox!!.centre
                    val turn = LassoGeometry.snap(LassoGeometry.turn(cx, cy, dragStartX, dragStartY, px, py))
                    dragMap = Affine.rotateAbout(turn, cx, cy)
                }
            }
        }

    private fun lasso(event: MotionEvent): Boolean {
        val g = geometry
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                for (h in 0 until event.historySize) lassoAt(event.getHistoricalX(i, h), event.getHistoricalY(i, h))
                lassoAt(event.getX(i), event.getY(i))
                lassoX = event.getX(i); lassoY = event.getY(i)
                if (!lassoRun) { lassoRun = true; lassoTick = android.os.SystemClock.uptimeMillis(); postOnAnimation(lassoScroll) }
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                lassoRun = false
                val cancelled = event.actionMasked == MotionEvent.ACTION_CANCEL
                when (drag) {
                    Drag.LOOP -> if (!cancelled && loopIsTap()) {
                        // A tap on a table's line picks the table alone (a loop round it takes the ink in it too).
                        val tol = (TAP_PX * 2 / geometry.scale).toFloat()
                        val table = model.tables.lastOrNull { it.nearLine(loop[0], loop[1], tol) }
                        if (table != null) selection.add(table.id)
                        else (model.order.asReversed().firstOrNull { // a tap in a shape or a fill picks it, the topmost
                            model.shapeOf(it)?.contains(loop[0], loop[1]) == true || model.pictureOf(it)?.contains(loop[0], loop[1]) == true || model.chartOf(it)?.contains(loop[0], loop[1]) == true || model.fillOf(it)?.contains(loop[0], loop[1]) == true ||
                                model.connectorOf(it)?.let { c -> LassoGeometry.distToPath(loop[0], loop[1], c.path(model::shapeOf)) <= tol } == true
                        } ?: model.highlights.lastOrNull { h -> h.rects.any { loop[0] >= it.l && loop[0] <= it.r && loop[1] >= it.t && loop[1] <= it.b } }?.id)?.let { selection.add(it) }
                    } else if (!cancelled) {
                        selection.addAll(LassoGeometry.selected(model.items, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedBoxes(model.texts.map { it to layoutOf(it).height.toFloat() }, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedTables(model.tables, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedShapes(model.shapes, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedPictures(model.pictures, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedCharts(model.charts, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedFills(model.fills, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedHighlights(model.highlights, loop.toFloatArray()))
                        selection.addAll(LassoGeometry.selectedLines(model.connectors.map { c -> c.id to c.path(model::shapeOf) }, loop.toFloatArray()))
                    }
                    Drag.LINE -> if (!cancelled) linePreview?.takeIf { it !== lineBase }?.let { model.setTable(it) }
                    Drag.SHAPE_VERTEX, Drag.SHAPE_CORNER -> if (!cancelled) shapePreview?.takeIf { it !== shapeBase }?.let { model.setShape(it) }
                    Drag.CROP -> { if (!cancelled) cropPreview?.takeIf { it !== cropBase }?.let { model.setPicture(it) }; cropPreview = null; cropBase = null }
                    Drag.CHART_SIZE -> { if (!cancelled) chartPreview?.takeIf { it !== chartBase }?.let { model.setChart(it) }; chartPreview = null; chartBase = null }
                    Drag.ADD -> if (!cancelled) addBendAt(dragStartX.toFloat(), dragStartY.toFloat()) else addingBend = false
                    Drag.CONN_FROM, Drag.CONN_TO, Drag.CONN_BEND, Drag.CONN_VIA -> if (!cancelled) connPreview?.takeIf { it !== connBase }?.let { c ->
                        val (a, b) = c.resolve(model::shapeOf) // the ends remember where they landed
                        model.setConnector(c.copy(from = c.from.at(a), to = c.to.at(b)))
                    }
                    else -> {
                        val moved = dragMap?.takeIf { !cancelled }
                        // A touch that hardly moved is a tap: on a lone table it picks the cell; it never nudges anything.
                        val tap = drag == Drag.MOVE && (moved == null || Math.hypot(moved.e, moved.f) * geometry.scale < TAP_PX)
                        if (tap) {
                            if (!cancelled) lineTable()?.cellAt(dragStartX.toFloat(), dragStartY.toFloat())?.let { cellSel = it }
                        } else moved?.let { if (drag != Drag.MOVE || !moveToOtherPage(it)) model.transform(selection, it) }
                    }
                }
                loop.clear()
                dragMap = null
                linePreview = null
                lineBase = null
                connPreview = null
                connBase = null
                shapePreview = null
                shapeBase = null
                guides = emptyList()
                lassoing = false
                changed(true)
            }
        }
        return true
    }

    /**
     * A selection moved by [m] (a plain move) that ends up mostly over another page goes onto that page: copied there
     * first and only then taken off this one, so a failure cannot lose it. Returns false if it stays on this page.
     * The two pages have their own undo steps.
     */
    private fun moveToOtherPage(m: Affine): Boolean {
        val l = layout ?: return false
        val src = model
        val boxes = src.order.filter { it in selection }.mapNotNull(::boxOf)
        if (boxes.isEmpty()) return false
        val left = boxes.minOf { it.l }; val top = boxes.minOf { it.t }
        val (ox, oy) = l.origin(src)
        val cx = ox + (left + boxes.maxOf { it.r }) / 2 + m.e
        val cy = oy + (top + boxes.maxOf { it.b }) / 2 + m.f
        val dst = l.pageAt(cx, cy)?.takeIf { it !== src } ?: return false
        val clip = Clip.of("", src, selection, ::boxOf) ?: return false
        val (dx, dy) = l.origin(dst)
        val ids = dst.paste(clip, (ox + left + m.e - dx).toFloat(), (oy + top + m.f - dy).toFloat())
        if (ids.isEmpty()) return false
        src.delete(selection)
        becomeWork(dst) // clears the selection and makes [dst] the page the code works on
        selection.addAll(ids)
        return true
    }

    // ---- Straight line: the pen drags out a line from where it landed; it is stored when the pen lifts. ----

    private var lining = false
    private var lineHl = false // the line being dragged is a highlighter stroke
    private var lineDotted = false // ...or a dotted one
    private var ruling = false // ...and it runs along the ruler's edge
    private var rulerSide = 0
    private var lineStartX = 0f
    private var lineStartY = 0f
    private var lineStartMs = 0L
    private var lineEnd = 0f to 0f // page units, after snapping
    private val linePaint = Paint().apply { strokeCap = Paint.Cap.ROUND; isAntiAlias = true }

    /**
     * Show the line's angle live while it is drawn (with the line tools and along the ruler). While it is on the line is
     * free: it is not pulled onto level or upright, so the angle can be set exactly.
     */
    var lineAngle = false
    private val angleArc = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 3f; color = 0xFF6750A4.toInt(); isAntiAlias = true }
    private val angleText = Paint().apply { color = Color.WHITE; textSize = 34f; isAntiAlias = true; textAlign = Paint.Align.CENTER }

    /** A level reference line, the arc up to the line, and the angle in a pill by the pen. */
    private fun drawAngle(canvas: Canvas, sx: Float, sy: Float, ex: Float, ey: Float) {
        val len = Math.hypot((ex - sx).toDouble(), (ey - sy).toDouble()).toFloat()
        if (len < 16f) return
        val deg = LineGeometry.angleDeg(sx, sy, ex, ey)
        val r = minOf(70f, len * 0.6f)
        canvas.drawLine(sx, sy, sx + maxOf(r * 1.5f, 60f), sy, dragPaint) // the level line the angle is measured from
        canvas.drawArc(android.graphics.RectF(sx - r, sy - r, sx + r, sy + r), 0f, -deg.toFloat(), false, angleArc) // counterclockwise
        val label = LineGeometry.angleLabel(deg)
        val w = angleText.measureText(label) + 28f
        val cx = (ex + 24f + w / 2).coerceIn(w / 2 + 8f, width - w / 2 - 8f)
        val cy = (ey - 36f).coerceAtLeast(40f)
        canvas.drawRoundRect(cx - w / 2, cy - 28f, cx + w / 2, cy + 22f, 25f, 25f, hintBg)
        canvas.drawText(label, cx, cy + 12f, angleText)
    }

    private fun drawLinePreview(canvas: Canvas) {
        if (!lining) return
        val g = geometry
        linePaint.color = tone(if (lineHl) highlighterColor else penColor)
        linePaint.strokeWidth = maxOf(1.5f, ((if (lineHl) highlighterWidth else penWidth) * g.scale).toFloat())
        linePaint.pathEffect = null
        if (lineDotted && !lineHl) {
            linePaint.strokeWidth = maxOf(1.5f, (Dotted.dot(penWidth.toFloat()) * g.scale).toFloat())
            linePaint.pathEffect = android.graphics.DashPathEffect(floatArrayOf(0.01f, (Dotted.spacing(penWidth.toFloat()) * g.scale).toFloat()), 0f)
        }
        canvas.drawLine(
            g.toScreenX(lineStartX.toDouble()).toFloat(), g.toScreenY(lineStartY.toDouble()).toFloat(),
            g.toScreenX(lineEnd.first.toDouble()).toFloat(), g.toScreenY(lineEnd.second.toDouble()).toFloat(), linePaint,
        )
        if (lineAngle) drawAngle(
            canvas, g.toScreenX(lineStartX.toDouble()).toFloat(), g.toScreenY(lineStartY.toDouble()).toFloat(),
            g.toScreenX(lineEnd.first.toDouble()).toFloat(), g.toScreenY(lineEnd.second.toDouble()).toFloat(),
        )
    }

    private fun line(event: MotionEvent): Boolean {
        val g = geometry
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                val rl = ruler
                lineEnd = if (ruling && rl != null) {
                    val (ex, ey) = rl.onEdge(event.getX(i), event.getY(i), rulerSide) // along the edge, never snapped to level
                    g.toPageX(ex.toDouble()).toFloat() to g.toPageY(ey.toDouble()).toFloat()
                } else if (lineAngle) { // the angle is on show, so the line goes exactly where the pen is
                    g.toPageX(event.getX(i).toDouble()).toFloat() to g.toPageY(event.getY(i).toDouble()).toFloat()
                } else LineGeometry.end(lineStartX, lineStartY, g.toPageX(event.getX(i).toDouble()).toFloat(), g.toPageY(event.getY(i).toDouble()).toFloat())
                pageLayer.invalidate()
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                val pts = if (event.actionMasked == MotionEvent.ACTION_CANCEL) null
                    else LineGeometry.points(lineStartX, lineStartY, lineEnd.first, lineEnd.second, event.eventTime - lineStartMs)
                lining = false
                ruling = false
                if (pts != null) {
                    if (lineHl) model.add(StrokeTool.TOOL_HIGHLIGHTER, highlighterColor, highlighterWidth, pts)
                    else model.add(if (lineDotted) StrokeTool.TOOL_DOTTED else StrokeTool.TOOL_PEN, penColor, penWidth, pts)
                }
                changed(true)
            }
        }
        return true
    }

    // ---- Dotted pen: the pen draws a row of dots. It is drawn here (not by the ink library's live layer) and stored as
    // an ordinary stroke with the dotted tool when the pen lifts. ----

    private var dotting = false
    private val dotPaint = Paint().apply { style = Paint.Style.STROKE; strokeCap = Paint.Cap.ROUND; isAntiAlias = true }
    private val dotFillPaint = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }
    private val dottedPaths = HashMap<String, Triple<Item, android.graphics.Path, FloatArray>>() // each finished one's path and its box

    // ---- Highlighting PDF text: with the highlighter started on a word of a PDF page, the drag takes in the words from there to here,
    // line by line, instead of drawing a stroke, and lifting keeps it as a text highlight (see [TextHighlight]). ----

    /** If true, a highlighter drag that starts on a word of a PDF page selects text; if false, or off the words, it draws as usual. */
    var snapToText = true
    private var textSnapping = false
    private var snapPage = 0 // the PDF page of the drag
    private var snapSource: PdfPages? = null
    private var snapFromX = 0f
    private var snapFromY = 0f
    private var snapAsked = 0 // numbers each request so a late answer to an old one is ignored
    private var snapPick: PdfPages.TextPick? = null
    private var snapRects: List<HRect> = emptyList() // the picked words as one bar for each line, in page units

    /** Starts a text drag if the pen went down on a word of a PDF page; false (nothing done) otherwise. */
    private fun beginTextSnap(event: MotionEvent, i: Int): Boolean {
        val n = model.page.pdfPage
        val src = pdf?.get(model.page.pdfSource)
        if (!snapToText || n == 0 || src == null || geometry.infinite || !PdfPages.textSupported) return false
        val nx = (geometry.toPageX(event.getX(i).toDouble()) / geometry.pageW).toFloat(); val ny = (geometry.toPageY(event.getY(i).toDouble()) / geometry.pageH).toFloat()
        val slop = 0.004f // a little off the word still counts
        val words = src.textBoxes(n) ?: return false // not fetched yet: this one is drawn freely, and the next will snap
        if (words.none { nx >= it.left - slop && nx <= it.right + slop && ny >= it.top - slop && ny <= it.bottom + slop }) return false
        textSnapping = true; snapPage = n; snapSource = src; snapFromX = nx; snapFromY = ny; snapPick = null; snapRects = emptyList()
        askSnap(nx, ny)
        return true
    }

    private fun askSnap(nx: Float, ny: Float) {
        val src = snapSource ?: return
        val mine = ++snapAsked
        src.pick(snapPage, snapFromX, snapFromY, nx, ny) { pick ->
            if (mine == snapAsked && textSnapping) { // an answer that comes after the pen lifted must not bring the preview back
                snapPick = pick
                val w = geometry.pageW.toFloat(); val h = geometry.pageH.toFloat()
                snapRects = pick?.let { TextLines.merge(it.lines.map { r -> HRect(r.left * w, r.top * h, r.right * w, r.bottom * h) }) }.orEmpty()
                pageLayer.invalidate()
            }
        }
    }

    private fun textSnapGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                val nx = (geometry.toPageX(event.getX(i).toDouble()) / geometry.pageW).toFloat().coerceIn(0f, 1f)
                val ny = (geometry.toPageY(event.getY(i).toDouble()) / geometry.pageH).toFloat().coerceIn(0f, 1f)
                askSnap(nx, ny)
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                textSnapping = false
                snapAsked++ // any request still on its way is now out of date
                val pick = snapPick; val rects = snapRects
                snapPick = null; snapRects = emptyList()
                if (event.actionMasked != MotionEvent.ACTION_CANCEL && pick != null && model.addHighlight(highlighterColor, rects, pick.text) != null) changed(true)
                pageLayer.invalidate()
            }
        }
        return true
    }

    private val highlightPaint = Paint().apply { style = Paint.Style.FILL; xfermode = android.graphics.PorterDuffXfermode(android.graphics.PorterDuff.Mode.DARKEN) } // the see-through colour over the page, but dark words stay dark (a multiply blend came out far too dark on the tablet)

    /** One line-box bar for each of [rects] (page units: the canvas has the page matrix) in [color]. */
    private fun drawTextHighlight(canvas: Canvas, color: Int, rects: List<HRect>) {
        highlightPaint.color = color
        for (r in rects) canvas.drawRect(r.l, r.t, r.r, r.b, highlightPaint)
    }

    /** The words being taken in, as the highlighter colour over each line, on the page's PDF. */
    private fun drawTextSnap(canvas: Canvas) {
        if (!textSnapping || snapRects.isEmpty()) return // only while the drag lasts: what is kept is drawn with the page
        val g = geometry
        canvas.save()
        canvas.translate(g.toScreenX(0.0).toFloat(), g.toScreenY(0.0).toFloat()); canvas.scale(g.scale.toFloat(), g.scale.toFloat()) // page units
        drawTextHighlight(canvas, highlighterColor, snapRects)
        canvas.restore()
    }

    private fun dotGesture(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) { collect(event, i); pageLayer.invalidate() }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                dotting = false
                if (event.actionMasked != MotionEvent.ACTION_CANCEL && drawn.isNotEmpty()) model.add(StrokeTool.TOOL_DOTTED, penColor, penWidth, Dotted.thinned(drawn.toList()))
                drawn.clear()
                changed(true)
            }
        }
        return true
    }

    /** The dots as the pen draws them, on the screen. */
    private fun drawDottedPreview(canvas: Canvas) {
        if (!dotting || drawn.isEmpty()) return
        val g = geometry
        val w = penWidth.toFloat()
        dotPaint.color = tone(penColor)
        dotPaint.strokeWidth = maxOf(1.5f, (Dotted.dot(w) * g.scale).toFloat())
        dotPaint.pathEffect = android.graphics.DashPathEffect(floatArrayOf(0.01f, (Dotted.spacing(w) * g.scale).toFloat()), 0f)
        val path = android.graphics.Path()
        drawn.forEachIndexed { k, p ->
            val x = g.toScreenX(p.x.toDouble()).toFloat(); val y = g.toScreenY(p.y.toDouble()).toFloat()
            if (k == 0) path.moveTo(x, y) else path.lineTo(x, y)
        }
        if (drawn.size == 1) {
            dotFillPaint.color = tone(penColor)
            canvas.drawCircle(g.toScreenX(drawn[0].x.toDouble()).toFloat(), g.toScreenY(drawn[0].y.toDouble()).toFloat(), dotPaint.strokeWidth / 2, dotFillPaint)
        } else canvas.drawPath(path, dotPaint)
    }

    /** Draws a finished dotted stroke in page units (the canvas has the page matrix). */
    private fun drawDotted(canvas: Canvas, item: Item, vl: Float, vt: Float, vr: Float, vb: Float) {
        val moved = dragMap?.takeIf { item.id in selection }
        val cached = dottedPaths[item.id]?.takeIf { it.first === item } ?: run {
            val p = android.graphics.Path()
            item.pts.forEachIndexed { k, pt -> if (k == 0) p.moveTo(pt.x, pt.y) else p.lineTo(pt.x, pt.y) }
            val pad = Dotted.dot(item.width.toFloat())
            Triple(item, p, floatArrayOf(item.pts.minOf { it.x } - pad, item.pts.minOf { it.y } - pad, item.pts.maxOf { it.x } + pad, item.pts.maxOf { it.y } + pad))
                .also { dottedPaths[item.id] = it }
        }
        val (l, t, r, b) = cached.third.toList()
        if (moved == null && (r < vl || l > vr || b < vt || t > vb)) return
        canvas.save()
        if (moved != null) canvas.concat(Matrix().apply { setValues(floatArrayOf(moved.a.toFloat(), moved.c.toFloat(), moved.e.toFloat(), moved.b.toFloat(), moved.d.toFloat(), moved.f.toFloat(), 0f, 0f, 1f)) })
        val w = item.width.toFloat()
        val dot = maxOf(Dotted.dot(w), (1.5 / geometry.scale).toFloat())
        if (item.pts.size == 1) {
            dotFillPaint.color = tone(item.color)
            canvas.drawCircle(item.pts[0].x, item.pts[0].y, dot / 2, dotFillPaint)
        } else {
            dotPaint.color = tone(item.color)
            dotPaint.strokeWidth = dot
            dotPaint.pathEffect = android.graphics.DashPathEffect(floatArrayOf(0.01f, Dotted.spacing(w)), 0f)
            canvas.drawPath(cached.second, dotPaint)
        }
        canvas.restore()
    }

    // ---- Laser pointer: a red dot that follows the pen and fades. Nothing is stored. ----

    private var lasering = false
    private val laserTrail = LaserTrail()
    private val laserPaint = Paint().apply { color = Color.RED; isAntiAlias = true; strokeCap = Paint.Cap.ROUND }

    private fun laserTo(event: MotionEvent, i: Int) {
        for (h in 0 until event.historySize) laserTrail.add(event.getHistoricalX(i, h), event.getHistoricalY(i, h), event.getHistoricalEventTime(h))
        laserTrail.add(event.getX(i), event.getY(i), event.eventTime)
        pageLayer.invalidate()
    }

    private fun laser(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) laserTo(event, i)
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                lasering = false
                laserTrail.lift()
            }
        }
        return true
    }

    private fun drawLaser(canvas: Canvas) {
        val now = android.os.SystemClock.uptimeMillis()
        laserTrail.prune(now)
        if (laserTrail.isEmpty) return
        var prev: LaserDot? = null
        for (d in laserTrail.alive(now)) {
            laserPaint.alpha = (d.alpha * 255).toInt()
            laserPaint.strokeWidth = 8f * d.alpha + 2f
            val p = prev
            if (d.joined && p != null) canvas.drawLine(p.x, p.y, d.x, d.y, laserPaint) else canvas.drawPoint(d.x, d.y, laserPaint)
            prev = d
        }
        pageLayer.postInvalidateOnAnimation() // keeps fading until it is gone
    }

    // ---- Ruler: lies on the screen; a pen stroke that starts at its edge runs straight along it. ----

    /** The ruler, or null when it is hidden. It is not saved and not synced. */
    var ruler: Ruler? = null
        private set

    /** How close (on screen) the pen must land to a ruler edge to be drawn along it: 8 mm. */
    private val rulerReachPx get() = resources.displayMetrics.xdpi / 25.4f * 8f

    fun toggleRuler() {
        ruler = if (ruler != null) null else {
            val perCm = resources.displayMetrics.xdpi / 2.54f
            Ruler(width / 2f, height / 3f, 0f, minOf(20f * perCm, width * 0.9f), 1.5f * perCm)
        }
        rulerIds.clear()
        pageLayer.invalidate()
    }

    private val rulerIds = ArrayList<Int>() // the fingers holding the ruler (up to two)
    private val rulerLast = HashMap<Int, Pair<Float, Float>>()

    private val penBusy get() = strokeId != null || lining || erasing || lassoing || lasering || snapped != null || textTapping || tabling || charting

    /** A finger landing on the ruler takes hold of it (instead of scrolling the page). True if it did. */
    private fun rulerGrab(event: MotionEvent): Boolean {
        val r = ruler ?: return false
        val a = event.actionMasked
        if (a != MotionEvent.ACTION_DOWN && a != MotionEvent.ACTION_POINTER_DOWN) return false
        val i = event.actionIndex
        if (isPen(event.getToolType(i)) || gestureActive || rulerIds.size >= 2 || !r.contains(event.getX(i), event.getY(i))) return false
        if (palm.tooBig(event.getTouchMajor(i))) return false // a palm does not take the ruler (a finger may, even while writing)
        val id = event.getPointerId(i)
        rulerIds.add(id)
        rulerLast[id] = event.getX(i) to event.getY(i)
        return true
    }

    /** Moves and turns the ruler with the fingers holding it. True if the event was only theirs (the pen is not busy). */
    private fun rulerFingers(event: MotionEvent): Boolean {
        val r = ruler
        if (r == null || rulerIds.isEmpty()) return false
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> {
                val now = rulerIds.map { id -> event.findPointerIndex(id).let { if (it < 0) null else event.getX(it) to event.getY(it) } }
                if (now.all { it != null }) {
                    val old = rulerIds.map { rulerLast.getValue(it) }
                    if (now.size == 2) r.follow(old[0].first, old[0].second, old[1].first, old[1].second, now[0]!!.first, now[0]!!.second, now[1]!!.first, now[1]!!.second)
                    else r.move(now[0]!!.first - old[0].first, now[0]!!.second - old[0].second)
                    rulerIds.forEachIndexed { k, id -> rulerLast[id] = now[k]!! }
                    pageLayer.invalidate()
                }
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP -> {
                val id = event.getPointerId(event.actionIndex)
                if (rulerIds.remove(id)) rulerLast.remove(id)
            }
            MotionEvent.ACTION_CANCEL -> { rulerIds.clear(); rulerLast.clear() }
            else -> return false // a pen landing is the pen's
        }
        return !penBusy
    }

    private val rulerFill = Paint().apply { color = 0x66B0BEC5; style = Paint.Style.FILL }
    private val rulerEdge = Paint().apply { color = 0xFF546E7A.toInt(); style = Paint.Style.STROKE; strokeWidth = 2f; isAntiAlias = true }

    private fun drawRuler(canvas: Canvas) {
        val r = ruler ?: return
        val c = r.corners()
        val body = android.graphics.Path().apply { moveTo(c[0].first, c[0].second); for (k in 1..3) lineTo(c[k].first, c[k].second); close() }
        canvas.drawPath(body, rulerFill)
        canvas.drawPath(body, rulerEdge)
        // Metric ticks go on the top edge, inches on the top edge or (with both) on the bottom one.
        if (rulerUnits != RulerUnits.INCHES) drawTicks(canvas, r, false, -1)
        if (rulerUnits != RulerUnits.METRIC) drawTicks(canvas, r, true, if (rulerUnits == RulerUnits.BOTH) 1 else -1)
    }

    private val rulerText = Paint().apply { color = 0xFF37474F.toInt(); textSize = 24f; isAntiAlias = true }

    /** The ticks of one scale along long edge [side] (-1 top, 1 bottom), pointing inwards, numbers beside the long ones. */
    private fun drawTicks(canvas: Canvas, r: Ruler, imperial: Boolean, side: Int) {
        val inward = (-sin(r.angle) to cos(r.angle)) // across the ruler, from the top edge to the bottom one
        val sign = -side // from the edge a tick starts on, inwards
        for (m in RulerScale.marks(imperial, r.length, geometry.scale)) {
            val len = r.thickness * listOf(0.3f, 0.22f, 0.17f, 0.13f, 0.1f)[if (imperial) m.rank else listOf(0, 1, 4)[m.rank]]
            val (x, y) = r.edgePoint(m.along, side)
            canvas.drawLine(x, y, x + inward.first * len * sign, y + inward.second * len * sign, rulerEdge)
            val label = m.label ?: continue
            canvas.save()
            canvas.translate(x, y)
            canvas.rotate(Math.toDegrees(r.angle.toDouble()).toFloat())
            canvas.drawText(label, 4f, if (sign > 0) len + rulerText.textSize else -len - 4f, rulerText)
            canvas.restore()
        }
    }

    /** What the ruler's edges measure. */
    var rulerUnits = RulerUnits.METRIC
        set(v) { field = v; pageLayer.invalidate() }

    private var erasing = false
    private var eraserEnd = false

    /** Follows the pen across the page; every point it passed since the last event counts, so a fast drag leaves no gaps. */
    private fun erase(event: MotionEvent): Boolean {
        val i = event.findPointerIndex(pointerId)
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> if (i >= 0) {
                for (h in 0 until event.historySize) eraseAt(event.getHistoricalX(i, h), event.getHistoricalY(i, h))
                eraseTo(event, i)
            }
            MotionEvent.ACTION_UP, MotionEvent.ACTION_POINTER_UP, MotionEvent.ACTION_CANCEL -> {
                if (event.actionMasked == MotionEvent.ACTION_POINTER_UP && event.getPointerId(event.actionIndex) != pointerId) return true
                model.endErase()
                erasing = false
                changed(true)
            }
        }
        return true
    }

    private fun eraseTo(event: MotionEvent, i: Int) = eraseAt(event.getX(i), event.getY(i))

    private fun eraseAt(sx: Float, sy: Float) {
        val g = geometry
        val partial = tool == Tool.ERASER_PART && !eraserEnd
        if (model.erase(g.toPageX(sx.toDouble()).toFloat(), g.toPageY(sy.toDouble()).toFloat(), (eraserPx / g.scale).toFloat(), partial, eraseOnly) { layoutOf(it).height.toFloat() }) {
            pageLayer.invalidate()
        }
    }

    // The finished stroke is handed to pageLayer a moment after the pen lifts, but on the SM-P620 nothing redrew the
    // screen until the next touch. Asking for a few frames in a row makes sure that hand-off gets drawn.
    private var handoffPending = false // set when the pen lifts, cleared once the page layer has the stroke
    private fun keepDrawing(frames: Int) {
        if (frames <= 0 || !handoffPending) return // stop at the hand-off: a full page redraw every frame made the next stroke lag
        pageLayer.invalidate()
        postOnAnimation { keepDrawing(frames - 1) }
    }

    private fun screenToPage(): Matrix {
        val g = geometry
        return Matrix().apply {
            setTranslate(-g.tx.toFloat(), -g.ty.toFloat())
            postScale((1 / g.scale).toFloat(), (1 / g.scale).toFloat())
        }
    }

    private fun drawing(event: MotionEvent): Boolean {
        predictor.record(event)
        val predicted = predictor.predict()
        try {
            when (event.actionMasked) {
                MotionEvent.ACTION_MOVE -> {
                    val id = strokeId ?: return true
                    val k = event.findPointerIndex(pointerId)
                    if (k >= 0 && collect(event, k)) { // moved on: the hold starts again
                        removeCallbacks(holdCheck)
                        if (autoStraighten && liveTool == StrokeTool.TOOL_PEN) postDelayed(holdCheck, penmanship.holdMs)
                    }
                    liveLayer.addToStroke(event, pointerId, id, predicted)
                }
                MotionEvent.ACTION_UP,
                MotionEvent.ACTION_POINTER_UP -> {
                    val id = strokeId ?: return true
                    if (event.getPointerId(event.actionIndex) != pointerId) return true
                    removeCallbacks(holdCheck)
                    liveLayer.finishStroke(event, pointerId, id)
                    strokeId = null
                    // Without this, a fresh launch kept the stroke in the live layer and it vanished (seen on the SM-P620).
                    liveLayer.requestHandoff()
                    handoffPending = true
                    keepDrawing(30)
                }
                MotionEvent.ACTION_CANCEL -> {
                    removeCallbacks(holdCheck)
                    strokeId?.let { liveLayer.cancelStroke(it, event); strokePage.remove(it) }
                    strokeId = null
                }
            }
        } finally {
            predicted?.recycle()
        }
        return true
    }

    /** Two fingers pan and zoom; one finger pans. */
    private fun moving(event: MotionEvent): Boolean {
        if (!gestureActive || viewLocked) return true
        if (carryPage != null) return carry(event)
        scaleDetector.onTouchEvent(event)
        velocity?.addMovement(event)
        val action = event.actionMasked
        if (action == MotionEvent.ACTION_POINTER_UP && cancelledAsPalm(event)) palmLifted = true
        val skip = if (action == MotionEvent.ACTION_POINTER_UP) event.actionIndex else -1
        var cx = 0f
        var cy = 0f
        var n = 0
        for (i in 0 until event.pointerCount) {
            if (i == skip) continue
            cx += event.getX(i); cy += event.getY(i); n++
        }
        if (n > 0) { cx /= n; cy /= n }
        if (action == MotionEvent.ACTION_MOVE) {
            var dx = (cx - lastX).toDouble()
            var dy = (cy - lastY).toDouble()
            moveTotal += Math.hypot(dx, dy)
            if (n > 1) { pinched = true; gridCell = null } // two fingers pinch: the grid's lock is for one
            var held = false
            if (gridCell != null && gridAxis == null) { // locked scrolling picks its direction from the first few pixels
                gridDx += dx; gridDy += dy
                if (maxOf(Math.abs(gridDx), Math.abs(gridDy)) < AXIS_SLOP_PX) held = true
                else { gridAxis = if (Math.abs(gridDy) >= Math.abs(gridDx)) Axis.V else Axis.H; dx = gridDx; dy = gridDy }
            }
            if (!held) {
                val (leftX, leftY) = pan(dx, dy)
                slid += Math.abs(dx) + (if (gridCell != null) Math.abs(dy) else 0.0)
                if (gridCell != null && n == 1) { // one finger pulls at the end of a row or column
                    pullX = PageTurn.pull(pullX, dx, leftX)
                    pullY = PageTurn.pull(pullY, dy, leftY)
                    PageTurn.dominant(pullX, pullY).let { pullDrawX = it.first; pullDrawY = it.second }
                    // A pull counts only once it has gone far enough and been held there for a moment.
                    val reached = PageTurn.direction(pullX, pullY)?.let { (_, px) -> PageTurn.decide(px / pxPerUnit) == Turn.ADD } == true
                    if (!reached) pullReachedAt = 0L
                    else if (pullReachedAt == 0L) { pullReachedAt = android.os.SystemClock.uptimeMillis(); postDelayed({ pageLayer.invalidate() }, PULL_HOLD_MS + 20) }
                }
            }
            pageLayer.invalidate()
        }
        lastX = cx
        lastY = cy
        if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) removeCallbacks(carryCheck)
        if (action == MotionEvent.ACTION_UP) {
            val pulled = endPull()
            val tracker = velocity
            velocity = null
            var glides = false
            if (!pulled && !pinched && !palmLifted && tracker != null) {
                tracker.computeCurrentVelocity(1000)
                val id = event.getPointerId(0)
                glides = startGlide(tracker.getXVelocity(id).toDouble(), tracker.getYVelocity(id).toDouble())
            }
            tracker?.recycle()
            if (!glides && !pulled && !pinched && !palmLifted && slid > SLIDE_MIN_PX) settle() // otherwise it settles when the glide ends
            // A tap on a page, seen from afar, zooms into it.
            if (!pinched && !palmLifted && moveTotal < TAP_PX * 1.5 && layout != null && !vp.infinite && vp.percent(maxOf(1, work.page.width)) < ZOOMED_OUT_PERCENT) {
                val wx = vp.toPageX(lastX.toDouble()); val wy = vp.toPageY(lastY.toDouble())
                val hit = layout?.pageAt(wx, wy)
                val empty = layout?.slotAt(wx, wy)?.takeIf { (c, r) -> notebook.at(c, r) == null }
                if (choosing != null) { if (hit != null) toggleChosen(hit) } // choosing pages for a PDF: a tap ticks or unticks a page, and adds nothing
                else if (hit != null) { plusCell = null; zoomIntoPage(hit) }
                else if (empty == null) { if (plusCell != null) { plusCell = null; pageLayer.invalidate() } }
                else tapEmptyCell(empty, lastX, lastY)
            }
        }
        // Two deliberate finger taps fire the programmable double-tap gesture right away (never blocked by PEN_QUIET_MS,
        // since undoing right after lifting the stylus is the most common case); a single tap on a picture still waits.
        if (action == MotionEvent.ACTION_UP && !pinched && !palmLifted && moveTotal < TAP_PX * 2.5 && carryPage == null &&
            !palm.tooBig(event.getTouchMajor(0)) &&
            (layout == null || vp.infinite || vp.percent(maxOf(1, work.page.width)) >= ZOOMED_OUT_PERCENT)) {
            val now = event.eventTime
            val dist = kotlin.math.hypot((lastX - lastTapX).toDouble(), (lastY - lastTapY).toDouble())
            if (onDoubleTap != null && now - lastTapAt <= 380L && dist <= 48.0 * resources.displayMetrics.density) {
                lastTapAt = 0L
                val g = geometry
                onDoubleTap?.invoke(g.toPageX(lastX.toDouble()).toFloat(), g.toPageY(lastY.toDouble()).toFloat())
            } else {
                lastTapAt = now; lastTapX = lastX; lastTapY = lastY
                if (event.eventTime - penSeenAt > PEN_QUIET_MS) tapPicture(lastX, lastY)
            }
        }
        if (action == MotionEvent.ACTION_CANCEL) {
            if (cancelledAsPalm(event) && !pinched) undoPalm() // the whole gesture was a palm: put the view back
            pullX = 0.0; pullY = 0.0; pullDrawX = 0.0; pullDrawY = 0.0; pullReachedAt = 0L; velocity?.recycle(); velocity = null; pageLayer.invalidate()
        }
        if (action == MotionEvent.ACTION_UP || action == MotionEvent.ACTION_CANCEL) gestureActive = false
        return true
    }

    // ---- Rearranging pages: seen from afar, hold a finger on a page to lift it, drag it to an empty cell (it moves),
    // another page (the two swap) or the bin (it is deleted), and let go. Page changes have their own undo. ----

    private var carryPage: PageModel? = null // the page lifted, while one is
    private var carryX = 0f // where the finger is
    private var carryY = 0f
    private var carryDownX = 0f
    private var carryDownY = 0f
    private val carryCheck = Runnable { startCarry() }
    private val carryDash = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 4f; color = 0xFF1A73E8.toInt(); isAntiAlias = true; pathEffect = android.graphics.DashPathEffect(floatArrayOf(18f, 12f), 0f) }
    private val carryHot = Paint().apply { style = Paint.Style.FILL; color = 0x331A73E8; isAntiAlias = true }
    private val carryEdge = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 8f; color = 0xFF1A73E8.toInt(); isAntiAlias = true }
    private val carryGhost = Paint().apply { style = Paint.Style.FILL; color = 0xCCFFFFFF.toInt() }
    private val binFill = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true }
    private val binLine = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 5f; strokeCap = Paint.Cap.ROUND; isAntiAlias = true; color = Color.WHITE }

    private var carryTick = 0L

    /** While a page is carried, a finger near the edge of the screen scrolls the view that way (not near the bin). */
    private val carryScroll = object : Runnable {
        override fun run() {
            if (carryPage == null) return
            val now = android.os.SystemClock.uptimeMillis()
            val dt = (now - carryTick).coerceIn(0L, 50L) / 1000.0
            carryTick = now
            val d = resources.displayMetrics.density
            val zone = 96 * d
            val top = 120 * d // the button row at the top is not a place to push against
            val bin = carryBin()
            fun push(pos: Float, size: Float, from: Float): Double =
                if (pos < from + zone) (1 - (pos - from) / zone).coerceIn(0f, 1f).toDouble() else if (pos > size - zone) -(1 - (size - pos) / zone).coerceIn(0f, 1f).toDouble() else 0.0
            val dx = push(carryX, width.toFloat(), 0f)
            val nearBin = carryX > bin.left - bin.width() && carryX < bin.right + bin.width()
            val dy = if (carryY > height - zone && nearBin) 0.0 else push(carryY, height.toFloat(), top - zone)
            if (dx != 0.0 || dy != 0.0) { vp.panBy(dx * 900 * d * dt, dy * 900 * d * dt); pageLayer.invalidate() }
            postOnAnimation(this)
        }
    }

    /** A finger went down: if the pages are seen from afar and it stays put for a moment, the page under it is lifted. */
    private fun armCarry(x: Float, y: Float) {
        carryDownX = x; carryDownY = y
        removeCallbacks(carryCheck)
        postDelayed(carryCheck, CARRY_HOLD_MS)
    }

    private fun startCarry() {
        val l = layout ?: return
        if (!gestureActive || pinched || carryPage != null || choosing != null || moveTotal >= TAP_PX * 1.5) return
        if (vp.infinite || vp.percent(maxOf(1, work.page.width)) >= ZOOMED_OUT_PERCENT) return
        val p = l.pageAt(vp.toPageX(carryDownX.toDouble()), vp.toPageY(carryDownY.toDouble())) ?: return
        finishText()
        stopGlide()
        gridCell = null
        plusCell = null
        velocity?.recycle(); velocity = null
        carryPage = p
        carryX = lastX; carryY = lastY
        carryTick = android.os.SystemClock.uptimeMillis()
        postOnAnimation(carryScroll)
        performHapticFeedback(android.view.HapticFeedbackConstants.LONG_PRESS)
        pageLayer.invalidate()
    }

    private fun carry(event: MotionEvent): Boolean {
        val p = carryPage ?: return true
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> { carryX = event.getX(0); carryY = event.getY(0); pageLayer.invalidate() }
            MotionEvent.ACTION_UP -> { carryX = event.getX(0); carryY = event.getY(0); dropCarry(p) }
        }
        if (event.actionMasked == MotionEvent.ACTION_UP || event.actionMasked == MotionEvent.ACTION_CANCEL) {
            carryPage = null
            gestureActive = false
            pageLayer.invalidate()
        }
        return true
    }

    /** The bin, at the bottom middle of the screen (the same on screen whatever the view). */
    private fun carryBin(): RectF {
        @Suppress("DEPRECATION") val bottom = rootWindowInsets?.systemWindowInsetBottom ?: 0
        val d = resources.displayMetrics.density
        val size = 88 * d
        return RectF(width / 2f - size / 2, height - bottom - 24 * d - size, width / 2f + size / 2, height - bottom - 24 * d)
    }

    private fun dropCarry(p: PageModel) {
        val l = layout ?: return
        if (carryBin().contains(carryX, carryY)) { pagesChanged { notebook.deletePage(p) }; return }
        val (c, r) = l.slotAt(vp.toPageX(carryX.toDouble()), vp.toPageY(carryY.toDouble()))
        pagesChanged { notebook.movePage(p, c, r, emptyLook) }
    }

    /**
     * Runs [change] (it changes the notebook's pages; true if it did) and lays the pages out again. The view stays
     * where it was, held by the page nearest the middle of the screen that did not change cell, and a working page is kept.
     */
    private fun pagesChanged(change: () -> Boolean) {
        finishText()
        val old = layout
        val cells = notebook.pages.associateWith { it.page.col to it.page.row }
        val (tx, ty) = vp.tx to vp.ty
        val mx = vp.toPageX(width / 2.0); val my = vp.toPageY(height / 2.0)
        if (!change()) return
        plusCell = null
        choosing?.let { c -> if (c.retainAll(notebook.pages.toSet())) onChosenChanged?.invoke() }
        // Looked up in the old layout, which is the one that still matches the cells recorded above.
        val keep = old?.nearestOf(notebook.pages.filter { cells[it] == it.page.col to it.page.row }, mx, my)
        val before = keep?.let { old.origin(it) }
        if (work !in notebook.pages) { selection.clear(); cellSel = null; loop.clear(); dragMap = null; work = notebook.current } else notebook.go(work)
        rebuildLayout(false)
        keepView(keep, before, tx, ty)
        onPageChanged?.invoke()
        pageLayer.invalidate()
    }

    /** Takes back the last page change (a move, swap or delete); drawing is undone by [undo]. */
    fun undoPage() = pagesChanged { notebook.undoPage() }

    /** Adds the pages of a PDF (a size for each, PDF number [source] of this note) below the working page's run, and goes to the first. False if there are none. */
    fun importPdf(sizes: List<Pair<Int, Int>>, source: Int): Boolean {
        var made: List<PageModel> = emptyList()
        // The empty cells and the grid's row and column sizes follow the new pages' paper, so a landscape PDF in a portrait note is not spaced out like portrait.
        pagesChanged { made = notebook.appendPdf(work, sizes, source); made.firstOrNull()?.let { emptyLook = it.page }; made.isNotEmpty() }
        made.firstOrNull()?.let { zoomIntoPage(it) }
        return made.isNotEmpty()
    }

    /** Adds a blank page right after the one being worked on (the pages below move down one) and goes to it. */
    fun insertPageAfter() {
        var made: PageModel? = null
        pagesChanged { made = notebook.insertAfter(work); made != null }
        made?.let { zoomIntoPage(it) }
    }
    fun redoPage() = pagesChanged { notebook.redoPage() }

    private val plusDash = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 3f; color = 0xFFB0B0B0.toInt(); isAntiAlias = true; pathEffect = android.graphics.DashPathEffect(floatArrayOf(18f, 12f), 0f) }
    private val plusSolid = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 2f; color = 0xFFB0B0B0.toInt() }
    private val plusPaint = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 6f; strokeCap = Paint.Cap.ROUND; isAntiAlias = true; color = 0xFF8A8A8A.toInt() }

    /**
     * Seen from afar, every empty cell (and the ring round the grid) shows as an outline. Adding a page there takes two
     * taps (see [OverviewTaps]): the first shows a plus in the cell ([plusCell]), a tap on the plus adds the page.
     */
    private fun drawPlusCells(canvas: Canvas) {
        val l = layout ?: return
        if (carryPage != null || choosing != null || vp.infinite || vp.percent(maxOf(1, work.page.width)) >= ZOOMED_OUT_PERCENT) return
        // Far out there can be hundreds of cells: they go in one path, and ones too small to tap are left out.
        val boxes = android.graphics.Path()
        var biggest = 0f
        for ((c, r) in l.slots(vp.visible())) {
            val q = l.slotRect(c, r, emptyLook.width, emptyLook.height)
            val x0 = vp.toScreenX(q[0]).toFloat(); val y0 = vp.toScreenY(q[1]).toFloat()
            val x1 = vp.toScreenX(q[0] + q[2]).toFloat(); val y1 = vp.toScreenY(q[1] + q[3]).toFloat()
            if (x1 - x0 < PLUS_MIN_PX) break // every cell is this size or smaller: nothing to tap, nothing to draw
            if (x1 < 0 || y1 < 0 || x0 > width || y0 > height || notebook.at(c, r) != null) continue
            biggest = maxOf(biggest, x1 - x0)
            boxes.addRect(x0, y0, x1, y1, android.graphics.Path.Direction.CW)
        }
        canvas.drawPath(boxes, if (biggest >= PLUS_DASH_PX) plusDash else plusSolid) // dashes only where they can be seen: they cost a lot
        val (c, r) = plusCell?.takeIf { (pc, pr) -> notebook.at(pc, pr) == null } ?: return
        val box = cellOnScreen(l, c, r)
        val cx = box.centerX(); val cy = box.centerY()
        val radius = OverviewTaps.plusRadius(box.left, box.top, box.right, box.bottom, plusMinRadius())
        canvas.drawCircle(cx, cy, radius, plusFill)
        val arm = radius * 0.5f
        canvas.drawLine(cx - arm, cy, cx + arm, cy, plusPaint); canvas.drawLine(cx, cy - arm, cx, cy + arm, plusPaint)
    }

    /** The empty cell whose plus is showing: a tap on that plus adds a page there. Null when no cell shows one. */
    private var plusCell: Pair<Int, Int>? = null
    private val plusFill = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true; color = 0x331A73E8 }

    /** The smallest the plus button gets: about a fingertip (24 dp across each way from the middle). */
    private fun plusMinRadius(): Float = 24 * resources.displayMetrics.density

    private fun cellOnScreen(l: NotebookLayout, c: Int, r: Int): RectF {
        val q = l.slotRect(c, r, emptyLook.width, emptyLook.height)
        return RectF(vp.toScreenX(q[0]).toFloat(), vp.toScreenY(q[1]).toFloat(), vp.toScreenX(q[0] + q[2]).toFloat(), vp.toScreenY(q[1] + q[3]).toFloat())
    }

    /** A finger tap at ([x], [y]) on the empty cell [cell]: the first shows a plus there, a tap on that plus adds a page. */
    private fun tapEmptyCell(cell: Pair<Int, Int>, x: Float, y: Float) {
        val l = layout ?: return
        val box = cellOnScreen(l, cell.first, cell.second)
        when (OverviewTaps.emptyCell(plusCell, cell, box.left, box.top, box.right, box.bottom, x, y, plusMinRadius())) {
            OverviewTaps.EmptyTap.ADD_PAGE -> pagesChanged { notebook.addAt(work, cell.first, cell.second, emptyLook) != null } // the cell is shown in the chosen size
            OverviewTaps.EmptyTap.SHOW_PLUS -> { plusCell = cell; pageLayer.invalidate() }
        }
    }

    // ---- Choosing pages for a PDF of some of them: the pages are seen from afar, and a tap on one ticks or unticks it. ----

    /** The pages ticked, while pages are being chosen; null otherwise. */
    private var choosing: LinkedHashSet<PageModel>? = null
    private var chooseWhenSized = false

    /** Called whenever a page is ticked or unticked, so the screen can show how many are chosen. */
    var onChosenChanged: (() -> Unit)? = null

    /** Whether pages can be chosen here: there must be more than one, all separate pages (an infinite canvas is not laid out in pages). */
    fun canChoosePages(): Boolean = layout != null && notebook.pages.size > 1

    /** Whether pages are being chosen. */
    val choosingPages: Boolean get() = choosing != null

    /** Starts choosing pages: zooms out to show them all, none ticked. False if pages cannot be chosen in this note. */
    fun startChoosingPages(): Boolean {
        if (!canChoosePages()) return false
        finishText()
        plusCell = null
        choosing = LinkedHashSet()
        if (width > 0 && height > 0) overview() else chooseWhenSized = true
        onChosenChanged?.invoke()
        pageLayer.invalidate()
        return true
    }

    /** Stops choosing pages; the ticks go. */
    fun stopChoosingPages() {
        choosing = null; chooseWhenSized = false
        onChosenChanged?.invoke()
        pageLayer.invalidate()
    }

    /** The pages ticked, in reading order (the order they are exported in). */
    fun chosenPages(): List<PageModel> = choosing?.let { OverviewTaps.inOrder(readingOrder(), it) } ?: emptyList()

    private fun toggleChosen(p: PageModel) {
        val c = choosing ?: return
        if (!c.remove(p)) c.add(p)
        onChosenChanged?.invoke()
        pageLayer.invalidate()
    }

    // The selection mark's colours (tokens honey, honey-text, honey-tint, surface, border-strong, on-honey). Pages are paper,
    // so these are the light ones in either theme.
    private val chosenEdge = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 8f; color = 0xFF975500.toInt(); isAntiAlias = true }
    private val chosenTint = Paint().apply { style = Paint.Style.FILL; color = 0x33F2A20F }
    private val chosenHex = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true; color = 0xFFF2A20F.toInt() }
    private val chosenHexEdge = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 3f; strokeJoin = Paint.Join.ROUND; isAntiAlias = true; color = 0xFF975500.toInt() }
    private val unchosenHex = Paint().apply { style = Paint.Style.FILL; isAntiAlias = true; color = 0xEEFFFDF8.toInt() }
    private val unchosenHexEdge = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 3f; strokeJoin = Paint.Join.ROUND; isAntiAlias = true; color = 0xFF857760.toInt() }
    private val tick = Paint().apply { style = Paint.Style.STROKE; strokeWidth = 5f; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND; isAntiAlias = true; color = 0xFF1E1B17.toInt() }

    /** While choosing, every page has a hexagon in its top right corner (the selection mark, as on library cards): ticked pages are tinted and outlined in honey, with a tick. */
    private fun drawChosen(canvas: Canvas) {
        val c = choosing ?: return
        val l = layout ?: return
        val d = resources.displayMetrics.density
        for (p in notebook.pages) {
            val (ox, oy) = l.origin(p)
            val rect = RectF(vp.toScreenX(ox).toFloat(), vp.toScreenY(oy).toFloat(), vp.toScreenX(ox + p.page.width).toFloat(), vp.toScreenY(oy + p.page.height).toFloat())
            if (rect.right < 0 || rect.bottom < 0 || rect.left > width || rect.top > height) continue
            val on = p in c
            if (on) { canvas.drawRect(rect, chosenTint); canvas.drawRect(rect, chosenEdge) }
            val r = minOf(14 * d, rect.width() / 6)
            val cx = rect.right - r - 6 * d; val cy = rect.top + r + 6 * d
            val hex = hexagonPath(cx, cy, r)
            canvas.drawPath(hex, if (on) chosenHex else unchosenHex)
            canvas.drawPath(hex, if (on) chosenHexEdge else unchosenHexEdge)
            if (on) canvas.drawPath(android.graphics.Path().apply { hexTick(cx, cy, r) { x, y, first -> if (first) moveTo(x, y) else lineTo(x, y) } }, tick)
        }
    }

    private fun drawCarry(canvas: Canvas) {
        val p = carryPage ?: return
        val l = layout ?: return
        val w = p.page.width; val h = p.page.height
        val bin = carryBin()
        val overBin = bin.contains(carryX, carryY)
        val target = if (overBin) null else l.slotAt(vp.toPageX(carryX.toDouble()), vp.toPageY(carryY.toDouble()))
        for ((c, r) in l.slots(vp.visible())) {
            val q = l.slotRect(c, r, emptyLook.width, emptyLook.height)
            val rect = RectF(vp.toScreenX(q[0]).toFloat(), vp.toScreenY(q[1]).toFloat(), vp.toScreenX(q[0] + q[2]).toFloat(), vp.toScreenY(q[1] + q[3]).toFloat())
            val here = notebook.at(c, r)
            val hot = target == c to r
            if (here == null || here === p) { if (hot) canvas.drawRect(rect, carryHot); canvas.drawRect(rect, carryDash) }
            else if (hot) canvas.drawRect(rect, carryEdge) // a page there: the two swap
            if (here === p) canvas.drawRect(rect, carryGhost) // the lifted page leaves a pale sheet behind
        }
        val gw = (w * vp.scale).toFloat(); val gh = (h * vp.scale).toFloat()
        canvas.drawRect(carryX - gw / 2, carryY - gh / 2, carryX + gw / 2, carryY + gh / 2, carryGhost)
        canvas.drawRect(carryX - gw / 2, carryY - gh / 2, carryX + gw / 2, carryY + gh / 2, sheetEdge)
        val last = notebook.pages.size == 1 // the last page cannot be deleted: the bin is pale
        binFill.color = if (last) 0x66A63A31 else if (overBin) 0xFFA63A31.toInt() else 0xCCA63A31.toInt()
        canvas.drawRoundRect(bin, 24f, 24f, binFill)
        val cx = bin.centerX(); val cy = bin.centerY()
        canvas.drawRect(cx - 16f, cy - 8f, cx + 16f, cy + 26f, binLine) // the can
        canvas.drawLine(cx - 24f, cy - 12f, cx + 24f, cy - 12f, binLine) // the lid
        canvas.drawLine(cx - 8f, cy - 20f, cx + 8f, cy - 20f, binLine)
    }

    // ---- Pages: all on one surface. Scroll across them; pull past the surface's end to add a page there. ----

    private var pullX = 0.0 // how far the finger has pulled past an edge, in screen pixels
    private var pullY = 0.0
    private var pullDrawX = 0.0 // how far the surface is drawn displaced by the pull (it eases back when the finger lets go)
    private var pullDrawY = 0.0
    private var pullAnim: android.animation.ValueAnimator? = null
    private var pullReachedAt = 0L // when the pull got far enough to add a page (0 if it has not)

    /** Has the pull gone far enough, and been held there long enough, to add a page on letting go? */
    private fun pullArmed() = pullReachedAt != 0L && android.os.SystemClock.uptimeMillis() - pullReachedAt >= PULL_HOLD_MS
    private var slid = 0.0 // how far this finger gesture moved sideways, in pixels
    private var moveTotal = 0.0 // how far the finger has moved in all, in pixels (a tap barely moves)
    private var pinched = false // this gesture used two fingers
    private var snapAnim: android.animation.ValueAnimator? = null

    /**
     * Lets go of a pull: adds a page if it was long enough, beside the last page of the row or column being scrolled,
     * on the side that was pulled. True if there was a pull.
     */
    private fun endPull(): Boolean {
        val pull = PageTurn.direction(pullX, pullY)
        val (shiftX, shiftY) = PageTurn.dominant(pullX, pullY)
        pullX = 0.0
        pullY = 0.0
        var added = false
        val cell = gridCell
        val armed = pullArmed()
        pullReachedAt = 0L
        if (pull != null && cell != null && layout != null) {
            val (dir, px) = pull
            if (armed && PageTurn.decide(px / pxPerUnit) == Turn.ADD) {
                finishText()
                val before = layout?.origin(cell)
                val (tx, ty) = vp.tx to vp.ty
                val current = notebook.current
                val made = notebook.add(notebook.end(cell, dir), dir)
                if (made != null) {
                    // The view stays on the page it was on, as the pull left it, then slides to show the edge of the new one.
                    notebook.go(current)
                    rebuildLayout(false)
                    keepView(cell, before, tx, ty, shiftX * PULL_SHIFT, shiftY * PULL_SHIFT)
                    peek(cell, before, tx, ty, dir)
                    added = true
                }
            }
        }
        // The displacement the pull showed goes away smoothly (when a page was added it moved into the scroll itself).
        pullAnim?.cancel()
        if (added || (pullDrawX == 0.0 && pullDrawY == 0.0)) { pullDrawX = 0.0; pullDrawY = 0.0 }
        else {
            val fx = pullDrawX; val fy = pullDrawY
            pullAnim = android.animation.ValueAnimator.ofFloat(1f, 0f).apply {
                duration = 220
                interpolator = android.view.animation.DecelerateInterpolator()
                addUpdateListener { pullDrawX = fx * it.animatedValue as Float; pullDrawY = fy * it.animatedValue as Float; pageLayer.invalidate() }
                start()
            }
        }
        pageLayer.invalidate()
        // Only a real pull (as long as it needs to be to add a page) ends the scroll there and then; the little a
        // finger drifts sideways during a vertical flick is not one, and must not stop the glide.
        return pull != null && pull.second / pxPerUnit >= PageTurn.PULL
    }

    /** Slides the view a little towards the page just added in direction [dir], so the edge of it shows. [cell] is the page the view is on. */
    private fun peek(cell: PageModel, before: Pair<Double, Double>?, tx: Double, ty: Double, dir: Dir) {
        val after = layout?.origin(cell) ?: return
        if (before == null) return
        val s = vp.scale
        // Where the page's own spot on the screen is now (the pull's shift already applied by the caller).
        val baseX = tx - (after.first - before.first) * s
        val baseY = ty - (after.second - before.second) * s
        val gap = NotebookLayout.GAP * s
        val toX = baseX - dir.dCol * (gap + PEEK * width)
        val toY = baseY - dir.dRow * (gap + PEEK * height)
        val fromX = vp.tx
        val fromY = vp.ty
        snapAnim?.cancel()
        snapAnim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 320
            interpolator = android.view.animation.DecelerateInterpolator()
            addUpdateListener {
                val f = it.animatedFraction
                vp.offsetTo(fromX + (toX - fromX) * f, fromY + (toY - fromY) * f)
                pageLayer.invalidate()
            }
            start()
        }
    }

    // ---- Grid scrolling: while a page is fitted to the screen, a drag goes one way only (the first few pixels say
    // which), keeps to the row or column of the page it started on, and settles onto pages. ----

    private enum class Axis { H, V }

    private var gridCell: PageModel? = null // the page nearest the middle when the finger came down; null when scrolling is free
    private var gridAxis: Axis? = null
    private var gridDx = 0.0
    private var gridDy = 0.0

    /** Is locked scrolling in force: the grid mode, several pages, and zoomed out to about a fitted page. */
    private fun gridOn() = scrollMode == ScrollMode.GRID && layout != null && !vp.infinite &&
        vp.percent(maxOf(1, work.page.width)) in GRID_MIN_PERCENT..GRID_MAX_PERCENT

    /** The page nearest the middle of the screen. */
    fun centrePage(): PageModel? = layout?.nearest(vp.toPageX(width / 2.0), vp.toPageY(height / 2.0))

    private fun beginGrid() {
        pullAnim?.cancel()
        pullDrawX = 0.0; pullDrawY = 0.0
        pullReachedAt = 0L
        gridCell = if (gridOn()) centrePage() else null
        gridAxis = null
        gridDx = 0.0
        gridDy = 0.0
    }

    /** How far the surface may be scrolled (its offset) along an axis for the row or column through [cell]. */
    private fun gridRange(cell: PageModel, horizontal: Boolean): Pair<Double, Double> {
        val l = layout ?: return 0.0 to 0.0
        val spans = notebook.run(cell, horizontal).map { p ->
            l.origin(p).let { o -> if (horizontal) o.first to p.page.width.toDouble() else o.second to p.page.height.toDouble() }
        }
        return PageSnap.range(if (horizontal) width else height, vp.scale, spans, PageGeometry.MARGIN)
    }

    /**
     * [t] moved by [d] but kept within [lo] to [hi]. If it is already outside (the view is between rows, say), it is
     * never pulled back in with a jump: it may only move towards the range, and no further out.
     */
    private fun softClamp(t: Double, d: Double, lo: Double, hi: Double): Double = when {
        t < lo -> if (d > 0) minOf(t + d, hi) else t
        t > hi -> if (d < 0) maxOf(t + d, lo) else t
        else -> (t + d).coerceIn(lo, hi)
    }

    /** Scrolls by (dx, dy) pixels and returns what could not be applied. Locked: one direction, within the row or column. */
    private fun pan(dx: Double, dy: Double): Pair<Double, Double> {
        val cell = gridCell ?: return geometry.panBy(dx, dy)
        val axis = gridAxis ?: return 0.0 to 0.0
        val ax = if (axis == Axis.H) dx else 0.0
        val ay = if (axis == Axis.V) dy else 0.0
        val (x0, x1) = gridRange(cell, true)
        val (y0, y1) = gridRange(cell, false)
        val nx = softClamp(vp.tx, ax, x0, x1)
        val ny = softClamp(vp.ty, ay, y0, y1)
        val fromX = vp.tx
        val fromY = vp.ty
        vp.slideBy(nx - fromX, ny - fromY)
        // What is left over is what the surface really did not move: its own edges can be tighter than the row's or
        // column's range (a page shorter than the screen cannot be centred at the very end), and that counts as a pull too.
        return (ax - (vp.tx - fromX)) to (ay - (vp.ty - fromY))
    }

    private var velocity: VelocityTracker? = null
    private var glide: Fling? = null
    private var glideAt = 0L

    private val glideStep = object : Runnable {
        override fun run() {
            val f = glide ?: return
            val now = System.nanoTime()
            val dt = ((now - glideAt) / 1e9).coerceIn(0.0, 0.1)
            glideAt = now
            val (dx, dy) = f.step(dt)
            val (leftX, leftY) = pan(dx, dy)
            if (Math.abs(leftX) > Math.abs(dx) * 0.5 + 0.01) f.stopX() // the page met an edge (or has no room that way)
            if (Math.abs(leftY) > Math.abs(dy) * 0.5 + 0.01) f.stopY()
            pageLayer.invalidate()
            if (f.done) {
                glide = null
                if (slid > SLIDE_MIN_PX && !pinched && !glideLanded) settle()
            } else postOnAnimation(this)
        }
    }

    /** Lets the scroll carry on after the finger lets go, at the speed it had. False if it was too slow. */
    private var glideLanded = false // the glide was bent to end on a page, so nothing needs to settle it after

    private fun startGlide(vx0: Double, vy0: Double): Boolean {
        var vx = vx0; var vy = vy0
        glideLanded = false
        val cell = gridCell
        if (cell != null) { // locked: it carries on in the direction it was going, and only that, and comes to rest on a page
            val l = layout
            val tau = Fling.TAU * scrollIntensity
            when (gridAxis) {
                Axis.H -> {
                    vy = 0.0
                    if (l != null) {
                        val spans = notebook.run(centrePage() ?: cell, true).map { p -> l.origin(p).first to p.page.width.toDouble() }
                        val to = PageSnap.target(vp.tx + vx * tau, vp.scale, width, spans, PageGeometry.MARGIN, PageSnap.LAND * width)
                        vx = Fling.landing(vp.tx, vx, tau, to).also { glideLanded = it != vx }
                    }
                }
                Axis.V -> {
                    vx = 0.0
                    if (l != null) {
                        val spans = notebook.run(centrePage() ?: cell, false).map { p -> l.origin(p).second to p.page.height.toDouble() }
                        val to = PageSnap.target(vp.ty + vy * tau, vp.scale, height, spans, PageGeometry.MARGIN, PageSnap.LAND * height)
                        vy = Fling.landing(vp.ty, vy, tau, to).also { glideLanded = it != vy }
                    }
                }
                null -> return false
            }
        }
        val f = Fling.start(vx, vy, scrollIntensity) ?: return false
        glide = f
        glideAt = System.nanoTime()
        postOnAnimation(glideStep)
        return true
    }

    /** Stops any glide or settle in progress (a touch catches the page; a new layout makes them stale). */
    private fun stopGlide() {
        glide = null
        removeCallbacks(glideStep)
        snapAnim?.cancel()
    }

    /**
     * After a scroll, a page slides the last bit into place if one is close (see [PageSnap]): sideways in either mode
     * (with the grid, along the row of the page in the middle), and up or down too with the grid.
     */
    private fun settle() {
        val l = layout ?: return
        if (vp.percent(maxOf(1, work.page.width)) < GRID_MIN_PERCENT) return // zoomed out to see several pages: nothing to snap to, the scroll is free
        val surface = vp
        val cell = if (gridOn()) centrePage() else null
        val columns = if (cell != null) notebook.run(cell, true).map { p -> l.origin(p).first to p.page.width.toDouble() } else l.columns
        val toX = PageSnap.target(surface.tx, surface.scale, width, columns, PageGeometry.MARGIN, PageSnap.RANGE * width)
        val toY = if (cell == null) null else PageSnap.target(
            surface.ty, surface.scale, height, notebook.run(cell, false).map { p -> l.origin(p).second to p.page.height.toDouble() },
            PageGeometry.MARGIN, PageSnap.RANGE_Y * height,
        )
        if (toX == null && toY == null) return
        val fromX = surface.tx
        val fromY = surface.ty
        snapAnim?.cancel()
        snapAnim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 280
            interpolator = android.view.animation.AccelerateDecelerateInterpolator()
            addUpdateListener {
                val f = it.animatedFraction
                surface.slideBy(if (toX == null) 0.0 else fromX + (toX - fromX) * f - surface.tx, if (toY == null) 0.0 else fromY + (toY - fromY) * f - surface.ty)
                pageLayer.invalidate()
            }
            start()
        }
    }

    private val hintBg = Paint().apply { color = 0xE6322B3A.toInt(); isAntiAlias = true }
    private val hintText = Paint().apply { color = Color.WHITE; textSize = 40f; isAntiAlias = true; textAlign = Paint.Align.CENTER }

    private val pullHexFill = Paint().apply { isAntiAlias = true }
    private val pullHexLine = Paint().apply {
        style = Paint.Style.STROKE; isAntiAlias = true; strokeCap = Paint.Cap.ROUND; strokeJoin = Paint.Join.ROUND
    }

    /**
     * Once the pull is long enough to count, the selection mark's hexagon appears and fills with honey while it is held;
     * at full it shows a plus, the page letting go will add.
     */
    private fun drawPullHint(canvas: Canvas) {
        val (dir, px) = PageTurn.direction(pullX, pullY) ?: return
        if (layout == null || gridCell == null || PageTurn.decide(px / pxPerUnit) != Turn.ADD) return
        val progress = if (pullReachedAt == 0L) 0f else ((android.os.SystemClock.uptimeMillis() - pullReachedAt).toFloat() / PULL_HOLD_MS).coerceIn(0f, 1f)
        val d = resources.displayMetrics.density
        val r = 34f * d
        // Clear of the system bars (the view runs under them); the top also has the throwaway button row.
        @Suppress("DEPRECATION") val bottom = rootWindowInsets?.systemWindowInsetBottom ?: 0
        @Suppress("DEPRECATION") val top = rootWindowInsets?.systemWindowInsetTop ?: 0
        val cx = when (dir) { Dir.LEFT -> r + 24f * d; Dir.RIGHT -> width - r - 24f * d; else -> width / 2f }
        val cy = when (dir) { Dir.UP -> top + 88f * d + r; Dir.DOWN -> height - bottom - 96f * d - r; else -> height / 2f }
        val hex = hexagonPath(cx, cy, r)
        val honey = 0xFFE6A21E.toInt()
        val onHoney = 0xFF1F1600.toInt()
        pullHexFill.style = Paint.Style.FILL
        pullHexFill.color = if (darkPage) 0xD91E1B24.toInt() else 0xD9FFFFFF.toInt()
        canvas.drawPath(hex, pullHexFill)
        if (progress > 0f) {
            canvas.save()
            canvas.clipPath(hex)
            pullHexFill.color = honey
            canvas.drawRect(cx - r, cy + r - 2f * r * progress, cx + r, cy + r, pullHexFill)
            canvas.restore()
        }
        pullHexLine.color = honey
        pullHexLine.strokeWidth = 2.5f * d
        canvas.drawPath(hex, pullHexLine)
        if (progress >= 1f) {
            pullHexLine.color = onHoney
            pullHexLine.strokeWidth = 2.8f * d
            val arm = r * 0.36f
            canvas.drawLine(cx - arm, cy, cx + arm, cy, pullHexLine)
            canvas.drawLine(cx, cy - arm, cx, cy + arm, pullHexLine)
        } else pageLayer.postInvalidateOnAnimation() // so the honey climbs to full while the pull is held
    }

    private companion object {
        var copiedClip: Clip? = null
        const val PLUS_MIN_PX = 14f // an empty cell narrower than this is not drawn
        const val PLUS_DASH_PX = 70f // dashed outlines only on cells wider than this
        const val FLY_PAGE_PX = 640f // while flying, pages narrower than this use their picture (the picture is 600 wide, so the swap is not seen)
        const val SMALL_PAGE_PX = 560f // a page narrower than this on screen is drawn from its picture
        const val CACHE_PX = 600 // the width of that picture's sheet
        const val CACHE_PX_LONG = 360 // the same, for a notebook of over 60 pages
        const val PAGE_PIC_BYTES = 2_200_000 // about what one of those pictures takes (an A4 page at CACHE_PX)
        const val PAGE_CACHE_MIN = 80 * 1024 * 1024
        const val PAGE_CACHE_MAX = 160 * 1024 * 1024
        const val PDF_SMALL_PX = 512 // the PDF is drawn this wide for those small pictures (about 1.4 MB a page, so a long PDF's pages fit the PDF cache)
        const val BUILD_AHEAD_FROM = 32 // fewer strokes than this to build are built one by one, as they are drawn
        /** Each builder thread's own outline renderer: a renderer keeps a cache that is not safe to share between threads. */
        private val outlines = ThreadLocal.withInitial { CanvasStrokeRenderer.create(forcePathRendering = true) }
        /** Threads that build strokes for [buildAhead], shared by every canvas. */
        private val builders = java.util.concurrent.Executors.newFixedThreadPool(maxOf(2, Runtime.getRuntime().availableProcessors() - 1)) { r ->
            Thread(r, "stroke builder").apply { isDaemon = true }
        }
        const val CHEAP_STROKES = 40 // a page with more strokes than this is drawn with plain lines for its picture
        const val CACHE_MS = 6L // the most time a frame spends making page pictures once it has made one
        const val HANDLE_PX = 36f
        const val ROTATE_STEM_PX = 56f
        const val PULL_SHIFT = 0.4f // how much of a pull the surface follows
        const val CARRY_HOLD_MS = 500L // a finger held this long on a page, seen from afar, lifts it
        const val PEN_QUIET_MS = 1500L // a finger tap this soon after the pen is taken for a palm
        const val MIN_CHART_W = 3000f // a chart box at least 30 mm by 20 mm
        const val MIN_CHART_H = 2000f
        const val TAP_PX = 10.0 // a touch that moved less than this on screen is a tap
        const val PULL_HOLD_MS = 400L // a pull must be held this long past its distance before letting go adds a page
        const val PEEK = 0.12 // after a page is added the view slides this share of the screen past the gap towards it
        const val AXIS_SLOP_PX = 6.0 // a locked drag picks its direction once it has moved this far
        const val GRID_MIN_PERCENT = 90 // locked scrolling is for a page about fitted to the screen (90 to 105%); zoomed out or in further, the scroll is free
        const val GRID_MAX_PERCENT = 105
        const val ZOOMED_OUT_PERCENT = 90 // below this the pages are seen from afar, and a tap on one zooms into it
        const val SLIDE_MIN_PX = 8.0 // a finger gesture that moved sideways less than this does not settle onto a page
        const val TEXT_MIN_WIDTH = 1000f // a dragged box narrower than 10 mm is not a box
        const val TEXT_SIZE = 400f // text 4 mm high
        const val CORNER_INSET_PX = 26f // a rectangle's corner-radius handle sits this far in from the corner, clear of the resize handle
        const val SNAP_PX = 24f // right-angle connectors line up with their neighbours within this many screen pixels
        const val BEND_REACH_PX = 80f // a tap this close (on screen) to a connector's line adds a bend point on it
        const val CONNECT_SNAP = 500f // a connector end this close (5 mm) to the middle of a side lands on it
        const val CONNECT_REACH = 600f // a pen this close (6 mm) to a shape aims a connector at it, and to a side's middle picks that side
        const val SHAPE_MIN = 300f // a dragged shape smaller than 3 mm either way is not one
        const val SHAPE_PAD = 200f // room between a shape's edge and its text, 2 mm
    }
}
