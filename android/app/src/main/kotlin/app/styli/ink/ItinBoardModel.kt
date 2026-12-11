package app.styli.ink

import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToLong

// The board of a path (its Arrange view), as data: the same rules as the web's itinlogic.js, so a board moved on one
// reads the same on the other. Nothing here draws; ItinBoard.kt does. The file format is in DESIGN.md (Itinerarium).

/** One to-do item. */
data class BoardItem(val done: Boolean, val text: String)

/**
 * A note on a card. [state] is "here", "not_here", "trash" or "missing"; it is only shown, never saved. A piece's
 * [part] says which part it shows ("heading:Krebs cycle" or "page:page-0002.stylog"), and [area] a box on that page.
 */
data class BoardNote(val title: String, val path: String, val id: String, val state: String = "", val part: String = "", val area: String = "")

/**
 * A card. [kind] is sticky, todo, group, piece or overview; a kind this version does not know is kept as it came.
 * [on] is the note ID of the stop it is tied to ("" untied) and [x], [y] its offset from that stop, or its board place
 * when untied. [made] is an overview's tag of the text it was written from, [stale] true once those notes changed
 * (shown, never saved). [extra] is settings a newer Styli wrote, sent back as they came.
 */
data class BoardCard(
    val id: String, val kind: String, val on: String = "", val x: Int = 0, val y: Int = 0, val text: String = "",
    val items: List<BoardItem> = emptyList(), val notes: List<BoardNote> = emptyList(),
    val made: String = "", val extra: String = "", val stale: Boolean = false,
)

object ItinBoard {
    const val STOP_STEP = 280 // from one stop to the next, in board units (dp here, CSS pixels on the web)
    const val MAX_PLACE = 1_000_000 // the core refuses anything further out
    const val MAX_OVERVIEW_NOTES = 12 // keep in step with aiqueue.MaxOverviewNotes
    val KINDS = linkedMapOf(
        "sticky" to "Sticky note", "todo" to "To-do list", "group" to "Group of notes", "piece" to "Piece of a note", "overview" to "Overview",
    )

    data class Place(val x: Int, val y: Int)

    fun stopPlace(i: Int) = Place(i * STOP_STEP, 0)

    private val romanMarks = listOf(
        1000 to "M", 900 to "CM", 500 to "D", 400 to "CD", 100 to "C", 90 to "XC",
        50 to "L", 40 to "XL", 10 to "X", 9 to "IX", 5 to "V", 4 to "IV", 1 to "I",
    )

    /** A stop's number on the wax board, in Roman numerals as the web's roman(); digits outside 1 to 3999. */
    fun roman(n: Int): String {
        if (n !in 1..3999) return n.toString()
        var left = n
        return buildString { for ((value, mark) in romanMarks) while (left >= value) { append(mark); left -= value } }
    }

    /** Where [card] is on the board. A card tied to a stop that has left the path is shown at its offset. */
    fun cardPlace(card: BoardCard, stopIds: List<String>): Place {
        val i = if (card.on.isEmpty()) -1 else stopIds.indexOf(card.on)
        if (i < 0) return Place(card.x, card.y)
        val s = stopPlace(i)
        return Place(s.x + card.x, s.y + card.y)
    }

    /** [card] moved to the board place [at]: a copy with its saved offset. A card whose stop has left the path is untied. */
    fun placeCard(card: BoardCard, at: Place, stopIds: List<String>): BoardCard {
        val clamp = { v: Int -> v.coerceIn(-MAX_PLACE, MAX_PLACE) }
        val i = if (card.on.isEmpty()) -1 else stopIds.indexOf(card.on)
        if (i < 0) return card.copy(on = "", x = clamp(at.x), y = clamp(at.y))
        val s = stopPlace(i)
        return card.copy(x = clamp(at.x - s.x), y = clamp(at.y - s.y))
    }

    /** [card] tied to stop [on] ("" to untie), staying where it is on the board. */
    fun retie(card: BoardCard, on: String, stopIds: List<String>): BoardCard {
        val at = cardPlace(card, stopIds)
        return placeCard(card.copy(on = on), at, stopIds)
    }

