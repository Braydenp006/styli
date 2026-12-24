package app.styli.ink

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.Matrix
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Line icons on a 24 grid, 1.5 stroke, rounded caps and joins (the design system's style; Lucide is not bundled yet). */
enum class Ic { LIBRARY, NEXUS, ROUTE, MIC, STYLUS, TRASH, SETTINGS, PLUS, PIN, CHEVRON, GRIP, LINES }

/** The logo's bone stylus as a 24-grid outline (made from design/logos' stylus): a new notebook. */
private const val STYLUS = "M3.00 21.00L4.31 17.50L11.94 9.86C12.65 9.16 12.58 8.23 12.71 7.68C12.38 6.79 12.77 5.79 13.61 5.35C14.46 4.91 15.50 5.16 16.05 5.94C16.19 6.65 18.06 7.10 18.76 7.25C19.54 7.79 19.80 8.83 19.36 9.68C18.92 10.53 17.92 10.91 17.02 10.59C15.77 11.42 14.84 11.35 14.14 12.06L6.50 19.69Z"

@Composable
fun StyIcon(ic: Ic, color: Color, size: Dp = 24.dp, bold: Boolean = false) { // bold: the section in use
    Canvas(Modifier.size(size)) {
        val k = this.size.width / 24f
        val st = Stroke((if (bold) 2f else 1.5f) * k, cap = StrokeCap.Round, join = StrokeJoin.Round)
        fun p(x: Float, y: Float) = Offset(x * k, y * k)
        fun line(a: Offset, b: Offset) = drawLine(color, a, b, st.width, StrokeCap.Round)
        when (ic) {
            Ic.PIN -> { // a pushpin
                drawRoundRect(color, p(8f, 3f), Size(8f * k, 8f * k), CornerRadius(2f * k), style = st)
                line(p(6f, 11f), p(18f, 11f)); line(p(12f, 11f), p(12f, 21f))
            }
            Ic.CHEVRON -> { line(p(9f, 6f), p(15f, 12f)); line(p(15f, 12f), p(9f, 18f)) } // points right
            Ic.PLUS -> { line(p(12f, 5f), p(12f, 19f)); line(p(5f, 12f), p(19f, 12f)) }
            Ic.LIBRARY -> { // three books on a shelf, the last leaning, as the iPhone's
                drawRoundRect(color, p(3f, 5f), Size(4.5f * k, 15f * k), CornerRadius(1.2f * k), style = st)
                drawRoundRect(color, p(7.5f, 3f), Size(5f * k, 17f * k), CornerRadius(1.2f * k), style = st)
                val leaning = Path().apply { moveTo(13.6f * k, 6.6f * k); lineTo(17.3f * k, 5.6f * k); lineTo(21f * k, 18.9f * k); lineTo(17.3f * k, 19.9f * k); close() }
                drawPath(leaning, color, style = st)
                line(p(7.5f, 7f), p(12.5f, 7f)); line(p(3f, 16.5f), p(7.5f, 16.5f))
            }
            Ic.NEXUS -> { // three notes joined by dotted lines
                val dots = Stroke(st.width, cap = StrokeCap.Round, pathEffect = androidx.compose.ui.graphics.PathEffect.dashPathEffect(floatArrayOf(0.1f, 3f * k), 0f))
                for ((a, b) in listOf(p(10.5f, 8f) to p(6.5f, 15f), p(13.5f, 8f) to p(17.5f, 15f), p(8.5f, 18f) to p(15.5f, 18f)))
                    drawLine(color, a, b, dots.width, StrokeCap.Round, dots.pathEffect)
                for (c in listOf(p(12f, 5.5f), p(5.2f, 18f), p(18.8f, 18f))) drawCircle(color, 2.7f * k, c, style = st)
            }
            Ic.ROUTE -> { // a winding path between two stops (paths in the Nexus)
                val route = Path().apply { moveTo(7f * k, 18f * k); cubicTo(18f * k, 18f * k, 6f * k, 11f * k, 17f * k, 6f * k) }
                drawPath(route, color, style = st)
                drawCircle(color, 2f * k, p(6f, 18f), style = st); drawCircle(color, 2f * k, p(18f, 6f), style = st)
            }
            Ic.STYLUS -> { // the logo's bone stylus: a new notebook
                val stylus = PathParser().parsePathString(STYLUS).toPath()
                stylus.transform(Matrix().apply { scale(k, k) })
                drawPath(stylus, color, style = st)
            }
            Ic.MIC -> { // straight sound bars, tallest in the middle, as the iPhone's Audire icon
                listOf(3f to 2f, 6f to 4.5f, 9f to 3f, 12f to 7.5f, 15f to 4f, 18f to 5.5f, 21f to 2.5f).forEach { (x, h) ->
                    line(p(x, 12f - h), p(x, 12f + h))
                }
            }
            Ic.TRASH -> { // a ribbed bin
                line(p(4f, 6.5f), p(20f, 6.5f))
                val lid = Path().apply { moveTo(9f * k, 6.5f * k); lineTo(9f * k, 4.8f * k); quadraticTo(9f * k, 3.4f * k, 10.4f * k, 3.4f * k); lineTo(13.6f * k, 3.4f * k); quadraticTo(15f * k, 3.4f * k, 15f * k, 4.8f * k); lineTo(15f * k, 6.5f * k) }
                val body = Path().apply { moveTo(5.8f * k, 6.5f * k); lineTo(6.7f * k, 19f * k); quadraticTo(6.9f * k, 20.8f * k, 8.6f * k, 20.8f * k); lineTo(15.4f * k, 20.8f * k); quadraticTo(17.1f * k, 20.8f * k, 17.3f * k, 19f * k); lineTo(18.2f * k, 6.5f * k) }
                drawPath(lid, color, style = st); drawPath(body, color, style = st)
                line(p(9.4f, 10f), p(9.8f, 17.3f)); line(p(12f, 10f), p(12f, 17.3f)); line(p(14.6f, 10f), p(14.2f, 17.3f))
            }
            Ic.LINES -> { line(p(4f, 7f), p(20f, 7f)); line(p(4f, 12f), p(16.5f, 12f)); line(p(4f, 17f), p(12f, 17f)) } // the logo's written lines: a Markdown note
            Ic.GRIP -> { line(p(5f, 8f), p(19f, 8f)); line(p(5f, 12f), p(19f, 12f)); line(p(5f, 16f), p(19f, 16f)) }
            Ic.SETTINGS -> { // a gear of eight soft teeth
                val gear = Path().apply {
                    for (i in 0 until 192) {
                        val a = i / 192.0 * 2 * Math.PI
                        val r = 8.3 + 1.25 * (kotlin.math.cos(8 * a) * 1.8).coerceIn(-1.0, 1.0)
                        val x = (12 + r * kotlin.math.sin(a)).toFloat() * k; val y = (12 - r * kotlin.math.cos(a)).toFloat() * k
                        if (i == 0) moveTo(x, y) else lineTo(x, y)
                    }
                    close()
                }
                drawPath(gear, color, style = st); drawCircle(color, 3.3f * k, p(12f, 12f), style = st)
            }
        }
    }
}

/** A filled folder in [color]: a back with a tab, and a lighter front. */
@Composable
fun FolderIcon(color: Color, modifier: Modifier) {
    // A bound portfolio (2026-12-15, option F): the cover in the folder's colour, a darker spine, and at tile size the
    // pages showing at the top and a tie. Drawn on a 100 by 76 grid.
    val sty = LocalSty.current
    Canvas(modifier) {
        val sx = size.width / 100f; val sy = size.height / 76f
        val dark = lerp(color, Color.Black, 0.28f)
        fun box(c: Color, x: Float, y: Float, w: Float, h: Float, r: Float) = drawRoundRect(c, Offset(x * sx, y * sy), Size(w * sx, h * sy), CornerRadius(r * sx))
        if (size.width < 40.dp.toPx()) { // row size: the cover and its spine
            box(color, 4f, 6f, 92f, 68f, 8f); box(dark, 4f, 6f, 20f, 68f, 8f)
            return@Canvas
        }
        box(sty.raise, 10f, 2f, 84f, 66f, 5f)
        drawRoundRect(sty.borderStrong, Offset(10 * sx, 2 * sy), Size(84 * sx, 66 * sy), CornerRadius(5 * sx), style = androidx.compose.ui.graphics.drawscope.Stroke(1.5f * sx))
        box(color, 4f, 8f, 88f, 66f, 6f)
        box(dark, 4f, 8f, 14f, 66f, 6f)
        box(dark, 80f, 38.5f, 12f, 5f, 2.5f) // the tie
        drawCircle(sty.surface, 4 * sx, Offset(80 * sx, 41 * sy))
    }
}

/** The two-line menu icon; when [open] the lines swing across each other into an X. */
@Composable
fun MenuIcon(open: Boolean, color: Color, size: Dp = 24.dp) {
    val t by androidx.compose.animation.core.animateFloatAsState(if (open) 1f else 0f, androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow), label = "menu")
    Canvas(Modifier.size(size)) {
        val k = this.size.width / 24f
        for (sign in listOf(-1f, 1f)) { // the upper line swings one way, the lower the other
            val cy = (12f + sign * 3f * (1f - t)) * k
            val a = Math.toRadians((sign * -45.0 * t)).toFloat()
            val dx = 8f * k * kotlin.math.cos(a); val dy = 8f * k * kotlin.math.sin(a)
            drawLine(color, Offset(12f * k - dx, cy - dy), Offset(12f * k + dx, cy + dy), 1.5f * k, StrokeCap.Round)
        }
    }
}

