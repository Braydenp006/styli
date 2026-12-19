package app.styli.ink

import android.content.Context
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateRectAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONArray
import org.json.JSONObject
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sin

// The first-run tour (docs/TOUR.md), as the iPhone's TourOverlay.swift. Each step shows the real screen, filled with the
// core's sample (Mobile.tourSample: a small library, its trash, two recordings and a large made-up Nexus map) in place of
// the notes folder, so nothing the tour shows is read from or written to the vault. The screens take no touches while it
// runs: the tour's layer is over them. What a step explains is marked in the screen's own code with Modifier.tourTarget,
// and the tour spotlights it.

/** The tour's state, and where the marked parts of the screens are. */
object TourState {
    private const val PREFS = "styli_tour"
    private const val KEY_DONE = "done"
    private const val KEY_HIDE_HELP = "hide_help"

    var active by mutableStateOf(false)
    var step by mutableIntStateOf(0)
    var sub by mutableIntStateOf(0) // which of the step's points is shown
    var sectionFilter by mutableStateOf<Int?>(null) // non-null when replaying the tour for just one tab
    var hideHelp by mutableStateOf(false)
        private set
    private var helpLoaded = false
    private var feed by mutableStateOf<TourFeed?>(null)
    /** Where each part marked with tourTarget is, in the window's root. */
    val frames = mutableStateMapOf<String, Rect>()

    fun loadHelpPref(context: Context) {
        if (helpLoaded) return
        helpLoaded = true
        hideHelp = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean(KEY_HIDE_HELP, false)
    }

    fun setHideHelp(context: Context, hide: Boolean) {
        hideHelp = hide
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean(KEY_HIDE_HELP, hide).apply()
    }

    fun start(fromIntro: Boolean = false) {
        if (feed == null) feed = runCatching { TourFeed.make(app.styli.core.mobile.Mobile.tourSample()) }.getOrNull()
        sectionFilter = null
        step = if (fromIntro) 0 else 1; sub = 0
        active = true
    }

    /** Replays only the tour steps belonging to [tab] (invoked from the screen's `?` help button). */
    fun startTab(tab: Int) {
        val first = TOUR.indexOfFirst { it.tab == tab && it.id != "welcome" }
        if (first < 0) return
        if (feed == null) feed = runCatching { TourFeed.make(app.styli.core.mobile.Mobile.tourSample()) }.getOrNull()
        sectionFilter = tab
        step = first; sub = 0
        active = true
    }

    /** The first start, on an empty notes folder: offer the tour once. */
    fun maybeOffer(context: Context, isEmpty: Boolean) {
        loadHelpPref(context)
        if (!Shots.on && !active && isEmpty && !context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean(KEY_DONE, false)) start(fromIntro = true)
    }

    fun dismiss(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean(KEY_DONE, true).apply()
        active = false; sectionFilter = null; feed = null
    }

    /** What the screens are given in place of the notes folder at this step, or null for the real one. */
    val shown: TourFeed?
        get() {
            val f = feed ?: return null
            val s = TOUR.getOrNull(step) ?: return null
            if (!active || !s.sample) return null
            return f.copy(reveal = s.id == "nexus", showPath = s.id == "paths")
        }
}

/** The sample, as the screens take it. */
data class TourFeed(
    val library: Library,
    val ui: LibUi,
    val map: NexusMap,
    val path: List<Int>,
    val audire: String, // as the core's AudireJSON
    val reveal: Boolean = false, // the Nexus builds itself, topic by topic
    val showPath: Boolean = false, // the Nexus shows the sample path
) {
    /** The sample path as the Nexus draws a route: each leg is a link on the map. */
    val route: PathRules.Route get() = PathRules.Route(path, path.zipWithNext { a, b -> PathRules.Leg(a, b, true) })

    companion object {
        fun make(json: String): TourFeed {
            val o = JSONObject(json)
            fun kind(s: String) = when (s) { "markdown" -> FileKind.MARKDOWN; "pdf" -> FileKind.PDF; else -> FileKind.INK }
            val lib = Library() // no store: nothing of it is written anywhere
            val folders = o.getJSONArray("library")
            for (i in 0 until folders.length()) {
                val f = folders.getJSONObject(i)
                val name = f.getString("folder")
                val folder = if (name.isEmpty()) lib.root else lib.newFolder(name)
                val notes = f.getJSONArray("notes")
                for (j in 0 until notes.length()) {
                    val n = notes.getJSONObject(j); val k = kind(n.getString("kind"))
                    if (k == FileKind.INK) lib.newFile(folder, n.getString("name")) else lib.addFile(folder, n.getString("name"), k)
                }
            }
            val trash = o.getJSONArray("trash")
            for (i in 0 until trash.length()) {
                val t = trash.getJSONObject(i); val k = kind(t.getString("kind")); val at = t.getLong("at")
                lib.trash.add(Trashed(NoteFile(t.getString("name"), k, if (k == FileKind.INK) Notebook() else null, at, at), listOf(t.getString("from")), at))
            }
            val path = o.getJSONArray("path").let { a -> List(a.length()) { a.getInt(it) } }
            return TourFeed(lib, LibUi(), NexusMap.parse(o.getJSONObject("nexus").toString()), path, o.getJSONObject("audire").toString())
        }
    }
}

