package app.styli.ink

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.net.Uri
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sqrt

/** The JSON snapshots the home screen widgets read, and the Nexus chart drawing itself. */
object WidgetSync {

    /** Open tasks a daily widget shows. */
    const val MAX_TASKS = 5

    /** Preview lines a daily widget shows. */
    const val MAX_PREVIEW = 4

    /** Nodes the Nexus chart keeps. */
    const val MAX_NODES = 48

    /** Hub labels the Nexus chart draws. */
    private const val MAX_LABELS = 5

    /** Kept nodes land in this part of the chart so their labels stay on screen. */
    private const val MIN_POS = 0.08
    private const val MAX_POS = 0.92

    private const val DAILY_JSON = "widget-daily.json"
    private const val NEXUS_JSON = "widget-nexus.json"

    /** Today's note snapshot. */
    fun dailySnapshot(context: Context): File = File(context.filesDir, DAILY_JSON)

    /** The Nexus chart snapshot. */
    fun nexusSnapshot(context: Context): File = File(context.filesDir, NEXUS_JSON)

    /** Recomputes today's note snapshot from the vault at [root] and redraws the daily widgets. */
    fun refreshDaily(context: Context, root: File) {
        val name = isoDate(System.currentTimeMillis())
        val note = dailyNoteFile(root, name)
        val text = note?.let { file -> runCatching { file.readText() }.getOrDefault("") } ?: ""
        val tasks = ArrayList<String>()
        val preview = ArrayList<String>()
        var openTotal = 0
        var done = 0
        for (raw in text.lineSequence()) {
            val line = raw.trim()
            if (line.isEmpty() || line.startsWith("<!--") || line.startsWith("-->")) continue
            val openTask = taskText(line, "[ ]")
            if (openTask != null) {
                openTotal++
                if (tasks.size < MAX_TASKS) tasks.add(openTask)
                continue
            }
            if (taskText(line, "[x]") != null || taskText(line, "[X]") != null) {
                done++
                continue
            }
            if (preview.size >= MAX_PREVIEW) continue
            val stripped = line.trimStart('#').trim()
            if (stripped.isEmpty()) continue
            preview.add(stripped)
        }
        val json = JSONObject()
        json.put("date", name)
        json.put("hasNote", note != null)
        json.put("hasInk", File(root, "$DAILY_FOLDER/$name.ink").isFile)
        json.put("openCount", openTotal)
        json.put("doneCount", done)
        json.put("tasks", JSONArray(tasks))
        json.put("preview", JSONArray(preview))
        writeAtomically(dailySnapshot(context), json)
        DailyNoteWidgetProvider.updateAll(context)
    }

    /** Writes the Nexus chart snapshot and redraws the chart widgets. */
    fun refreshNexus(
        context: Context,
        noteCount: Int,
        linkCount: Int,
        titles: List<String>,
        xs: List<Double>,
        ys: List<Double>,
        degrees: List<Int>,
        ea: List<Int>,
        eb: List<Int>,
    ) {
        val count = minOf(titles.size, xs.size, ys.size, degrees.size)
        val kept = (0 until count).sortedByDescending { degrees[it] }.take(MAX_NODES).sorted()
        val xMin = kept.map { xs[it] }.minOrNull() ?: 0.0
        val xMax = kept.map { xs[it] }.maxOrNull() ?: 0.0
        val yMin = kept.map { ys[it] }.minOrNull() ?: 0.0
        val yMax = kept.map { ys[it] }.maxOrNull() ?: 0.0
        val nodes = JSONArray()
        val slot = HashMap<Int, Int>()
        for ((index, old) in kept.withIndex()) {
            slot[old] = index
            val node = JSONObject()
            node.put("title", titles[old])
            node.put("x", normalize(xs[old], xMin, xMax))
            node.put("y", normalize(ys[old], yMin, yMax))
            node.put("degree", degrees[old])
            nodes.put(node)
        }
        val edges = JSONArray()
        val seen = HashSet<Long>()
        for (i in ea.indices) {
            if (i >= eb.size) break
            val a = slot[ea[i]] ?: continue
            val b = slot[eb[i]] ?: continue
            if (a == b) continue
            val key = (min(a, b).toLong() shl 32) or max(a, b).toLong()
            if (!seen.add(key)) continue
            edges.put(JSONArray().put(a).put(b))
        }
        val json = JSONObject()
        json.put("notes", noteCount)
        json.put("links", linkCount)
        json.put("nodes", nodes)
        json.put("edges", edges)
        writeAtomically(nexusSnapshot(context), json)
        NexusChartWidgetProvider.updateAll(context)
    }

