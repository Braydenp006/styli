package app.styli.ink

/**
 * The Nexus topic palettes, mirrored from the nexus-<id>-1..5 tokens in design/tokens.json (generated from it: change the tokens,
 * not these). Each is five stops, light and dark; a topic's colour is shaded along them by its tone (0..1), as the web does.
 */
object NexusPalette {
    class Palette(val name: String, val light: List<Int>, val dark: List<Int>)

    val ALL = listOf(
        Palette("Chart", listOf(0xFFC2A25A.toInt(), 0xFFB9744A.toInt(), 0xFFB0605A.toInt(), 0xFF7F9A6A.toInt(), 0xFF5E9A96.toInt()), listOf(0xFFE2CB8A.toInt(), 0xFFD99A72.toInt(), 0xFFD68F86.toInt(), 0xFFA9C294.toInt(), 0xFF8CC0BB.toInt())),
        Palette("Honey", listOf(0xFFB8860B.toInt(), 0xFFC8902E.toInt(), 0xFFB5651D.toInt(), 0xFF9C3D2E.toInt(), 0xFF6E3B5A.toInt()), listOf(0xFFF0C46A.toInt(), 0xFFE0AE57.toInt(), 0xFFE08A4F.toInt(), 0xFFD9705E.toInt(), 0xFFC489B0.toInt())),
        Palette("Spectrum", listOf(0xFFC0392B.toInt(), 0xFFB87A0E.toInt(), 0xFF3D8B37.toInt(), 0xFF2E7D9A.toInt(), 0xFF6A4C9C.toInt()), listOf(0xFFF28B82.toInt(), 0xFFF5C26B.toInt(), 0xFF8FD3A8.toInt(), 0xFF7CC4E0.toInt(), 0xFFB9A3E3.toInt())),
        Palette("Ocean", listOf(0xFF2A8C7A.toInt(), 0xFF1F7A99.toInt(), 0xFF3366B8.toInt(), 0xFF5552B0.toInt(), 0xFF6E44A0.toInt()), listOf(0xFF74D1BF.toInt(), 0xFF6EC3E0.toInt(), 0xFF8EAEF5.toInt(), 0xFFA9A4F5.toInt(), 0xFFC29CF0.toInt())),
        Palette("Forest", listOf(0xFF6A8F2A.toInt(), 0xFF2E6B45.toInt(), 0xFF3F6E5E.toInt(), 0xFF8A7A1E.toInt(), 0xFF7A5230.toInt()), listOf(0xFFB5D67A.toInt(), 0xFF8FD3A8.toInt(), 0xFF86C2AE.toInt(), 0xFFE0CF7A.toInt(), 0xFFD4A57A.toInt())),
    )

    /** The colour at [x] (0..1) along [stops], shaded straight between them (nexus.js shade). */
    fun shade(stops: List<Int>, x: Double): Int {
        val f = x.coerceIn(0.0, 1.0) * (stops.size - 1)
        val i = minOf(f.toInt(), stops.size - 2)
        val t = f - i
        fun ch(c: Int, s: Int) = (c shr s) and 0xFF
        fun mix(s: Int) = Math.round(ch(stops[i], s) + (ch(stops[i + 1], s) - ch(stops[i], s)) * t).toInt()
        return (0xFF shl 24) or (mix(16) shl 16) or (mix(8) shl 8) or mix(0)
    }
}