/** Marks a part of a screen the tour can point at. */
fun Modifier.tourTarget(id: String): Modifier = onGloballyPositioned { TourState.frames[id] = it.boundsInRoot() }

// The steps

/** A point of a step: what it spotlights and says. A point with [tap] asks the person to tap that tab, and the tour goes on
 *  when they do: they learn the way round as they go. */
private class TourPoint(val target: String?, val text: String, val tap: Int? = null)
private class TourStep(val id: String, val tab: Int, val sample: Boolean, val title: String, val points: List<TourPoint>)
private fun p(target: String?, text: String) = TourPoint(target, text)
private fun tap(tab: Int, text: String) = TourPoint("bar.$tab", text, tab)

// Tabs as LibraryScreen numbers them: 0 Tabularium, 1 Nexus, 2 Audire, 3 Trash, 4 Settings.
private val TOUR = listOf(
    TourStep("welcome", 0, false, "Welcome to Styli", listOf(
        p(null, "A short tour of your notes, the Nexus, Audire and Trash. It uses sample notes, so nothing of yours changes."),
    )),
    TourStep("tabularium", 0, true, "Your Tabularium", listOf(
        p("tab.search", "Every notebook, Markdown note and PDF lives here. Search them by name."),
        p("tab.kinds", "Show only handwritten notes, Markdown or PDFs."),
        p("tab.recent", "The notes you opened last stay at hand."),
        p("tab.folders", "Folders keep related notes together, with folders inside them as deep as you like. Swipe right to see them all, or to go back out of one."),
        p("tab.add", "Make a new folder or note here, or bring in a PDF."),
        p("tab.quick", "Tap Quick note to jot something down fast, or hold it for a handwritten note or today's daily note."),
        tap(1, "Now tap Nexus to see how your notes link together."),
    )),
    TourStep("nexus", 1, true, "Your Nexus", listOf(
        p(null, "As you write, Styli links related notes and gathers them into topics, until your notes form a map of what you know. This one is made up; yours grows with your notes."),
    )),
    TourStep("nexus-views", 1, true, "Clusters and the list", listOf(
        p("nexus.clusters", "Clusters shows the map by topic. Each topic's name sits over its notes, and the notes are named as you zoom in."),
        p("nexus.search", "Search for a note to find it on the map, or pick one cluster from All clusters to see it on its own."),
        p("nexus.list", "List shows the same notes as a list, grouped by topic, biggest first. Tap a note there to find it on the map."),
    )),
    TourStep("paths", 1, true, "Paths", listOf(
        p("nexus.paths", "A path is a route through your notes: a course, a project, a reading list. On the map it runs stop by stop, each one numbered."),
        tap(2, "Next, tap Audire for your recordings."),
    )),
    TourStep("audire", 2, true, "Audire", listOf(
        p("audire.record", "Record a meeting or a voice note. Styli writes the transcript and fills out a note from it."),
        p("audire.list", "Each recording keeps its audio and its transcript, with who said what."),
        p("audire.sort", "Sort the recordings by date, name or length."),
        p("audire.row", "Tap a recording to open it: play it back, read the transcript, name who spoke and fill out its note."),
        tap(3, "Tap Trash to see where deleted notes go."),
    )),
    TourStep("trash", 3, true, "Trash", listOf(
        p("trash.items", "Deleted notes wait here first, so nothing is lost by accident. Restore them, or delete them for good from this device or everywhere."),
        tap(4, "Last, tap Settings: your other devices."),
    )),
    TourStep("mesh", 4, false, "Beyond one device", listOf(
        p(null, "Styli works on its own. Link your phone, tablet and computer through an atrium at home to keep every note in step, hand heavy AI jobs to the strongest machine, and keep backups, with no cloud in between."),
    )),
    TourStep("ai", 4, false, "What your AI does", listOf(
        p(null, "An AI you run yourself, on your atrium or on your phone or tablet, reads your handwriting into Markdown, turns sketches into diagrams, links related notes and writes up your recordings. Your notes never go to anyone else's server."),
    )),
    TourStep("pair", 4, false, "Link your first device", listOf(
        p(null, "Pick one device as your atrium, an always-on computer or tablet at home, then pair the others with four magic words over your Wi-Fi or VPN. Replay this tour any time from Settings, Help."),
    )),
    TourStep("next", 0, false, "Where to next?", listOf(
        p(null, "Pick one to try now. The ink and Markdown editors each have a short tour of their own. Each help button keeps this list until you have tried them all."),
    )),
)

