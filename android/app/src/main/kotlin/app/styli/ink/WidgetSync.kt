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

    /** The Nexus chart as a bitmap: encapsulates the entire Nexus circle with celestial ring and topic-coloured stars. */
    fun renderNexusBitmap(context: Context, widthPx: Int, heightPx: Int): Bitmap {
        val width = max(widthPx, 1)
        val height = max(heightPx, 1)
        val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
        val canvas = Canvas(bitmap)
        val dark = isNight(context)
        canvas.drawColor(if (dark) Color.rgb(19, 17, 14) else Color.rgb(250, 244, 233))

        val unit = min(width, height).toFloat()
        val pad = max(8f, unit * 0.04f)
        val cx = width / 2f
        val cy = height / 2f
        val circleR = max(12f, unit / 2f - pad)

        // Encapsulating Nexus circle: sky disc, subtle inner orbit, and outer celestial rim.
        val skyPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.FILL
            color = if (dark) Color.rgb(26, 23, 19) else Color.rgb(255, 253, 248)
        }
        canvas.drawCircle(cx, cy, circleR, skyPaint)
        val rimPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            style = Paint.Style.STROKE
            strokeWidth = max(1.5f, unit * 0.004f)
            color = if (dark) 0x38F3ECDF else 0x2B1E1B17
        }
        canvas.drawCircle(cx, cy, circleR, rimPaint)
        rimPaint.color = if (dark) 0x18F3ECDF else 0x141E1B17
        canvas.drawCircle(cx, cy, circleR * 0.56f, rimPaint)

        val json = readJson(nexusSnapshot(context)) ?: return bitmap
        val stored = json.optJSONArray("nodes") ?: return bitmap
        val edges = json.optJSONArray("edges") ?: JSONArray()
        val rawNodes = ArrayList<Point>()
        for (i in 0 until stored.length()) {
            val node = stored.optJSONObject(i) ?: continue
            rawNodes.add(Point(node.optDouble("x", 0.5).toFloat(), node.optDouble("y", 0.5).toFloat(), max(node.optInt("degree", 1), 1), node.optString("title", "")))
        }
        if (rawNodes.isEmpty()) return bitmap

        // Fit the full node cloud uniformly inside the circle so the entire Nexus is visible.
        val midX = (rawNodes.minOf { it.x } + rawNodes.maxOf { it.x }) / 2f
        val midY = (rawNodes.minOf { it.y } + rawNodes.maxOf { it.y }) / 2f
        val maxDist = max(0.05f, rawNodes.maxOf { sqrt((it.x - midX) * (it.x - midX) + (it.y - midY) * (it.y - midY)) })
        val usableR = circleR * 0.80f
        val points = rawNodes.map { n ->
            Point(cx + (n.x - midX) / maxDist * usableR, cy + (n.y - midY) / maxDist * usableR, n.degree, n.title)
        }

        val base = max(2.5f, unit * 0.011f)
        val radii = FloatArray(points.size) { i ->
            min(base * (1f + sqrt(points[i].degree.toFloat()) * 0.42f), unit * 0.05f)
        }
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
            val col = palette[i % palette.size]
            if (points[i].degree >= 3) {
                nodePaint.color = (col and 0x00FFFFFF) or (if (dark) 0x38000000 else 0x28000000)
                canvas.drawCircle(points[i].x, points[i].y, radii[i] * 2.0f, nodePaint)
            }
            nodePaint.color = col
            canvas.drawCircle(points[i].x, points[i].y, radii[i], nodePaint)
        }
        val labelPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            color = if (dark) Color.rgb(243, 236, 223) else Color.rgb(30, 27, 23)
            textSize = max(11f, unit * 0.034f)
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.NORMAL)
        }
        val hubs = points.indices.sortedByDescending { points[it].degree }.take(MAX_LABELS)
        val room = circleR * 0.85f
        for (i in hubs) {
            val point = points[i]
            if (point.title.isBlank()) continue
            var text = point.title.trim()
            if (labelPaint.measureText(text) > room) {
                while (text.length > 1 && labelPaint.measureText("$text...") > room) text = text.dropLast(1)
                text = "$text..."
            }
            val textWidth = labelPaint.measureText(text)
            var tx = point.x + radii[i] + 4f
            if (tx + textWidth > cx + circleR - 6f) tx = point.x - radii[i] - 4f - textWidth
            tx = max(tx, cx - circleR + 6f)
            canvas.drawText(text, tx, point.y + labelPaint.textSize * 0.35f, labelPaint)
        }
        return bitmap
    }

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
