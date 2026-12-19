package app.styli.ink

import android.graphics.Canvas
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Typeface
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.sin
import kotlin.math.sqrt

// Engraved star chart: paper, graticule, ink specks, dotted topic rings, double-rule frame.
object NexusSky {
    val CHART_RINGS = intArrayOf(240, 480, 720, 960, 1200)

    const val DOTTED_RING = 2

    // The rim of the plate, outside the outer circle, in map units (it zooms with the map): a degree scale, a band of
    // alternating blocks every 5 degrees, the 24 hours in Roman numerals, and a double rule round it all.
    object RIM {
        const val ticks = 18
        const val blocks = 26
        const val hours = 62
        const val rule = 66
    }

    private val ROMAN = arrayOf(
        "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII", "XIII", "XIV", "XV", "XVI",
        "XVII", "XVIII", "XIX", "XX", "XXI", "XXII", "XXIII", "XXIV",
    )

    data class Speck(val x: Double, val y: Double, val r: Double, val a: Double)

    data class Ring(val x: Float, val y: Float, val r: Float, val color: Int?)

    // Built on first draw so touching NexusSky off-device (unit tests) stays clear of android.graphics.
    private val stroke: Paint by lazy(LazyThreadSafetyMode.NONE) {
        Paint().apply {
            isAntiAlias = true
            style = Paint.Style.STROKE
            strokeWidth = 1f
        }
    }
    private val fill: Paint by lazy(LazyThreadSafetyMode.NONE) {
        Paint().apply {
            isAntiAlias = true
            style = Paint.Style.FILL
        }
    }
    private val glyph: Paint by lazy(LazyThreadSafetyMode.NONE) {
        Paint().apply {
            isAntiAlias = true
            style = Paint.Style.FILL
            textAlign = Paint.Align.CENTER
        }
    }
    private val path: Path by lazy(LazyThreadSafetyMode.NONE) { Path() }
    private val oval: RectF by lazy(LazyThreadSafetyMode.NONE) { RectF() }
    private val speckPaths: ArrayList<Path> by lazy(LazyThreadSafetyMode.NONE) { ArrayList() }
    private val dotsDash: DashPathEffect by lazy(LazyThreadSafetyMode.NONE) { DashPathEffect(floatArrayOf(1f, 5f), 0f) }
    private val ringDash: DashPathEffect by lazy(LazyThreadSafetyMode.NONE) { DashPathEffect(floatArrayOf(2f, 4f), 0f) }

    fun speckField(seed: Int, count: Int, spread: Double): List<Speck> {
        var a = seed
        fun rand(): Double {
            a += 0x6d2b79f5
            var t = a
            t = (t xor (t ushr 15)) * (t or 1)
            t = t xor (t + (t xor (t ushr 7)) * (t or 61))
            return ((t xor (t ushr 14)).toLong() and 0xffffffffL) / 4294967296.0
        }
        val n = if (count > 0) count else 0
        val reach = if (spread > 0) spread else 0.0
        val out = ArrayList<Speck>(n)
        for (i in 0 until n) {
            val radius = reach * sqrt(rand())
            val angle = rand() * 2 * Math.PI
            out.add(
                Speck(
                    x = cos(angle) * radius,
                    y = sin(angle) * radius,
                    r = 0.5 + rand() * 1.1,
                    a = 0.18 + rand() * 0.37,
                )
            )
        }
        return out
    }