private fun isReducedMotion(context: Context): Boolean = StyA11y.calm(context)

// The tour's layer

/** [onSelectTab] shows a tab; [onSettingsSync] shows Settings, Sync (for the last two steps, and Pair a device). */
@Composable
fun TourOverlay(onSelectTab: (Int) -> Unit, onSettingsSync: () -> Unit) {
    if (!TourState.active) return
    val context = LocalContext.current
    val sty = LocalSty.current
    val d = LocalDensity.current.density
    val reduced = remember(context) { isReducedMotion(context) }
    val index = TourState.step.coerceIn(0, TOUR.lastIndex)
    val step = TOUR[index]
    val scoped = TourState.sectionFilter != null
    val visiblePts = if (scoped) step.points.filter { it.tap == null }.ifEmpty { step.points } else step.points
    val point = visiblePts[TourState.sub.coerceIn(0, visiblePts.lastIndex)]
    var origin by remember { mutableStateOf(Offset.Zero) }
    var size by remember { mutableStateOf(Rect.Zero) }
    var card by remember { mutableStateOf(Rect.Zero) }
    var lastTarget by remember { mutableStateOf<Rect?>(null) } // kept while the next part is not measured yet, so the spotlight never blinks off
    val drawn = remember { Animatable(0f) } // how much of the trail is drawn

    LaunchedEffect(index) {
        lastTarget = null
        if (step.tab == 4) onSettingsSync() else onSelectTab(step.tab)
    }
    LaunchedEffect(index, TourState.sub) {
        drawn.snapTo(if (reduced) 1f else 0f)
        if (!reduced) { kotlinx.coroutines.delay(350); drawn.animateTo(1f, tween(700, easing = FastOutSlowInEasing)) }
    }

    val found = point.target?.let { TourState.frames[it] }?.translate(-origin)?.inflate(6 * d)?.takeIf { it.overlaps(size) }
    if (found != null) lastTarget = found
    val target = found ?: lastTarget?.takeIf { point.target != null && step.id !in CHART_STEPS }
    val goOn: () -> Unit = { // the next point, or the next step
        val filter = TourState.sectionFilter
        when {
            TourState.sub < visiblePts.lastIndex -> TourState.sub += 1
            filter != null -> {
                val nextIdx = TOUR.indices.firstOrNull { it > index && TOUR[it].tab == filter && TOUR[it].id != "next" }
                if (nextIdx != null) { TourState.sub = 0; TourState.step = nextIdx } else TourState.dismiss(context)
            }
            index == TOUR.lastIndex -> { TourState.dismiss(context); onSelectTab(0) }
            else -> { TourState.sub = 0; TourState.step = index + 1 }
        }
    }
    val goBack: () -> Unit = { // the previous point, or the last non-tap point of the previous step
        val filter = TourState.sectionFilter
        when {
            TourState.sub > 0 -> TourState.sub -= 1
            filter != null -> {
                val prev = TOUR.indices.lastOrNull { it > 0 && it < index && TOUR[it].tab == filter }
                if (prev != null) {
                    val pts = TOUR[prev].points.filter { it.tap == null }.ifEmpty { TOUR[prev].points }
                    TourState.sub = pts.lastIndex.coerceAtLeast(0)
                    TourState.step = prev
                }
            }
            index > 0 -> {
                val prev = index - 1
                val pts = TOUR[prev].points
                TourState.sub = pts.indexOfLast { it.tap == null }.coerceAtLeast(0)
                TourState.step = prev
            }
        }
    }
    val hole by animateRectAsState(target ?: Rect.Zero, tween(if (reduced) 0 else 350), label = "the tour's spotlight")
    val cardOnTop = target != null && target.center.y > size.height * 0.55f

    Box(
        Modifier.fillMaxSize()
            .onGloballyPositioned { val b = it.boundsInRoot(); origin = b.topLeft; size = Rect(Offset.Zero, b.size) }
            // Every touch stops here, so the screen under the tour can't be changed; but a tap on the tab a point asks for
            // opens that tab, and the tour goes on.
            .pointerInput(point, target) {
                awaitEachGesture {
                    var at: Offset? = null
                    while (true) {
                        val e = awaitPointerEvent()
                        e.changes.forEach { if (at == null && it.pressed) at = it.position; it.consume() }
                        if (e.changes.all { !it.pressed }) {
                            val down = at; val up = e.changes.firstOrNull()?.position; val t = point.tap
                            if (t != null && target != null && down != null && up != null && target.contains(down) && target.contains(up)) { onSelectTab(t); goOn() }
                            break
                        }
                    }
                }
            },
    ) {
        if (step.id in CHART_STEPS) {
            Box(Modifier.fillMaxSize().background(sty.bg))
            val at = Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = StySize.space6, start = StySize.space5, end = StySize.space5).widthIn(max = 420.dp).fillMaxWidth()
            if (step.id == "ai") AiTablet(at) else MeshChart(at)
        } else {
            val dim = Color.Black.copy(alpha = if (step.id == "nexus") 0.15f else 0.5f)
            Canvas(Modifier.fillMaxSize()) {
                if (target == null) { drawRect(dim); return@Canvas }
                val r = CornerRadius((if (point.tap != null) 12 else 14) * d)
                val box = if (point.tap != null) {
                    val side = min(hole.width, hole.height).coerceAtLeast(36 * d)
                    Rect(hole.center - Offset(side / 2, side / 2), androidx.compose.ui.geometry.Size(side, side))
                } else hole
                clipPath(Path().apply { addRoundRect(RoundRect(box, r)) }, ClipOp.Difference) { drawRect(dim) }
                drawRoundRect(sty.honey, box.topLeft, box.size, r, style = Stroke(2 * d))
                if (card != Rect.Zero) {
                    val from = Offset(hole.center.x.coerceIn(card.left + 40 * d, card.right - 40 * d), if (cardOnTop) card.bottom + 6 * d else card.top - 6 * d)
                    val to = Offset(hole.center.x, if (cardOnTop) hole.top - 6 * d else hole.bottom + 6 * d)
                    val trail = handTrail(from, to, d)
                    val pm = PathMeasure().apply { setPath(trail, false) }
                    val part = Path().also { pm.getSegment(0f, pm.length * drawn.value, it, true) }
                    drawPath(part, sty.honey, style = Stroke(2.2f * d, cap = StrokeCap.Round, join = StrokeJoin.Round))
                }
            }
        }
        val last = index == TOUR.lastIndex
        val count = TOUR.size - 1 // the welcome is not counted
        Column(
            Modifier.align(if (index == 0) Alignment.Center else if (cardOnTop) Alignment.TopCenter else Alignment.BottomCenter)
                .statusBarsPadding().navigationBarsPadding().padding(StySize.space4).widthIn(max = 480.dp).fillMaxWidth()
                .onGloballyPositioned { card = it.boundsInRoot().translate(-origin) }
                .shadow(8.dp, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.border, StyShapes.Lg)
                .padding(StySize.space5),
            verticalArrangement = Arrangement.spacedBy(StySize.space2),
        ) {
            if (index > 0) Text("${PathRules.roman(index)} of ${PathRules.roman(count)}", color = sty.inkMuted, style = MaterialTheme.typography.labelSmall)
            Text(step.title, Modifier.semantics { heading() }, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
            Text(point.text, color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
            if (step.id == "welcome") Box(Modifier.padding(top = StySize.space2)) { ComingFromPicker() }
            if (step.id == "next") GettingStartedList(showDone = false)
            Row(Modifier.padding(top = StySize.space2), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (index > 0) for (i in 1..count) {
                    Box(Modifier.width(if (i == index) 18.dp else 6.dp).height(6.dp).clip(RoundedCornerShape(3.dp))
                        .background(if (i == index) sty.honey else if (i < index) sty.borderStrong else sty.border))
                }
                Spacer(Modifier.weight(1f))
                if (!last) TextButton({
                    val full = TourState.sectionFilter == null
                    TourState.dismiss(context)
                    onSelectTab(0)
                    // A full tour left early still offers the list of what to try first.
                    if (full && index > 0 && GettingStarted.open.isNotEmpty()) GettingStarted.showing = true
                }) { Text(if (index == 0) "Not now" else "Skip", color = sty.inkMuted) }
                if (index > 0) TextButton(goBack) { Text("Back", color = sty.ink) }
                if (step.id == "pair" && TourState.sectionFilter == null) TextButton({ TourState.dismiss(context); onSettingsSync() }) { Text("Pair now", color = sty.ink) }
                if (point.tap == null) Button(goOn) { Text(if (index == 0) "Take the tour" else if (last) "Done" else "Next") }
            }
        }
    }
}

/** A trail that looks drawn by hand: a gentle curve with a slight, steady wobble, as the tour's mesh chart. */
private fun handTrail(from: Offset, to: Offset, d: Float): Path {
    val dx = to.x - from.x; val dy = to.y - from.y
    val len = max(hypot(dx, dy), 1f)
    val nx = -dy / len; val ny = dx / len // across the line
    val bow = min(len * 0.18f, 40 * d) * (if (dx >= 0) 1 else -1)
    val c = Offset((from.x + to.x) / 2 + nx * bow, (from.y + to.y) / 2 + ny * bow)
    val steps = max((len / (6 * d)).toInt(), 8)
    return Path().apply {
        for (k in 0..steps) {
            val t = k.toFloat() / steps; val u = 1 - t
            val x = u * u * from.x + 2 * u * t * c.x + t * t * to.x
            val y = u * u * from.y + 2 * u * t * c.y + t * t * to.y
            val w = (sin(k * 0.9f) * 0.6f + sin(k * 0.37f) * 0.5f) * sin(PI.toFloat() * t) * d // none at the ends
            if (k == 0) moveTo(x + nx * w, y + ny * w) else lineTo(x + nx * w, y + ny * w)
        }
    }
}

// The mesh chart

private val Hand = FontFamily(Font(R.font.caveat_semibold))

/** One pen stroke of the chart: its points on the 342 by 452 grid, when it starts drawing (seconds), and if it is a honey link. */
private class Stroke2(val pts: List<Offset>, val at: Float, val honey: Boolean)

/** The steps drawn as a chart on a plain page, with no spotlight. */
private val CHART_STEPS = setOf("mesh", "ai")

private fun rrectPts(x: Float, y: Float, w: Float, h: Float, r: Float): List<Offset> {
    val pts = mutableListOf<Offset>()
    for ((cx, cy, a0) in listOf(Triple(x + w - r, y + r, -90.0), Triple(x + w - r, y + h - r, 0.0), Triple(x + r, y + h - r, 90.0), Triple(x + r, y + r, 180.0)))
        for (k in 0..6) { val a = (a0 + k * 15) * PI / 180; pts += Offset(cx + r * cos(a).toFloat(), cy + r * sin(a).toFloat()) }
    return pts + pts[0]
}

/** The AI step's strokes (as AiTablet in TourOverlay.swift): the tablet, then each row's small honey sketch in turn. */
private val AI_STROKES: List<Stroke2> by lazy {
    fun line(vararg p: Pair<Int, Int>) = p.map { Offset(it.first.toFloat(), it.second.toFloat()) }
    fun wave(x: Float, y: Float, n: Int) = (0..n * 8).map { k -> Offset(x + k * 2, y - 4 * sin(k / 8f * PI.toFloat())) }
    fun circle(cx: Float, cy: Float, r: Float) = (0..16).map { k -> val a = k / 16.0 * 2 * PI; Offset(cx + r * cos(a).toFloat(), cy + r * sin(a).toFloat()) }
    fun row(k: Int) = 0.9f + 0.7f * k
    listOf(
        Stroke2(rrectPts(14f, 16f, 314f, 420f, 14f), 0f, false), Stroke2(rrectPts(24f, 26f, 294f, 400f, 8f), 0.3f, false),
        Stroke2(wave(262f, 98f, 3), row(0), true), Stroke2(wave(262f, 116f, 2), row(0) + 0.15f, true),
        Stroke2(rrectPts(258f, 184f, 26f, 20f, 3f), row(1), true), Stroke2(rrectPts(290f, 210f, 26f, 20f, 3f), row(1) + 0.15f, true), Stroke2(line(284 to 196, 292 to 212), row(1) + 0.3f, true),
        Stroke2(circle(268f, 296f, 7f), row(2), true), Stroke2(circle(308f, 284f, 7f), row(2) + 0.15f, true), Stroke2(line(275 to 294, 301 to 286), row(2) + 0.3f, true),
        Stroke2(line(262 to 384, 262 to 372), row(3), true), Stroke2(line(274 to 390, 274 to 366), row(3) + 0.06f, true), Stroke2(line(286 to 384, 286 to 372), row(3) + 0.12f, true),
        Stroke2(line(298 to 394, 298 to 362), row(3) + 0.18f, true), Stroke2(line(310 to 384, 310 to 372), row(3) + 0.24f, true),
    )
}

/** The AI step's chart: a carved tablet listing what the AI does, I to IV, each row coming in with its honey sketch. */
@Composable
private fun AiTablet(modifier: Modifier) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val reduced = remember(context) { isReducedMotion(context) }
    val measurer = rememberTextMeasurer()
    val paths = remember { AI_STROKES.mapIndexed { i, s -> sketch(s.pts, if (s.honey) 60 + i else i) } }
    var t by remember { mutableFloatStateOf(if (reduced) 10f else 0f) }
    LaunchedEffect(Unit) {
        if (reduced) return@LaunchedEffect
        val start = withFrameMillis { it }
        while (t < 4.2f) t = withFrameMillis { (it - start) / 1000f }
    }
    val rows = listOf(
        Triple("I", "Handwriting", "read into Markdown"), Triple("II", "Sketches", "turned into diagrams"),
        Triple("III", "Links", "found between your notes"), Triple("IV", "Recordings", "written up as notes"),
    )
    Canvas(modifier.aspectRatio(342f / 452f).semantics {
        contentDescription = "A carved tablet: I, handwriting read into Markdown; II, sketches turned into diagrams; III, links found between your notes; IV, recordings written up as notes"
    }) {
        val s = min(size.width / 342f, size.height / 452f)
        translate(left = (size.width - 342f * s) / 2) {
            scale(s, s, pivot = Offset.Zero) {
                AI_STROKES.forEachIndexed { i, st ->
                    val p = ((t - st.at) / 0.7f).coerceIn(0f, 1f)
                    if (p <= 0f) return@forEachIndexed
                    val pm = PathMeasure().apply { setPath(paths[i], false) }
                    val part = Path().also { pm.getSegment(0f, pm.length * (1 - (1 - p).pow(3)), it, true) }
                    drawPath(part, if (st.honey) sty.honey else sty.ink, style = Stroke(if (st.honey) 2.2f else 2f, cap = StrokeCap.Round, join = StrokeJoin.Round))
                }
                rows.forEachIndexed { k, (numeral, title, line) ->
                    val fade = ((t - 0.9f - 0.7f * k) / 0.4f).coerceIn(0f, 1f)
                    val y = 100f + k * 90f
                    // The grid is in dp-free units scaled by s, so the type is sized in grid units too.
                    fun text(str: String, font: androidx.compose.ui.text.font.FontFamily, size: Int, colour: Color) =
                        measurer.measure(str, TextStyle(fontFamily = font, fontSize = (size / density / fontScale).sp, color = colour.copy(alpha = fade)))
                    val n = text(numeral, DisplayFont, 26, sty.honeyText)
                    drawText(n, topLeft = Offset(70f - n.size.width, y - n.size.height / 2f))
                    val a = text(title, DisplayFont, 22, sty.ink)
                    drawText(a, topLeft = Offset(86f, y - 10f - a.size.height / 2f))
                    val b = text(line, Hand, 19, sty.inkMuted)
                    drawText(b, topLeft = Offset(86f, y + 14f - b.size.height / 2f))
                }
            }
        }
    }
}