    /** A new card ID: "c" and 8 letters and digits, as the web makes them. */
    fun newCardId(random: java.util.Random = java.util.Random()): String {
        val abc = "abcdefghijklmnopqrstuvwxyz0123456789"
        return buildString { append('c'); repeat(8) { append(abc[random.nextInt(abc.length)]) } }
    }

    private val markupLines = listOf(
        Regex("^<!--"), Regex("<!--\\s*styli:"), Regex("^-\\s+\\[( |x|X)]\\s"), Regex("^-\\s+\\[.*]\\(.*\\)"), Regex("^\\d+\\.\\s+\\[.*]\\(.*\\)"),
    )

    /** True when a line would be read back as a to-do item or a note's link instead of plain text (the web's textReadsAsMarkup). */
    fun readsAsMarkup(text: String): Boolean = text.lines().any { l -> val t = l.trim(); markupLines.any { it.containsMatchIn(t) } }

    /** What a piece shows: ("heading" or "page" or "", the heading's text or the page's file name). */
    fun piecePart(part: String): Pair<String, String> {
        val at = part.indexOf(':')
        if (at < 0) return "" to ""
        val kind = part.substring(0, at)
        return if (kind == "heading" || kind == "page") kind to part.substring(at + 1) else "" to ""
    }

    /** A box on a page: left, top, width and height as parts of the page's width and height, each from 0 to 1. */
    data class Area(val x: Float, val y: Float, val w: Float, val h: Float)

    /** "0.1,0.2,0.5,0.3" as an [Area], or null when it is not a box on the page. */
    fun parseArea(text: String): Area? {
        val n = text.split(',').map { it.trim().toFloatOrNull() ?: return null }
        if (n.size != 4) return null
        val (x, y, w, h) = n
        if (x < 0 || y < 0 || w <= 0 || h <= 0 || x + w > 1.0001f || y + h > 1.0001f) return null
        return Area(x, y, w, h)
    }

    /**
     * The box between two corners a drag picked (each from 0 to 1 across and down the page, in any order), as the file
     * keeps it: three decimals, inside the page. Edges are rounded before the size, so the box never ends past the page.
     * A box too thin to read is null.
     */
    fun areaText(ax: Float, ay: Float, bx: Float, by: Float): String? {
        fun r(v: Float) = (v.coerceIn(0f, 1f) * 1000).roundToLong()
        val x = r(min(ax, bx)); val y = r(min(ay, by))
        val w = r(max(ax, bx)) - x; val h = r(max(ay, by)) - y
        if (w < 20 || h < 20) return null
        fun d(v: Long) = (v / 1000.0).toBigDecimal().stripTrailingZeros().toPlainString()
        return listOf(x, y, w, h).joinToString(",") { d(it) }
    }

    /** A line of a piece's text as the tablet shows it. [kind] is "heading", "bullet", "code" or "text". */
    data class PieceLine(val kind: String, val text: String)

    private val mdLink = Regex("!?\\[([^\\]]*)]\\([^)]*\\)")

    /**
     * The Markdown under a heading as plain lines for a small card: headings, list items and code kept apart, links as
     * their words, emphasis marks and comments dropped, runs of blank lines as one. Math stays as its TeX, unrendered.
     */
    fun pieceLines(md: String): List<PieceLine> {
        val out = ArrayList<PieceLine>()
        var code = false
        val comment = Regex("<!--.*?-->")
        for (raw in md.lines()) {
            if (!code && raw.isNotBlank() && comment.replace(raw, "").isBlank()) continue // a line that is only a comment
            val t = (if (code) raw else comment.replace(raw, "")).trimEnd()
            if (t.trimStart().startsWith("```")) { code = !code; continue }
            if (code) { out.add(PieceLine("code", t)); continue }
            val inline = { x: String -> mdLink.replace(x) { if (it.value.startsWith("!")) "" else it.groupValues[1] }.replace("**", "").replace("__", "").replace("`", "") }
            val s = t.trim()
            when {
                s.isEmpty() -> if (out.isNotEmpty() && out.last().text.isNotEmpty()) out.add(PieceLine("text", ""))
                s.startsWith("#") -> out.add(PieceLine("heading", inline(s.trimStart('#').trim())))
                Regex("^([-*+]|\\d+[.)])\\s+").containsMatchIn(s) -> out.add(PieceLine("bullet", inline(s.replace(Regex("^([-*+]|\\d+[.)])\\s+(\\[[ xX]]\\s+)?"), ""))))
                else -> out.add(PieceLine("text", inline(s.removePrefix(">").trim())))
            }
        }
        while (out.isNotEmpty() && out.last().text.isEmpty() && out.last().kind == "text") out.removeAt(out.size - 1)
        return out
    }