/**
 * A honeycomb hexagon, point up, centred on (cx, cy) with corner radius [r]: the selection mark's shape, with slightly
 * rounded corners (2026-12-15): each corner is cut a fifth of the way along both sides and bent round.
 */
fun hexagonPath(cx: Float, cy: Float, r: Float): android.graphics.Path {
    val v = (0 until 6).map { i -> val a = Math.toRadians(-90.0 + 60.0 * i); floatArrayOf(cx + r * Math.cos(a).toFloat(), cy + r * Math.sin(a).toFloat()) }
    fun toward(a: FloatArray, b: FloatArray) = floatArrayOf(a[0] + (b[0] - a[0]) * 0.2f, a[1] + (b[1] - a[1]) * 0.2f)
    return android.graphics.Path().apply {
        val s = toward(v[0], v[5]); moveTo(s[0], s[1])
        for (i in 0 until 6) {
            val n = v[(i + 1) % 6]; val b = toward(v[i], n); val a = toward(n, v[i])
            quadTo(v[i][0], v[i][1], b[0], b[1]); lineTo(a[0], a[1])
        }
        close()
    }
}

/** The tick inside a picked hexagon centred on (cx, cy) with radius [r]. */
inline fun hexTick(cx: Float, cy: Float, r: Float, to: (Float, Float, Boolean) -> Unit) {
    to(cx - r * 0.42f, cy + r * 0.02f, true); to(cx - r * 0.1f, cy + r * 0.34f, false); to(cx + r * 0.45f, cy - r * 0.3f, false)
}
