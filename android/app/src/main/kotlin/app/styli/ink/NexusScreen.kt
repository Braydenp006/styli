package app.styli.ink

import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.selected
import androidx.compose.material3.HorizontalDivider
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
import androidx.compose.ui.layout.layout
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.animation.core.animateFloat
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.ui.graphics.Color
import androidx.compose.foundation.layout.size
import androidx.compose.ui.draw.alpha
import androidx.compose.foundation.clickable
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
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
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.liveRegion
import android.graphics.DashPathEffect
import kotlinx.coroutines.delay
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.File
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.PI

/** The atrium's Nexus map, as GET /sync/v1/nexus sends it (core/internal/syncsrv/nexus.go). Indices tie it together. */
class NexusMap(val ids: Array<String>, val titles: Array<String>, val folders: Array<String>, val notebook: BooleanArray,
               val x: DoubleArray, val y: DoubleArray, val topic: IntArray,
               val ea: IntArray, val eb: IntArray, val score: DoubleArray, val reason: Array<String>,
               val topicName: Array<String>, val tone: DoubleArray,
               /** When the atrium sent this map (RFC 3339), on a map kept on this tablet while the atrium can't be reached; "" for a live map. */
               val saved: String = "",
               /** The atrium couldn't be reached: this is the kept map ([saved]) or, with nothing kept yet, an empty one. */
               val away: Boolean = false,
               /** When this tablet last synced (RFC 3339), on an empty map while the atrium is away; "" if not since it started. */
               val synced: String = "",
               /** Each topic's icon, the SVG path the atrium's AI picked for it; "" where it picked none. */
               val topicIcon: Array<String> = emptyArray(),
               /** The map was made on this tablet by the on-device linking model, not sent by the atrium. */
               val here: Boolean = false,
               /** Made here with no linking model yet: the notes as they are, with no links between them. */
               val plain: Boolean = false) {
    val size get() = ids.size

    /** The line a map shows while the atrium is away ("Saved map from 3 h ago. …", or why it is empty), or null for a live map. */
    val savedLine: String? get() = when {
        plain -> if (size == 0) null else "These are your notes as they are. To link related ones, get the on-device linking model in Settings, On-device AI, or pair with an atrium."
        here -> LINKED_HERE
        saved.isNotEmpty() -> "Saved map from ${relativeTimeText(saved)}. The atrium can't be reached. New links show once it's back, or get the on-device linking model in Settings, On-device AI."
        away && synced.isNotEmpty() -> "Last synced with the atrium ${relativeTimeText(synced)}. The atrium can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here."
        away -> "No map from the atrium yet. It can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here."
        else -> null
    }
    val links: Array<MutableList<Int>> = Array(ids.size) { mutableListOf() } // edge indices per note
    init { for (e in ea.indices) { links[ea[e]].add(e); links[eb[e]].add(e) } }

    /** The notes linked to [i], strongest first, each with the AI's reason. */
    fun near(i: Int): List<Pair<Int, String>> =
        links[i].sortedByDescending { score[it] }.map { e -> (if (ea[e] == i) eb[e] else ea[e]) to reason[e] }

    /** The icon the atrium picked for topic [t], an SVG path ("" when it picked none). */
    fun icon(t: Int) = topicIcon.getOrElse(t) { "" }

    /** The notes by topic, biggest group first and the topic's own order breaking a tie; the notes with no link last, as -1. */
    fun groups(): List<Pair<Int, List<Int>>> {
        val by = Array(topicName.size) { mutableListOf<Int>() }
        val loose = mutableListOf<Int>()
        for (i in 0 until size) if (topic[i] >= 0) by[topic[i]].add(i) else loose.add(i)
        var out = by.withIndex().filter { it.value.isNotEmpty() }.map { (t, notes) -> t to notes.toList() }
            .sortedWith(compareByDescending<Pair<Int, List<Int>>> { it.second.size }.thenBy { it.first })
        if (loose.isNotEmpty()) out = out + (-1 to loose.toList())
        return out
    }

    /** What the Nexus can do now: wait, read the map, or say what is missing (see [readiness]). */
    sealed interface Readiness {
        data object Loading : Readiness
        data object Fetch : Readiness
        data class Off(val why: String, val offer: Boolean = false) : Readiness
    }

    companion object {
        const val LINKED_HERE = "Linked on this device with the on-device linking model."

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
                o.optString("saved"), o.optBoolean("away"), o.optString("synced"),
                topicIcon = Array(t.length()) { t.getJSONObject(it).optString("icon") },
                here = o.optBoolean("here"), plain = o.optBoolean("plain"),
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

        /**
         * [Loading] while the core is still opening, so the chart's skeleton shows instead of saying the atrium is needed. An
         * open core always has a map: the atrium's, one linked here, or the notes as they are.
         */
        fun readiness(hasCore: Boolean, openError: String?, hasFolder: Boolean): Readiness {
            if (!hasCore) return when {
                openError != null -> Readiness.Off(openError, offer = false)
                !hasFolder -> Readiness.Off(NEXUS_NEEDS, offer = true)
                else -> Readiness.Loading
            }
            return Readiness.Fetch
        }
    }
}

private sealed interface NexusLoad {
    data object Loading : NexusLoad
    /** [offer]: no atrium and no on-device linking model, so the page offers both ways to get the map. */
    data class Off(val why: String, val offer: Boolean = false) : NexusLoad
    data class Ready(val map: NexusMap) : NexusLoad
}

private const val CARD_DOCK = 170.0 // half the card and its margin: a picked note sits in the middle of what is left
private const val HUB_LINKS = 5
private const val REVEAL_GAP = 0.45f // the tour's reveal: seconds between one constellation starting and the next, round the chart
private const val REVEAL_END = 3.4f // and how long the last one takes, its name included
private const val HUB_ZOOM = 1.5
private const val BAR_COVER = 96.0 // what the section bar along the bottom covers of the chart: the whole map is centred above it

/** How big the dots are at a zoom, on a map whose own size gives them [base]: smaller as it is zoomed out, so far off they stay stars. */
internal fun nexusDots(base: Float, zoom: Double): Float = base * kotlin.math.sqrt(zoom).coerceIn(0.33, 1.0).toFloat()
private const val PATH_PANEL = 340.0 // the Paths panel's width on a wide screen, beside the map

/**
 * The Nexus: the atrium's map of how notes link, drawn on the engraved star chart. Drag to pan, pinch to zoom, tap a note for
 * its card; the atrium arranges the map, this only draws it. The core keeps the last map, so while the atrium can't be
 * reached the kept one shows, with a line saying how old it is; with no kept map it says the atrium is needed. Everything is drawn in dp, so the web's sizes carry over unchanged.
 */
