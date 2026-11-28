package app.styli.ink

import android.graphics.Canvas
import android.graphics.Paint
import app.styli.ink.proto.Template
import kotlin.math.ceil
import kotlin.math.floor
import kotlin.math.max
import kotlin.math.min

/**
 * The paper behind the ink: the styles to choose from, their names, and how each is drawn. One drawing routine serves the page
 * itself and the small pictures in the page settings, so the pictures show exactly what the page will look like.
 * Sizes are in page units (0.01 mm).
 */
object Paper {
    /** In the order the page settings show them. */
    val STYLES = listOf(
        Template.TEMPLATE_BLANK, Template.TEMPLATE_LINED_NARROW, Template.TEMPLATE_LINED, Template.TEMPLATE_LINED_WIDE,
        Template.TEMPLATE_GRID, Template.TEMPLATE_GRID_MEDIUM, Template.TEMPLATE_GRID_LARGE,
        Template.TEMPLATE_DOTS_SMALL, Template.TEMPLATE_DOTS, Template.TEMPLATE_ISO_DOTS,
        Template.TEMPLATE_CORNELL, Template.TEMPLATE_MUSIC, Template.TEMPLATE_TODO,
    )

    /** What a new note starts on: the 7 mm grid (the 5 mm one was too tight to write on). */
    val NEW_NOTE = Template.TEMPLATE_GRID_MEDIUM

    fun label(t: Template) = when (t) {
        Template.TEMPLATE_LINED_NARROW -> "Narrow lines"; Template.TEMPLATE_LINED -> "Lined"; Template.TEMPLATE_LINED_WIDE -> "Wide lines"
        Template.TEMPLATE_GRID -> "Small grid"; Template.TEMPLATE_GRID_MEDIUM -> "Grid"; Template.TEMPLATE_GRID_LARGE -> "Large grid"
        Template.TEMPLATE_DOTS_SMALL -> "Small dots"; Template.TEMPLATE_DOTS -> "Dots"; Template.TEMPLATE_ISO_DOTS -> "Isometric dots"
        Template.TEMPLATE_CORNELL -> "Cornell notes"; Template.TEMPLATE_MUSIC -> "Music staff"; Template.TEMPLATE_TODO -> "To-do list"
        else -> "Blank"
    }

    /** The gap between lines or dots, for the styles that are a plain row or grid; 0 for the others. */
    fun step(t: Template) = when (t) {
        Template.TEMPLATE_LINED_NARROW -> 600; Template.TEMPLATE_LINED -> 800; Template.TEMPLATE_LINED_WIDE -> 1000
        Template.TEMPLATE_GRID -> 500; Template.TEMPLATE_GRID_MEDIUM -> 700; Template.TEMPLATE_GRID_LARGE -> 1000
        Template.TEMPLATE_DOTS_SMALL -> 500; Template.TEMPLATE_DOTS -> 700; Template.TEMPLATE_ISO_DOTS -> 700
        else -> 0
    }

    const val DARK_PAGE = 0xFF1C1C1E.toInt() // the dark sheet (the page in dark mode)
    const val DARK_DESK = 0xFF0E0E10.toInt() // the desk round the pages in dark mode, a little darker

    /** The colour of a page's paper: [color] (opaque ARGB) when one was set, otherwise white, or the dark page when the app is dark. */
    fun fill(color: Int, systemDark: Boolean) = if (color != 0) color else if (systemDark) DARK_PAGE else android.graphics.Color.WHITE

    /** True when [fill] is dark enough that black ink is drawn white on it. */
    fun isDark(fill: Int): Boolean {
        val r = fill shr 16 and 0xFF; val g = fill shr 8 and 0xFF; val b = fill and 0xFF
        return 0.299 * r + 0.587 * g + 0.114 * b < 128
    }

    private const val LINED_TOP = 1600 // 16 mm of space above the first line of a lined page
    private const val MAX_DOTS = 20000

    private fun rule(dark: Boolean) = if (dark) 0xFF2B3850.toInt() else 0xFFC3D3EA.toInt() // the blue of ruled paper
    private fun grid(dark: Boolean) = if (dark) 0xFF3A3A3A.toInt() else 0xFFD5D5D5.toInt()
    private fun dot(dark: Boolean) = if (dark) 0xFF5A5A5A.toInt() else 0xFFB0B0B0.toInt()