private val STROKES: List<Stroke2> by lazy {
    fun rrect(x: Float, y: Float, w: Float, h: Float, r: Float): List<Offset> {
        val pts = mutableListOf<Offset>()
        for ((cx, cy, a0) in listOf(Triple(x + w - r, y + r, -90.0), Triple(x + w - r, y + h - r, 0.0), Triple(x + r, y + h - r, 90.0), Triple(x + r, y + r, 180.0)))
            for (k in 0..6) { val a = (a0 + k * 15) * PI / 180; pts += Offset(cx + r * cos(a).toFloat(), cy + r * sin(a).toFloat()) }
        return pts + pts[0]
    }
    fun line(vararg p: Pair<Int, Int>) = p.map { Offset(it.first.toFloat(), it.second.toFloat()) }
    fun quad(a: Offset, c: Offset, b: Offset) = (0..20).map { k -> val t = k / 20f; val u = 1 - t; Offset(u * u * a.x + 2 * u * t * c.x + t * t * b.x, u * u * a.y + 2 * u * t * c.y + t * t * b.y) }
    fun wave(x: Float, y: Float, n: Int) = (0..n * 8).map { k -> Offset(x + k * 2, y - 5 * sin(k / 8f * PI.toFloat())) }
    fun circle(cx: Float, cy: Float, r: Float) = (0..16).map { k -> val a = k / 16.0 * 2 * PI; Offset(cx + r * cos(a).toFloat(), cy + r * sin(a).toFloat()) }
    listOf(
        Stroke2(line(134 to 190, 171 to 164, 208 to 190, 134 to 190), 0f, false), Stroke2(line(138 to 196, 204 to 196), 0f, false),
        Stroke2(line(146 to 200, 146 to 230), 0.3f, false), Stroke2(line(160 to 200, 160 to 230), 0.35f, false),
        Stroke2(line(182 to 200, 182 to 230), 0.4f, false), Stroke2(line(196 to 200, 196 to 230), 0.45f, false),
        Stroke2(line(132 to 234, 210 to 234), 0.5f, false), Stroke2(line(128 to 240, 214 to 240), 0.55f, false),
        Stroke2(quad(Offset(100f, 104f), Offset(126f, 132f), Offset(140f, 180f)), 0.9f, true),
        Stroke2(quad(Offset(232f, 114f), Offset(212f, 142f), Offset(200f, 180f)), 1.1f, true),
        Stroke2(quad(Offset(171f, 310f), Offset(166f, 282f), Offset(171f, 250f)), 1.3f, true),
        Stroke2(rrect(44f, 40f, 54f, 94f, 10f), 1.5f, false), Stroke2(line(62 to 50, 80 to 50), 1.7f, false), Stroke2(circle(71f, 122f, 3f), 1.7f, false),
        Stroke2(rrect(236f, 30f, 86f, 114f, 10f), 1.7f, false), Stroke2(wave(252f, 70f, 3), 2.0f, false), Stroke2(wave(252f, 90f, 2), 2.05f, false),
        Stroke2(line(298 to 164, 332 to 120), 2.1f, false),
        Stroke2(rrect(122f, 314f, 98f, 62f, 6f), 1.9f, false), Stroke2(line(106 to 378, 236 to 378, 228 to 390, 114 to 390, 106 to 378), 2.1f, false),
    )
}

