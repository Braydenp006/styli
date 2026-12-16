package app.styli.ink

import kotlin.math.roundToInt

// ---- Paths through notes, shown in the Nexus (DESIGN.md, Nexus paths): the rules with no screen, the same as the web's
// pathlogic.js. Pure: no Android, so they are tested on the JVM. ----

private fun pathFolder(pathFile: String): List<String> = pathFile.split('/').dropLast(1).filter { it.isNotEmpty() }

private fun pathSegments(path: String): List<String> = path.split('/').filter { it.isNotEmpty() && it != "." }

/** The note [link], written in [pathFile], points at: a path from the notes folder. Null if it climbs above it. */
internal fun pathTarget(pathFile: String, link: String): String? {
    val out = ArrayList<String>(pathFolder(pathFile))
    for (seg in link.split('/')) when (seg) {
        "", "." -> {}
        ".." -> if (out.isEmpty()) return null else out.removeAt(out.size - 1)
        else -> out.add(seg)
    }
    return out.joinToString("/")
}

/** The link to write in [pathFile] for [target], relative to the path's own folder. */
internal fun pathLink(pathFile: String, target: String): String {
    val from = pathFolder(pathFile)
    val to = pathSegments(target)
    var same = 0
    while (same < from.size && same < to.size && from[same] == to[same]) same++
    val link = List(from.size - same) { ".." } + to.drop(same)
    return if (link.isEmpty()) "." else link.joinToString("/")
}

/**
 * Where the stop at [from] lands after being dragged by [offset] pixels, with rows [rowHeight] tall among [size] stops:
 * rounded to the nearest row and kept within the list. Without a known height the stop stays where it was.
 */
internal fun dragTarget(from: Int, offset: Float, rowHeight: Float, size: Int): Int {
    if (rowHeight <= 0f || size <= 0) return from
    return (from + (offset / rowHeight).roundToInt()).coerceIn(0, size - 1)
}

/** A copy of [list] with the item at [from] moved to [to]. */
internal fun <T> moved(list: List<T>, from: Int, to: Int): List<T> {
    if (from !in list.indices || to !in list.indices || from == to) return list.toList()
    val out = list.toMutableList()
    out.add(to, out.removeAt(from))
    return out
}

/**
 * What can be added to the path whose own file is [pathFile], for the query [q]: first the notes on this device whose name
 * matches, then the atrium's hits that are not here. [local] maps a rel path to the name shown on its card. A blank query
 * offers nothing. Entries found here carry no id: the core finds them by their link when the path is opened again.
 */
internal fun addChoices(
    q: String, local: Map<String, String>, atrium: List<SyncCore.AtriumHit>?, pathFile: String,
): List<SyncCore.PathEntry> {
    val query = q.trim()
    if (query.isEmpty()) return emptyList()
    val out = ArrayList<SyncCore.PathEntry>()
    local.entries
        .filter { it.key != pathFile && it.value.contains(query, ignoreCase = true) }
        .sortedBy { it.value.lowercase() }
        .take(30)
        .forEach { out.add(SyncCore.PathEntry(it.value, pathLink(pathFile, it.key), "", "")) }
    for (hit in atrium ?: emptyList()) {
        if (out.size >= 30) break
        if (hit.path == pathFile || local.containsKey(hit.path)) continue
        out.add(SyncCore.PathEntry(hit.title, pathLink(pathFile, hit.path), hit.id, ""))
    }
    return out
}

/** A suggested stop as the Suggested list shows it: its title, then its note when it has one. */
internal fun suggestedStepText(s: SyncCore.SuggestedStep): String =
    s.title + if (s.note.isBlank()) "" else " — " + s.note.trim()

/** A path's overview as opened. [made] tags the text it was written from; [skip] are the stops it left out (locked or not
 * read yet); [extra] are marker settings a newer version wrote, sent back as they came. [stale]: the stops changed since. */
data class PathOverview(val text: String, val made: String = "", val skip: List<String> = emptyList(), val extra: String = "", val stale: Boolean = false)

object PathRules {
    /** Keep in step with aiqueue.MaxPathNotes: the most stops an overview is written from. */
    const val MAX_PATH_NOTES = 60

    /** The folder new paths are made in (paths.Folder in the core). */
    const val FOLDER = "Paths"

    private val romanMarks = listOf(
        1000 to "M", 900 to "CM", 500 to "D", 400 to "CD", 100 to "C", 90 to "XC",
        50 to "L", 40 to "XL", 10 to "X", 9 to "IX", 5 to "V", 4 to "IV", 1 to "I",
    )

    /** A stop's number on the map, in Roman numerals: 4 is IV. Numbers outside 1 to 3999 stay as digits. */
    fun roman(n: Int): String {
        if (n !in 1..3999) return n.toString()
        var left = n
        return buildString { for ((value, mark) in romanMarks) while (left >= value) { append(mark); left -= value } }
    }

    /** "1 stop", "3 stops". */
    fun stopCount(n: Int): String = "$n ${if (n == 1) "stop" else "stops"}"

