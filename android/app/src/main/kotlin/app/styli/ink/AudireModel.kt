package app.styli.ink

// Audire on the tablet and phone (DESIGN.md, Audire): what the core says about recordings, read with MiniJson so the
// unit tests can check it, and the small pieces of arithmetic the screens and the recorder share.

/** One line of a transcript: when it was said, in milliseconds, who said it ("" when not split into speakers) and what. */
data class AudireCue(val startMs: Long, val endMs: Long, val speaker: String, val text: String)

/** One recording as the Audire list shows it. [state] is "transcribing", "filling", "transcribed" or "filled". */
data class AudireListed(
    val note: String, val title: String, val path: String, val audio: String, val hasAudio: Boolean,
    val lengthMs: Long, val made: Long, val state: String,
)

/** Settings, Audire: fill out by itself or [tapOnly]; on this device's reader ([here], with [server] and [model]) or the atrium's. */
data class AudireSettings(val tapOnly: Boolean, val here: Boolean, val server: String, val model: String)

/** One of a note's recordings with its transcript and its speakers' names ("you", "1", "2"... to a name). */
data class AudireRecording(val listed: AudireListed, val cues: List<AudireCue>, val names: Map<String, String>)

/** A note's Audire views: its recordings, and its filled-out section if it has one ([edited] by hand, or [changed] since). */
data class AudireNote(
    val recordings: List<AudireRecording>, val filled: Boolean, val edited: Boolean, val changed: Boolean, val filling: Boolean,
    val spoken: Boolean = false, val plain: Boolean = false, val template: String = "", val best: String = "",
) {
    /** The kind it is written up as now: "Meeting", a template's name, or "" while it isn't written up. */
    val writtenAs: String
        get() = when {
            !filled || plain -> ""
            spoken -> template
            else -> "Meeting"
        }
}

/** One kind of note a recording can become: [example] is the Markdown of a note written in it, and [own] is a template of the person's. */
data class SpeakKind(val name: String, val example: String, val own: Boolean)

/** One parsed block of a [SpeakKind.example] preview. */
sealed interface ExampleBlock {
    data class Heading(val text: String) : ExampleBlock
    data class Task(val text: String, val done: Boolean) : ExampleBlock
    data class Bullet(val text: String) : ExampleBlock
    data class Numbered(val mark: String, val text: String) : ExampleBlock
    data class Table(val rows: List<List<String>>) : ExampleBlock
    data class Plain(val text: String) : ExampleBlock
}

/** A speech model the core offers ([here] once downloaded), and how its download is going. */
data class SpeechModel(val key: String, val about: String, val size: Long, val here: Boolean, val inUse: Boolean)
data class SpeechDownload(val key: String, val done: Long, val size: Long, val error: String, val over: Boolean)
/** [liveModel] is what live transcription uses while recording: the tiny or base model if here, else [model]. */
data class SpeechState(val model: String, val models: List<SpeechModel>, val download: SpeechDownload?, val noticeSeen: Boolean, val liveModel: String = "")

@Suppress("UNCHECKED_CAST")
object Audire {
    private fun s(m: Map<String, Any?>, k: String) = m[k] as? String ?: ""
    private fun n(m: Map<String, Any?>, k: String) = (m[k] as? Number)?.toLong() ?: 0L
    private fun objs(v: Any?) = (v as? List<Any?>).orEmpty().mapNotNull { it as? Map<String, Any?> }

    private fun listed(o: Map<String, Any?>) = AudireListed(
        s(o, "note"), s(o, "title"), s(o, "path"), s(o, "audio"), n(o, "audio_file") >= 0, n(o, "length_ms"), n(o, "made"), s(o, "state"),
    )

    private fun settings(o: Map<String, Any?>?): AudireSettings {
        val r = o?.get("reader") as? Map<String, Any?>
        return AudireSettings(o?.get("tap_only") == true, o?.get("here") == true, r?.let { s(it, "server") } ?: "", r?.let { s(it, "model") } ?: "")
    }

    /** The core's AudireJSON: every recording, newest first, and the settings. */
    fun parseList(json: String): Pair<List<AudireListed>, AudireSettings> {
        val o = MiniJson.parse(json)
        return objs(o["recordings"]).map(::listed) to settings(o["settings"] as? Map<String, Any?>)
    }

