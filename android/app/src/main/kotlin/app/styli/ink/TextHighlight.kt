package app.styli.ink

/** A box in page units: left, top, right, bottom. */
data class HRect(val l: Float, val t: Float, val r: Float, val b: Float) {
    val h get() = b - t
}

/**
 * Words of a PDF page taken in with the highlighter: one box for each line of text, the colour, and the quoted words (kept so highlights
 * can later become notes). It sits above the PDF and below the ink, and is not one of the layers ([PageModel.order]).
 */
data class TextHighlight(val id: String, val color: Int, val rects: List<HRect>, val text: String)

object TextLines {
    /**
     * The boxes of the words found by the PDF renderer made into one bar for each line of text: boxes on the same line (they overlap
     * mostly in height) all take the line's full height, and ones that touch or nearly touch (a space between words) become one.
     * So the colour is even, and where two boxes overlapped it does not go darker.
     */
    fun merge(boxes: List<HRect>): List<HRect> {
        val lines = ArrayList<MutableList<HRect>>()
        for (b in boxes.filter { it.r > it.l && it.b > it.t }.sortedBy { it.t }) {
            val line = lines.firstOrNull { l ->
                val top = l.minOf { it.t }; val bottom = l.maxOf { it.b }
                val shared = minOf(bottom, b.b) - maxOf(top, b.t)
                shared > 0.5f * minOf(bottom - top, b.h)
            }
            if (line == null) lines.add(mutableListOf(b)) else line.add(b)
        }
        val out = ArrayList<HRect>()
        for (line in lines.sortedBy { l -> l.minOf { it.t } }) {
            val top = line.minOf { it.t }; val bottom = line.maxOf { it.b }
            val gap = 0.6f * (bottom - top) // a word space is smaller than this; a gap between columns is bigger
            var cur: HRect? = null
            for (b in line.sortedBy { it.l }) {
                val c = cur
                if (c != null && b.l <= c.r + gap) cur = HRect(c.l, top, maxOf(c.r, b.r), bottom)
                else { c?.let { out.add(it) }; cur = HRect(b.l, top, b.r, bottom) }
            }
            cur?.let { out.add(it) }
        }
        return out
    }
}
