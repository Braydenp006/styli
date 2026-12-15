package app.styli.ink

const val WINDOWS_NAME_HINT = "Windows can't use this name. Avoid names like CON or NUL, the characters < > : \" / \\ | ? *, and a dot or space at the end."

private val RESERVED = setOf("CON", "PRN", "AUX", "NUL")

private val ILLEGAL = "<>:\"/\\|?*"

/** True when [name] is a name Windows can hold too, so a synced library never breaks there. */
fun isPortableName(name: String): Boolean {
    if (name.isEmpty()) return false
    if (name.endsWith(".") || name.endsWith(" ")) return false
    for (c in name) {
        if (c.code < 0x20 || c.code == 0x7f || c in ILLEGAL) return false
    }
    val stem = name.substringBefore('.').trimEnd(' ').uppercase()
    if (stem in RESERVED) return false
    if (stem.length == 4 && (stem.startsWith("COM") || stem.startsWith("LPT"))) {
        val c = stem[3]
        if (c in '0'..'9' || c == '¹' || c == '²' || c == '³') return false
    }
    return true
}