/** The points as a pen would draw them: each run cut into short steps that wander a little either side. */
private fun sketch(pts: List<Offset>, seed: Int): Path = Path().apply {
    var k = 0
    moveTo(pts[0].x, pts[0].y)
    for (i in 1 until pts.size) {
        val a = pts[i - 1]; val b = pts[i]
        val len = hypot(b.x - a.x, b.y - a.y)
        val n = max((len / 5).toInt(), 1)
        val nx = if (len > 0) -(b.y - a.y) / len else 0f; val ny = if (len > 0) (b.x - a.x) / len else 0f
        for (j in 1..n) {
            val t = j.toFloat() / n
            val w = if (j == n && i == pts.lastIndex) 0f else sin((k + seed) * 1.3f) * 0.5f + sin((k + seed) * 0.45f) * 0.45f
            lineTo(a.x + (b.x - a.x) * t + nx * w, a.y + (b.y - a.y) * t + ny * w)
            k++
        }
    }
}

/** Step VII's chart: the phone, tablet and computer, each joined to the atrium at home, drawn in like a pen sketch (docs/TOUR.md, mockup A). */
@Composable
private fun MeshChart(modifier: Modifier) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val reduced = remember(context) { isReducedMotion(context) }
    val measurer = rememberTextMeasurer()
    val paths = remember { STROKES.mapIndexed { i, s -> sketch(s.pts, if (s.honey) 40 + i else i) } }
    var t by remember { mutableFloatStateOf(if (reduced) 10f else 0f) }
    LaunchedEffect(Unit) {
        if (reduced) return@LaunchedEffect
        val start = withFrameMillis { it }
        while (t < 3.2f) t = withFrameMillis { (it - start) / 1000f }
    }
    // text, x, y, size, strong, honey; x 104 is a right edge, the rest centres
    val labels = listOf(
        Triple("your atrium", Offset(104f, 210f), Triple(24, true, true)), Triple("at home", Offset(104f, 232f), Triple(19, false, false)),
        Triple("phone", Offset(71f, 156f), Triple(24, true, false)), Triple("voice, reading", Offset(71f, 176f), Triple(19, false, false)),
        Triple("tablet", Offset(279f, 180f), Triple(24, true, false)), Triple("ink, handwriting", Offset(279f, 200f), Triple(19, false, false)),
        Triple("computer", Offset(171f, 412f), Triple(24, true, false)), Triple("typing, heavy AI jobs", Offset(171f, 434f), Triple(19, false, false)),
    )
    Canvas(modifier.aspectRatio(342f / 452f).semantics { contentDescription = "A sketch: your phone, tablet and computer, each joined by a line to your atrium at home in the middle" }) {
        val s = min(size.width / 342f, size.height / 452f)
        translate(left = (size.width - 342f * s) / 2) {
            scale(s, s, pivot = Offset.Zero) {
                STROKES.forEachIndexed { i, st ->
                    val p = ((t - st.at) / 0.8f).coerceIn(0f, 1f)
                    if (p <= 0f) return@forEachIndexed
                    val pm = PathMeasure().apply { setPath(paths[i], false) }
                    val part = Path().also { pm.getSegment(0f, pm.length * (1 - (1 - p).pow(3)), it, true) }
                    drawPath(part, if (st.honey) sty.honey else sty.ink, style = Stroke(if (st.honey) 2.2f else 2f, cap = StrokeCap.Round, join = StrokeJoin.Round))
                }
                val fade = ((t - 2.4f) / 0.6f).coerceIn(0f, 1f)
                for ((text, at, look) in labels) {
                    val (sz, strong, honey) = look
                    val colour = (if (honey) sty.honeyText else if (strong) sty.ink else sty.inkMuted).copy(alpha = fade)
                    // The grid is in dp-free units scaled by s, so the type is sized in grid units too.
                    val layout = measurer.measure(text, TextStyle(fontFamily = Hand, fontSize = (sz / density / fontScale).sp, color = colour))
                    val x = if (at.x == 104f) at.x - layout.size.width else at.x - layout.size.width / 2
                    drawText(layout, topLeft = Offset(x, at.y - layout.size.height * 0.72f))
                }
            }
        }
    }
}

