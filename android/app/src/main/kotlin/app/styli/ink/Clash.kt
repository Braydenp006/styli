package app.styli.ink

/** One page (or the cover) kept in two versions, as the core lists it (core/mobile/clash.go): [copy] is a device's log, [page] the atrium's. */
data class Clash(val copy: String, val copyVersion: String, val page: String, val pageVersion: String, val deleted: Boolean, val cover: Boolean, val canMerge: Boolean) {
    /** The page the copy is of is in the note (it can have been deleted since). */
    val hasPage get() = pageVersion.isNotEmpty()

    /** The choices this one has: what the core calls it, and what the button says. */
    fun choices(): List<Pair<String, String>> = when {
        deleted && hasPage -> listOf("keep" to "Keep the page", "delete" to "Delete the page everywhere")
        deleted -> listOf("delete" to "Delete the page everywhere")
        !hasPage -> listOf("device" to "Keep this version", "atrium" to "Do not keep it")
        cover -> listOf("atrium" to "Keep the atrium's", "device" to "Keep the device's")
        else -> listOf("atrium" to "Keep the atrium's", "device" to "Keep the device's", "both" to "Keep both as two pages") +
            if (canMerge) listOf("merge" to "Merge together") else emptyList()
    }

    /** What happened, in a sentence. [number] is the page's place in the note, if it is known. */
    fun what(number: Int?): String {
        val it = if (cover) "The cover" else if (number != null) "Page $number" else "A page"
        return when {
            deleted && hasPage -> "$it was deleted on one device and changed on another."
            deleted -> "$it was deleted on one device and changed on another, and is not in the note any more."
            !hasPage -> "$it was changed on two devices at once. The atrium's version is not in the note any more."
            else -> "$it was changed on two devices at once."
        }
    }
}

/** What is left to settle in a notebook. [flagged] with no [list] is a picture or PDF that was kept twice. */
class Clashes(val id: String, val flagged: Boolean, val list: List<Clash>) {
    companion object {
        fun parse(json: String): Clashes {
            val o = MiniJson.parse(json) as Map<*, *>
            val list = (o["clashes"] as List<*>).map { x ->
                x as Map<*, *>
                fun s(k: String) = x[k] as String
                Clash(s("copy"), s("copy_version"), s("page"), s("page_version"), x["deleted"] == true, x["cover"] == true, x["can_merge"] == true)
            }
            return Clashes(o["id"] as String, o["flagged"] == true, list)
        }
    }
}
