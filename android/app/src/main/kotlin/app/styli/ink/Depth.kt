package app.styli.ink

import android.graphics.BlurMaskFilter
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.asAndroidPath
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * The three levels of depth from the design system (decided 2026-12-10): `Raised` for resting cards (with their border),
 * `Card` for things that float over the page, `Focal` for the one thing a screen is about. Each is a token in
 * `design/tokens.json` (shadow-raised, shadow-card, shadow-focal), written as CSS shadows; [StyDepth] holds the same values.
 */
enum class Depth { Raised, Card, Focal }

/** One CSS shadow layer: moved down [dy], blurred by [blur] (both CSS px, drawn as dp), in [argb]. */
internal data class ShadowLayer(val dy: Float, val blur: Float, val argb: Long)

/** A level's shadow layers, and the light line along the top edge that catches the light (CSS `inset 0 1px 0`). */
internal data class DepthSpec(val layers: List<ShadowLayer>, val topLine: Long? = null)

/** The shadow tokens, light and dark. CSS writes a colour #RRGGBBAA; here it is 0xAARRGGBB. Mirror the tokens, never invent. */
internal object StyDepth {
    private val light = mapOf(
        Depth.Raised to DepthSpec(listOf(ShadowLayer(1f, 2f, 0x1C1E1B17), ShadowLayer(3f, 10f, 0x1A1E1B17)), 0xB3FFFFFF),
        Depth.Card to DepthSpec(listOf(ShadowLayer(2f, 6f, 0x1F1E1B17), ShadowLayer(10f, 28f, 0x2E1E1B17)), 0xB3FFFFFF),
        Depth.Focal to DepthSpec(listOf(ShadowLayer(4f, 10f, 0x1A1E1B17), ShadowLayer(28f, 72f, 0x401E1B17)), 0xB3FFFFFF),
    )
    private val dark = mapOf(
        Depth.Raised to DepthSpec(listOf(ShadowLayer(1f, 2f, 0x80000000), ShadowLayer(3f, 10f, 0x59000000)), 0x14FFFFFF),
        Depth.Card to DepthSpec(listOf(ShadowLayer(4f, 14f, 0x80000000), ShadowLayer(14f, 36f, 0x66000000)), 0x1AFFFFFF),
        Depth.Focal to DepthSpec(listOf(ShadowLayer(12f, 32f, 0x99000000), ShadowLayer(32f, 80f, 0x73000000)), 0x1FFFFFFF),
    )

    fun spec(depth: Depth, dark: Boolean): DepthSpec = (if (dark) this.dark else light).getValue(depth)

    /**
     * Android's blur radius for a CSS blur. CSS blurs with a Gaussian of sigma = blur / 2; Android (Skia) turns a blur
     * radius r into sigma = 0.57735 r + 0.5, so r = (sigma - 0.5) / 0.57735.
     */
    fun blurRadius(cssBlur: Float): Float = ((cssBlur / 2f - 0.5f) / 0.57735f).coerceAtLeast(0.1f)

    /**
     * Android's own shadow for a level, for what Android draws in a window of its own (menus and dialogs): the window is cut
     * to its content, so a drawn shadow would be clipped there. The heights are picked to look like the tokens' larger layer.
     */
    fun elevation(depth: Depth): Dp = when (depth) { Depth.Raised -> 2.dp; Depth.Card -> 8.dp; Depth.Focal -> 24.dp }
}

/**
 * Draws a level of depth around this element, which is a [shape] (put it before the element's clip and background, so the
 * shadow is drawn underneath). The shadow spills outside the element: whatever holds it must not clip it.
 */
fun Modifier.styDepth(depth: Depth, shape: Shape): Modifier = composed {
    val spec = StyDepth.spec(depth, LocalSty.current.dark)
    drawBehind { spec.layers.forEach { shadow(it, shape) } }
        .then(spec.topLine?.let { line -> Modifier.drawWithContent { drawContent(); topLine(shape, Color(line)) } } ?: Modifier)
}

/**
 * Liquid glass for what floats over the page (the recording bar, the player): a see-through surface lit from the top, a
 * rim that is bright along the top edge, and the card depth. The shadow is drawn only outside the shape, so it does not
 * muddy the glass.
 */
fun Modifier.styGlass(shape: Shape): Modifier = composed {
    val sty = LocalSty.current
    val spec = StyDepth.spec(Depth.Card, sty.dark)
    val lit = Color.White.copy(alpha = if (sty.dark) 0.12f else 0.6f)
    val rim = Color.White.copy(alpha = if (sty.dark) 0.28f else 0.95f)
    drawBehind { clipPath(outlinePath(shape), ClipOp.Difference) { spec.layers.forEach { shadow(it, shape) } } }
        .clip(shape)
        .background(sty.surface.copy(alpha = if (sty.dark) 0.8f else 0.74f))
        .background(Brush.verticalGradient(0f to lit, 0.55f to Color.Transparent))
        .border(1.dp, Brush.verticalGradient(0f to rim, 0.6f to sty.border.copy(alpha = 0.7f)), shape)
}

/**
 * Soft depth (tokens shadow-soft and shadow-sunk, decided 2026-12-13): a flat face pushed out of the page by a light shadow
 * above-left and a dark one below-right, or sunk into it ([sunk]) while pressed, on or picked. No gradients. The face is
 * [fill], or `raise` when none is given. Every soft control keeps a hairline `border-strong` outline (decided 2026-12-15): the
 * face is barely lighter than the page, so the shadow alone vanishes in bright light. Put it before the element's padding;
 * whatever holds it must not clip the shadow.
 */