    /**
     * The Audire folders in the core's AudireJSON ("Audire/Work"), with each first-level folder a recording sits in, sorted
     * as the web app sorts them. A folder made on this device and still empty is in the core's list only.
     */
    fun parseFolders(json: String, list: List<AudireListed>): List<String> {
        val o = MiniJson.parse(json)
        val all = (o["folders"] as? List<Any?>).orEmpty().filterIsInstance<String>().toMutableSet()
        for (r in list) { // and every folder a recording sits in, at any depth
            val parts = r.path.split("/")
            if (parts.size > 2 && parts[0] == "Audire") for (k in 2 until parts.size) all.add(parts.subList(0, k).joinToString("/"))
        }
        return all.sortedBy { it.lowercase() }
    }

    /** The folders directly inside [parent] ("Audire" for the top), by name. */
    fun children(parent: String, folders: List<String>): List<String> =
        folders.filter { it.startsWith("$parent/") && '/' !in it.substring(parent.length + 1) }.sortedBy { folderName(it).lowercase() }

    /** The folder in [folders] a recording shows in, or "" for one in the Audire folder itself or a note elsewhere. */
    fun folderOf(r: AudireListed, folders: List<String>): String {
        val dir = r.path.substringBeforeLast("/", "")
        return folders.filter { dir == it || dir.startsWith("$it/") }.maxByOrNull { it.length } ?: "" // the deepest
    }

    /** A folder's own name: "Audire/Work" is "Work". */
    fun folderName(f: String): String = f.substringAfterLast("/")

    /** The core's RecordingsJSON for one note. */
    fun parseNote(json: String): AudireNote {
        val o = MiniJson.parse(json)
        val recs = objs(o["recordings"]).map { r ->
            val cues = objs(r["cues"]).map { AudireCue(n(it, "start_ms"), n(it, "end_ms"), s(it, "speaker"), s(it, "text")) }
            val names = (r["names"] as? Map<String, Any?>).orEmpty().mapValues { (_, v) -> v as? String ?: "" }.filterValues { it.isNotEmpty() }
            AudireRecording(listed(r), cues, names)
        }
        val sec = o["section"] as? Map<String, Any?>
        return AudireNote(
            recs, sec != null, sec?.get("edited") == true, sec?.get("changed") == true, o["filling"] == true,
            sec?.get("spoken") == true, sec?.get("plain") == true, sec?.let { s(it, "as") } ?: "", sec?.let { s(it, "best") } ?: "",
        )
    }

    /** The kinds of note a recording can become, from the core's JSON list; skips nameless entries and returns empty on bad JSON. */
    fun kinds(json: String): List<SpeakKind> = try {
        val o = MiniJson.parse("""{"kinds":$json}""")
        objs(o["kinds"]).mapNotNull { m ->
            val name = s(m, "name")
            if (name.isEmpty()) null else SpeakKind(name, s(m, "example"), m["own"] == true)
        }
    } catch (_: Exception) {
        emptyList()
    }

