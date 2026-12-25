package app.styli.ink

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.sin

/** Scribble to erase: telling a scribble from writing, and which strokes it rubs out. Everything is in page units. */
object ScribbleGeometry {
    private const val PASSES = 5 // a scribble goes back and forth at least this many times
    private const val MIN_ACROSS = 300.0 // and its passes are at least 3 mm long
    private const val TIGHT = 0.3 // each pass moves on by less than this share of its length; joined-up letters move on by more
    private const val COVERED = 0.6 // this much of a stroke has to be under the scribble for it to go

    /**
     * How far from its line a scribble rubs out, or null when [pts] is writing. A scribble runs over the same ground again
     * and again: along some direction it makes several full passes and hardly moves on between them.
     */
    fun reach(pts: List<Pt>): Double? {
        if (pts.size < 8) return null
        for (k in 0 until 12) {
            val a = k * PI / 12
            val ux = cos(a); val uy = sin(a)
            val along = DoubleArray(pts.size) { pts[it].x * ux + pts[it].y * uy }
            val off = DoubleArray(pts.size) { pts[it].y * ux - pts[it].x * uy }
            val across = along.max() - along.min()
            val drift = off.max() - off.min()
            if (across < MIN_ACROSS) continue
            // Full passes only: a turn counts once the pen has come back a good part of the way.
            var n = 0
            var dir = 0
            var end = along[0] // the furthest the pass in hand has got
            for (v in along) {
                if (dir == 0) { if (abs(v - end) > across * 0.5) { n = 1; dir = if (v > end) 1 else -1; end = v } }
                else if ((v - end) * dir > 0) end = v
                else if ((end - v) * dir > across * 0.5) { n++; dir = -dir; end = v }
            }
            if (n >= PASSES && drift <= TIGHT * across * n) return (drift / n).coerceIn(40.0, 150.0)
        }
        return null
    }

    /**
     * The strokes of [items] that the scribble [pts] rubs out: the ones it runs across and mostly covers. Empty when [pts]
     * is writing, or a scribble over nothing.
     */
    fun hits(pts: List<Pt>, items: List<Item>): Set<String> {
        val reach = reach(pts) ?: return emptySet()
        val l = pts.minOf { it.x }; val r = pts.maxOf { it.x }; val t = pts.minOf { it.y }; val b = pts.maxOf { it.y }
        return items.filter { item ->
            if (item.pts.isEmpty()) return@filter false
            val d = (reach + item.width / 2.0).toFloat()
            val il = item.pts.minOf { it.x }; val ir = item.pts.maxOf { it.x }; val top = item.pts.minOf { it.y }; val ib = item.pts.maxOf { it.y }
            if (il > r + d || ir < l - d || top > b + d || ib < t - d) return@filter false
            val dots = spread(item.pts, 48)
            if (dots.count { EraseGeometry.hits(pts, it.x, it.y, d) } < COVERED * dots.size) return@filter false
            hypot(ir - il, ib - top) < 150f || crosses(pts, item.pts) // a dot is too small to run across
        }.map { it.id }.toSet()
    }

    /** [n] points evenly spaced along the path (a stroke's own points bunch up where the pen was slow). */
    private fun spread(pts: List<Pt>, n: Int): List<Pt> {
        var total = 0f
        for (i in 1 until pts.size) total += hypot(pts[i].x - pts[i - 1].x, pts[i].y - pts[i - 1].y)
        if (total <= 0f) return listOf(pts[0])
        val out = arrayListOf(pts[0])
        val step = maxOf(total / n, 0.001f)
        var next = step
        var at = 0f
        for (i in 1 until pts.size) {
            val a = pts[i - 1]; val b = pts[i]
            val len = hypot(b.x - a.x, b.y - a.y)
            while (len > 0f && next <= at + len && out.size <= n) {
                val f = (next - at) / len
                out.add(Pt(a.x + (b.x - a.x) * f, a.y + (b.y - a.y) * f, 0, 1f))
                next += step
            }
            at += len
        }
        return out
    }

    private fun crosses(p: List<Pt>, q: List<Pt>): Boolean {
        fun side(a: Pt, b: Pt, c: Pt) = (b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x)
        for (i in 1 until p.size) {
            val a = p[i - 1]; val b = p[i]
            for (j in 1 until q.size) {
                val c = q[j - 1]; val d = q[j]
                if (maxOf(a.x, b.x) < minOf(c.x, d.x) || maxOf(c.x, d.x) < minOf(a.x, b.x) || maxOf(a.y, b.y) < minOf(c.y, d.y) || maxOf(c.y, d.y) < minOf(a.y, b.y)) continue
                if ((side(a, b, c) > 0) != (side(a, b, d) > 0) && (side(c, d, a) > 0) != (side(c, d, b) > 0)) return true
            }
        }
        return false
    }
}