    /**
     * The Nexus as a bitmap for the home screen widget: the whole engraved star chart, edge to edge with no frame or border
     * (as the iPhone's widget), and every note on it in its topic's colour, the best-linked named.
     */
    fun renderNexusBitmap(context: Context, widthPx: Int, heightPx: Int): Bitmap {
        val width = max(widthPx, 1)
        val height = max(heightPx, 1)
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val dark = isNight(context)
        val w = width.toFloat(); val h = height.toFloat()
        val unit = min(w, h)
        val ink = if (dark) Color.rgb(243, 236, 223) else Color.rgb(30, 27, 23)
        val paper = if (dark) Color.rgb(20, 18, 15) else Color.rgb(242, 232, 212)
        val cx = w / 2f; val cy = h / 2f
        val chartScale = max(w, h) * 0.62f / NexusSky.CHART_RINGS.last()
        NexusSky.drawChart(canvas, w, h, paper, ink, dark, cx, cy, chartScale, widgetSpecks, emptyList(), Typeface.SERIF, framed = false)

        val json = readJson(nexusSnapshot(context)) ?: return bitmap
        val stored = json.optJSONArray("nodes") ?: return bitmap
        val edges = json.optJSONArray("edges") ?: JSONArray()
        val rawNodes = ArrayList<Point>()
        for (i in 0 until stored.length()) {
            val node = stored.optJSONObject(i) ?: continue
            rawNodes.add(Point(node.optDouble("x", 0.5).toFloat(), node.optDouble("y", 0.5).toFloat(), max(node.optInt("degree", 1), 1), node.optString("title", "")))
        }
        if (rawNodes.isEmpty()) return bitmap

        // The whole node cloud fitted to the widget, a margin in from each edge, so all of the Nexus shows.
        val minX = rawNodes.minOf { it.x }; val maxX = rawNodes.maxOf { it.x }
        val minY = rawNodes.minOf { it.y }; val maxY = rawNodes.maxOf { it.y }
        val pad = unit * 0.12f
        val k = min((w - 2 * pad) / max(0.05f, maxX - minX), (h - 2 * pad) / max(0.05f, maxY - minY))
        val points = rawNodes.map { n -> Point(cx + (n.x - (minX + maxX) / 2f) * k, cy + (n.y - (minY + maxY) / 2f) * k, n.degree, n.title) }

        val base = max(2.5f, unit * 0.011f)
        val radii = FloatArray(points.size) { i -> min(base * (1f + sqrt(points[i].degree.toFloat()) * 0.42f), unit * 0.05f) }
        val linkPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = max(1f, unit * 0.003f)
            color = if (dark) 0x42F3ECDF else 0x351E1B17
        }
        for (i in 0 until edges.length()) {
            val edge = edges.optJSONArray(i) ?: continue
            val a = edge.optInt(0, -1)
            val b = edge.optInt(1, -1)
            if (a < 0 || b < 0 || a >= points.size || b >= points.size) continue
            canvas.drawLine(points[a].x, points[a].y, points[b].x, points[b].y, linkPaint)
        }
        val palette = intArrayOf(
            Color.rgb(140, 192, 187), // Teal
            Color.rgb(169, 194, 148), // Sage
            Color.rgb(214, 143, 134), // Rose
            Color.rgb(217, 154, 114), // Terra
            Color.rgb(242, 162, 15),  // Honey
        )
        val nodePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.FILL }
        for (i in points.indices) {
            nodePaint.color = palette[i % palette.size]
            canvas.drawCircle(points[i].x, points[i].y, radii[i], nodePaint)
        }
        val labelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = ink
            textSize = max(11f, unit * 0.034f)
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.NORMAL)
        }
        val halo = Paint(labelPaint).apply { style = Paint.Style.STROKE; strokeWidth = labelPaint.textSize * 0.25f; color = paper }
        val room = w * 0.4f
        for (i in points.indices.sortedByDescending { points[it].degree }.take(MAX_LABELS)) {
            val point = points[i]
            if (point.title.isBlank()) continue
            var text = point.title.trim()
            if (labelPaint.measureText(text) > room) {
                while (text.length > 1 && labelPaint.measureText("$text...") > room) text = text.dropLast(1)
                text = "$text..."
            }
            val textWidth = labelPaint.measureText(text)
            var tx = point.x + radii[i] + 4f
            if (tx + textWidth > w - 6f) tx = point.x - radii[i] - 4f - textWidth
            tx = tx.coerceIn(6f, max(6f, w - 6f - textWidth))
            val ty = point.y + labelPaint.textSize * 0.35f
            canvas.drawText(text, tx, ty, halo)
            canvas.drawText(text, tx, ty, labelPaint)
        }
        return bitmap
    }

    private val widgetSpecks by lazy { NexusSky.speckField(7, 260, 1500.0) }

    /** Opens the app on [url] from a widget tap. */
    fun appIntent(context: Context, url: String): PendingIntent {
        val intent = Intent(context, MainActivity::class.java)
            .setAction(Intent.ACTION_VIEW)
            .setData(Uri.parse(url))
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        return PendingIntent.getActivity(
            context,
            url.hashCode(),
            intent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
    }

    /** A widget background that follows the system theme. */
    fun surfaceColor(context: Context): Int =
        if (isNight(context)) Color.rgb(22, 20, 17) else Color.rgb(250, 244, 233)

    /** Text on [surfaceColor]. */
    fun primaryTextColor(context: Context): Int =
        if (isNight(context)) Color.rgb(236, 227, 211) else Color.rgb(58, 52, 42)

    /** Quiet text on [surfaceColor]. */
    fun secondaryTextColor(context: Context): Int =
        if (isNight(context)) Color.rgb(176, 163, 140) else Color.rgb(138, 124, 99)

    /** Whether the system asks for the dark theme. */
    fun isNight(context: Context): Boolean =
        (context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) ==
            Configuration.UI_MODE_NIGHT_YES

    /** [file] parsed as JSON, or null when it is missing or broken. */
    fun readJson(file: File): JSONObject? =
        runCatching { if (file.isFile) JSONObject(file.readText()) else null }.getOrNull()

    private class Point(val x: Float, val y: Float, val degree: Int, val title: String)

    private fun writeAtomically(target: File, json: JSONObject) {
        val text = json.toString()
        runCatching {
            target.parentFile?.mkdirs()
            val temp = File(target.parentFile, target.name + ".tmp")
            temp.writeText(text)
            if (!temp.renameTo(target)) {
                target.writeText(text)
                temp.delete()
            }
        }
    }

    private fun normalize(value: Double, low: Double, high: Double): Double {
        if (high - low < 1e-9) return (MIN_POS + MAX_POS) / 2
        return MIN_POS + (value - low) / (high - low) * (MAX_POS - MIN_POS)
    }

    private fun dailyNoteFile(root: File, name: String): File? {
        val flat = File(root, "$DAILY_FOLDER/$name.md")
        if (flat.isFile) return flat
        val folder = File(root, "$DAILY_FOLDER/$name")
        if (!folder.isDirectory) return null
        return folder.listFiles()?.sortedBy { it.name }?.firstOrNull { it.isFile && it.name.endsWith(".md") }
    }

    private fun taskText(line: String, mark: String): String? {
        if (!line.startsWith("- ") && !line.startsWith("* ")) return null
        val body = line.substring(2).trimStart()
        if (!body.startsWith(mark)) return null
        return body.substring(mark.length).trim()
    }
}