    /** Parses a [SpeakKind.example] Markdown string into blocks for the card preview (ExamplePreview.blocks in WriteItAs.swift). */
    fun exampleBlocks(md: String): List<ExampleBlock> {
        fun clean(text: String) = text.replace("**", "").replace("`", "")
        val parsed = ArrayList<ExampleBlock>()
        val rows = ArrayList<List<String>>()
        fun closeTable() {
            val first = rows.firstOrNull() ?: return
            parsed.add(ExampleBlock.Table(rows.map { r -> if (r.size >= first.size) r else r + List(first.size - r.size) { "" } }))
            rows.clear()
        }
        for (line in md.split('\n')) {
            val trimmed = line.trim()
            if (trimmed.isEmpty()) { closeTable(); continue }
            if (trimmed.startsWith("<!--") && trimmed.endsWith("-->")) continue
            if (trimmed.startsWith("|")) {
                val inner = trimmed.removePrefix("|").removeSuffix("|")
                if (inner.all { it == '-' || it == ':' || it == '|' || it == ' ' }) continue
                rows.add(inner.split('|').map { clean(it.trim()) })
                continue
            }
            closeTable()
            val hashes = trimmed.takeWhile { it == '#' }.length
            if (hashes > 0 && trimmed.drop(hashes).startsWith(" ")) {
                parsed.add(ExampleBlock.Heading(clean(trimmed.drop(hashes + 1))))
                continue
            }
            if (trimmed.startsWith("- [ ]")) {
                parsed.add(ExampleBlock.Task(clean(trimmed.drop(5).trim()), false))
                continue
            }
            if (trimmed.startsWith("- [x]") || trimmed.startsWith("- [X]")) {
                parsed.add(ExampleBlock.Task(clean(trimmed.drop(5).trim()), true))
                continue
            }
            if (trimmed.startsWith("- ") || trimmed.startsWith("* ")) {
                parsed.add(ExampleBlock.Bullet(clean(trimmed.drop(2))))
                continue
            }
            val digits = trimmed.takeWhile { it.isDigit() }
            if (digits.isNotEmpty() && trimmed.drop(digits.length).startsWith(". ")) {
                parsed.add(ExampleBlock.Numbered("$digits.", clean(trimmed.drop(digits.length + 2))))
                continue
            }
            parsed.add(ExampleBlock.Plain(clean(trimmed)))
        }
        closeTable()
        return parsed
    }

    /** The core's SpeechJSON. */
    fun parseSpeech(json: String): SpeechState {
        val o = MiniJson.parse(json)
        val models = objs(o["models"]).map { SpeechModel(s(it, "key"), s(it, "about"), n(it, "size"), it["here"] == true, it["in_use"] == true) }
        val d = (o["download"] as? Map<String, Any?>)?.let { SpeechDownload(s(it, "key"), n(it, "done"), n(it, "size"), s(it, "error"), it["over"] == true) }
        return SpeechState(s(o, "model"), models, d, o["notice_seen"] == true, s(o, "live_model"))
    }

    /** What PutTranscriptCues takes: [{"start_ms","end_ms","text"}]. */
    fun cuesJson(cues: List<AudireCue>): String = cues.joinToString(",", "[", "]") { """{"start_ms":${it.startMs},"end_ms":${it.endMs},"text":${quote(it.text)}}""" }

    /** What SetSpeakers takes: {"you" or "1".. : name}. */
    fun namesJson(names: Map<String, String>): String = names.entries.joinToString(",", "{", "}") { (k, v) -> "${quote(k)}:${quote(v)}" }

    private fun quote(s: String) = buildString {
        append('"')
        for (c in s) when {
            c == '"' -> append("\\\""); c == '\\' -> append("\\\\"); c == '\n' -> append("\\n"); c == '\t' -> append("\\t"); c == '\r' -> append("\\r")
            c < ' ' -> append("\\u%04x".format(c.code))
            else -> append(c)
        }
        append('"')
    }

    /** One segment as whisper_jni.c writes it: "start_ms\tend_ms\ttext"; null for an empty or broken one. */
    fun parseSegment(s: String): AudireCue? {
        val parts = s.split('\t', limit = 3)
        if (parts.size != 3) return null
        val text = parts[2].trim()
        if (text.isEmpty() || text == "[BLANK_AUDIO]") return null
        return AudireCue(parts[0].toLongOrNull() ?: return null, parts[1].toLongOrNull() ?: return null, "", text)
    }

    /** Live transcription's words without whisper's markers for silence and sounds ("[BLANK_AUDIO]", "(music)"). */
    fun said(text: String): String =
        text.replace(Regex("""\[[^\].,!?]*\]|\([^).,!?]*\)"""), " ").replace(Regex("""\s+"""), " ").trim()

    /** The end of [text], at most [n] characters, cut at a word: what the recording bar has room for. */
    fun lastWords(text: String, n: Int): String {
        val t = text.trim()
        if (t.length <= n) return t
        val end = t.takeLast(n)
        if (t[t.length - n - 1] == ' ') return "…$end"
        val at = end.indexOf(' ')
        return "…" + if (at >= 0) end.substring(at + 1) else end
    }