    /**
     * Draws the paper of [t] for the part of a [pageW] by [pageH] page that shows ([vl], [vt])-([vr], [vb]) in page units, where a page unit
     * is [scale] pixels and the page's corner is at ([ox], [oy]) on [canvas]. [infinite] pages have no edges, so only what shows is drawn.
     * [paint] is only borrowed (its colour, width and cap are changed).
     */
    fun draw(
        canvas: Canvas, t: Template, pageW: Int, pageH: Int, infinite: Boolean, vl: Double, vt: Double, vr: Double, vb: Double,
        ox: Double, oy: Double, scale: Double, dark: Boolean, paint: Paint,
    ) {
        if (t == Template.TEMPLATE_BLANK) return
        val top = if (infinite) vt else max(vt, 0.0); val bottom = if (infinite) vb else min(vb, pageH.toDouble())
        val left = if (infinite) vl else max(vl, 0.0); val right = if (infinite) vr else min(vr, pageW.toDouble())
        fun sx(x: Double) = (ox + x * scale).toFloat()
        fun sy(y: Double) = (oy + y * scale).toFloat()
        fun h(y: Double, x0: Double = left, x1: Double = right) = canvas.drawLine(sx(x0), sy(y), sx(x1), sy(y), paint)
        fun v(x: Double, y0: Double = top, y1: Double = bottom) = canvas.drawLine(sx(x), sy(y0), sx(x), sy(y1), paint)
        paint.style = Paint.Style.STROKE; paint.strokeWidth = 1f; paint.strokeCap = Paint.Cap.BUTT
        val step = step(t)
        when (t) {
            Template.TEMPLATE_LINED, Template.TEMPLATE_LINED_NARROW, Template.TEMPLATE_LINED_WIDE -> {
                paint.color = rule(dark)
                val first = if (infinite) Int.MIN_VALUE.toDouble() else LINED_TOP.toDouble()
                for (y in PageGeometry.lines(max(top, first), bottom, step, LINED_TOP, scale)) h(y.toDouble())
            }
            Template.TEMPLATE_GRID, Template.TEMPLATE_GRID_MEDIUM, Template.TEMPLATE_GRID_LARGE -> {
                paint.color = grid(dark)
                for (y in PageGeometry.lines(top, bottom, step, 0, scale)) h(y.toDouble())
                for (x in PageGeometry.lines(left, right, step, 0, scale)) v(x.toDouble())
            }
            Template.TEMPLATE_DOTS, Template.TEMPLATE_DOTS_SMALL -> {
                val xs = PageGeometry.lines(left, right, step, 0, scale); val ys = PageGeometry.lines(top, bottom, step, 0, scale)
                if (xs.size.toLong() * ys.size <= MAX_DOTS) {
                    val pts = FloatArray(xs.size * ys.size * 2); var i = 0
                    for (y in ys) for (x in xs) { pts[i++] = sx(x.toDouble()); pts[i++] = sy(y.toDouble()) }
                    dots(canvas, pts, scale, dark, paint)
                }
            }
            Template.TEMPLATE_ISO_DOTS -> {
                val rowH = step * 0.8660254 // equilateral: the rows are closer than the dots in a row
                val first = ceil(top / rowH).toLong(); val last = floor(bottom / rowH).toLong()
                val xs = PageGeometry.lines(left - step, right, step, 0, scale)
                if (rowH * scale >= 4 && (last - first + 1) * xs.size <= MAX_DOTS) {
                    val pts = ArrayList<Float>()
                    for (r in first..last) for (x in xs) {
                        val px = x + if (r % 2L != 0L) step / 2.0 else 0.0
                        if (px in left..right) { pts.add(sx(px)); pts.add(sy(r * rowH)) }
                    }
                    dots(canvas, pts.toFloatArray(), scale, dark, paint)
                }
            }
            Template.TEMPLATE_CORNELL -> if (!infinite) {
                paint.color = rule(dark)
                val headY = 2500.0; val summaryY = pageH - 5000.0; val cueX = pageW * 0.3
                h(headY); h(summaryY); v(cueX, headY, summaryY)
                for (y in PageGeometry.lines(max(top, headY), min(bottom, summaryY), 800, 2500, scale)) if (y.toDouble() != headY) h(y.toDouble(), cueX, right)
            }
            Template.TEMPLATE_MUSIC -> {
                paint.color = grid(dark)
                val gap = 180.0; val pitch = 1700.0; val x0 = if (infinite) left else max(left, 1200.0); val x1 = if (infinite) right else min(right, pageW - 1200.0)
                val firstStave = floor((top - 4 * gap) / pitch).toLong(); val lastStave = ceil(bottom / pitch).toLong()
                if (gap * scale >= 2.5) for (s in firstStave..lastStave) {
                    val y0 = 2000.0 + s * pitch
                    if (!infinite && (y0 < 1000.0 || y0 + 4 * gap > pageH - 1000.0)) continue
                    for (k in 0..4) h(y0 + k * gap, x0, x1)
                }
            }
            Template.TEMPLATE_TODO -> {
                paint.color = rule(dark)
                val rows = PageGeometry.lines(max(top, if (infinite) Int.MIN_VALUE.toDouble() else LINED_TOP.toDouble()), bottom, 900, LINED_TOP, scale)
                val box = 350.0
                for (y in rows) {
                    h(y.toDouble(), max(left, 1500.0), right)
                    if (900 * scale >= 12) { // a box is only worth drawing when it is big enough to be one
                        val bx = 800.0; val by = y - box - 120.0
                        canvas.drawRect(sx(bx), sy(by), sx(bx + box), sy(by + box), paint)
                    }
                }
            }
            else -> {}
        }
    }

    private fun dots(canvas: Canvas, pts: FloatArray, scale: Double, dark: Boolean, paint: Paint) {
        paint.color = dot(dark); paint.strokeCap = Paint.Cap.ROUND; paint.strokeWidth = max(2f, (35 * scale).toFloat())
        canvas.drawPoints(pts, paint)
    }
}