    /** Where an overview stands: "empty" before it is written, "stale" once one of its notes changed since, else "ready". */
    fun overviewState(card: BoardCard): String = when {
        card.made.isEmpty() || card.text.isEmpty() -> "empty"
        card.stale -> "stale"
        else -> "ready"
    }

    // ---- JSON, as the core reads and writes it (core/mobile: ItinerariumJSON and SaveItinerarium) ----

    /** The board in an opened path: null when the path has none (the core then keeps the file's board as it is). */
    @Suppress("UNCHECKED_CAST")
    fun fromJson(list: List<Any?>?): List<BoardCard>? = list?.mapNotNull { c ->
        val o = c as? Map<String, Any?> ?: return@mapNotNull null
        fun s(m: Map<String, Any?>, k: String) = m[k] as? String ?: ""
        fun i(k: String) = (o[k] as? Number)?.toInt() ?: 0
        BoardCard(
            s(o, "id"), s(o, "kind"), s(o, "on"), i("x"), i("y"), s(o, "text"),
            (o["items"] as? List<Any?>).orEmpty().mapNotNull { it as? Map<String, Any?> }.map { BoardItem(it["done"] == true, s(it, "text")) },
            (o["notes"] as? List<Any?>).orEmpty().mapNotNull { it as? Map<String, Any?> }.map {
                BoardNote(s(it, "title"), s(it, "path"), s(it, "id"), s(it, "state"), s(it, "part"), s(it, "area"))
            },
            s(o, "made"), s(o, "extra"), o["stale"] == true,
        )
    }

    /** One card as the core takes it: what the screen added (a note's state, an overview's staleness) is left out. */
    fun toJson(c: BoardCard): Map<String, Any?> = linkedMapOf<String, Any?>(
        "id" to c.id, "kind" to c.kind, "on" to c.on, "x" to c.x.toLong(), "y" to c.y.toLong(), "text" to c.text,
        "items" to c.items.map { linkedMapOf<String, Any?>("done" to it.done, "text" to it.text) },
        "notes" to c.notes.map { n ->
            linkedMapOf<String, Any?>("title" to n.title, "path" to n.path, "id" to n.id).apply {
                if (n.part.isNotEmpty()) put("part", n.part)
                if (n.area.isNotEmpty()) put("area", n.area)
            }
        },
    ).apply {
        if (c.made.isNotEmpty()) put("made", c.made)
        if (c.extra.isNotEmpty()) put("extra", c.extra)
    }
}

/**
 * "You are here" on a path: the stop whose note was opened last from the path, on this tablet only. It is kept in the
 * app's settings, never in the path's file, so two devices can be at different stops without a sync conflict. The
 * settings value is JSON, {"here":[{"path","note"}]}, newest first; the oldest of more than [KEEP] paths is dropped.
 */
object ItinHere {
    private const val KEEP = 50

    @Suppress("UNCHECKED_CAST")
    private fun read(json: String?): List<Pair<String, String>> = try {
        (MiniJson.parse(json ?: return emptyList())["here"] as? List<Any?>).orEmpty().mapNotNull { e ->
            val m = e as? Map<String, Any?> ?: return@mapNotNull null
            val p = m["path"] as? String ?: return@mapNotNull null
            val n = m["note"] as? String ?: return@mapNotNull null
            p to n
        }
    } catch (_: IllegalArgumentException) { emptyList() }

    /** The note ID of the stop this tablet is at on path [pathId], or "". */
    fun at(json: String?, pathId: String): String = read(json).firstOrNull { it.first == pathId }?.second ?: ""

    /** [json] with this tablet at stop [noteId] of path [pathId]. */
    fun set(json: String?, pathId: String, noteId: String): String {
        val list = (listOf(pathId to noteId) + read(json).filter { it.first != pathId }).take(KEEP)
        return MiniJson.write(mapOf("here" to list.map { (p, n) -> linkedMapOf<String, Any?>("path" to p, "note" to n) }))
    }
}