    /** The key a speaker is named by: "You" is "you", "Speaker 3" is "3" (and "Person 3", as transcripts said before 2026-12-15); "" for none. */
    fun speakerKey(speaker: String): String = when {
        speaker == "You" -> "you"
        else -> listOf("Speaker ", "Person ").firstNotNullOfOrNull { p ->
            if (speaker.startsWith(p)) speaker.removePrefix(p).takeIf { k -> k.isNotEmpty() && k.all { it.isDigit() } } else null
        } ?: ""
    }

    /** How a speaker with no name of its own is shown: You, or Speaker N. */
    fun unnamed(key: String): String = if (key == "you") "You" else "Speaker $key"

    /** The name a line shows: the name given to its speaker, else You or Speaker N, else the speaker as written. */
    fun shownSpeaker(speaker: String, names: Map<String, String>): String =
        speakerKey(speaker).let { k -> names[k] ?: if (k.isEmpty()) speaker else unnamed(k) }

    /** A length or a moment as the screens write it: 4:05, or 1:02:09 past an hour. */
    fun clock(ms: Long): String {
        val t = (ms.coerceAtLeast(0) / 1000)
        val h = t / 3600; val m = t / 60 % 60; val sec = t % 60
        return if (h > 0) "%d:%02d:%02d".format(h, m, sec) else "%d:%02d".format(m, sec)
    }

    /** Where a recording stands, in words for the list. */
    fun stateWords(state: String): String = when (state) {
        "transcribing" -> "Not transcribed yet"
        "filling" -> "Writing it up"
        "transcribed" -> "Transcribed"
        "filled" -> "Written up"
        else -> state
    }

    /** A download size in words: 77 MB, 1.2 GB. */
    fun size(bytes: Long): String = if (bytes >= 1_000_000_000) "%.1f GB".format(bytes / 1e9) else "${(bytes + 500_000) / 1_000_000} MB"

    /** The loudest sample of [n] bytes of 16-bit little-endian sound in [b], from 0 to 1: the recording bar's meter. */
    fun level(b: ByteArray, n: Int): Float {
        var peak = 0
        var i = 0
        while (i + 1 < n) {
            val v = (b[i].toInt() and 0xff) or (b[i + 1].toInt() shl 8)
            val a = if (v < 0) -v else v
            if (a > peak) peak = a
            i += 2
        }
        return (peak / 32768f).coerceIn(0f, 1f)
    }

    /** Milliseconds of raw recording (16 kHz, 16-bit, mono) in [bytes]. */
    fun rawMs(bytes: Long): Long = bytes / 32

    /** Raw recordings shorter than this are dropped: nothing was said. */
    const val MIN_RAW_BYTES = 16_000L // half a second
}

/**
 * Turns decoded sound at [rate] into what whisper takes, 16 kHz mono 16-bit, by straight-line interpolation: enough for
 * speech, and the Opus decoder hands over 48 kHz, an exact multiple. Feed it mono samples with [push]; it writes as it goes.
 */
class Resampler16k(private val rate: Int) {
    private val step = rate / 16000.0
    private var pos = 0.0 // the next output's position, in input samples since [base]
    private var prev: Short = 0
    private var havePrev = false

    /** Takes [n] more mono samples from [input] and returns the 16 kHz samples they complete. */
    fun push(input: ShortArray, n: Int): ShortArray {
        if (n <= 0) return ShortArray(0)
        if (rate == 16000) return input.copyOf(n)
        // The samples in view: the last one of the previous push (at index -1), then these.
        val out = ArrayList<Short>((n / step).toInt() + 2)
        val start = if (havePrev) -1 else 0
        while (true) {
            val i = kotlin.math.floor(pos).toLong()
            if (i + 1 > n - 1) break
            if (i < start) { pos = start.toDouble(); continue }
            val a = if (i < 0) prev.toInt() else input[i.toInt()].toInt()
            val b = input[(i + 1).toInt()].toInt()
            val f = pos - i
            out.add((a + (b - a) * f).toInt().toShort())
            pos += step
        }
        pos -= n
        prev = input[n - 1]
        havePrev = true
        return ShortArray(out.size) { out[it] }
    }
}

/** The last [capacity] bytes of a recording (whole 16-bit samples), for live transcription. Safe across threads. */
class AudioTail(private val capacity: Int) {
    private val ring = ByteArray(capacity)
    private var end = 0 // where the next byte goes
    private var size = 0

