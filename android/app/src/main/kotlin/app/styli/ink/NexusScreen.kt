package app.styli.ink

import android.animation.ValueAnimator
import android.content.Context
import android.widget.Toast
import android.graphics.Paint
import android.hardware.Sensor
import android.hardware.SensorEvent
import android.hardware.SensorEventListener
import android.hardware.SensorManager
import android.graphics.RectF
import android.graphics.Typeface
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min

/** The atrium's Nexus map, as GET /sync/v1/nexus sends it (core/internal/syncsrv/nexus.go). Indices tie it together. */
class NexusMap(val ids: Array<String>, val titles: Array<String>, val folders: Array<String>, val notebook: BooleanArray,
               val x: DoubleArray, val y: DoubleArray, val topic: IntArray,
               val ea: IntArray, val eb: IntArray, val score: DoubleArray, val reason: Array<String>,
               val topicName: Array<String>, val tone: DoubleArray,
               /** When the atrium sent this map (RFC 3339), on a map kept on this tablet while the atrium can't be reached; "" for a live map. */
               val saved: String = "") {
    val size get() = ids.size

    /** The line a kept map shows ("Saved map from 3 h ago. …"), or null for a live map. */
    val savedLine: String? get() = if (saved.isEmpty()) null else "Saved map from ${relativeTimeText(saved)}. The atrium can't be reached, so new links show once it's back."
    val links: Array<MutableList<Int>> = Array(ids.size) { mutableListOf() } // edge indices per note
    init { for (e in ea.indices) { links[ea[e]].add(e); links[eb[e]].add(e) } }

    /** The notes linked to [i], strongest first, each with the AI's reason. */
    fun near(i: Int): List<Pair<Int, String>> =
        links[i].sortedByDescending { score[it] }.map { e -> (if (ea[e] == i) eb[e] else ea[e]) to reason[e] }

    companion object {
        fun parse(json: String): NexusMap {
            val o = JSONObject(json)
            val n = o.getJSONArray("nodes"); val e = o.getJSONArray("edges"); val t = o.getJSONArray("topics")
            fun node(i: Int) = n.getJSONObject(i)
            fun edge(i: Int) = e.getJSONObject(i)
            val count = n.length()
            val ea = IntArray(e.length()) { edge(it).getInt("a") }; val eb = IntArray(e.length()) { edge(it).getInt("b") }
            require(ea.all { it in 0 until count } && eb.all { it in 0 until count }) { "a link to a note the map does not have" }
            return NexusMap(
                Array(count) { node(it).getString("id") }, Array(count) { node(it).optString("title") }, Array(count) { node(it).optString("folder") },
                BooleanArray(count) { node(it).optString("kind") == "notebook" },
                DoubleArray(count) { node(it).getDouble("x") }, DoubleArray(count) { node(it).getDouble("y") },
                IntArray(count) { node(it).optInt("topic", -1).takeIf { k -> k < t.length() } ?: -1 },
                ea, eb, DoubleArray(e.length()) { edge(it).optDouble("score", 0.0) }, Array(e.length()) { edge(it).optString("reason") },
                Array(t.length()) { t.getJSONObject(it).optString("name") }, DoubleArray(t.length()) { t.getJSONObject(it).optDouble("tone", 0.0) },
                o.optString("saved"),
            )
        }

        /** The view that fits the map's notes into w by h (dp) with [pad] round it (nexuslayout.js fitView). */
        fun fit(m: NexusMap, w: Double, h: Double, pad: Double): NexusView {
            if (m.size == 0 || w <= 0 || h <= 0) return NexusView(1.0, 0.0, 0.0)
            val x0 = m.x.min(); val x1 = m.x.max(); val y0 = m.y.min(); val y1 = m.y.max()
            val s = (0.85 * min(max(w - 2 * pad, 1.0) / max(x1 - x0, 1.0), max(h - 2 * pad, 1.0) / max(y1 - y0, 1.0))).coerceIn(0.15, 6.0)
            return NexusView(s, -(x0 + x1) / 2 * s, -(y0 + y1) / 2 * s)
        }

        fun dot(links: Int) = 6f + min(links, 12) * 0.5f // 6 to 12 dp by how connected a note is (nexus.js DOT)
    }
}