/**
 * A screen's `?` help button, in its title bar beside the screen's other buttons and drawn like them: [soft] for the square
 * soft buttons (the Tabularium's menu, Settings), otherwise Material's outlined button (Nexus, Audire, Trash). It replays the
 * tour for [tab], or hides help buttons from now on. Hidden while a tour runs, after "Hide help buttons", and in screenshots.
 */
@Composable
fun HelpButton(tab: Int, name: String, soft: Boolean = false) {
    if (TourState.active || TourState.hideHelp || Shots.on) return
    val context = androidx.compose.ui.platform.LocalContext.current
    val sty = LocalSty.current
    var open by remember { mutableStateOf(false) }
    Box {
        val describe = Modifier.semantics { contentDescription = "Help for $name" }
        if (soft) Box(
            Modifier.size(StySize.touch).stySoft(StyShapes.Md).clickable { open = true }.then(describe),
            contentAlignment = Alignment.Center,
        ) { Text("?", color = sty.ink, style = MaterialTheme.typography.titleMedium) }
        else androidx.compose.material3.OutlinedButton({ open = true }, describe) {
            Text("?", color = sty.ink, style = MaterialTheme.typography.labelLarge)
        }
        androidx.compose.material3.DropdownMenu(open, { open = false }) {
            GettingStarted.load(context)
            val todo = GettingStarted.open
            if (todo.isNotEmpty()) {
                Text("Getting started", Modifier.padding(horizontal = StySize.space4, vertical = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                for (b in todo) androidx.compose.material3.DropdownMenuItem({ Text(b.title) }, { open = false; GettingStarted.go(b) })
                androidx.compose.material3.HorizontalDivider(color = sty.border)
            }
            androidx.compose.material3.DropdownMenuItem({ Text("Replay tour for $name") }, { open = false; TourState.startTab(tab) })
            androidx.compose.material3.DropdownMenuItem({ Text("Hide help buttons") }, { open = false; TourState.setHideHelp(context, true) })
        }
    }
}