    @Synchronized fun add(buf: ByteArray, n: Int) {
        val from = maxOf(0, n - capacity) // more than fits: only the end of it
        for (i in from until n) { ring[end] = buf[i]; end = (end + 1) % capacity }
        size = minOf(capacity, size + (n - from))
    }

    /** What is held, oldest first. */
    @Synchronized fun snapshot(): ByteArray {
        val out = ByteArray(size)
        val start = (end - size + capacity) % capacity
        for (i in 0 until size) out[i] = ring[(start + i) % capacity]
        return out
    }

    @Synchronized fun clear() { end = 0; size = 0 }
}

private val AUDIRE_SECTION_MARK = "<!-- styli:audire made="
private val AUDIRE_ACTION_HEAD = Regex("^#{1,6}\\s+(?:action items?|to-?dos?|next steps?|follow[- ]?ups?)\\b", RegexOption.IGNORE_CASE)
private val AUDIRE_TASK_ITEM = Regex("^[-*+]\\s+\\[ ]\\s+(.+)$")
private val AUDIRE_BULLET_ITEM = Regex("^[-*+]\\s+(.+)$")
private val AUDIRE_DONE_PREFIX = Regex("^\\[[xX]]\\s+")
private val AUDIRE_TRAILING_STAMP = Regex("(?:\\s*\\[\\d{1,2}:\\d{2}(?::\\d{2})?]\\([^)]*#t=\\d+[^)]*\\))+\\s*$")

/** Pulls to-do items from the filled-out Audire section of a note's Markdown text. */
fun audireActionItems(noteText: String): List<String> {
    val start = noteText.indexOf(AUDIRE_SECTION_MARK)
    if (start < 0) return emptyList()
    val out = ArrayList<String>()
    val seen = HashSet<String>()
    var inActions = false
    for (raw in noteText.substring(start).lines()) {
        val line = raw.trim()
        if (line.isEmpty() || line.startsWith("<!--")) continue
        if (line.startsWith("#") && Regex("^#{1,6}\\s+").containsMatchIn(line)) {
            inActions = AUDIRE_ACTION_HEAD.containsMatchIn(line)
            continue
        }
        val item = AUDIRE_TASK_ITEM.matchEntire(line)?.groupValues?.get(1)
            ?: if (inActions) AUDIRE_BULLET_ITEM.matchEntire(line)?.groupValues?.get(1)?.takeUnless { AUDIRE_DONE_PREFIX.containsMatchIn(it) } else null
        if (item == null) continue
        val clean = item.replace(AUDIRE_TRAILING_STAMP, "").trim()
        if (clean.isNotEmpty() && seen.add(clean.lowercase())) out.add(clean)
    }
    return out
}

private val AUDIRE_SUMMARY_HEAD = Regex("^#{1,6}\\s+summary\\b", RegexOption.IGNORE_CASE)
private val AUDIRE_ANY_HEAD = Regex("^#{1,6}\\s+")
private val AUDIRE_ANY_STAMP = Regex("\\s*\\[\\d{1,2}:\\d{2}(?::\\d{2})?]\\([^)]*#t=\\d+[^)]*\\)")

/** The Summary of the filled-out Audire section of a note's Markdown text, as one plain paragraph ("" when it has none). */
fun audireSummary(noteText: String): String {
    val start = noteText.indexOf(AUDIRE_SECTION_MARK)
    if (start < 0) return ""
    val out = ArrayList<String>()
    var inside = false
    for (raw in noteText.substring(start).lines()) {
        val line = raw.trim()
        if (line.startsWith("<!--")) { if (inside) break else continue }
        if (AUDIRE_ANY_HEAD.containsMatchIn(line)) { if (inside) break; inside = AUDIRE_SUMMARY_HEAD.containsMatchIn(line); continue }
        if (!inside || line.isEmpty()) continue
        val text = line.replace(Regex("^[-*+]\\s+"), "").replace(AUDIRE_ANY_STAMP, "").replace("**", "").trim()
        if (text.isNotEmpty()) out.add(text)
    }
    return out.joinToString(" ")
}
