package app.styli.ink

/**
 * Just enough JSON for the small files beside the notes (`file.json`, `.folder.json`, `trash.json`): one object of
 * strings, numbers (whole ones are Long), true or false, null, lists, and objects of those (the Markdown files' details in
 * `.folder.json`). A `note.json` may hold fields of a later version, so all of JSON is read and can be written back. Written as readable, indented text. There is
 * no JSON library on the JVM test classpath, and these files are too small to need one.
 */
object MiniJson {
    fun write(map: Map<String, Any?>): String = map.entries.joinToString(",\n", "{\n", "\n}\n") { (k, v) -> "  ${quote(k)}: ${value(v)}" }

    private fun value(v: Any?): String = when (v) {
        null -> "null"
        is Boolean, is Int, is Long, is java.math.BigDecimal -> v.toString()
        is String -> quote(v)
        is List<*> -> v.joinToString(", ", "[", "]") { value(it) }
        is Map<*, *> -> v.entries.joinToString(",\n    ", "{\n    ", "\n  }") { (k, x) -> "${quote(k as String)}: ${value(x)}" }
        else -> throw IllegalArgumentException("cannot write ${v::class.simpleName}")
    }

    private fun quote(s: String) = buildString {
        append('"')
        for (c in s) when {
            c == '"' -> append("\\\""); c == '\\' -> append("\\\\"); c == '\n' -> append("\\n"); c == '\t' -> append("\\t"); c == '\r' -> append("\\r")
            c < ' ' -> append("\\u%04x".format(c.code))
            else -> append(c)
        }
        append('"')
    }

    /** The object in [text]; throws IllegalArgumentException if it is not one this writer could have made. */
    fun parse(text: String): Map<String, Any?> {
        var i = 0
        fun fail(): Nothing = throw IllegalArgumentException("bad JSON near position $i")
        fun ws() { while (i < text.length && text[i].isWhitespace()) i++ }
        fun expect(c: Char) { ws(); if (i >= text.length || text[i] != c) fail(); i++ }
        fun str(): String {
            expect('"')
            val sb = StringBuilder()
            while (true) {
                if (i >= text.length) fail()
                val c = text[i++]
                if (c == '"') return sb.toString()
                if (c != '\\') { sb.append(c); continue }
                if (i >= text.length) fail()
                when (val e = text[i++]) {
                    'n' -> sb.append('\n'); 't' -> sb.append('\t'); 'r' -> sb.append('\r')
                    'b' -> sb.append('\b'); 'f' -> sb.append('\u000c')
                    'u' -> { if (i + 4 > text.length) fail(); sb.append(text.substring(i, i + 4).toInt(16).toChar()); i += 4 }
                    '"', '\\', '/' -> sb.append(e)
                    else -> fail()
                }
            }
        }
        lateinit var valueFn: () -> Any? // objects hold values and values hold objects; local functions cannot see ahead
        fun obj(): Map<String, Any?> {
            val out = LinkedHashMap<String, Any?>()
            expect('{'); ws()
            if (i >= text.length) fail()
            if (text[i] == '}') { i++; return out }
            while (true) {
                val k = str(); expect(':'); out[k] = valueFn(); ws()
                if (i >= text.length) fail()
                if (text[i] == ',') i++ else { expect('}'); break }
            }
            return out
        }
        fun value(): Any? {
            ws()
            if (i >= text.length) fail()
            return when {
                text[i] == '"' -> str()
                text[i] == '{' -> obj()
                text[i] == '[' -> {
                    i++; val out = ArrayList<Any?>(); ws(); if (i >= text.length) fail()
                    if (text[i] == ']') { i++; return out }
                    while (true) { out.add(valueFn()); ws(); if (i >= text.length) fail(); if (text[i] == ',') i++ else { expect(']'); break } }
                    out
                }
                text.startsWith("true", i) -> { i += 4; true }
                text.startsWith("false", i) -> { i += 5; false }
                text.startsWith("null", i) -> { i += 4; null }
                else -> {
                    val start = i
                    while (i < text.length && (text[i] in "+-.eE" || text[i].isDigit())) i++
                    text.substring(start, i).let { it.toLongOrNull() ?: it.toBigDecimalOrNull() } ?: fail()
                }
            }
        }
        valueFn = ::value
        return obj()
    }
}
