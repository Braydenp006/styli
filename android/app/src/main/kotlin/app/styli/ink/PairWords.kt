package app.styli.ink

/**
 * How the magic words being typed read so far, from the core's `Mobile.readWords` (the same reading the desktop app's
 * join screen uses): each word as it reads ("" where it fits no word or several), whether all four read so Pair can be
 * pressed, what is wrong with the words finished so far, and the words the one being typed could become.
 */
data class WordReading(val words: List<String>, val ready: Boolean, val problem: String, val suggest: List<String>) {
    /** "Reads as: amber anchor anvil apple" when some words were typed by their beginnings, otherwise "". */
    fun readsAs(typed: String): String {
        if (!ready) return ""
        val whole = words.joinToString(" ")
        return if (whole == splitTyped(typed).joinToString(" ")) "" else "Reads as: $whole"
    }

    companion object {
        val EMPTY = WordReading(emptyList(), false, "", emptyList())

        fun parse(json: String): WordReading {
            val m = MiniJson.parse(json)
            fun strings(k: String) = (m[k] as? List<*>)?.map { it as? String ?: "" } ?: emptyList()
            return WordReading(strings("words"), m["ready"] == true, m["problem"] as? String ?: "", strings("suggest"))
        }
    }
}

private val separators = Regex("[\\s,.\\-]+")

private fun splitTyped(typed: String) = typed.lowercase().split(separators).filter { it.isNotEmpty() }

/** The words field after a suggested word is tapped: the word being typed (the last one) becomes [word], then a space. */
fun completeLastWord(typed: String, word: String): String {
    val cut = typed.indexOfLast { it.isWhitespace() || it == ',' || it == '.' || it == '-' } + 1
    return typed.substring(0, cut) + word + " "
}

/** The atrium to fill in by itself: the only one found on the network, while the address field is still empty. */
fun loneAtrium(found: List<Pair<String, String>>, addr: String): String? = if (addr.isEmpty() && found.size == 1) found[0].second else null