fun Modifier.stySoft(shape: Shape, sunk: Boolean = false, fill: Color? = null): Modifier = composed {
    val sty = LocalSty.current
    val face = fill ?: sty.raise
    val s = StySoft
    if (!sunk) softShadow(shape, sty.dark).clip(shape).background(face).border(1.dp, sty.borderStrong, shape)
    else clip(shape).background(face).border(1.dp, sty.borderStrong, shape).drawBehind {
        innerShadow(shape, 2f, 2f, if (sty.dark) 6f else 5f, if (sty.dark) s.SUNK_SHADE_DARK else s.SUNK_SHADE_LIGHT)
        innerShadow(shape, -2f, -2f, 5f, if (sty.dark) s.SUNK_LIT_DARK else s.SUNK_LIT_LIGHT)
    }
}

/** Only the two outer shadows of soft depth, for something that draws its own face (a Material button). */
fun Modifier.softShadow(shape: Shape, dark: Boolean): Modifier = drawBehind {
    val s = StySoft
    // Tighter than the token (-3 -3 8, 4 4 10): that one reached past the usual 8 dp between buttons, so the next button or
    // the view below covered part of it and it looked cut off (as on the iPhone, Theme.swift stySoft).
    offsetShadow(shape, -2f, -2f, 5f, if (dark) s.LIT_DARK else s.LIT_LIGHT)
    offsetShadow(shape, 2f, 2.5f, if (dark) 7f else 6f, if (dark) s.SHADE_DARK else s.SHADE_LIGHT)
}

/** The two inner shadows of shadow-sunk, drawn over a face that something else filled (a pressed Material button). */
fun androidx.compose.ui.graphics.drawscope.ContentDrawScope.sunkOverlay(shape: Shape, dark: Boolean) {
    val s = StySoft
    innerShadow(shape, 2f, 2f, if (dark) 6f else 5f, if (dark) s.SUNK_SHADE_DARK else s.SUNK_SHADE_LIGHT)
    innerShadow(shape, -2f, -2f, 5f, if (dark) s.SUNK_LIT_DARK else s.SUNK_LIT_LIGHT)
}

/** The colours of shadow-soft and shadow-sunk. CSS writes #RRGGBBAA; here it is 0xAARRGGBB. Mirror the tokens, never invent. */
internal object StySoft {
    const val LIT_LIGHT = 0xE6FFFFFFL; const val LIT_DARK = 0x0FFFFFFFL
    const val SHADE_LIGHT = 0x3D6B4A2BL; const val SHADE_DARK = 0xA6000000L
    const val SUNK_SHADE_LIGHT = 0x476B4A2BL; const val SUNK_SHADE_DARK = 0xB3000000L
    const val SUNK_LIT_LIGHT = 0xE6FFFFFFL; const val SUNK_LIT_DARK = 0x0DFFFFFFL
}

private fun DrawScope.blurPaint(argb: Long, blur: Float) = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply {
    color = Color(argb).toArgb()
    maskFilter = BlurMaskFilter(StyDepth.blurRadius(blur.dp.toPx()), BlurMaskFilter.Blur.NORMAL)
}

/** The shape moved by (dx, dy) dp and blurred: one outer shadow of soft depth. */
private fun DrawScope.offsetShadow(shape: Shape, dx: Float, dy: Float, blur: Float, argb: Long) {
    val path = outlinePath(shape).apply { translate(Offset(dx.dp.toPx(), dy.dp.toPx())) }
    drawIntoCanvas { it.nativeCanvas.drawPath(path.asAndroidPath(), blurPaint(argb, blur)) }
}

/** An inner shadow: everything outside the shape, moved by (dx, dy) dp, blurred and seen only inside the shape. */
private fun DrawScope.innerShadow(shape: Shape, dx: Float, dy: Float, blur: Float, argb: Long) {
    val outline = outlinePath(shape)
    val pad = 64.dp.toPx()
    val moved = outlinePath(shape).apply { translate(Offset(dx.dp.toPx(), dy.dp.toPx())) }
    val frame = Path().apply {
        op(Path().apply { addRect(androidx.compose.ui.geometry.Rect(-pad, -pad, size.width + pad, size.height + pad)) }, moved, PathOperation.Difference)
    }
    clipPath(outline) { drawIntoCanvas { it.nativeCanvas.drawPath(frame.asAndroidPath(), blurPaint(argb, blur)) } }
}

private fun DrawScope.outlinePath(shape: Shape): Path = when (val o = shape.createOutline(size, layoutDirection, this)) {
    is Outline.Generic -> o.path
    is Outline.Rounded -> Path().apply { addRoundRect(o.roundRect) }
    is Outline.Rectangle -> Path().apply { addRect(o.rect) }
}

/** One layer: the shape moved down and blurred, in the layer's colour (the element's own background then covers its middle). */
private fun DrawScope.shadow(layer: ShadowLayer, shape: Shape) {
    val path = outlinePath(shape).apply { translate(Offset(0f, layer.dy.dp.toPx())) }
    val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply {
        color = Color(layer.argb).toArgb()
        maskFilter = BlurMaskFilter(StyDepth.blurRadius(layer.blur.dp.toPx()), BlurMaskFilter.Blur.NORMAL)
    }
    drawIntoCanvas { it.nativeCanvas.drawPath(path.asAndroidPath(), paint) }
}

/** The lit top edge: the part of the shape not covered by the same shape moved down 1 px, drawn over the element. */
private fun DrawScope.topLine(shape: Shape, color: Color) {
    val outline = outlinePath(shape)
    val lower = outlinePath(shape).apply { translate(Offset(0f, 1.dp.toPx())) }
    val band = Path().apply { op(outline, lower, PathOperation.Difference) }
    clipPath(outline) { drawPath(band, color) }
}