    fun drawChart(
        c: Canvas,
        w: Float,
        h: Float,
        paper: Int,
        line: Int,
        dark: Boolean,
        cx: Float,
        cy: Float,
        scale: Float,
        specks: List<Speck>,
        rings: List<Ring>,
        font: Typeface,
        framed: Boolean = true, // false: the chart runs to the edges with no plate or frame (the home screen widget)
    ) {
        if (!(w > 0f) || !(h > 0f)) return

        // The plate's corners: rounded like the iPhone's own frame, so the chart's square edges do not look alien on it.
        val r = minOf(48f, minOf(w, h) / 3f)
        fill.color = rgba(paper, 1.0)
        if (framed) c.drawRoundRect(0f, 0f, w, h, r, r, fill) else c.drawRect(0f, 0f, w, h, fill)

        // The chart stays inside its frame, as on a printed plate.
        c.save()
        if (framed) c.clipPath(Path().apply { addRoundRect(12f, 12f, w - 12f, h - 12f, r, r, Path.Direction.CW) }) // Android takes right and bottom, the web width and height
        else c.clipRect(0f, 0f, w, h)
        stroke.pathEffect = null
        stroke.strokeWidth = 1f
        stroke.color = rgba(line, if (dark) 0.14 else 0.2)
        for (i in CHART_RINGS.indices) {
            if (i == DOTTED_RING) {
                stroke.pathEffect = dotsDash
                stroke.strokeCap = Paint.Cap.ROUND
            }
            path.reset()
            path.addCircle(cx, cy, CHART_RINGS[i] * scale, Path.Direction.CW)
            c.drawPath(path, stroke)
            if (i == DOTTED_RING) stroke.pathEffect = null
        }

        val outer = CHART_RINGS[CHART_RINGS.size - 1] * scale
        val outerD = outer.toDouble()
        path.reset()
        for (i in 0 until 12) {
            val angle = i * Math.PI / 6
            path.moveTo(cx, cy)
            path.lineTo(cx + (cos(angle) * outerD).toFloat(), cy + (sin(angle) * outerD).toFloat())
        }
        c.drawPath(path, stroke)
        rim(c, cx, cy, outer, scale, line, dark, font)
        ecliptic(c, cx, cy, outer, line, dark)

        // Specks share one path per (rounded) brightness: a handful of fills, not one per speck.
        val levels = LinkedHashMap<Int, Path>()
        var taken = 0
        for (s in specks) {
            val x = cx + (s.x * scale).toFloat()
            val y = cy + (s.y * scale).toFloat()
            if (x < -4f || x > w + 4f || y < -4f || y > h + 4f) continue
            val a = Math.round(s.a * (if (dark) 0.8 else 1.0) * 10).toInt()
            var pts = levels[a]
            if (pts == null) {
                pts = if (taken < speckPaths.size) speckPaths[taken] else Path().also { speckPaths.add(it) }
                pts.reset()
                taken++
                levels[a] = pts
            }
            pts.addCircle(x, y, s.r.toFloat(), Path.Direction.CW)
        }
        for ((a, pts) in levels) {
            fill.color = rgba(line, a / 10.0)
            c.drawPath(pts, fill)
        }

        stroke.strokeWidth = 1f
        stroke.pathEffect = ringDash
        for (ring in rings) {
            if (!(ring.r > 0f)) continue
            stroke.color = rgba(ring.color ?: line, if (dark) 0.45 else 0.55)
            path.reset()
            path.addCircle(ring.x, ring.y, ring.r, Path.Direction.CW)
            c.drawPath(path, stroke)
        }
        stroke.pathEffect = null
        c.restore()
        if (!framed) return

        stroke.color = rgba(line, 0.5)
        stroke.strokeWidth = 1.5f
        c.drawRoundRect(8f, 8f, w - 8f, h - 8f, r, r, stroke)
        stroke.strokeWidth = 0.75f
        c.drawRoundRect(12f, 12f, w - 12f, h - 12f, r, r, stroke)
    }

