package app.styli.ink

/** Characters a Windows, macOS or Linux file name refuses, plus every control character. */
private const val unsafe = "<>:\"/\\|?*"

/** [name] with the characters a file system refuses turned into '-', and no trailing dots or spaces. */
fun fileSafe(name: String): String {
    val kept = name.map { c -> if (c in unsafe || c.code < 0x20) '-' else c }.joinToString("")
    val trimmed = kept.trimEnd('.', ' ')
    return trimmed.ifEmpty { "Untitled" }
}

/** The name of the file that sums up something called [name]. */
fun summaryName(name: String): String = "Summary of " + fileSafe(name)

/** The Markdown of a summing up: a title, one paragraph a sentence, then where it came from. */
fun summaryMarkdown(name: String, sourceLine: String, text: String): String =
    "# Summary of " + name + "\n\n" +
        text.split('\n').map { it.trim() }.filter { it.isNotEmpty() }.joinToString("\n\n") +
        "\n\n" + sourceLine + "\n"
