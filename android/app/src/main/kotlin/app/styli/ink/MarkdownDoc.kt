package app.styli.ink

import java.io.File
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import java.nio.charset.CodingErrorAction

/**
 * One Markdown file open in the editor. The file is plain text and stays exactly what the person typed. This class only
 * moves text between the editor and the file, and keeps one promise: it never overwrites text it has not seen. It
 * remembers what the file said when it last read or wrote it; if the file says something else at the next save (another
 * app, a computer, or a sync changed it), [save] refuses until the editor says to go ahead, and then it first keeps
 * the other version beside the file, so neither version is lost. No Android in here, so it is tested on the JVM.
 *
 * A note's sticky notes and to-dos live in a block at its end (NoteCards.split). The editor never shows that block: it
 * gets the note's own text, and each save puts the block back as the file has it then. A change elsewhere to the block
 * alone (a to-do ticked in the Nexus or on another device) is taken in quietly, since the editor's text did not change.
 */
class MarkdownDoc(val file: File) {
    private var seen: String? = null // what the file said when we last read or wrote it, cards block and all

    /** The note's own text, for the editor to show. Throws, in plain words, if the file is too big or is not text. */
    fun load(): String = read(file).also { seen = it }.let { NoteCards.split(it).first }

    /** The note's own text as it is on disk now (null if it is gone), for showing "their version" next to the editor's. */
    fun theirs(): String? = if (file.isFile) NoteCards.split(read(file)).first else null

    /** Takes what is on disk now as the text the editor has shown, so the next save goes through. Returns its own text. */
    fun useTheirs(): String? = (if (file.isFile) read(file) else null).also { seen = it }?.let { NoteCards.split(it).first }

    /**
     * Writes [text], the note's own text, with the file's cards block after it. Returns [OK], or [CHANGED] if the file's own
     * text is not what this last saw (changed or gone) and [force] is not set. With [force], the version on disk is kept first
     * as "<name> (other version).md" beside it. Throws if it cannot write.
     */
    fun save(text: String, force: Boolean = false): String {
        val now = if (file.isFile) read(file) else null
        val last = seen
        // Only the cards block moved since: take it in, and save on top of it.
        if (now != null && last != null && now != last && NoteCards.split(now).first.trimEnd() == NoteCards.split(last).first.trimEnd()) seen = now
        if (now != seen && !force) return CHANGED
        val full = NoteCards.join(text, NoteCards.split(now ?: "").second)
        if (now == full) { seen = full; return OK } // already says this
        if (now != null && now != seen) keepBeside(now) // a forced save over someone else's change: that change is kept
        file.parentFile?.mkdirs()
        val tmp = File(file.parentFile, ".${file.name}.tmp")
        try {
            java.io.FileOutputStream(tmp).use { it.write(full.toByteArray(Charsets.UTF_8)); it.fd.sync() }
            if (!tmp.renameTo(file)) throw IOException("could not replace ${file.name}")
        } catch (e: IOException) { tmp.delete(); throw e }
        seen = full
        return OK
    }

    private fun keepBeside(text: String) {
        val base = file.name.removeSuffix(".md").removeSuffix(".MD")
        var n = 1
        var copy: File
        do { copy = File(file.parentFile, "$base (other version${if (n > 1) " $n" else ""}).md"); n++ } while (copy.exists())
        copy.writeText(text)
    }

    companion object {
        const val OK = "ok"
        const val CHANGED = "changed"
        /** Past this the editor would be too slow to be worth opening (the desktop app's limit too). */
        const val MAX_BYTES = 64L * 1024 * 1024

        /** Reads [f] as UTF-8; a file that is not valid text is refused rather than opened, because saving it would damage it. */
        fun read(f: File): String {
            if (f.length() > MAX_BYTES) throw IOException("This file is too big to open here (over 64 MB).")
            return decode(f.readBytes())
        }

        /** Reads at most the size limit plus one byte from [ins], so a huge file is refused by [decode] without being held in memory. */
        fun readLimited(ins: java.io.InputStream): ByteArray {
            val out = java.io.ByteArrayOutputStream(); val buf = ByteArray(64 * 1024)
            while (out.size() <= MAX_BYTES) { val n = ins.read(buf); if (n < 0) break; out.write(buf, 0, n) }
            return out.toByteArray()
        }

        fun decode(bytes: ByteArray): String {
            if (bytes.size > MAX_BYTES) throw IOException("This file is too big to open here (over 64 MB).")
            return try {
                Charsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT).onUnmappableCharacter(CodingErrorAction.REPORT)
                    .decode(ByteBuffer.wrap(bytes)).toString().removePrefix("\uFEFF")
            } catch (e: CharacterCodingException) { throw IOException("This file is not plain text, so it is not opened here.") }
        }
    }
}
