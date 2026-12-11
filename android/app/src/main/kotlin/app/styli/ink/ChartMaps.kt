package app.styli.ink

/**
 * The outlines a map chart draws: the world's countries, Canada's provinces and territories and the US states. They
 * are the core's own files (core/internal/inkdraw/maps, made by tools/maps/build.py, already projected), read here the
 * same way, so the tablet and the core draw the same picture and match the same names. No Android, so it is tested on
 * the JVM.
 */
object ChartMaps {
    /** The maps there are, as a chart names them ([Chart.map]); an unknown or empty name is the world. */
    val NAMES = listOf("world", "canada", "usa")

    /** How a map is named in the chart window. */
    fun label(name: String) = when (name) { "canada" -> "Canada"; "usa" -> "United States"; else -> "World" }

    /** A region: its code and name, where its label goes, and its outline as rings of x, y pairs in map units (y down). */
    class Region(val code: String, val name: String, val keys: List<String>, val lx: Double, val ly: Double, val rings: List<DoubleArray>)

    class GeoMap(val w: Double, val h: Double, val regions: List<Region>, private val byKey: Map<String, Int>) {
        /** The region a category names (by code or name, ignoring case, accents, spaces and dots), or -1. */
        fun find(s: String): Int = byKey[key(s)] ?: -1
    }

    private val loaded = HashMap<String, GeoMap>()

    /** The map called [name], read once; the world for a name there is none of. */
    @Synchronized fun named(name: String): GeoMap {
        val n = if (name in NAMES) name else "world"
        return loaded.getOrPut(n) {
            val text = ChartMaps::class.java.getResourceAsStream("/$n.map")?.use { it.readBytes().toString(Charsets.UTF_8) }
            text?.let { parse(it) } ?: GeoMap(1.0, 1.0, emptyList(), emptyMap())
        }
    }

    /** Reads the format tools/maps/build.py writes; null if the first line is not a map's. */
    fun parse(s: String): GeoMap? {
        val lines = s.split("\n")
        val head = lines[0].trim().split(Regex("\\s+"))
        if (head.size < 5 || head[0] != "styli-map" || head[1] != "1") return null
        val w = maxOf(1.0, head[3].toDoubleOrNull() ?: 0.0); val h = maxOf(1.0, head[4].toDoubleOrNull() ?: 0.0)
        class Building(val code: String, val name: String, val keys: List<String>, val lx: Double, val ly: Double) { val rings = ArrayList<DoubleArray>() }
        val regions = ArrayList<Building>()
        for (ln in lines.drop(1)) {
            val f = ln.split("\t")
            if (f[0] == "R" && f.size >= 6) {
                val keys = (listOf(f[1], f[2]) + f[3].split("|")).map { key(it) }.filter { it.isNotEmpty() }
                regions.add(Building(f[1], f[2], keys, f[4].toDoubleOrNull() ?: 0.0, f[5].toDoubleOrNull() ?: 0.0))
            } else if (f[0] == "P" && f.size >= 2 && regions.isNotEmpty()) {
                val nums = f[1].trim().split(Regex("\\s+")).filter { it.isNotEmpty() }
                val ring = DoubleArray(nums.size / 2 * 2)
                var x = 0.0; var y = 0.0
                var i = 0
                while (i + 1 < nums.size) { x += nums[i].toDouble(); y += nums[i + 1].toDouble(); ring[i] = x; ring[i + 1] = y; i += 2 }
                regions.last().rings.add(ring)
            }
        }
        // Codes and names win over the other names when two regions share one (as in the core).
        val byKey = HashMap<String, Int>()
        for (pass in 0..1) for ((i, r) in regions.withIndex()) for ((j, k) in r.keys.withIndex()) if ((pass == 0) == (j < 2)) byKey.putIfAbsent(k, i)
        return GeoMap(w, h, regions.map { Region(it.code, it.name, it.keys, it.lx, it.ly, it.rings) }, byKey)
    }

    /** The plain letter for an accented Latin one: the same table as the core's maps.go, so both match the same names. */
    private val FOLD: Map<Char, Char> = buildMap {
        for ((plain, accented) in listOf('a' to "àáâãäåā", 'c' to "çčć", 'e' to "èéêëē", 'i' to "ìíîï", 'n' to "ñ", 'o' to "òóôõöøō", 's' to "šś", 'u' to "ùúûüū", 'y' to "ýÿ", 'z' to "žźż"))
            for (ch in accented) put(ch, plain)
    }

    /** A name as it is matched: lower case, accents dropped, "&" read as "and", and only letters and digits kept. */
    fun key(s: String): String {
        val b = StringBuilder()
        for (c0 in s.replace("&", "and").lowercase(java.util.Locale.ROOT)) {
            val c = FOLD[c0] ?: c0
            if (c in 'a'..'z' || c in '0'..'9') b.append(c)
        }
        return b.toString()
    }

    /** The value of each region a map chart names (two rows naming one region add up), the lowest and highest, and the rows that name no region. */
    class Data(val map: GeoMap, val value: Map<Int, Double>, val lo: Double, val hi: Double, val unknown: List<Int>) {
        /** How far up the colour ramp [v] sits (0 the lowest, 1 the highest; 1 when all are the same). */
        fun shadeOf(v: Double) = if (hi <= lo) 1.0 else (v - lo) / (hi - lo)
    }

    fun data(c: Chart): Data {
        val m = named(c.map)
        val value = LinkedHashMap<Int, Double>()
        val unknown = ArrayList<Int>()
        val s = c.series.firstOrNull()
        if (s != null) for ((i, name) in c.categories.withIndex()) {
            val v = s.at(i) ?: continue
            val r = m.find(name)
            if (r < 0) unknown.add(i) else value[r] = (value[r] ?: 0.0) + v
        }
        return Data(m, value, value.values.minOrNull() ?: 0.0, value.values.maxOrNull() ?: 0.0, unknown)
    }

    /** The categories of [c] that name no region on its map (the chart window marks them). */
    fun unknownNames(c: Chart): Set<Int> {
        val m = named(c.map)
        return c.categories.indices.filter { c.categories[it].isNotBlank() && m.find(c.categories[it]) < 0 }.toSet()
    }

    /** The scale and offset that put the map's units in the middle of [p], as large as fits, not stretched. */
    fun fit(m: GeoMap, p: Box): Triple<Double, Double, Double> {
        val s = minOf((p.r - p.l) / m.w, (p.b - p.t) / m.h)
        return Triple(s, p.l + ((p.r - p.l) - m.w * s) / 2, p.t + ((p.b - p.t) - m.h * s) / 2)
    }
}