    /** The notes an overview is written from: the stops that can be read, in order. */
    fun overviewNotes(entries: List<SyncCore.PathEntry>): List<String> =
        entries.filter { it.id.isNotEmpty() && it.state != "missing" && it.state != "trash" }.map { it.id }

    /** The titles of the stops an overview left out, in path order. */
    fun skippedTitles(entries: List<SyncCore.PathEntry>, skip: List<String>): List<String> {
        val left = skip.toSet()
        return entries.filter { it.id in left }.map { it.title }
    }

    /** What to say about a stop whose note is not simply here, or null. */
    fun stateText(state: String): String? = when (state) {
        "not_here" -> "Not on this device"
        "trash" -> "This note is in the trash"
        "missing" -> "Can't find this note"
        else -> null
    }

    /** Why a stop has no spot on the map, for the panel. */
    fun offMapText(state: String): String = when (state) {
        "not_here" -> "Not on the map: this note isn't on this device."
        "trash" -> "Not on the map: this note is in the trash."
        "missing" -> "Not on the map: this note can't be found."
        else -> "Not on the map yet."
    }

    /** One leg of a path drawn on the map: from note [a] to note [b] (map indices); [linked] when the map links them. */
    data class Leg(val a: Int, val b: Int, val linked: Boolean)

    /** A path on the map: [at] is each stop's note index (-1 when it has no spot), [legs] the route through those that do. */
    data class Route(val at: List<Int>, val legs: List<Leg>)

    /** Entry indices leading directly into stop [i]: explicit [from] parent IDs when set, else the previous stop. */
    fun parentsOf(entries: List<SyncCore.PathEntry>, i: Int): List<Int> {
        val e = entries.getOrNull(i) ?: return emptyList()
        if (e.from.isNotEmpty()) {
            val out = ArrayList<Int>(e.from.size)
            for (id in e.from) {
                val j = entries.indexOfFirst { it.id.isNotEmpty() && it.id == id }
                if (j >= 0 && j != i && j !in out) out.add(j)
            }
            return out
        }
        return if (i > 0) listOf(i - 1) else emptyList()
    }

    /** Entry indices that stop [i] leads directly into (2+ at a fork). */
    fun childrenOf(entries: List<SyncCore.PathEntry>, i: Int): List<Int> =
        entries.indices.filter { j -> j != i && i in parentsOf(entries, j) }

    /** Toggles [parentId] on stop [i], returning emptyList() when back to the linear previous-stop default. */
    fun toggleParent(entries: List<SyncCore.PathEntry>, i: Int, parentId: String): List<String> {
        val cur = parentsOf(entries, i).mapNotNull { entries[it].id.ifEmpty { null } }
        val next = if (parentId in cur) cur.filter { it != parentId } else cur + parentId
        val prevId = if (i > 0) entries[i - 1].id else ""
        return if (next.isEmpty() || (next.size == 1 && next[0] == prevId)) emptyList() else next
    }

    /** Where each stop of [entries] is on the map ([indexOf] gives a note's index, or null) and the route between them (following branches). */
    fun route(entries: List<SyncCore.PathEntry>, indexOf: (String) -> Int?, linked: (Int, Int) -> Boolean): Route {
        val at = entries.map { e -> if (e.id.isEmpty() || e.state == "missing" || e.state == "trash") -1 else indexOf(e.id) ?: -1 }
        val legs = ArrayList<Leg>()
        val seenEdge = HashSet<Long>()
        for (j in entries.indices) {
            if (at[j] < 0) continue
            val visited = HashSet<Int>().apply { add(j) }
            val queue = ArrayDeque(parentsOf(entries, j))
            while (queue.isNotEmpty()) {
                val p = queue.removeFirst()
                if (!visited.add(p)) continue
                if (at[p] >= 0) {
                    val a = at[p]; val b = at[j]
                    val key = (a.toLong() shl 32) or (b.toLong() and 0xffffffffL)
                    if (a != b && seenEdge.add(key)) legs.add(Leg(a, b, linked(a, b)))
                } else {
                    for (gp in parentsOf(entries, p)) if (gp !in visited) queue.add(gp)
                }
            }
        }
        return Route(at, legs)
    }
}

/**
 * "You are here" on a path: the stop whose note was opened last from the path, on this device only. It is kept in the
 * app's settings, never in the path's file, so two devices can be at different stops without a sync conflict. The
 * settings value is JSON, {"here":[{"path","note"}]}, newest first; the oldest of more than [KEEP] paths is dropped.
 */
object PathHere {
    const val PREFS = "styli.paths"
    const val KEY = "here"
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

    /** The note ID of the stop this device is at on path [pathId], or "". */
    fun at(json: String?, pathId: String): String = read(json).firstOrNull { it.first == pathId }?.second ?: ""

    /** [json] with this device at stop [noteId] of path [pathId]. */
    fun set(json: String?, pathId: String, noteId: String): String {
        val list = (listOf(pathId to noteId) + read(json).filter { it.first != pathId }).take(KEEP)
        return MiniJson.write(mapOf("here" to list.map { (p, n) -> linkedMapOf<String, Any?>("path" to p, "note" to n) }))
    }
}
