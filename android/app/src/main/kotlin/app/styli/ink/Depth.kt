package app.styli.ink

import android.graphics.BlurMaskFilter
import android.os.Build
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.BlurEffect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Outline
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.layer.GraphicsLayer
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.asAndroidPath
import androidx.compose.ui.graphics.rememberGraphicsLayer
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/** Shared GraphicsLayer recording the content behind floating glass bars so `styGlass` can render a live frosted blur on Android 12+. */
val LocalGlassBackdrop = compositionLocalOf<GraphicsLayer?> { null }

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
        Depth.Raised to DepthSpec(listOf(ShadowLayer(1f, 2f, 0x141E1B17), ShadowLayer(3f, 8f, 0x121E1B17)), 0x99FFFFFF),
        Depth.Card to DepthSpec(listOf(ShadowLayer(2f, 5f, 0x171E1B17), ShadowLayer(8f, 24f, 0x211E1B17)), 0x99FFFFFF),
        Depth.Focal to DepthSpec(listOf(ShadowLayer(4f, 8f, 0x141E1B17), ShadowLayer(24f, 60f, 0x301E1B17)), 0x99FFFFFF),
    )
    private val dark = mapOf(
        Depth.Raised to DepthSpec(listOf(ShadowLayer(1f, 2f, 0x59000000), ShadowLayer(3f, 8f, 0x40000000)), 0x0FFFFFFF),
        Depth.Card to DepthSpec(listOf(ShadowLayer(4f, 12f, 0x5E000000), ShadowLayer(12f, 30f, 0x4A000000)), 0x14FFFFFF),
        Depth.Focal to DepthSpec(listOf(ShadowLayer(10f, 26f, 0x73000000), ShadowLayer(26f, 64f, 0x57000000)), 0x17FFFFFF),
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
 * muddy the glass. [tinted] makes the glass nearly opaque, for a sheet that covers the page it floats over. [vertical]
 * turns the light on its side for a tall narrow piece (the section pill standing up in tablet landscape): the wash and
 * the bright rim run in from the start edge, so a long bar is not lit more at one end than the other.
 */
fun Modifier.styGlass(shape: Shape, tinted: Boolean = false, vertical: Boolean = false): Modifier = composed {
    val sty = LocalSty.current
    val spec = StyDepth.spec(Depth.Card, sty.dark)
    val backdrop = LocalGlassBackdrop.current
    val useBlur = backdrop != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S
    var posInRoot by remember { mutableStateOf(Offset.Zero) }
    val blurLayer = if (useBlur) rememberGraphicsLayer() else null
    val lit = Color.White.copy(alpha = if (sty.dark) 0.08f else 0.62f)
    val rim = Color.White.copy(alpha = if (sty.dark) 0.22f else 0.94f)
    // With live backdrop blur active we can stay translucent while still feeling deeply frosted; without it, add more frost opacity.
    val face = if (tinted) {
        if (sty.dark) 0.88f else 0.90f
    } else if (useBlur) {
        if (sty.dark) 0.66f else 0.70f
    } else {
        if (sty.dark) 0.84f else 0.86f
    }
    val wash = if (vertical) Brush.horizontalGradient(0f to lit, 0.42f to Color.Transparent) else Brush.verticalGradient(0f to lit, 0.42f to Color.Transparent)
    val rimBrush = if (vertical) Brush.horizontalGradient(0f to rim, 0.5f to sty.border.copy(alpha = 0.75f)) else Brush.verticalGradient(0f to rim, 0.65f to sty.border.copy(alpha = 0.75f))
    onGloballyPositioned { posInRoot = it.positionInRoot() }
        .drawBehind { clipPath(outlinePath(shape), ClipOp.Difference) { spec.layers.forEach { shadow(it, shape) } } }
        .clip(shape)
        .drawBehind {
            if (useBlur && backdrop != null && blurLayer != null) {
                val r = 24f * density
                blurLayer.renderEffect = BlurEffect(r, r, TileMode.Clamp)
                blurLayer.record {
                    translate(-posInRoot.x, -posInRoot.y) {
                        drawLayer(backdrop)
                    }
                }
                drawLayer(blurLayer)
            }
        }
        .background(sty.surface.copy(alpha = face))
        .background(wash)
        .border(1.dp, rimBrush, shape)
}

/**
 * The section bar's surface (SectionBar in AppShell.swift): the app's own paper with the card edge and a soft lift, not
 * floating glass, so it matches the pages. [tinted] (a card docked in it) lays the raised colour over it.
 */
fun Modifier.styPaper(shape: Shape, tinted: Boolean = false): Modifier = composed {
    val sty = LocalSty.current
    drawBehind { shadow(ShadowLayer(4f, 24f, 0x1A000000), shape) }
        .clip(shape).background(sty.surface).then(if (tinted) Modifier.background(sty.raise.copy(alpha = 0.6f)) else Modifier)
        .border(1.dp, sty.border, shape)
}

/**
 * Soft depth (tokens shadow-soft and shadow-sunk): a flat face lifted by a faint shade straight below, or sunk into the page
 * ([sunk]) while pressed, on or picked. No gradients and no outline (the light glow above-left went 2026-12-15: beside the
 * shade it read as a border). The face is [fill], or `raise` when none is given. Put it before the element's padding;
 * whatever holds it must not clip the shadow.
 */
fun Modifier.stySoft(shape: Shape, sunk: Boolean = false, fill: Color? = null): Modifier = composed {
    val sty = LocalSty.current
    val face = fill ?: sty.raise
    val s = StySoft
    if (!sunk) softShadow(shape, sty.dark).clip(shape).background(face).then(if (sty.dark) Modifier.topLight(shape) else Modifier)
    else clip(shape).background(face).drawBehind {
        innerShadow(shape, 2f, 2f, if (sty.dark) 6f else 5f, if (sty.dark) s.SUNK_SHADE_DARK else s.SUNK_SHADE_LIGHT)
        innerShadow(shape, -2f, -2f, 5f, if (sty.dark) s.SUNK_LIT_DARK else s.SUNK_LIT_LIGHT)
    }
}

/**
 * Dark mode's top-edge light on a raised control (Brayden's trial, Dec 20; StySoft.topLight on iOS): the shape's own outline,
 * one dp inside it, white at 25%, kept only along the top and fading out down the corners.
 */
private fun Modifier.topLight(shape: Shape): Modifier = drawWithContent {
    drawContent()
    val light = Color(0x40FFFFFF)
    drawPath(
        outlinePath(shape),
        Brush.verticalGradient(0f to light, 0.27f to light, 1f to Color.Transparent, startY = 0f, endY = size.height * 0.3f),
        style = androidx.compose.ui.graphics.drawscope.Stroke(width = 2.dp.toPx()), // half of it is outside the clip: one dp shows
    )
}

/** Only the two outer shadows of soft depth, for something that draws its own face (a Material button). */
fun Modifier.softShadow(shape: Shape, dark: Boolean): Modifier = drawBehind {
    val s = StySoft
    offsetShadow(shape, 0f, 1f, 3f, if (dark) s.NEAR_DARK else s.NEAR_LIGHT)
    offsetShadow(shape, 0f, 4f, 10f, if (dark) s.FAR_DARK else s.FAR_LIGHT)
}

/** The two inner shadows of shadow-sunk, drawn over a face that something else filled (a pressed Material button). */
fun androidx.compose.ui.graphics.drawscope.ContentDrawScope.sunkOverlay(shape: Shape, dark: Boolean) {
    val s = StySoft
    innerShadow(shape, 2f, 2f, if (dark) 6f else 5f, if (dark) s.SUNK_SHADE_DARK else s.SUNK_SHADE_LIGHT)
    innerShadow(shape, -2f, -2f, 5f, if (dark) s.SUNK_LIT_DARK else s.SUNK_LIT_LIGHT)
}

/** The colours of shadow-soft and shadow-sunk. CSS writes #RRGGBBAA; here it is 0xAARRGGBB. Mirror the tokens, never invent. */
internal object StySoft {
    const val NEAR_LIGHT = 0x335A3C20L; const val NEAR_DARK = 0x73000000L // 0 1px 3px
    const val FAR_LIGHT = 0x265A3C20L; const val FAR_DARK = 0x4D000000L   // 0 4px 10px
    const val SUNK_SHADE_LIGHT = 0x405A3C20L; const val SUNK_SHADE_DARK = 0xA6000000L
    const val SUNK_LIT_LIGHT = 0xE8FFFFFFL; const val SUNK_LIT_DARK = 0x12FFFFFFL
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

/** One thing a pill dock can show: the same [slot] replaces the one before it, [tinted] asks the pill for the raised colour,
 *  and [sizesItself] says it moves its own height (a sheet under a finger), so the pill only follows. */
class PillDockItem(val id: String, val slot: String, val tinted: Boolean = false, val sizesItself: Boolean = false, val content: @Composable () -> Unit)

/** What the app's pill dock is showing now; a screen puts its controls here instead of in a glass pill of its own. */
class PillDockState { var item by mutableStateOf<PillDockItem?>(null) }

val LocalPillDock = compositionLocalOf<PillDockState?> { null }

/** Tucks the section bar down to its icons (true) or brings it back, for a page that moves without scrolling (the Nexus map). */
val LocalBarTuck = compositionLocalOf<(Boolean) -> Unit> { {} }

/** Whether the pill dock stands its pill up the side (a tall, narrow window) instead of along the bottom. */
val LocalPillVertical = compositionLocalOf { false }