private sealed interface NexusLoad {
    data object Loading : NexusLoad
    data class Off(val why: String) : NexusLoad
    data class Ready(val map: NexusMap) : NexusLoad
}

private const val CARD_DOCK = 170.0 // half the card and its margin: a picked note sits in the middle of what is left
private const val HUB_LINKS = 5
private const val HUB_ZOOM = 1.5

/**
 * The Nexus: the atrium's map of how notes link, drawn on the engraved star chart. Drag to pan, pinch to zoom, tap a note for
 * its card; the atrium arranges the map, this only draws it. The core keeps the last map, so while the atrium can't be
 * reached the kept one shows, with a line saying how old it is; with no kept map it says the atrium is needed. Everything is drawn in dp, so the web's sizes carry over unchanged.
 */
@Composable
fun NexusScreen(lib: Library, root: File?, settings: AppSettings, onOpen: (NoteFile) -> Unit, onStartPath: (String) -> Unit = {}) {
    var load by remember { mutableStateOf<NexusLoad>(NexusLoad.Loading) }
    var local by remember { mutableStateOf<Map<String, NoteFile>?>(null) } // the atrium's ids of the notes on this tablet
    var asList by remember { mutableStateOf(false) } // the map or the list of it; the map stays composed, so the camera and picked note survive a switch
    LaunchedEffect(Unit) {
        val core = SyncCore.current
        if (core == null || !core.status.paired) { load = NexusLoad.Off("Pair this tablet with an atrium in Settings, and the Nexus shows how your notes link."); return@LaunchedEffect }
        load = try {
            NexusLoad.Ready(withContext(Dispatchers.IO) { NexusMap.parse(core.nexus()) })
        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
            NexusLoad.Off(e.message ?: "The atrium could not be reached.")
        }
        if (root == null) { local = emptyMap(); return@LaunchedEffect }
        local = withContext(Dispatchers.IO) {
            val ids = runCatching { core.idsByPath() }.getOrDefault(emptyMap())
            lib.root.allFiles().mapNotNull { (_, f) -> f.disk?.let { ConvertState.relPath(root, it) }?.let { rel -> ids[rel]?.let { it to f } } }.toMap()
        }
    }
    when (val l = load) {
        NexusLoad.Loading -> Message("Nexus", "Asking the atrium for the map…")
        is NexusLoad.Off -> Message("Needs the atrium", l.why)
        is NexusLoad.Ready -> if (l.map.size == 0) Message("Nexus", "No notes on the map yet.") else {
            val sty = LocalSty.current
            Box(Modifier.fillMaxSize()) {
                NexusChart(l.map, local, root, settings, onOpen, onStartPath, Modifier.shownOnlyIf(!asList), !asList)
                if (asList) NexusList(l.map, local, onOpen, Modifier.fillMaxSize().background(sty.bg))
                Column(Modifier.align(Alignment.TopStart).padding(StySize.space4)) {
                    TextButton({ asList = !asList }, Modifier
                        .background(sty.surface, RoundedCornerShape(50)).border(1.dp, sty.border, RoundedCornerShape(50))) {
                        Text(if (asList) "Map" else "List", color = sty.ink, style = MaterialTheme.typography.labelLarge)
                    }
                    // A map kept on this tablet while the atrium can't be reached says so, and how old it is.
                    l.map.savedLine?.let {
                        Text(it, Modifier.padding(top = StySize.space2).widthIn(max = 360.dp)
                            .background(sty.surface, RoundedCornerShape(StySize.radiusMd)).border(1.dp, sty.border, RoundedCornerShape(StySize.radiusMd))
                            .padding(horizontal = StySize.space3, vertical = StySize.space2),
                            color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
}

@Composable
private fun Message(title: String, blurb: String) {
    val sty = LocalSty.current
    Column(Modifier.fillMaxSize().padding(horizontal = StySize.space6, vertical = StySize.space5)) {
        Text(title, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
        Text(blurb, Modifier.padding(top = StySize.space2), color = sty.inkMuted)
    }
}

@Composable
private fun NexusChart(m: NexusMap, local: Map<String, NoteFile>?, root: File?, settings: AppSettings, onOpen: (NoteFile) -> Unit,
                       onStartPath: (String) -> Unit, modifier: Modifier, back: Boolean) {
    val sty = LocalSty.current
    val d = LocalDensity.current.density
    val scope = rememberCoroutineScope()
    val ink = sty.ink.toArgb(); val muted = sty.inkMuted.toArgb(); val honeyText = sty.honeyText.toArgb(); val bg = sty.bg.toArgb()
    val dark = 0.299 * ((bg shr 16) and 255) + 0.587 * ((bg shr 8) and 255) + 0.114 * (bg and 255) < 128
    fun mixTo(c: Int, r: Int, g: Int, b: Int, t: Double): Int {
        fun ch(s: Int, to: Int) = Math.round(((c shr s) and 255) + (to - ((c shr s) and 255)) * t).toInt()
        return (0xFF shl 24) or (ch(16, r) shl 16) or (ch(8, g) shl 8) or ch(0, b)
    }
    val paper = if (dark) mixTo(bg, 0, 0, 0, 0.25) else mixTo(bg, 214, 196, 160, 0.35) // nexus.js paperOf
    val palette = NexusPalette.ALL[settings.nexusPalette].let { if (dark) it.dark else it.light }
    val topicColour = remember(m, palette) { IntArray(m.tone.size) { NexusPalette.shade(palette, m.tone[it]) } }
    val specks = remember { NexusSky.speckField(7, 260, 1500.0) }
    // Each topic of two or more notes: its centre and reach, for its dotted ring.
    val rings = remember(m) {
        val members = Array(m.tone.size) { mutableListOf<Int>() }
        for (i in 0 until m.size) if (m.topic[i] >= 0) members[m.topic[i]].add(i)
        members.mapIndexedNotNull { t, list ->
            if (list.size < 2) return@mapIndexedNotNull null
            val cx = list.sumOf { m.x[it] } / list.size; val cy = list.sumOf { m.y[it] } / list.size
            Triple(t, cx to cy, list.maxOf { hypot(m.x[it] - cx, m.y[it] - cy) })
        }
    }
    // A dense map: smaller dots and fainter links, so the links weave together instead of turning into a blot (nexus.js).
    val many = ((m.size - 150) / 850.0).coerceIn(0.0, 1.0)
    val dotScale = (1 - 0.55 * many).toFloat()
    // Links of one rounded strength go in one array of line ends: a handful of drawLines a frame, not one per link.
    val linkBatches = remember(m) {
        val by = HashMap<Int, MutableList<Int>>()
        for (e in m.ea.indices) by.getOrPut(Math.round((0.12 + 0.68 * m.score[e]) * (1 - 0.6 * many) * 20).toInt()) { mutableListOf() }.add(e)
        by.map { (k, es) -> k / 20f to FloatArray(es.size * 4).also { a -> es.forEachIndexed { j, e -> a[j * 4] = m.x[m.ea[e]].toFloat(); a[j * 4 + 1] = m.y[m.ea[e]].toFloat(); a[j * 4 + 2] = m.x[m.eb[e]].toFloat(); a[j * 4 + 3] = m.y[m.eb[e]].toFloat() } } }
    }
    val paint = remember { Paint().apply { isAntiAlias = true } }
    val text = remember { Paint().apply { isAntiAlias = true; textSize = 12f } }
    val square = remember { RectF() }

    // The tablet's tilt: the notes, links and titles lean up to 8 dp against the star chart, which stays put.
    val sensorContext = LocalContext.current
    val view0 = LocalView.current
    var tilt by remember { mutableStateOf(0f to 0f) }
    DisposableEffect(back) {
        var manager: SensorManager? = null
        var listener: SensorEventListener? = null
        val sm = sensorContext.getSystemService(Context.SENSOR_SERVICE) as? SensorManager
        val gravity = sm?.getDefaultSensor(Sensor.TYPE_GRAVITY)
        if (back && ValueAnimator.areAnimatorsEnabled() && sm != null && gravity != null) {
            var base: Pair<Float, Float>? = null // the reading with the tablet level
            var sx = 0f; var sy = 0f
            val l = object : SensorEventListener {
                override fun onSensorChanged(e: SensorEvent) {
                    val b = base
                    if (b == null) { sx = e.values[0]; sy = e.values[1]; base = sx to sy }
                    else { sx += 0.15f * (e.values[0] - sx); sy += 0.15f * (e.values[1] - sy) } // a low-pass, so a shake does not flicker
                    val at = base ?: return
                    val next = NexusTilt.offset(sx, sy, at.first, at.second, view0.display?.rotation ?: 0)
                    if (NexusTilt.moved(next, tilt)) tilt = next
                }
                override fun onAccuracyChanged(sensor: Sensor?, accuracy: Int) {}
            }
            sm.registerListener(l, gravity, SensorManager.SENSOR_DELAY_UI)
            manager = sm; listener = l
        }
        onDispose {
            listener?.let { manager?.unregisterListener(it) }
            tilt = 0f to 0f
        }
    }

    var stage by remember { mutableStateOf(0f to 0f) } // the stage in dp
    var view by remember { mutableStateOf<NexusView?>(null) }
    var picked by remember { mutableIntStateOf(-1) }
    var flight by remember { mutableStateOf<Job?>(null) }
    val phone = isPhone()
    val dock = if (phone) 0.0 else CARD_DOCK // a phone's card is along the bottom, so the picked note stays in the middle
    fun fly(to: NexusView) {
        val from = view ?: return
        flight?.cancel()
        flight = scope.launch {
            val t = Animatable(0f)
            t.animateTo(1f, tween(NexusCamera.FOCUS_MS, easing = LinearEasing)) { view = NexusCamera.tweenView(from, to, value.toDouble()) } // tweenView eases
        }
    }
    fun focus(i: Int) {
        picked = i
        val v = view ?: return
        fly(NexusCamera.focusView(m.x[i], m.y[i], v.scale.coerceIn(1.6, 3.0), dock))
    }
    androidx.activity.compose.BackHandler(picked >= 0 && back) { picked = -1 }

    Box(modifier.fillMaxSize()) {
        Box(
            Modifier.fillMaxSize().clipToBounds()
                .pointerInput(m) {
                    detectTransformGestures { c, pan, zoom, _ ->
                        val v = view ?: return@detectTransformGestures
                        flight?.cancel()
                        val (w, h) = stage
                        val cx = c.x / d - w / 2; val cy = c.y / d - h / 2
                        val s = (v.scale * zoom).coerceIn(0.15, 6.0)
                        val k = s / v.scale // the world point under the fingers stays under them
                        view = NexusView(s, cx - (cx - v.x) * k + pan.x / d, cy - (cy - v.y) * k + pan.y / d)
                    }
                }
                .pointerInput(m) {
                    detectTapGestures { p ->
                        val v = view ?: return@detectTapGestures
                        val (w, h) = stage
                        val px = p.x / d; val py = p.y / d
                        var best = -1; var bestD = Double.MAX_VALUE
                        for (i in 0 until m.size) {
                            val dd = hypot(w / 2 + v.x + tilt.first + m.x[i] * v.scale - px, h / 2 + v.y + tilt.second + m.y[i] * v.scale - py)
                            if (dd < bestD && dd <= NexusMap.dot(m.links[i].size) * dotScale + 12) { best = i; bestD = dd } // a finger is wider than a pointer
                        }
                        if (best >= 0) focus(best) else picked = -1
                    }
                }
                .drawBehind {
                    val w = size.width / d; val h = size.height / d
                    if (stage != (w to h)) stage = w to h
                    val v = view ?: NexusMap.fit(m, w.toDouble(), h.toDouble(), 24.0).also { view = it }
                    val ox = (w / 2 + v.x).toFloat(); val oy = (h / 2 + v.y).toFloat(); val s = v.scale.toFloat()
                    val mx = ox + tilt.first; val my = oy + tilt.second // the chart stays put; the notes on it lean
                    drawIntoCanvas { cv ->
                        val c = cv.nativeCanvas
                        c.save(); c.scale(d, d)
                        // Past a dozen topics the rings pile up into clutter: then only the ring of the picked note's topic.
                        val only = if (picked >= 0) m.topic[picked] else -1
                        val shown = rings.filter { rings.size <= 12 || it.first == only }
                            .map { (t, at, reach) -> NexusSky.Ring(ox + at.first.toFloat() * s, oy + at.second.toFloat() * s, ((reach + 28) * s).toFloat(), topicColour[t]) }
                        NexusSky.drawChart(c, w, h, paper, ink, dark, ox, oy, s, specks, shown, Typeface.SERIF)
                        c.save(); c.clipRect(12f, 12f, w - 12f, h - 12f) // the map stays inside the chart's frame

                        c.save(); c.translate(mx, my); c.scale(s, s)
                        paint.style = Paint.Style.STROKE; paint.strokeWidth = 0f; paint.strokeCap = Paint.Cap.BUTT // a hairline: thousands a frame cost little, a 1 dp line many times more
                        for ((alpha, pts) in linkBatches) { paint.color = withAlpha(ink, alpha); c.drawLines(pts, paint) }
                        if (picked >= 0) { // the picked note's links, lit
                            paint.color = withAlpha(honeyText, 0.85f)
                            for (e in m.links[picked]) c.drawLine(m.x[m.ea[e]].toFloat(), m.y[m.ea[e]].toFloat(), m.x[m.eb[e]].toFloat(), m.y[m.eb[e]].toFloat(), paint)
                        }
                        c.restore()

                        paint.style = Paint.Style.FILL
                        for (i in 0 until m.size) {
                            val x = mx + m.x[i].toFloat() * s; val y = my + m.y[i].toFloat() * s
                            val r = NexusMap.dot(m.links[i].size) * (if (i == picked) max(1.8f * dotScale, 1.5f) else dotScale)
                            if (x < -r || y < -r || x > w + r || y > h + r) continue
                            paint.color = if (m.topic[i] >= 0) topicColour[m.topic[i]] else ink
                            shape(c, x, y, r, m.notebook[i], paint, square)
                        }
                        if (picked >= 0) {
                            val r = NexusMap.dot(m.links[picked].size) * max(1.8f * dotScale, 1.5f)
                            paint.style = Paint.Style.STROKE; paint.strokeWidth = 2f; paint.color = honeyText
                            shape(c, mx + m.x[picked].toFloat() * s, my + m.y[picked].toFloat() * s, r, m.notebook[picked], paint, square)
                        }

                        // Titles only for the picked note (its folder beside it, muted) and for hubs once zoomed in.
                        text.typeface = Typeface.DEFAULT
                        for (i in 0 until m.size) {
                            if (i != picked && !(v.scale > HUB_ZOOM && m.links[i].size >= HUB_LINKS)) continue
                            val x = mx + m.x[i].toFloat() * s; val y = my + m.y[i].toFloat() * s
                            if (x < -40 || y < -20 || x > w + 20 || y > h + 20) continue
                            val title = m.titles[i].let { if (it.length > 22) it.take(21) + "…" else it }
                            val tx = x + NexusMap.dot(m.links[i].size) * dotScale + 4; val ty = y - (text.descent() + text.ascent()) / 2
                            text.color = ink; c.drawText(title, tx, ty, text)
                            if (i == picked && m.folders[i].isNotEmpty() && m.folders[i] != ".") { text.color = muted; c.drawText(m.folders[i], tx + text.measureText(title) + 6, ty, text) }
                        }
                        c.restore()
                        c.restore()
                    }
                },
        )

        // The picked note's topic, named at the top.
        val name = if (picked >= 0 && m.topic[picked] >= 0) m.topicName[m.topic[picked]] else ""
        AnimatedVisibility(name.isNotEmpty(), Modifier.align(Alignment.TopCenter).padding(top = StySize.space5, end = if (picked >= 0) (dock * 2).dp else 0.dp),
            enter = fadeIn(tween(NexusCamera.LABEL_MS)), exit = fadeOut(tween(NexusCamera.LABEL_MS))) {
            var last by remember { mutableStateOf(name) }
            if (name.isNotEmpty()) last = name
            Text(last, Modifier.background(sty.surface.copy(alpha = 0.82f), RoundedCornerShape(50)).border(1.dp, sty.border, RoundedCornerShape(50))
                .padding(horizontal = StySize.space3, vertical = StySize.space1), color = sty.ink, style = MaterialTheme.typography.labelLarge)
        }

        if (picked >= 0) NexusCard(m, picked, local?.get(m.ids[picked]), local != null, root, Modifier.align(if (phone) Alignment.BottomCenter else Alignment.TopEnd).padding(StySize.space4), ::focus, onOpen, onStartPath) { picked = -1 }
    }
}

private fun withAlpha(c: Int, a: Float) = (c and 0x00FFFFFF) or (Math.round(a * 255).coerceIn(0, 255) shl 24)

// A dot: a circle, or a rounded square for a notebook (nexus.js addShape).
private fun shape(c: android.graphics.Canvas, x: Float, y: Float, r: Float, notebook: Boolean, p: Paint, rect: RectF) {
    if (!notebook) { c.drawCircle(x, y, r, p); return }
    val s = r * 1.2f
    rect.set(x - s, y - s, x + s, y + s)
    c.drawRoundRect(rect, s * 0.4f, s * 0.4f, p)
}

@Composable
private fun NexusCard(m: NexusMap, i: Int, file: NoteFile?, looked: Boolean, root: File?, modifier: Modifier, focus: (Int) -> Unit,
                      onOpen: (NoteFile) -> Unit, onStartPath: (String) -> Unit, onClose: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var starting by remember { mutableStateOf(false) }
    var startName by remember { mutableStateOf("") }
    var startBusy by remember { mutableStateOf(false) } // making a path takes seconds on a large vault: one tap, one path
    Column(
        // On a phone: the screen's width, and no more than about half its height, so the map shows above it.
        modifier.then(if (isPhone()) Modifier.fillMaxWidth().heightIn(max = (LocalConfiguration.current.screenHeightDp * 0.45f).dp) else Modifier.width(320.dp).heightIn(max = 640.dp)).background(sty.surface, RoundedCornerShape(StySize.radiusLg))
            .border(1.dp, sty.borderStrong, RoundedCornerShape(StySize.radiusLg)).verticalScroll(rememberScrollState()).padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Box(Modifier.fillMaxWidth()) {
            Text(m.titles[i], Modifier.padding(end = 40.dp), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
            TextButton(onClose, Modifier.align(Alignment.TopEnd)) { Text("Close", color = sty.inkMuted) }
        }
        if (m.folders[i].isNotEmpty() && m.folders[i] != ".") Text(m.folders[i], color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (file != null) Cover(file, 288.dp, 170.dp, Modifier)
        val near = m.near(i)
        if (near.isNotEmpty()) {
            Text("Related", Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
            for ((j, why) in near) Column {
                Text(m.titles[j], Modifier.heightIn(min = 28.dp).pointerInput(j) { detectTapGestures { focus(j) } }, color = sty.honeyText, style = MaterialTheme.typography.bodyMedium)
                if (why.isNotEmpty()) Text(if (why.length > 60) why.take(60) + "…" else why, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
            }
        }
        if (file != null) Button({ onOpen(file) }, Modifier.padding(top = StySize.space1)) { Text("Go to this note") }
        else Text(if (!looked) "Finding it on this tablet…" else "This note is not on this tablet.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        OutlinedButton({ startName = m.titles[i]; starting = true }, Modifier.padding(top = StySize.space1)) { Text("Start a path from here") }
    }

    if (starting) AlertDialog(
        onDismissRequest = { if (!startBusy) starting = false },
        title = { Text("Start a path") },
        text = {
            OutlinedTextField(startName, { startName = it }, Modifier.fillMaxWidth(), singleLine = true, label = { Text("Name") })
        },
        confirmButton = {
            Button({
                val name = startName.trim()
                startBusy = true
                scope.launch {
                    try {
                        val id = withContext(Dispatchers.IO) {
                            val core = SyncCore.current ?: throw IllegalStateException("The sync core is still starting.")
                            val made = core.newPath(name)
                            val doc = core.openPath(made)
                            // The note's path from the notes folder: its file here, else the atrium's own path, else its title.
                            val here = file?.disk?.let { d -> root?.let { ConvertState.relPath(it, d) } }
                            val rel = here ?: core.notHere().firstOrNull { it.id == m.ids[i] }?.path ?: (m.titles[i] + ".md")
                            core.savePath(made, doc.title, "", listOf(SyncCore.PathEntry(m.titles[i], itinLink(doc.path, rel), m.ids[i], "")), doc.version)
                            made
                        }
                        starting = false
                        onStartPath(id)
                    } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                        Toast.makeText(context, e.message ?: "This path could not be made.", Toast.LENGTH_LONG).show()
                    } finally { startBusy = false }
                }
            }, enabled = startName.isNotBlank() && !startBusy) { Text(if (startBusy) "Starting…" else "Start path") }
        },
        dismissButton = { TextButton({ starting = false }, enabled = !startBusy) { Text("Cancel") } },
    )
}
