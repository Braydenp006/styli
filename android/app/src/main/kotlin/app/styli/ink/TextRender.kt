package app.styli.ink

import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.text.Layout
import android.text.StaticLayout
import android.text.TextPaint

/** Draws a [TextBox] in page units. The editor ([InkCanvasView]'s `EditText`) is set up to look the same. */
object TextRender {
    /**
     * On a dark page a grey (black and white included) is drawn as its lightness opposite, so black is white and a darker grey comes out
     * lighter than a lighter one; the alpha stays. A colour is grey when its red, green and blue are within [GREY_SPREAD] of each other.
     * Every other colour is drawn as stored. Nothing stored changes.
     */
    fun tone(color: Int, dark: Boolean): Int {
        if (!dark) return color
        val r = color shr 16 and 0xFF; val g = color shr 8 and 0xFF; val b = color and 0xFF
        if (maxOf(r, g, b) - minOf(r, g, b) > GREY_SPREAD) return color
        return (color and 0xFF000000.toInt()) or ((255 - r) shl 16) or ((255 - g) shl 8) or (255 - b)
    }
    private const val GREY_SPREAD = 10

    /** A zero-alpha colour means the page's ordinary ink colour (the format's rule), black, which a [dark] page draws white. */
    fun ink(color: Int, dark: Boolean = false) = tone(if (color ushr 24 == 0) Color.BLACK else color, dark)

    /** Highlight is behind the text; zero alpha means none. */
    fun hasHighlight(highlight: Int) = highlight ushr 24 != 0

    /** Same flags for the saved text and the editor, so glyphs are not rounded to whole pixels at one size only. */
    fun smooth(paint: Paint) { paint.flags = paint.flags or Paint.LINEAR_TEXT_FLAG or Paint.SUBPIXEL_TEXT_FLAG or Paint.ANTI_ALIAS_FLAG }

    /** The text wrapped to the box's width, in page units. Its height is the box's height. */
    fun layout(box: TextBox, align: Layout.Alignment = Layout.Alignment.ALIGN_NORMAL, dark: Boolean = false): StaticLayout {
        val paint = TextPaint().apply {
            smooth(this)
            textSize = box.fontSize
            color = ink(box.color, dark)
            typeface = Typeface.SANS_SERIF
        }
        return StaticLayout.Builder.obtain(box.text, 0, box.text.length, paint, box.width.toInt().coerceAtLeast(1))
            .setAlignment(align)
            .setIncludePad(false)
            .build()
    }

    private val fill = Paint()

    fun draw(canvas: Canvas, box: TextBox, layout: StaticLayout) {
        canvas.save()
        canvas.translate(box.x, box.y)
        canvas.rotate(Math.toDegrees(box.angle.toDouble()).toFloat()) // clockwise on screen, about the top left
        if (hasHighlight(box.highlight)) {
            fill.color = box.highlight
            canvas.drawRect(0f, 0f, box.width, layout.height.toFloat(), fill)
        }
        layout.draw(canvas)
        canvas.restore()
    }
}
