package app.styli.ink

// Pure camera maths for the Nexus canvas. A view draws a world point (wx, wy) at
// screen (width/2 + x + wx*scale, height/2 + y + wy*scale), so x and y are the
// world offset of the screen centre.

data class NexusView(val scale: Double, val x: Double, val y: Double)

object NexusCamera {
    // Focus animations run a little under the label fade so the label lands with the view.
    const val FOCUS_MS = 650
    const val LABEL_MS = 220

    // Cubic ease-in-out. Values outside 0..1 are clamped so a tween can be driven
    // past its ends without overshooting.
    fun easeInOut(t: Double): Double {
        val c = if (t <= 0.0) 0.0 else if (t >= 1.0) 1.0 else t
        return if (c < 0.5) 4 * c * c * c else 1 - Math.pow(-2 * c + 2, 3.0) / 2
    }

    // Tweens between two views. The scale moves geometrically so a zoom feels even
    // all the way through, and the world point under the screen centre moves in a
    // straight line, which keeps the pan linear in world space.
    fun tweenView(from: NexusView, to: NexusView, t: Double): NexusView {
        val e = easeInOut(t)
        if (e <= 0.0) return NexusView(from.scale, from.x, from.y)
        if (e >= 1.0) return NexusView(to.scale, to.x, to.y)
        val scale = from.scale * Math.pow(to.scale / from.scale, e)
        val fromX = -from.x / from.scale
        val fromY = -from.y / from.scale
        val toX = -to.x / to.scale
        val toY = -to.y / to.scale
        val cx = fromX + (toX - fromX) * e
        val cy = fromY + (toY - fromY) * e
        return NexusView(scale, -cx * scale, -cy * scale)
    }

    // The view that puts world point (px, py) at `scale`, `offsetX` pixels left of
    // the screen centre.
    fun focusView(px: Double, py: Double, scale: Double, offsetX: Double = 0.0): NexusView =
        NexusView(scale, -offsetX - px * scale, -py * scale)
}

/**
 * The view that fits the world points [xs], [ys] into a stage w by h (dp) with [pad] round them, centred [offsetX] left of
 * the stage's middle: how the Nexus shows a whole path when it is picked. One point is shown at scale 2; no points, null.
 */
fun fitPoints(xs: List<Double>, ys: List<Double>, w: Double, h: Double, pad: Double, offsetX: Double = 0.0): NexusView? {
    if (xs.isEmpty() || xs.size != ys.size || w <= 0 || h <= 0) return null
    val x0 = xs.min(); val x1 = xs.max(); val y0 = ys.min(); val y1 = ys.max()
    val room = Math.max(w - 2 * pad - 2 * Math.abs(offsetX), 1.0)
    val s = if (xs.size == 1) 2.0 else (0.85 * Math.min(room / Math.max(x1 - x0, 1.0), Math.max(h - 2 * pad, 1.0) / Math.max(y1 - y0, 1.0))).coerceIn(0.15, 3.0)
    return NexusCamera.focusView((x0 + x1) / 2, (y0 + y1) / 2, s, offsetX)
}