@Composable
fun NexusScreen(lib: Library, root: File?, settings: AppSettings, onOpen: (NoteFile) -> Unit, ui: LibUi? = null, shown: Boolean = true,
                onSettings: (SettingsSection) -> Unit = {}, coreOpen: Boolean = true) {
    val tour = TourState.shown ?: Shots.sample // the first-run tour's made-up map, shown in place of the atrium's (and in CI's pictures)
    var load by remember { mutableStateOf<NexusLoad>(NexusLoad.Loading) }
    // Where the view is and the note picked: kept when a newer map takes a map's place.
    val camera = remember { mutableStateOf<NexusView?>(null) }
    val pick = remember { mutableIntStateOf(-1) }
    var answered by remember { mutableStateOf(false) } // the core has been heard since the app started: until then a kept map can't say how old it is
    var lastMap by remember { mutableStateOf<String?>(null) } // the map as last read: a read with nothing new keeps the chart and where the view was
    val context = LocalContext.current
    val pathScope = rememberCoroutineScope()
    val paths = remember { PathController(context, pathScope, lib, root, ui) }
    var pathsOpen by remember { mutableStateOf(false) } // the Paths section: a panel beside the map, or a sheet under it on a narrower screen
    fun showPaths(open: Boolean) { pathsOpen = open; if (!open && paths.id != null) paths.open(null) }
    LaunchedEffect(SectionAsk.newPath) { if (SectionAsk.newPath) showPaths(true) } // the Paths list asks for the name
    var local by remember { mutableStateOf<Map<String, NoteFile>?>(null) } // the atrium's ids of the notes on this tablet
    var asList by remember { mutableStateOf(false) } // the map or the list of it; the map stays composed, so the camera and picked note survive a switch
    var openGroups by remember { mutableStateOf(setOf<Int>()) } // the list's open topics, kept while the map shows
    var onlyTopic by remember { mutableStateOf<Int?>(null) } // one topic on the map, the rest stepped back
    var query by remember { mutableStateOf("") } // the map's search: the notes that do not match step back
    var showing by remember { mutableIntStateOf(-1) } // the note a tap in the list picks, for the map to fly to
    // Kept built while another tab shows (LibraryScreen), so the camera survives; read again each time it shows.
    var savedGone by remember { mutableStateOf(false) } // the "Saved map from…" line goes 8 seconds after the Nexus opens
    LaunchedEffect(shown) { savedGone = false; if (shown) { delay(8000); savedGone = true } }
    var fromTour by remember { mutableStateOf(false) } // the tour's map is showing: it goes as soon as the tour ends
    val core = SyncCore.current
    LaunchedEffect(shown, coreOpen, core?.openError, root != null, tour != null) {
        if (tour == null && fromTour) { fromTour = false; load = NexusLoad.Loading } // not a moment of the sample map once the tour is over
        /** Puts [map] up, keeping where the view was and the note picked when it takes another of this device's place. */
        fun put(map: NexusMap, json: String?) {
            val was = (load as? NexusLoad.Ready)?.map
            if (was != null && json != null && lastMap != null) {
                pick.intValue = was.ids.getOrNull(pick.intValue)?.let { map.ids.indexOf(it) } ?: -1
                if (!was.topicName.contentEquals(map.topicName)) onlyTopic = null
            } else { camera.value = null; pick.intValue = -1; onlyTopic = null }
            load = NexusLoad.Ready(map); lastMap = json; openGroups = emptySet()
        }
        // The map as it was last time, at once: the core may still be opening, and the atrium can take seconds to answer. Made
        // ready behind the page the app starts on, a second after it, so the first tap on the Nexus finds it drawn.
        if (tour == null && load is NexusLoad.Loading && core != null) {
            if (!shown) delay(1000)
            withContext(Dispatchers.IO) { core.lastShown("nexus")?.let { j -> runCatching { NexusMap.parse(j) to j }.getOrNull() } }?.let { (m, j) -> put(m, j) }
        }
        if (!shown) return@LaunchedEffect
        if (tour != null) { put(tour.map, null); local = emptyMap(); fromTour = true; return@LaunchedEffect }
        // A core that is still opening, or one that just opened, shows the chart's skeleton rather than saying the atrium is needed.
        if (core == null || !coreOpen) {
            when (val r = NexusMap.readiness(false, core?.openError, root != null)) {
                is NexusMap.Readiness.Off -> load = NexusLoad.Off(r.why, offer = r.offer)
                NexusMap.Readiness.Loading, NexusMap.Readiness.Fetch -> if (load !is NexusLoad.Ready) load = NexusLoad.Loading
            }
            return@LaunchedEffect
        }
        val here = withContext(Dispatchers.IO) { core.relatedHere() } // the on-device linking model makes the map when the atrium can't
        when (val r = NexusMap.readiness(true, null, root != null)) {
            is NexusMap.Readiness.Off -> { load = NexusLoad.Off(r.why, offer = r.offer); return@LaunchedEffect }
            NexusMap.Readiness.Loading -> { if (load !is NexusLoad.Ready) load = NexusLoad.Loading; return@LaunchedEffect }
            NexusMap.Readiness.Fetch -> if (load !is NexusLoad.Ready) load = NexusLoad.Loading // the skeleton stays until the map is read
        }
        suspend fun read() {
            // The first time after an update nothing was last shown: the core's own kept map shows while the atrium is asked.
            if (load is NexusLoad.Loading) withContext(Dispatchers.IO) { runCatching { core.nexusKept().let { NexusMap.parse(it) to it } }.getOrNull() }?.let { (m, j) -> put(m, j) }
            try {
                val json = withContext(Dispatchers.IO) { core.nexus() }
                answered = true
                if (load !is NexusLoad.Ready || json != lastMap) {
                    val parsed = withContext(Dispatchers.IO) { NexusMap.parse(json) }
                    put(parsed, json)
                    withContext(Dispatchers.IO) {
                        core.keepShown("nexus", json)
                        WidgetSync.refreshNexus(
                            context,
                            noteCount = parsed.size,
                            linkCount = parsed.ea.size,
                            titles = parsed.titles.toList(),
                            xs = parsed.x.toList(),
                            ys = parsed.y.toList(),
                            degrees = parsed.links.map { it.size },
                            ea = parsed.ea.toList(),
                            eb = parsed.eb.toList(),
                        )
                    }
                }
            } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                load = NexusLoad.Off(e.message ?: if (here) "The on-device linking model could not link your notes." else "The atrium could not be reached.")
            }
        }
        read()
        // A first ask can fail while the core is still finding out that the atrium is out of reach; asked again a moment
        // later it knows, and the empty chart shows without a tap.
        if (load is NexusLoad.Off) { kotlinx.coroutines.delay(3000); read() }
        if (root == null) { local = emptyMap(); return@LaunchedEffect }
        local = withContext(Dispatchers.IO) {
            val ids = runCatching { core.idsByPath() }.getOrDefault(emptyMap())
            lib.root.allFiles().mapNotNull { (_, f) -> f.disk?.let { ConvertState.relPath(root, it) }?.let { rel -> ids[rel]?.let { it to f } } }.toMap()
        }
    }
    when (val l = load) {
        NexusLoad.Loading -> {
            val sty = LocalSty.current
            // Linking on this tablet reads each note once; how far it is shows while it runs.
            var reading by remember { mutableStateOf<Pair<Int, Int>?>(null) }
            LaunchedEffect(Unit) { while (true) { reading = withContext(Dispatchers.IO) { SyncCore.current?.linkingProgress() }; kotlinx.coroutines.delay(500) } }
            NexusSkeleton {
                reading?.let { (done, total) ->
                    Text("Linking your notes on this device: $done of $total", Modifier.padding(StySize.space5).background(sty.surface, StyShapes.Md).border(1.dp, sty.edge, StyShapes.Md)
                        .padding(horizontal = StySize.space3, vertical = StySize.space2), color = sty.ink, style = MaterialTheme.typography.bodySmall.copy(fontFeatureSettings = "tnum"))
                }
            }
        }
        is NexusLoad.Off -> Message("Nexus", l.why, if (l.offer) onSettings else null)
        // An empty map while the atrium is away still draws the chart, with the line saying why it is empty.
        is NexusLoad.Ready -> if (l.map.size == 0 && l.map.savedLine == null) EmptyPage(EmptyCards.Kind.NEXUS) else {
            val sty = LocalSty.current
            val matched = remember(l.map, query) {
                val term = query.trim()
                if (term.isEmpty()) null else BooleanArray(l.map.size) { l.map.titles[it].contains(term, true) || l.map.folders[it].contains(term, true) }
            }
            // The page's own head (its name, its views, its search), then the engraved star chart under it (NexusView.swift).
            Column(Modifier.fillMaxSize()) {
                NexusChrome(l.map, asList, pathsOpen, onlyTopic, query, { query = it },
                    onView = { v -> when (v) { 0 -> { asList = true; showPaths(false) }; 1 -> { asList = false; showPaths(true) }; else -> { asList = false; showPaths(false) } } },
                    onTopic = { t -> onlyTopic = t; if (t != null) asList = false })
                Box(Modifier.weight(1f).fillMaxWidth()) {
                    androidx.compose.runtime.key(l.map) { // a new map is a new chart: only the camera and the picked note are kept ([put])
                        NexusChart(l.map, local, root, settings, onOpen, paths, pathsOpen, ::showPaths, Modifier.shownOnlyIf(!asList), !asList && shown, camera, pick,
                            onlyTopic = onlyTopic, showing = showing, onShown = { showing = -1 }, matched = matched,
                            // Only ever on the sample map they are for: tapped through fast, another map can still be up for a moment.
                            reveal = tour?.reveal == true && l.map === tour.map, tourRoute = if (tour?.showPath == true && l.map === tour.map) tour.route else null)
                    }
                    if (asList) NexusList(l.map, local, openGroups,
                        { t -> openGroups = if (t in openGroups) openGroups - t else openGroups + t },
                        { i -> asList = false; showing = i }, { t -> onlyTopic = t; asList = false },
                        Modifier.fillMaxSize().background(sty.bg))
                    // While the atrium can't be reached the map says so: how old the kept map is, or why there is none yet.
                    l.map.savedLine?.takeIf { answered && !savedGone && !asList }?.let {
                        Text(it, Modifier.align(Alignment.TopStart).padding(StySize.space5).widthIn(max = 360.dp)
                            .background(sty.surface, RoundedCornerShape(StySize.radiusMd)).border(1.dp, sty.edge, RoundedCornerShape(StySize.radiusMd))
                            .padding(horizontal = StySize.space3, vertical = StySize.space2),
                            color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
}

/**
 * The Nexus's head (chrome in NexusView.swift): its name and how many notes the map holds, with help; List, Paths and
 * Clusters as one segmented control; and, with the map, a search bar with the clusters to pick from.
 */
@Composable
private fun NexusChrome(m: NexusMap?, asList: Boolean, pathsOpen: Boolean, onlyTopic: Int?, query: String, onQuery: (String) -> Unit,
                        onView: (Int) -> Unit, onTopic: (Int?) -> Unit) {
    val sty = LocalSty.current
    val topics = remember(m) { m?.groups()?.filter { it.first >= 0 }.orEmpty() }
    fun name(t: Int) = m?.topicName?.getOrNull(t)?.takeIf { it.isNotEmpty() } ?: "Cluster ${t + 1}"
    Column(Modifier.fillMaxWidth().background(sty.bg).padding(horizontal = StySize.space4, vertical = StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("Nexus", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge, maxLines = 1)
                if (m == null) SkeletonText("100 connected ideas \u2022 Graph view", MaterialTheme.typography.bodySmall)
                else Text("${"%,d".format(m.size)} connected ${if (m.size == 1) "idea" else "ideas"} \u2022 ${if (asList) "List view" else if (pathsOpen) "Paths view" else "Graph view"}",
                    color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1)
            }
            HelpButton(1, "Nexus")
        }
        val picked = if (asList) 0 else if (pathsOpen) 1 else 2
        Row(Modifier.fillMaxWidth().stySoft(StyShapes.Md, sunk = true).padding(3.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            for ((k, label) in listOf("List", "Paths", if (m == null) "Clusters" else "Clusters (${topics.size})").withIndex()) {
                val on = k == picked
                Box(
                    Modifier.weight(1f).heightIn(min = 26.dp).tourTarget(listOf("nexus.list", "nexus.paths", "nexus.clusters")[k])
                        .clip(RoundedCornerShape(6.dp)).background(if (on) sty.honey else Color.Transparent)
                        .clickable(role = androidx.compose.ui.semantics.Role.Tab) { onView(k) }
                        .semantics { selected = on },
                    contentAlignment = Alignment.Center,
                ) {
                    Text(label, color = if (on) sty.onHoney else sty.ink, maxLines = 1, style = MaterialTheme.typography.bodySmall,
                        fontWeight = if (on) androidx.compose.ui.text.font.FontWeight.SemiBold else androidx.compose.ui.text.font.FontWeight.Normal)
                }
            }
        }
        if (!asList) Row(
            Modifier.fillMaxWidth().heightIn(min = 36.dp).stySoft(StyShapes.Md, sunk = true).tourTarget("nexus.search").padding(start = StySize.space3, end = StySize.space2),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
        ) {
            SvgIcon(Icons24.SEARCH, sty.inkMuted, 16.dp)
            androidx.compose.foundation.text.BasicTextField(
                query, onQuery, Modifier.weight(1f),
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                cursorBrush = androidx.compose.ui.graphics.SolidColor(sty.honeyText),
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(imeAction = androidx.compose.ui.text.input.ImeAction.Search),
                decorationBox = { field ->
                    Box(contentAlignment = Alignment.CenterStart) {
                        if (query.isEmpty()) Text("Search notes or folders", color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium, maxLines = 1)
                        field()
                    }
                },
            )
            if (query.isNotEmpty()) Box(
                Modifier.size(28.dp).clip(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button) { onQuery("") }.semantics { contentDescription = "Clear the search" },
                contentAlignment = Alignment.Center,
            ) { SvgIcon(Icons24.CLOSE, sty.inkMuted, 14.dp) }
            Box(Modifier.width(1.dp).height(16.dp).background(sty.border))
            Box {
                var open by remember { mutableStateOf(false) }
                Row(Modifier.heightIn(min = 32.dp).clickable(role = androidx.compose.ui.semantics.Role.Button) { open = true }.padding(horizontal = StySize.space1),
                    verticalAlignment = Alignment.CenterVertically) {
                    Text(onlyTopic?.let { name(it) } ?: "All clusters", Modifier.widthIn(max = 150.dp), color = if (onlyTopic != null) sty.honeyText else sty.ink,
                        style = MaterialTheme.typography.bodySmall, maxLines = 1)
                    Box(Modifier.padding(start = 4.dp).rotate(90f)) { StyIcon(Ic.CHEVRON, if (onlyTopic != null) sty.honeyText else sty.ink, 14.dp) }
                }
                DropdownMenu(open, { open = false }) {
                    DropdownMenuItem({ Text(if (onlyTopic == null) "All clusters  \u2713" else "All clusters") }, { open = false; onTopic(null) })
                    HorizontalDivider(color = sty.border)
                    for ((t, notes) in topics) {
                        val label = "${name(t)} (${notes.size})"
                        DropdownMenuItem({ Text(if (onlyTopic == t) "$label  \u2713" else label) }, { open = false; onTopic(t) })
                    }
                }
            }
        }
    }
}

/** While the map is asked for: the page's own head, with grey bars for the words that need the map, over the chart with no notes on it (NexusView.swift). */
@Composable
private fun NexusSkeleton(over: @Composable () -> Unit) {
    val sty = LocalSty.current
    val bg = sty.bg.toArgb(); val ink = sty.ink.toArgb()
    val context = LocalContext.current
    val font = remember { androidx.core.content.res.ResourcesCompat.getFont(context, R.font.marcellus_regular) ?: Typeface.SERIF }
    val specks = remember { NexusSky.speckField(7, 260, 1500.0) }
    val pulse = skeletonPulse()
    Column(Modifier.fillMaxSize().semantics { contentDescription = "Reading the map" }) {
        NexusChrome(null, false, false, null, "", {}, {}, {})
        Box(Modifier.weight(1f).fillMaxWidth()) {
            androidx.compose.foundation.Canvas(Modifier.fillMaxSize().graphicsLayer { alpha = pulse.value }) {
                val w = size.width / density; val h = size.height / density
                drawIntoCanvas { cv ->
                    val c = cv.nativeCanvas
                    c.save(); c.scale(density, density)
                    NexusSky.drawChart(c, w, h, nexusPaper(bg), ink, nexusDark(bg), w / 2, h / 2, min(w, h) * 0.41f / 1200f, specks, emptyList(), font)
                    c.restore()
                }
            }
            over()
        }
    }
}

/** Whether the chart is the dark one, by the theme's own paper, and that paper (nexus.js paperOf). */
private fun nexusDark(bg: Int) = 0.299 * ((bg shr 16) and 255) + 0.587 * ((bg shr 8) and 255) + 0.114 * (bg and 255) < 128
private fun nexusPaper(bg: Int): Int = if (nexusDark(bg)) mixTo(bg, 0, 0, 0, 0.25) else mixTo(bg, 214, 196, 160, 0.35)
private fun mixTo(c: Int, r: Int, g: Int, b: Int, t: Double): Int {
    fun ch(s: Int, to: Int) = Math.round(((c shr s) and 255) + (to - ((c shr s) and 255)) * t).toInt()
    return (0xFF shl 24) or (ch(16, r) shl 16) or (ch(8, g) shl 8) or ch(0, b)
}

@Composable
private fun Message(title: String, blurb: String, onSettings: ((SettingsSection) -> Unit)? = null) {
    val sty = LocalSty.current
    Column(Modifier.fillMaxSize().padding(horizontal = StySize.space6, vertical = StySize.space5)) {
        Text(title, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
        Text(blurb, Modifier.padding(top = StySize.space2), color = sty.inkMuted)
        if (onSettings != null) {
            Row(Modifier.padding(top = StySize.space5), horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                Button({ onSettings(SettingsSection.LOCAL_AI) }) { Text("Get the linking model") }
                OutlinedButton({ onSettings(SettingsSection.SYNC) }) { Text("Pair with an atrium") }
            }
        }
    }
}

/** The Nexus with no atrium and no on-device linking model. */
const val NEXUS_NEEDS = "Run the Nexus on your atrium, or get the on-device linking model to link your notes on this device."

@Composable
private fun NexusChart(m: NexusMap, local: Map<String, NoteFile>?, root: File?, settings: AppSettings, onOpen: (NoteFile) -> Unit,
                       paths: PathController, pathsOpen: Boolean, showPaths: (Boolean) -> Unit, modifier: Modifier, back: Boolean,
                       camera: androidx.compose.runtime.MutableState<NexusView?>, pick: androidx.compose.runtime.MutableIntState,
                       onlyTopic: Int? = null, showing: Int = -1, onShown: () -> Unit = {}, matched: BooleanArray? = null,
                       reveal: Boolean = false, tourRoute: PathRules.Route? = null) {
    // The tour's reveal (as NexusView.swift): seconds into it while it runs.
    var revealAt by remember { mutableStateOf<Float?>(null) }
    val revealContext = LocalContext.current
    LaunchedEffect(reveal) {
        revealAt = null
        if (!reveal || StyA11y.calm(revealContext)) return@LaunchedEffect
        val start = androidx.compose.runtime.withFrameMillis { it }
        val end = 0.6f + m.topicName.size * REVEAL_GAP + REVEAL_END
        while (true) {
            val t = androidx.compose.runtime.withFrameMillis { (it - start) / 1000f }
            if (t >= end) break
            revealAt = t
        }
        revealAt = null
    }
    val centres = remember(m) {
        val sum = Array(m.tone.size) { DoubleArray(3) }
        for (i in 0 until m.size) if (m.topic[i] >= 0) sum[m.topic[i]].let { it[0] += m.x[i]; it[1] += m.y[i]; it[2] += 1.0 }
        sum.map { if (it[2] == 0.0) 0.0 to 0.0 else it[0] / it[2] to it[1] / it[2] }
    }
    val sty = LocalSty.current
    val d = LocalDensity.current.density
    val scope = rememberCoroutineScope()
    val ink = sty.ink.toArgb(); val muted = sty.inkMuted.toArgb(); val honeyText = sty.honeyText.toArgb(); val bg = sty.bg.toArgb()
    val dark = nexusDark(bg)
    val paper = nexusPaper(bg)
    val palette = NexusPalette.ALL[settings.nexusPalette].let { if (dark) it.dark else it.light }
    val faded = AppSettings.FADES[settings.nexusFade] // notes and links off the picked path (Settings, Nexus)
    val topicColour = remember(m, palette) { IntArray(m.tone.size) { NexusPalette.shade(palette, m.tone[it]) } }
    val specks = remember { NexusSky.speckField(7, 260, 1500.0) }
    // Each topic of two or more notes: its centre and reach, for its dotted ring.
    // Each topic's turn in the reveal, in the order they lie round the chart from the top, clockwise (a sweep across the
    // sky), and how long after its turn each note appears: the best-linked first, as a constellation's brightest stars.
    val revealRank = remember(m) {
        val angle = centres.map { (x, y) -> Math.atan2(x, -y).let { if (it < 0) it + 2 * Math.PI else it } }
        FloatArray(angle.size).also { r -> angle.indices.sortedBy { angle[it] }.forEachIndexed { k, t -> r[t] = k.toFloat() } }
    }
    val revealDelay = remember(m) {
        val most = IntArray(m.tone.size) { 1 }
        for (i in 0 until m.size) if (m.topic[i] >= 0) most[m.topic[i]] = max(most[m.topic[i]], m.links[i].size)
        FloatArray(m.size) { i ->
            val top = if (m.topic[i] >= 0) most[m.topic[i]].toFloat() else 1f
            0.5f * (1 - m.links[i].size / top) + 0.15f * ((i * 7919) % 101) / 101f
        }
    }
    val revealFont = remember { androidx.core.content.res.ResourcesCompat.getFont(revealContext, R.font.marcellus_regular) ?: Typeface.SERIF }
    val nameFont = remember { androidx.core.content.res.ResourcesCompat.getFont(revealContext, R.font.inter_regular) ?: Typeface.DEFAULT }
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
    var view by camera
    var picked by pick
    // Opening Paths puts its card in place of the picked note's, rather than one over the other (or, on a phone, hidden by it).
    LaunchedEffect(pathsOpen) { if (pathsOpen) picked = -1 }
    var flight by remember { mutableStateOf<Job?>(null) }
    val phone = isPhone()
    val dock = if (phone) 0.0 else CARD_DOCK // a phone's card is along the bottom, so the picked note stays in the middle
    // A wide screen has the Paths panel beside the map, so what is shown is centred in the room left of it; a narrower one has a sheet.
    val wide = !phone && LocalConfiguration.current.screenWidthDp >= 900
    val shift by rememberUpdatedState(if (pathsOpen && wide) PATH_PANEL / 2 else 0.0)
    val localNow by rememberUpdatedState(local)

    // The picked path on the map: each stop's note, and the route through them.
    val indexOf = remember(m) { HashMap<String, Int>(m.size * 2).apply { m.ids.forEachIndexed { i, s -> put(s, i) } } }
    fun linked(a: Int, b: Int) = m.links[a].any { e -> m.ea[e] == b || m.eb[e] == b }
    val route by remember(m, tourRoute) { derivedStateOf { tourRoute ?: if (paths.id != null && paths.ready) PathRules.route(paths.entries.toList(), { indexOf[it] }, ::linked) else null } }
    val onPath by remember(m, tourRoute) { derivedStateOf { route?.let { r -> BooleanArray(m.size).also { a -> r.at.forEach { if (it >= 0) a[it] = true } } } } }
    var pickedStop by remember { mutableIntStateOf(-1) } // which stop the picked note is, when a note is a stop more than once
    var sheet by remember { mutableIntStateOf(1) } // the Paths sheet: 0 folded, 1 half, 2 tall
    // The sheet's height in dp, and how far a drag under way has pulled it down (up is negative). Both are read only when
    // the sheet is laid out, never while composing: a drag then moves the sheet alone, not the whole map, so it keeps up
    // with a fast finger.
    // Folded it shows its heading and New path, or the stop picked on the map; never taller than leaves the chart's top in view.
    fun sheetHeight(k: Int): Float = when (k) {
        0 -> if (picked >= 0 && route?.at?.contains(picked) == true) 132f else 96f
        1 -> (stage.second * 0.42f).coerceIn(240f, 380f)
        else -> (stage.second * 0.78f).coerceIn(420f, 640f)
    }.coerceAtMost((stage.second - 140f).coerceAtLeast(136f))
    val sheetH = remember { Animatable(-1f) }
    val sheetDrag = remember { androidx.compose.runtime.mutableFloatStateOf(0f) }
    var sheetDragging by remember { mutableStateOf(false) }
    LaunchedEffect(sheet, stage.second, sheetHeight(0)) {
        if (stage.second <= 0f || sheetDragging) return@LaunchedEffect
        if (sheetH.value < 0f || StyA11y.calm(sensorContext)) sheetH.snapTo(sheetHeight(sheet)) else sheetH.animateTo(sheetHeight(sheet), spring(stiffness = Spring.StiffnessMediumLow))
    }
    // The sheet follows the finger; let go, it settles on the size nearest where the flick would carry it.
    val sheetGrab = Modifier.draggable(
        rememberDraggableState { sheetDrag.floatValue += it / d }, Orientation.Vertical,
        onDragStarted = { sheetDragging = true; sheetH.stop() },
        onDragStopped = { v ->
            val now = (sheetH.value - sheetDrag.floatValue).coerceIn(sheetHeight(0), sheetHeight(2).coerceAtLeast(sheetHeight(0)))
            val end = now - v / d * 0.25f
            val next = (0..2).minBy { kotlin.math.abs(sheetHeight(it) - end) }
            sheetH.snapTo(now); sheetDrag.floatValue = 0f; sheetDragging = false
            sheet = next
            if (StyA11y.calm(sensorContext)) sheetH.snapTo(sheetHeight(next)) else sheetH.animateTo(sheetHeight(next), spring(stiffness = Spring.StiffnessMediumLow))
        },
    )
    // Its height is read as it is laid out (see sheetH), so dragging it does not compose the map again.
    val sheetLayout = Modifier.layout { m, c ->
        val hdp = (if (sheetH.value < 0f) sheetHeight(sheet) else sheetH.value) - sheetDrag.floatValue
        val hpx = hdp.coerceIn(0f, sheetHeight(2)).dp.roundToPx().coerceIn(c.minHeight, c.maxHeight)
        val p = m.measure(c.copy(minHeight = hpx, maxHeight = hpx))
        layout(p.width, hpx) { p.place(0, 0) }
    }
    // The section bar floats over the bottom of the chart (standing at the side it covers none), so the middle is higher by half of it.
    val cover = if (LocalPillDock.current != null && !LocalPillVertical.current) BAR_COVER else 0.0
    // The view the map opens at, and the way back to it once zoomed in.
    val home = remember(m, stage, cover) { if (stage.first > 0f) fitWhole(m, rings, stage.first.toDouble(), stage.second.toDouble(), cover) else null }
    val tuckBar by rememberUpdatedState(LocalBarTuck.current)
    var settling by remember { mutableStateOf<Job?>(null) }
    val dash = remember { DashPathEffect(floatArrayOf(6f, 5f), 0f) }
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
        val isStop = pathsOpen && route?.at?.contains(i) == true // a stop shows in the Paths panel, so nothing is docked over it
        val to = NexusCamera.focusView(m.x[i], m.y[i], v.scale.coerceIn(1.6, 3.0), (if (isStop) 0.0 else dock) - shift)
        fly(if (phone && isStop) to.copy(y = to.y - stage.second * 0.2) else to) // the stop's own page floats below the middle
    }
    // A note picked in the list: the map flies to it and shows its card, as a tap on it there does.
    LaunchedEffect(showing) { if (showing in 0 until m.size) { focus(showing); onShown() } }
    /** Shows stop [k] of the picked path: its note on the map with the stop in the Paths panel, or why it has no spot. */
    fun focusStop(k: Int) {
        val r = route ?: return
        val at = r.at.getOrNull(k) ?: return
        if (at < 0) { Toast.makeText(sensorContext, PathRules.offMapText(paths.entries.getOrNull(k)?.state.orEmpty()), Toast.LENGTH_SHORT).show(); return }
        pickedStop = k
        if (phone && sheet == 0) sheet = 1 // a folded sheet would hide the stop; half way shows it over the map
        focus(at)
    }
    // A path opened afresh: the map shows the whole of it.
    LaunchedEffect(paths.opened) {
        if (paths.opened == 0) return@LaunchedEffect
        val placed = route?.at?.filter { it >= 0 }?.distinct().orEmpty()
        val (w, h) = stage
        fitPoints(placed.map { m.x[it] }, placed.map { m.y[it] }, w.toDouble(), h.toDouble(), 48.0, -shift)?.let { picked = -1; fly(it) }
    }
    // Back steps out one thing at a time: the panel, then the path, then the picked note, then adding by taps (last here, so first).
    androidx.activity.compose.BackHandler(back && pathsOpen && paths.id == null) { showPaths(false) }
    androidx.activity.compose.BackHandler(back && paths.id != null) { paths.open(null) }
    androidx.activity.compose.BackHandler(picked >= 0 && back) { picked = -1 }
    androidx.activity.compose.BackHandler(back && paths.adding) { paths.adding = false }

    Box(modifier.fillMaxSize()) {
        Box(
            Modifier.fillMaxSize().clipToBounds()
                // TalkBack says the picked note as it is picked (the card it opens is not where TalkBack is).
                .semantics {
                    contentDescription = if (picked in 0 until m.size) "Nexus map, ${m.titles[picked]} picked, ${m.links[picked].size} links" else "Nexus map"
                    liveRegion = androidx.compose.ui.semantics.LiveRegionMode.Polite
                }
                .pointerInput(m) {
                    detectTransformGestures { c, pan, zoom, _ ->
                        val v = view ?: return@detectTransformGestures
                        flight?.cancel()
                        // The bar steps down to its icons while the map moves, and comes back once it rests.
                        tuckBar(true)
                        settling?.cancel(); settling = scope.launch { delay(700); tuckBar(false) }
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
                            if (dd < bestD && dd <= NexusMap.dot(m.links[i].size) * nexusDots(dotScale, v.scale) + 12) { best = i; bestD = dd } // a finger is wider than a pointer
                        }
                        if (best >= 0 && paths.adding && paths.id != null && paths.ready && !paths.conflict) {
                            paths.addNote(m.ids[best], m.titles[best], localNow?.get(m.ids[best])) // adding by taps: each note goes on the end
                        } else if (best >= 0) focus(best) else picked = -1
                    }
                }
                .drawBehind {
                    val w = size.width / d; val h = size.height / d
                    if (stage != (w to h)) stage = w to h
                    val v = view ?: fitWhole(m, rings, w.toDouble(), h.toDouble(), cover).also { view = it }
                    val ox = (w / 2 + v.x).toFloat(); val oy = (h / 2 + v.y).toFloat(); val s = v.scale.toFloat()
                    val mx = ox + tilt.first; val my = oy + tilt.second // the chart stays put; the notes on it lean
                    val dots = nexusDots(dotScale, v.scale); val pickedDots = max(1.8f * dots, 1.5f)
                    drawIntoCanvas { cv ->
                        val c = cv.nativeCanvas
                        c.save(); c.scale(d, d)
                        // Past a dozen topics the rings pile up into clutter: then only the ring of the picked note's topic.
                        // The tour's reveal, after the old star charts: the constellations come out one by one round the chart.
                        // In each, the brightest stars flare in first, then the rest; then its lines are traced star to star,
                        // and its name shows in Roman capitals for a moment.
                        val rv = revealAt
                        fun turn(t: Int): Float = 0.6f + (if (t >= 0) revealRank[t] else revealRank.size.toFloat()) * REVEAL_GAP
                        fun born(i: Int): Float = turn(m.topic[i]) + revealDelay[i]
                        fun vis(i: Int): Float = if (rv == null) 1f else ((rv - born(i)) / 0.35f).coerceIn(0f, 1f)
                        fun flare(v: Float): Float = if (v <= 0f) 0f else if (v >= 1f) 1f else min(1f, v * 3) * (1 + 0.8f * sin(PI.toFloat() * v))
                        fun drift(i: Int): Double = 1 + 0.15 * (1 - vis(i)).pow(3).toDouble() // a star drifts in a little from further out
                        fun spotX(i: Int): Float = if (rv == null || m.topic[i] < 0) m.x[i].toFloat() else (centres[m.topic[i]].first + (m.x[i] - centres[m.topic[i]].first) * drift(i)).toFloat()
                        fun spotY(i: Int): Float = if (rv == null || m.topic[i] < 0) m.y[i].toFloat() else (centres[m.topic[i]].second + (m.y[i] - centres[m.topic[i]].second) * drift(i)).toFloat()
                        val only = if (picked >= 0) m.topic[picked] else -1
                        val shown = rings.filter { (rings.size <= 12 || it.first == only) && (rv == null || rv >= turn(it.first) + 1.2f) }
                            .map { (t, at, reach) -> NexusSky.Ring(ox + at.first.toFloat() * s, oy + at.second.toFloat() * s, ((reach + 28) * s).toFloat(), topicColour[t]) }
                        NexusSky.drawChart(c, w, h, paper, ink, dark, ox, oy, s, specks, shown, revealFont)
                        c.save(); c.clipPath(android.graphics.Path().apply { addRoundRect(6f, 6f, w - 6f, h - 6f, minOf(48f, minOf(w, h) / 3f), minOf(48f, minOf(w, h) / 3f), android.graphics.Path.Direction.CW) }) // the map stays inside the chart's rounded frame

                        c.save(); c.translate(mx, my); c.scale(s, s)
                        paint.style = Paint.Style.STROKE; paint.strokeWidth = 0f; paint.strokeCap = Paint.Cap.BUTT // a hairline: thousands a frame cost little, a 1 dp line many times more
                        val r = route
                        // A picked path's notes, or one topic's: everything else on the map steps back.
                        val chosen = onPath ?: onlyTopic?.let { t -> BooleanArray(m.size) { m.topic[it] == t } }
                        // The search steps back the notes that do not match, as a picked topic does.
                        val on = if (matched == null) chosen else BooleanArray(m.size) { matched[it] && (chosen?.get(it) ?: true) }
                        val fade = if (on != null) faded else 1f
                        if (rv != null) {
                            val by = HashMap<Int, MutableList<Float>>()
                            for (e in m.ea.indices) { // traced from the star that came out first towards the other
                                val first = born(m.ea[e]) <= born(m.eb[e])
                                val a = if (first) m.ea[e] else m.eb[e]; val b = if (first) m.eb[e] else m.ea[e]
                                val l = ((rv - born(b) - 0.25f) / 0.45f).coerceIn(0f, 1f)
                                val k = Math.round((0.12 + 0.68 * m.score[e]) * (1 - 0.6 * many) * 20).toInt()
                                if (l <= 0f || k <= 0) continue
                                val ax = spotX(a); val ay = spotY(a)
                                by.getOrPut(k) { mutableListOf() }.apply { add(ax); add(ay); add(ax + (spotX(b) - ax) * l); add(ay + (spotY(b) - ay) * l) }
                            }
                            for ((k, pts) in by) { paint.color = withAlpha(ink, k / 20f * fade); c.drawLines(pts.toFloatArray(), paint) }
                        } else for ((alpha, pts) in linkBatches) { paint.color = withAlpha(ink, alpha * fade); c.drawLines(pts, paint) }
                        if (picked >= 0) { // the picked note's links, lit
                            paint.color = withAlpha(honeyText, 0.85f)
                            for (e in m.links[picked]) c.drawLine(m.x[m.ea[e]].toFloat(), m.y[m.ea[e]].toFloat(), m.x[m.eb[e]].toFloat(), m.y[m.eb[e]].toFloat(), paint)
                        }
                        c.restore()

                        // The path's route: a honey line from stop to stop, solid where the map links the two notes, dashed where it does not.
                        if (r != null) {
                            paint.style = Paint.Style.STROKE; paint.strokeWidth = 2.5f; paint.strokeCap = Paint.Cap.ROUND; paint.color = withAlpha(honeyText, 0.9f)
                            for (leg in r.legs) {
                                paint.pathEffect = if (leg.linked) null else dash
                                c.drawLine(mx + m.x[leg.a].toFloat() * s, my + m.y[leg.a].toFloat() * s, mx + m.x[leg.b].toFloat() * s, my + m.y[leg.b].toFloat() * s, paint)
                            }
                            paint.pathEffect = null; paint.strokeCap = Paint.Cap.BUTT
                        }

                        paint.style = Paint.Style.FILL
                        for (i in 0 until m.size) {
                            val x = mx + spotX(i) * s; val y = my + spotY(i) * s
                            val rad = NexusMap.dot(m.links[i].size) * (if (i == picked) pickedDots else dots) * flare(vis(i))
                            if (rad <= 0f) continue
                            if (x < -rad || y < -rad || x > w + rad || y > h + rad) continue
                            val colour = if (m.topic[i] >= 0) topicColour[m.topic[i]] else ink
                            paint.color = if (on != null && !on[i]) withAlpha(colour, faded) else colour
                            shape(c, x, y, rad, m.notebook[i], paint, square)
                        }
                        // Where this device is on the path: a ring round that stop's note.
                        val hereAt = if (r != null && paths.here.isNotEmpty()) indexOf[paths.here]?.takeIf { on?.get(it) == true } else null
                        if (hereAt != null) {
                            paint.style = Paint.Style.STROKE; paint.strokeWidth = 2f; paint.color = honeyText
                            c.drawCircle(mx + m.x[hereAt].toFloat() * s, my + m.y[hereAt].toFloat() * s, NexusMap.dot(m.links[hereAt].size) * dots + 6f, paint)
                        }
                        if (picked >= 0) {
                            val pr = NexusMap.dot(m.links[picked].size) * pickedDots
                            paint.style = Paint.Style.STROKE; paint.strokeWidth = 2f; paint.color = honeyText
                            shape(c, mx + m.x[picked].toFloat() * s, my + m.y[picked].toFloat() * s, pr, m.notebook[picked], paint, square)
                        }

                        // The reveal: each constellation's name above it while it comes out, as on a star chart.
                        if (rv != null) {
                            text.typeface = revealFont; text.textAlign = Paint.Align.CENTER
                            val size = text.textSize; text.textSize = 15f; text.letterSpacing = 0.2f
                            for ((t, at, reach) in rings) {
                                val a = ((rv - turn(t) - 0.9f) / 0.3f).coerceIn(0f, 1f) * ((turn(t) + 2.9f - rv) / 0.5f).coerceIn(0f, 1f)
                                if (a <= 0f) continue
                                text.color = withAlpha(topicColour[t], a)
                                c.drawText(m.topicName[t].uppercase(), ox + at.first.toFloat() * s, oy + ((at.second - reach) * s).toFloat() - 12, text)
                            }
                            text.textSize = size; text.letterSpacing = 0f; text.textAlign = Paint.Align.LEFT
                        }

                        // Zoomed out, each cluster's name sits over its notes, as on the iPhone; the notes are named as you zoom in.
                        // Zoomed into a cluster its name stays, over its ring, held at the top of the chart while the ring runs off it.
                        if (rv == null && r == null) {
                            text.typeface = revealFont; text.textAlign = Paint.Align.CENTER
                            val size = text.textSize; text.textSize = 14f
                            for ((t, at, reach) in rings) {
                                if (onlyTopic != null && onlyTopic != t) continue // one cluster picked: only its name
                                val label = m.topicName.getOrNull(t)?.takeIf { it.isNotEmpty() } ?: continue
                                val zoomed = v.scale > HUB_ZOOM
                                val top = my + ((at.second - reach) * s).toFloat() - 6; val bottom = my + ((at.second + reach) * s).toFloat()
                                if (zoomed && (bottom < 60f || top > h)) continue
                                val x = if (zoomed) (mx + at.first.toFloat() * s).coerceIn(90f, maxOf(90f, w - 90f)) else mx + at.first.toFloat() * s
                                val y = if (zoomed) maxOf(top, 34f) else top
                                if (x < -80 || y < -20 || x > w + 80 || y > h + 40) continue
                                text.color = topicColour[t]
                                c.drawText(label, x, y, text)
                            }
                            text.textSize = size; text.letterSpacing = 0f; text.textAlign = Paint.Align.LEFT
                        }
                        // Titles only for the picked note (its folder beside it, muted), a picked path's stops, and hubs once zoomed in.
                        text.typeface = nameFont
                        val fewFound = matched != null && matched.count { it } <= 8 // a short search's few results are named at any zoom
                        for (i in 0 until m.size) {
                            val stop = onPath?.get(i) == true || (on?.get(i) == true && (v.scale > HUB_ZOOM || (onlyTopic == null && fewFound)))
                            if (i != picked && !stop && !(r == null && v.scale > HUB_ZOOM && m.links[i].size >= HUB_LINKS)) continue
                            val x = mx + m.x[i].toFloat() * s; val y = my + m.y[i].toFloat() * s
                            if (x < -40 || y < -20 || x > w + 20 || y > h + 20) continue
                            val title = m.titles[i].let { if (it.length > 22) it.take(21) + "…" else it }
                            val tx = x + NexusMap.dot(m.links[i].size) * dots + 4; val ty = y - (text.descent() + text.ascent()) / 2
                            text.color = ink; c.drawText(title, tx, ty, text)
                            if (i == picked && m.folders[i].isNotEmpty() && m.folders[i] != ".") { text.color = muted; c.drawText(m.folders[i], tx + text.measureText(title) + 6, ty, text) }
                        }
                        // Each stop's number above its note, in Roman numerals; a note that is a stop twice shows both.
                        if (r != null) {
                            text.typeface = revealFont; text.color = honeyText; text.textAlign = Paint.Align.CENTER
                            val size = text.textSize; text.textSize = 13f
                            val above = HashMap<Int, String>()
                            r.at.forEachIndexed { k, at -> if (at >= 0) above[at] = above[at]?.let { "$it, ${PathRules.roman(k + 1)}" } ?: PathRules.roman(k + 1) }
                            for ((at, label) in above) {
                                val x = mx + m.x[at].toFloat() * s; val y = my + m.y[at].toFloat() * s
                                if (x < -40 || y < -20 || x > w + 40 || y > h + 20) continue
                                c.drawText(label, x, y - NexusMap.dot(m.links[at].size) * dots - 6, text)
                            }
                            text.textAlign = Paint.Align.LEFT; text.textSize = size
                        }
                        c.restore()
                        c.restore()
                    }
                },
        )

        // The way back to the whole map (or the whole path): one squircle up in the chart's corner (Brayden), as close as it
        // can sit with its own corner still 6 dp inside the rim's curve (the frame 6 dp in, its radius the smaller of 48
        // and a third of the chart's short side). Left of the card docked at the top right on a tablet.
        if (stage.first > 0f && !(pathsOpen && wide)) {
            val corner = min(48f, min(stage.first, stage.second) / 3f)
            val r = StySize.radiusMd.value
            val rim = max(12f, 6f + corner - r - (corner - 6f - r) / kotlin.math.sqrt(2f))
            Box(
                Modifier.align(Alignment.TopEnd).padding(top = rim.dp, end = rim.dp + if (picked >= 0) (dock * 2).dp else 0.dp).size(StySize.touch)
                    .stySoft(RoundedCornerShape(StySize.radiusMd))
                    .clickable(role = androidx.compose.ui.semantics.Role.Button) {
                        val r = route
                        val placed = r?.at?.filter { it >= 0 }?.distinct().orEmpty()
                        val (w, h) = stage
                        val to = if (placed.isNotEmpty()) fitPoints(placed.map { m.x[it] }, placed.map { m.y[it] }, w.toDouble(), h - cover, 48.0, -shift)?.let { it.copy(y = it.y - cover / 2) }
                                 else home?.let { it.copy(x = it.x - shift) }
                        if (to != null) { picked = -1; fly(to) }
                    }
                    .semantics { contentDescription = if (route != null) "Show the whole path" else "Back to the whole map" },
                contentAlignment = Alignment.Center,
            ) {
                SvgIcon("M5 12a7 7 0 1 0 14 0a7 7 0 1 0 -14 0M12 2v7M12 15v7M2 12h7M15 12h7", sty.ink) // a scope: a ring with a cross hair
            }
        }

        // The picked note's topic, named at the top.
        val name = if (picked >= 0 && m.topic[picked] >= 0) m.topicName[m.topic[picked]] else ""
        AnimatedVisibility(name.isNotEmpty(), Modifier.align(Alignment.TopCenter).padding(top = StySize.space5, end = if (picked >= 0) (dock * 2).dp else 0.dp),
            enter = fadeIn(tween(NexusCamera.LABEL_MS)), exit = fadeOut(tween(NexusCamera.LABEL_MS))) {
            var last by remember { mutableStateOf(name) }
            if (name.isNotEmpty()) last = name
            Text(last, Modifier.background(sty.surface.copy(alpha = 0.82f), RoundedCornerShape(50)).border(1.dp, sty.edge, RoundedCornerShape(50))
                .padding(horizontal = StySize.space3, vertical = StySize.space1), color = sty.ink, style = MaterialTheme.typography.labelLarge)
        }

        // Which stop of the picked path the picked note is, if any: the panel shows that stop, and the map its page beside it.
        val stop = if (picked < 0) -1 else {
            val r = route
            if (r == null) -1 else if (r.at.getOrNull(pickedStop) == picked) pickedStop else r.at.indexOf(picked)
        }

        val pillDock = LocalPillDock.current
        val sideBar = LocalPillVertical.current
        val showPathsSheet = pathsOpen && !(phone && picked >= 0 && stop < 0)
        val showNoteCard = picked >= 0 && stop < 0
        val dockPaths = back && pillDock != null && showPathsSheet
        val dockCard = back && pillDock != null && showNoteCard
        val isRecording = AudireLive.note != null && !AudireLive.expanded

        // Docked, the sheet grows out of the bar from nothing.
        LaunchedEffect(dockPaths) { if (dockPaths && !StyA11y.calm(sensorContext)) { sheetH.snapTo(0f); sheetH.animateTo(sheetHeight(sheet), spring(stiffness = Spring.StiffnessMediumLow)) } }

        if (pillDock != null) {
            val item: PillDockItem? = when {
                dockCard -> {
                    val file = local?.get(m.ids[picked])
                    val maxH = if (sideBar) (LocalConfiguration.current.screenHeightDp * 0.72f).dp.coerceAtMost(560.dp)
                    else (LocalConfiguration.current.screenHeightDp * (if (isRecording) 0.36f else 0.48f)).dp.coerceAtMost(if (isRecording) 280.dp else 380.dp)
                    PillDockItem(
                        id = "nexus-card-$picked-$sideBar-${local != null}-${paths.id ?: ""}-${paths.ready}-${paths.conflict}-$isRecording",
                        slot = "nexus-card",
                        tinted = true,
                    ) {
                        val mod = if (sideBar) Modifier.width(320.dp).heightIn(max = maxH) else Modifier.fillMaxWidth().heightIn(max = maxH)
                        NexusCard(m, picked, file, local != null, root, mod, ::focus, onOpen,
                            onStartPath = { id -> showPaths(true); paths.open(id) },
                            onAddToPath = if (paths.id != null && paths.ready && !paths.conflict) ({ paths.addNote(m.ids[picked], m.titles[picked], file) }) else null,
                            docked = true,
                            compact = !sideBar,
                        ) { picked = -1 }
                    }
                }
                dockPaths -> {
                    val maxH = (LocalConfiguration.current.screenHeightDp * 0.76f).dp.coerceAtMost(620.dp)
                    PillDockItem(
                        id = "nexus-paths-$sideBar-$stop-$picked-${paths.id ?: ""}-$isRecording", // not the sheet's size: a drag must not build it afresh
                        slot = "nexus-paths",
                        tinted = true,
                        sizesItself = !sideBar,
                    ) {
                        val mod = if (sideBar) Modifier.width(320.dp).heightIn(max = maxH)
                        else Modifier.fillMaxWidth().then(sheetGrab).then(sheetLayout)
                        Column(mod) {
                            if (!sideBar) Box(
                                Modifier.fillMaxWidth().height(28.dp).semantics { contentDescription = "Make the paths panel taller or shorter" }
                                    .pointerInput(Unit) { detectTapGestures { sheet = (sheet + 1) % 3 } }
                                    .then(sheetGrab),
                                contentAlignment = Alignment.Center,
                            ) { Box(Modifier.width(40.dp).height(5.dp).background(sty.borderStrong.copy(alpha = 0.5f), RoundedCornerShape(50))) }
                            PathsPanel(paths, route, ::focusStop, { f -> onOpen(f) }, { showPaths(false) },
                                (if (sideBar) Modifier.fillMaxWidth().heightIn(min = 120.dp, max = maxH) else Modifier.fillMaxWidth().weight(1f))
                                    .padding(horizontal = StySize.space4).padding(bottom = StySize.space3, top = if (sideBar) StySize.space3 else 0.dp),
                                suggest = settings.pathSuggestions,
                                stop = if (stop < 0) null else PathStopInfo(stop, m.ids[picked], m.folders[picked], local?.get(m.ids[picked]), local != null),
                                onLeaveStop = { picked = -1 }, grab = if (sideBar) Modifier else sheetGrab, onTall = { if (!sideBar) sheet = 2 })
                        }
                    }
                }
                else -> null
            }
            androidx.compose.runtime.SideEffect {
                if (item != null) {
                    if (pillDock.item?.id != item.id) pillDock.item = item
                } else if (pillDock.item?.slot == "nexus-card" || pillDock.item?.slot == "nexus-paths") {
                    pillDock.item = null
                }
            }
            androidx.compose.runtime.DisposableEffect(Unit) {
                onDispose { if (pillDock.item?.slot == "nexus-card" || pillDock.item?.slot == "nexus-paths") pillDock.item = null }
            }
        }

        // The Paths section: a panel down the left of a wide screen, or a sheet along the bottom that folds, opens half way or stands tall.
        if (showPathsSheet && !dockPaths) {
            // It floats over the map, inset from the edges, with the card depth: folded, it still shows its heading and New path.
            val panelShape = RoundedCornerShape(StySize.radiusLg)
            val panelModifier = if (wide) Modifier.align(Alignment.TopStart).padding(start = StySize.space4, top = 72.dp, bottom = StySize.space4).width(PATH_PANEL.dp).fillMaxHeight()
            else Modifier.align(Alignment.BottomCenter).padding(horizontal = StySize.space3).padding(bottom = StySize.space3).fillMaxWidth().then(sheetLayout)
            // A drag anywhere on the sheet moves it, not only on its top (2026-12-15); lists inside scroll first.
            Column(panelModifier.styDepth(Depth.Card, panelShape).clip(panelShape).background(sty.surface.copy(alpha = 0.97f)).border(1.dp, sty.edge, panelShape)
                .then(if (wide) Modifier else sheetGrab)) {
                if (!wide) Box(
                    Modifier.fillMaxWidth().height(28.dp).semantics { contentDescription = "Make the paths panel taller or shorter" }
                        .pointerInput(Unit) { detectTapGestures { sheet = (sheet + 1) % 3 } }
                        .then(sheetGrab),
                    contentAlignment = Alignment.Center,
                ) { Box(Modifier.width(40.dp).height(5.dp).background(sty.borderStrong.copy(alpha = 0.5f), RoundedCornerShape(50))) }
                PathsPanel(paths, route, ::focusStop, { f -> onOpen(f) }, { showPaths(false) },
                    Modifier.fillMaxSize().padding(horizontal = StySize.space4).padding(bottom = StySize.space3, top = if (wide) StySize.space3 else 0.dp),
                    suggest = settings.pathSuggestions,
                    stop = if (stop < 0) null else PathStopInfo(stop, m.ids[picked], m.folders[picked], local?.get(m.ids[picked]), local != null),
                    onLeaveStop = { picked = -1 }, grab = if (wide) Modifier else sheetGrab, onTall = { if (!wide) sheet = 2 })
            }
        }

        if (picked >= 0) {
            val cardAt = Modifier.align(if (phone) Alignment.BottomCenter else Alignment.TopEnd).padding(StySize.space4)
            val file = local?.get(m.ids[picked])
            if (stop < 0 && !dockCard) NexusCard(m, picked, file, local != null, root, cardAt, ::focus, onOpen,
                onStartPath = { id -> showPaths(true); paths.open(id) },
                onAddToPath = if (paths.id != null && paths.ready && !paths.conflict) ({ paths.addNote(m.ids[picked], m.titles[picked], file) }) else null,
            ) { picked = -1 }
            // A stop on the picked path: its page floats on the map beside its note, the panel says about the stop.
            else if (stop >= 0 && file != null) view?.let { v ->
                val x = (stage.first / 2 + v.x + m.x[picked] * v.scale + 18).coerceIn(8.0, stage.first - 88.0)
                val y = (stage.second / 2 + v.y + m.y[picked] * v.scale - 130).coerceIn(8.0, stage.second - 112.0)
                Cover(
                    file, 72.dp, 96.dp,
                    Modifier.align(Alignment.TopStart).offset(x = x.dp, y = y.dp)
                        .background(sty.surface, RoundedCornerShape(StySize.radiusMd)).border(1.dp, sty.edge, RoundedCornerShape(StySize.radiusMd)).padding(4.dp),
                )
            }
        }

    }
}

/** The whole map in the middle of the chart, counting the clusters' rings (28 dp past their notes) and the names above
 *  them, so what is drawn sits in the middle and not only the dots (the iPhone's framed). */
private fun fitWhole(m: NexusMap, rings: List<Triple<Int, Pair<Double, Double>, Double>>, w: Double, tall: Double, cover: Double): NexusView {
    val h = maxOf(1.0, tall - cover)
    if (m.size == 0) return NexusView(1.0, 0.0, -cover / 2)
    var x0 = m.x.min(); var x1 = m.x.max(); var y0 = m.y.min(); var y1 = m.y.max()
    for ((_, at, reach) in rings) {
        x0 = minOf(x0, at.first - reach - 28); x1 = maxOf(x1, at.first + reach + 28)
        y0 = minOf(y0, at.second - reach - 28); y1 = maxOf(y1, at.second + reach + 28)
    }
    val names = 22.0; val pad = 18.0
    val s = minOf((w - 2 * pad) / maxOf(x1 - x0, 1.0), (h - 2 * pad - names) / maxOf(y1 - y0, 1.0)).coerceIn(0.15, 6.0)
    return NexusView(s, -(x0 + x1) / 2 * s, -(y0 + y1) / 2 * s - cover / 2 + names / 2)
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
                      onOpen: (NoteFile) -> Unit, onStartPath: (String) -> Unit, onAddToPath: (() -> Unit)?,
                      docked: Boolean = false, compact: Boolean = isPhone(), onClose: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var starting by remember { mutableStateOf(false) }
    var startName by remember { mutableStateOf("") }
    var startBusy by remember { mutableStateOf(false) } // making a path takes seconds on a large vault: one tap, one path
    val shape = RoundedCornerShape(StySize.radiusLg)
    val startPath = { startName = m.titles[i]; starting = true }
    val surfaceMod = if (docked) Modifier else Modifier.background(sty.surface, shape).border(1.dp, sty.edgeStrong, shape)
    if (compact) {
        // A phone: a small card along the bottom with the name, an X, Start a path (or Add to this path) and Show related,
        // which opens it upward over the rest of the note; a drag down on it closes it again (NexusView.swift).
        var expanded by remember(i) { mutableStateOf(false) }
        Column(
            modifier.fillMaxWidth().then(if (docked) Modifier else Modifier.heightIn(max = (LocalConfiguration.current.screenHeightDp * 0.6f).dp))
                .then(surfaceMod)
                // A drag anywhere on the card opens or closes it, not only on its top (2026-12-15); the related list scrolls first.
                .pointerInput(Unit) {
                    var dy = 0f
                    detectVerticalDragGestures(onDragStart = { dy = 0f }, onDragEnd = {
                        if (dy > 40.dp.toPx()) expanded = false else if (dy < -40.dp.toPx()) expanded = true
                    }) { _, d -> dy += d }
                }
                .animateContentSize().padding(StySize.space4),
            verticalArrangement = Arrangement.spacedBy(StySize.space3),
        ) {
            Column(
                Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(StySize.space3),
            ) {
                if (expanded) Box(Modifier.align(Alignment.CenterHorizontally).width(40.dp).height(5.dp).background(sty.borderStrong.copy(alpha = 0.5f), RoundedCornerShape(50)))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(m.titles[i], Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, maxLines = 1,
                        overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                    Box(Modifier.size(44.dp).stySoft(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClose).semantics { contentDescription = "Close" },
                        contentAlignment = Alignment.Center) { SvgIcon("M18 6L6 18M6 6l12 12", sty.ink) }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                    if (onAddToPath != null) Button(onAddToPath) { Text("Add to this path") }
                    else OutlinedButton(startPath) { Text("Start a path from here") }
                    OutlinedButton({ expanded = !expanded }) {
                        ReservedLabel(if (expanded) "Close related" else "Show related", listOf("Show related", "Close related"), sty.ink)
                    }
                }
            }
            if (expanded) Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                NexusCardDetails(m, i, file, looked, focus, onOpen)
            }
        }
    } else Column(
        modifier.then(if (docked) Modifier else Modifier.width(320.dp).heightIn(max = 640.dp))
            .then(surfaceMod).verticalScroll(rememberScrollState()).padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Box(Modifier.fillMaxWidth()) {
            Text(m.titles[i], Modifier.padding(end = 40.dp), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
            TextButton(onClose, Modifier.align(Alignment.TopEnd)) { Text("Close", color = sty.inkMuted) }
        }
        NexusCardDetails(m, i, file, looked, focus, onOpen)
        if (onAddToPath != null) Button(onAddToPath, Modifier.padding(top = StySize.space1)) { Text("Add to this path") }
        else OutlinedButton(startPath, Modifier.padding(top = StySize.space1)) { Text("Start a path from here") }
    }

    val badStart = startName.isNotBlank() && !isPortableName(startName.trim())
    if (starting) AlertDialog(
        onDismissRequest = { if (!startBusy) starting = false },
        title = { Text("Start a path") },
        text = {
            OutlinedTextField(startName, { startName = it }, Modifier.fillMaxWidth(), singleLine = true, label = { Text("Name") }, isError = badStart, supportingText = if (badStart) { { Text(WINDOWS_NAME_HINT) } } else null)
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
                            core.savePath(made, doc.title, "", listOf(SyncCore.PathEntry(m.titles[i], pathLink(doc.path, rel), m.ids[i], "")), doc.version)
                            made
                        }
                        starting = false
                        onStartPath(id)
                    } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                        Toast.makeText(context, e.message ?: "This path could not be made.", Toast.LENGTH_LONG).show()
                    } finally { startBusy = false }
                }
            }, enabled = startName.isNotBlank() && !badStart && !startBusy) { ReservedLabel(if (startBusy) "Starting…" else "Start path", listOf("Starting…", "Start path")) }
        },
        dismissButton = { TextButton({ starting = false }, enabled = !startBusy) { Text("Cancel") } },
    )
}