    // Fine meridians every 15 degrees between the first circle and the rim, the degree scale and the rim's circles.
    private fun rim(
        c: Canvas,
        cx: Float,
        cy: Float,
        outer: Float,
        scale: Float,
        line: Int,
        dark: Boolean,
        font: Typeface,
    ) {
        val x = cx.toDouble()
        val y = cy.toDouble()
        val o = outer.toDouble()
        val s = scale.toDouble()
        fun k(u: Double): Double = o + u * s
        fun atX(r: Double, a: Double): Float = (x + cos(a) * r).toFloat()
        fun atY(r: Double, a: Double): Float = (y + sin(a) * r).toFloat()
        fun ring(r: Double) = path.addCircle(cx, cy, r.toFloat(), Path.Direction.CW)

        val inner = (CHART_RINGS[0] * scale).toDouble()
        stroke.color = rgba(line, if (dark) 0.08 else 0.11)
        path.reset()
        for (i in 0 until 24) {
            if (i % 2 == 0) continue // the 12 spokes already cover every other one
            val a = i * Math.PI / 12
            path.moveTo(atX(inner, a), atY(inner, a))
            path.lineTo(atX(o, a), atY(o, a))
        }
        c.drawPath(path, stroke)

        stroke.color = rgba(line, if (dark) 0.3 else 0.42)
        path.reset()
        ring(k(RIM.ticks.toDouble()))
        ring(k(RIM.blocks.toDouble()))
        ring(k(RIM.hours.toDouble()))
        ring(k(RIM.rule.toDouble()))
        if (scale * 6 > 1.5f) { // a degree scale too fine to see is left out
            for (d in 0 until 360) {
                val a = d * Math.PI / 180
                val len = if (d % 10 == 0) RIM.ticks else if (d % 5 == 0) 10 else 5
                path.moveTo(atX(o, a), atY(o, a))
                path.lineTo(atX(k(len.toDouble()), a), atY(k(len.toDouble()), a))
            }
        }
        for (i in 0 until 24) { // the hour band's divisions, halfway between numerals
            val a = (i + 0.5) * Math.PI / 12
            path.moveTo(atX(k(RIM.blocks.toDouble()), a), atY(k(RIM.blocks.toDouble()), a))
            path.lineTo(atX(k(RIM.hours.toDouble()), a), atY(k(RIM.hours.toDouble()), a))
        }
        c.drawPath(path, stroke)

        fill.color = rgba(line, if (dark) 0.22 else 0.3)
        path.reset()
        for (i in 0 until 72 step 2) {
            val a0 = i * Math.PI / 36
            val a1 = (i + 1) * Math.PI / 36
            val ticks = k(RIM.ticks.toDouble()).toFloat()
            val blocks = k(RIM.blocks.toDouble()).toFloat()
            path.moveTo(atX(ticks.toDouble(), a0), atY(ticks.toDouble(), a0))
            oval.set(cx - blocks, cy - blocks, cx + blocks, cy + blocks)
            path.arcTo(oval, deg(a0), 5f)
            oval.set(cx - ticks, cy - ticks, cx + ticks, cy + ticks)
            path.arcTo(oval, deg(a1), -5f)
        }
        c.drawPath(path, fill)

        val size = 24 * scale
        if (size < 5f) return // numerals too small to read are left out
        glyph.color = rgba(line, if (dark) 0.5 else 0.62)
        glyph.textSize = size
        glyph.typeface = font
        glyph.textAlign = Paint.Align.CENTER
        val base = -(glyph.descent() + glyph.ascent()) / 2f
        val mid = k((RIM.blocks + RIM.hours) / 2.0)
        for (i in 0 until 24) {
            val a = i * Math.PI / 12 - Math.PI / 2 // I at the top, running clockwise
            c.save()
            c.translate(atX(mid, a), atY(mid, a))
            c.rotate(deg(a + Math.PI / 2))
            c.drawText(ROMAN[i], 0f, base, glyph)
            c.restore()
        }
    }

    // The ecliptic: an off-centre circle in a double rule with a tick every 10 degrees, as on an old hemisphere plate.
    private fun ecliptic(c: Canvas, cx: Float, cy: Float, outer: Float, line: Int, dark: Boolean) {
        val ex = cx + outer * 0.2f
        val ey = cy - outer * 0.08f
        val r = (outer * 0.8f).toDouble()
        val gap = max(1.5, outer.toDouble() * 0.004)
        stroke.color = rgba(line, if (dark) 0.16 else 0.22)
        path.reset()
        path.addCircle(ex, ey, r.toFloat(), Path.Direction.CW)
        path.addCircle(ex, ey, (r + gap).toFloat(), Path.Direction.CW)
        for (d in 0 until 360 step 10) {
            val a = d * Math.PI / 180
            path.moveTo(ex + (cos(a) * r).toFloat(), ey + (sin(a) * r).toFloat())
            path.lineTo(ex + (cos(a) * (r + gap)).toFloat(), ey + (sin(a) * (r + gap)).toFloat())
        }
        c.drawPath(path, stroke)
    }

    private fun deg(rad: Double): Float = (rad * 180.0 / Math.PI).toFloat()

    // The JS rgba(c, a) becomes the colour with alpha a*255.
    private fun rgba(color: Int, a: Double): Int {
        val alpha = Math.round(a * 255).toInt().coerceIn(0, 255)
        return (color and 0x00FFFFFF) or (alpha shl 24)
    }
}
