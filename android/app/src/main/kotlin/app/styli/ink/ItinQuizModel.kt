package app.styli.ink

/**
 * A path's ending and its quizzes, the parts with no screen (see DESIGN.md, Itinerarium, and itinquiz.js on the web).
 * The ending is a few lines the atrium's reader writes from every stop, kept in the path's file. A quiz is a few
 * questions the reader writes on the stops up to the one you are at; only its last score is kept, on this tablet.
 */

/** A path's ending as opened. [made] tags the text it was written from; [skip] are the stops it left out (locked or
 * empty); [extra] are marker settings a newer version wrote, sent back as they came. [stale]: the stops changed since. */
data class PathEnding(val text: String, val made: String = "", val skip: List<String> = emptyList(), val extra: String = "", val stale: Boolean = false)

/** One question: [answer] is the index of the right one of the four [choices]; [note] is the stop it comes from, or "". */
data class QuizQuestion(val question: String, val choices: List<String>, val answer: Int, val why: String, val note: String)

/** A score: [right] of [of], at [at] (epoch milliseconds). */
data class QuizScore(val right: Int, val of: Int, val at: Long)

object ItinQuiz {
    /** Keep in step with aiqueue.MaxPathNotes: the most stops an ending or a quiz is written from. */
    const val MAX_PATH_NOTES = 60
    /** The ending's place among the scores, and the quiz on the whole path. */
    const val END = "end"

    private fun readable(e: SyncCore.PathEntry) = e.id.isNotEmpty() && e.state != "missing" && e.state != "trash"

    /** The stops an ending covers: every stop with a note ID, in order. */
    fun endingNotes(entries: List<SyncCore.PathEntry>): List<String> = entries.filter(::readable).map { it.id }

    /**
     * The stops a quiz at stop [index] is on, and its focus: that stop and the ones before it, the nearest
     * [MAX_PATH_NOTES]. A null [index] is the ending: the whole path, no focus. The focus is "" when the stop can't be read.
     */
    fun quizNotes(entries: List<SyncCore.PathEntry>, index: Int?): Pair<List<String>, String> {
        val upTo = if (index == null || index >= entries.size) entries else entries.take(index + 1)
        val notes = upTo.filter(::readable).map { it.id }.takeLast(MAX_PATH_NOTES)
        val focus = if (index == null) "" else entries.getOrNull(index)?.id.orEmpty()
        return notes to (if (focus in notes) focus else "")
    }

    /** The titles of the stops in [skip], in path order. */
    fun skippedTitles(entries: List<SyncCore.PathEntry>, skip: List<String>): List<String> =
        entries.filter { it.id in skip }.map { it.title }

    /** "Last quiz: 4 of 5". */
    fun scoreText(s: QuizScore) = "Last quiz: ${s.right} of ${s.of}"

    /** The core's quiz answer, {"questions":[...],"skip":[...]}, as questions and the stops left out. */
    @Suppress("UNCHECKED_CAST")
    fun parse(json: String): Pair<List<QuizQuestion>, List<String>> {
        val o = MiniJson.parse(json)
        val qs = (o["questions"] as? List<Any?>).orEmpty().mapNotNull { e ->
            val m = e as? Map<String, Any?> ?: return@mapNotNull null
            val choices = (m["choices"] as? List<Any?>).orEmpty().map { it as? String ?: return@mapNotNull null }
            val answer = (m["answer"] as? Number)?.toInt() ?: return@mapNotNull null
            if (choices.size < 2 || answer !in choices.indices) return@mapNotNull null
            QuizQuestion(m["question"] as? String ?: return@mapNotNull null, choices, answer, m["why"] as? String ?: "", m["note"] as? String ?: "")
        }
        val skip = (o["skip"] as? List<Any?>).orEmpty().filterIsInstance<String>()
        return qs to skip
    }
}

/**
 * The last quiz score at each stop of a path, on this tablet only, as "You are here" is ([ItinHere]): kept in the app's
 * settings, never in the path's file, so two devices never clash over them. The settings value is JSON,
 * {"quiz":[{"path","scores":{stop:{"right","of","at"}}}]}, newest path first; the oldest of more than [KEEP] is dropped.
 */
object ItinScores {
    private const val KEEP = 50

    @Suppress("UNCHECKED_CAST")
    private fun read(json: String?): List<Pair<String, Map<String, QuizScore>>> = try {
        (MiniJson.parse(json ?: return emptyList())["quiz"] as? List<Any?>).orEmpty().mapNotNull { e ->
            val m = e as? Map<String, Any?> ?: return@mapNotNull null
            val p = m["path"] as? String ?: return@mapNotNull null
            val s = (m["scores"] as? Map<String, Any?>).orEmpty().mapNotNull { (stop, v) ->
                val x = v as? Map<String, Any?> ?: return@mapNotNull null
                val right = (x["right"] as? Number)?.toInt() ?: return@mapNotNull null
                val of = (x["of"] as? Number)?.toInt() ?: return@mapNotNull null
                stop to QuizScore(right, of, (x["at"] as? Number)?.toLong() ?: 0L)
            }.toMap()
            p to s
        }
    } catch (_: IllegalArgumentException) { emptyList() }

    /** The last score at [stop] (a note ID, or [ItinQuiz.END]) of path [pathId], or null. */
    fun last(json: String?, pathId: String, stop: String): QuizScore? = read(json).firstOrNull { it.first == pathId }?.second?.get(stop)

    /** [json] with the score [right] of [of] at [stop] of path [pathId]. */
    fun set(json: String?, pathId: String, stop: String, right: Int, of: Int, at: Long = System.currentTimeMillis()): String {
        val all = read(json)
        val mine = all.firstOrNull { it.first == pathId }?.second.orEmpty() + (stop to QuizScore(right, of, at))
        val list = (listOf(pathId to mine) + all.filter { it.first != pathId }).take(KEEP)
        return MiniJson.write(mapOf("quiz" to list.map { (p, s) ->
            linkedMapOf<String, Any?>("path" to p, "scores" to s.mapValues { (_, q) -> linkedMapOf<String, Any?>("right" to q.right, "of" to q.of, "at" to q.at) })
        }))
    }
}