/** A note card's body under its name: the folder, the cover, the related notes, the sticky notes and to-dos, and the way in. */
@Composable
private fun NexusCardDetails(m: NexusMap, i: Int, file: NoteFile?, looked: Boolean, focus: (Int) -> Unit, onOpen: (NoteFile) -> Unit) {
    val sty = LocalSty.current
    if (m.folders[i].isNotEmpty() && m.folders[i] != ".") Text(m.folders[i], color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    if (file != null) Cover(file, 288.dp, 170.dp, Modifier)
    val near = m.near(i)
    if (near.isNotEmpty()) {
        Text("Related", Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        for ((j, why) in near) Column {
            Text(m.titles[j], Modifier.heightIn(min = StySize.touch).pointerInput(j) { detectTapGestures { focus(j) } }, color = sty.honeyText, style = MaterialTheme.typography.bodyMedium)
            if (why.isNotEmpty()) Text(if (why.length > 60) why.take(60) + "…" else why, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        }
    }
    // A note's sticky notes and to-dos belong to the note, so they show here as in the note and on a path's stop.
    NoteCardsSection(CoreCards(m.ids[i]), m.ids[i], Modifier.padding(top = StySize.space1))
    if (file != null) Button({ onOpen(file) }, Modifier.padding(top = StySize.space1)) { Text("Go to this note") }
    else Text(if (!looked) "Finding it on this device…" else "This note is not on this device.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
}

/** A button's label that keeps the room of the longest of [all], so the button never changes size when its text does. */
@Composable
internal fun ReservedLabel(text: String, all: List<String>, color: Color = Color.Unspecified) {
    Box(contentAlignment = Alignment.Center) {
        for (t in all) Text(t, Modifier.alpha(0f), maxLines = 1, style = MaterialTheme.typography.labelLarge)
        Text(text, color = color, maxLines = 1, style = MaterialTheme.typography.labelLarge)
    }
}
