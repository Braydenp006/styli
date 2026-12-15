package app.styli.ink

import android.content.Context
import android.provider.Settings
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay

/**
 * Interactive first-run tour state. All demo content is 100% ephemeral in-memory UI;
 * nothing in the tour ever touches the user's real vault or files on disk.
 */
object TourState {
    private const val PREFS = "styli_tour"
    private const val KEY_DONE = "done"

    var active by mutableStateOf(false)
    var step by mutableIntStateOf(0)

    fun isDone(context: Context): Boolean =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean(KEY_DONE, false)

    fun markDone(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean(KEY_DONE, true).apply()
    }

    fun start(fromIntro: Boolean = false) {
        step = if (fromIntro) 0 else 1
        active = true
    }

    fun maybeOffer(context: Context, isEmpty: Boolean) {
        if (!active && isEmpty && !isDone(context)) {
            step = 0
            active = true
        }
    }

    fun dismiss(context: Context) {
        markDone(context)
        active = false
    }
}

private enum class TourEmphasis { NONE, TRAIL, RING }

private data class TourStep(
    val id: String,
    val tab: Int,
    val title: String,
    val body: String,
    val emphasis: TourEmphasis,
    val curveBias: Float = 1f,
)

private val TOUR_STEPS = listOf(
    TourStep(
        id = "welcome",
        tab = 1,
        title = "Welcome to Styli",
        body = "Take a quick tour to see how your notes, map, recordings, and trash come together. Everything shown in the tour is sample data and never touches your vault.",
        emphasis = TourEmphasis.NONE,
    ),
    TourStep(
        id = "tabularium",
        tab = 0,
        title = "Tabularium",
        body = "Your library for handwritten notebooks, Markdown notes, and folders. Group related notes into folders, filter by type, or search by name.",
        emphasis = TourEmphasis.TRAIL,
        curveBias = 1f,
    ),
    TourStep(
        id = "nexus-grow",
        tab = 1,
        title = "Nexus",
        body = "As you write and link notes, Nexus builds a live map of how your ideas connect. Filter by topic to focus on one area at a time.",
        emphasis = TourEmphasis.TRAIL,
        curveBias = -1f,
    ),
    TourStep(
        id = "nexus-path",
        tab = 1,
        title = "Paths in Nexus",
        body = "Trace a path through linked notes to turn a loose cluster into a sequence, with sticky notes and to-dos pinned right onto each stop.",
        emphasis = TourEmphasis.RING,
    ),
    TourStep(
        id = "audire",
        tab = 2,
        title = "Audire",
        body = "Record meetings or voice memos and get clean transcripts with speaker labels and summaries, ready to turn into notes.",
        emphasis = TourEmphasis.TRAIL,
        curveBias = 0.85f,
    ),
    TourStep(
        id = "trash",
        tab = 3,
        title = "Trash",
        body = "Deleted notes always go to Trash first so nothing is lost by accident. Restore anything before it expires, or clear it when you are sure.",
        emphasis = TourEmphasis.RING,
    ),
    TourStep(
        id = "ai-mesh",
        tab = 4,
        title = "Beyond one device: your Styli mesh",
        body = "That's the core app — and Styli works great on its own, with optional on-device AI for handwriting, audio, and note linking. Link your Phone, Tablet, and Laptop through an Atrium to unlock private syncing, offloading heavier AI jobs to a stronger machine, and automatic backups without any third-party cloud.",
        emphasis = TourEmphasis.TRAIL,
        curveBias = -0.9f,
    ),
    TourStep(
        id = "first-link",
        tab = 4,
        title = "Link your first device",
        body = "Pick one device to act as your Atrium (a desktop, server, or always-on tablet), then pair your other devices with a short code over Wi-Fi, LAN, or VPN. Want to link your first device now? You can replay this tour anytime from Settings -> About.",
        emphasis = TourEmphasis.RING,
    ),
)

private fun isReducedMotion(context: Context): Boolean = runCatching {
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
}.getOrDefault(false)

@Composable
fun TourOverlay(onSelectTab: (Int) -> Unit, onStartPairing: () -> Unit = {}) {
    val context = LocalContext.current
    val sty = LocalSty.current
    val reduced = remember(context) { isReducedMotion(context) }

    AnimatedVisibility(
        visible = TourState.active,
        enter = fadeIn(tween(if (reduced) 0 else 180)),
        exit = fadeOut(tween(if (reduced) 0 else 150)),
    ) {
        val stepIndex = TourState.step.coerceIn(0, TOUR_STEPS.lastIndex)
        val current = TOUR_STEPS[stepIndex]

        LaunchedEffect(stepIndex) {
            onSelectTab(current.tab)
        }

        // Progressive dash-by-dash trail progress for TRAIL steps
        val trailProgress = remember(stepIndex) { Animatable(if (reduced) 1f else 0f) }
        LaunchedEffect(stepIndex, current.emphasis) {
            if (current.emphasis == TourEmphasis.TRAIL) {
                if (reduced) trailProgress.snapTo(1f)
                else {
                    trailProgress.snapTo(0f)
                    delay(120)
                    trailProgress.animateTo(1f, tween(760, easing = FastOutSlowInEasing))
                }
            }
        }

        Box(
            Modifier
                .fillMaxSize()
                .background(sty.bg.copy(alpha = 0.78f))
                .clickable(
                    interactionSource = remember { MutableInteractionSource() },
                    indication = null,
                    onClick = {},
                )
                .statusBarsPadding()
                .navigationBarsPadding()
                .padding(horizontal = StySize.space4, vertical = StySize.space4),
        ) {
            Column(
                Modifier.fillMaxSize(),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.SpaceBetween,
            ) {
                // Top / Center: Ephemeral preview stage
                Box(
                    Modifier
                        .weight(1f)
                        .fillMaxWidth()
                        .widthIn(max = 560.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    val ringModifier = if (current.emphasis == TourEmphasis.RING) {
                        Modifier
                            .background(sty.honeyTint.copy(alpha = 0.35f), StyShapes.Lg)
                            .padding(4.dp)
                            .border(2.5.dp, sty.honey, StyShapes.Lg)
                    } else {
                        Modifier.border(1.dp, sty.border, StyShapes.Lg)
                    }

                    when (current.id) {
                        "welcome" -> TourEmptyNexusPreview(Modifier.fillMaxWidth().then(ringModifier))
                        "tabularium" -> TourTabulariumPreview(Modifier.fillMaxWidth().then(ringModifier))
                        "nexus-grow" -> TourNexusPreview(showPath = false, reduced = reduced, modifier = Modifier.fillMaxWidth().then(ringModifier))
                        "nexus-path" -> TourNexusPreview(showPath = true, reduced = reduced, modifier = Modifier.fillMaxWidth().then(ringModifier))
                        "audire" -> TourAudirePreview(Modifier.fillMaxWidth().then(ringModifier))
                        "trash" -> TourTrashPreview(Modifier.fillMaxWidth().then(ringModifier))
                        "ai-mesh" -> TourMeshPreview(reduced = reduced, modifier = Modifier.fillMaxWidth().then(ringModifier))
                        "first-link" -> TourFirstLinkPreview(Modifier.fillMaxWidth().then(ringModifier))
                        else -> Spacer(Modifier.height(1.dp))
                    }
                }

                // Curved honey dotted trail connecting the tour card to the highlighted preview
                if (current.emphasis == TourEmphasis.TRAIL) {
                    CurvedHoneyTrail(
                        progress = trailProgress.value,
                        bias = current.curveBias,
                        color = sty.honey,
                        modifier = Modifier
                            .fillMaxWidth()
                            .widthIn(max = 560.dp)
                            .height(64.dp),
                    )
                } else {
                    Spacer(Modifier.height(StySize.space3))
                }

                // Floating tour card
                Column(
                    Modifier
                        .fillMaxWidth()
                        .widthIn(max = 520.dp)
                        .clip(StyShapes.Lg)
                        .background(sty.surface)
                        .border(1.dp, sty.border, StyShapes.Lg)
                        .padding(StySize.space5),
                    verticalArrangement = Arrangement.spacedBy(StySize.space3),
                ) {
                    Row(
                        Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween,
                    ) {
                        Text(
                            current.title,
                            color = sty.ink,
                            fontFamily = DisplayFont,
                            style = MaterialTheme.typography.headlineSmall,
                        )
                        // Step dots
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            TOUR_STEPS.indices.forEach { idx ->
                                Box(
                                    Modifier
                                        .size(if (idx == stepIndex) 8.dp else 6.dp)
                                        .clip(CircleShape)
                                        .background(if (idx == stepIndex) sty.honey else sty.border),
                                )
                            }
                        }
                    }

                    Text(
                        current.body,
                        color = sty.inkMuted,
                        style = MaterialTheme.typography.bodyMedium,
                    )

                    Row(
                        Modifier.fillMaxWidth().padding(top = StySize.space1),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        if (stepIndex == 0) {
                            TextButton({ TourState.dismiss(context) }) { Text("Skip") }
                            Button({ TourState.step = 1 }) { Text("Take a tour") }
                        } else if (current.id == "first-link") {
                            Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                                OutlinedButton({ TourState.step = stepIndex - 1 }) { Text("Back") }
                                TextButton({ TourState.dismiss(context); onSelectTab(0) }) { Text("Do it later") }
                            }
                            Button({ TourState.dismiss(context); onStartPairing() }) { Text("Pair my first device") }
                        } else {
                            Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                                TextButton({ TourState.dismiss(context) }) { Text("Skip") }
                                if (stepIndex > 1) {
                                    OutlinedButton({ TourState.step = stepIndex - 1 }) { Text("Back") }
                                }
                            }
                            Button({ TourState.step = stepIndex + 1 }) { Text("Next") }
                        }
                    }
                }
            }
        }
    }
}

/**
 * Draws a natural cubic Bézier S-curve honey dotted trail from the card (bottom) up to
 * the highlighted preview (top), animated dash-by-dash via PathMeasure.
 */
@Composable
private fun CurvedHoneyTrail(
    progress: Float,
    bias: Float,
    color: Color,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier) {
        val p = progress.coerceIn(0f, 1f)
        if (p <= 0.01f) return@Canvas

        val w = size.width
        val h = size.height
        val start = Offset(w * (0.5f - 0.14f * bias), h - 4.dp.toPx())
        val end = Offset(w * (0.5f + 0.12f * bias), 6.dp.toPx())
        val c1 = Offset(w * (0.5f - 0.34f * bias), h * 0.62f)
        val c2 = Offset(w * (0.5f + 0.32f * bias), h * 0.36f)

        val full = Path().apply {
            moveTo(start.x, start.y)
            cubicTo(c1.x, c1.y, c2.x, c2.y, end.x, end.y)
        }
        val measure = PathMeasure().apply { setPath(full, false) }
        val seg = Path()
        measure.getSegment(0f, measure.length * p, seg, true)

        drawPath(
            path = seg,
            color = color,
            style = Stroke(
                width = 3.dp.toPx(),
                cap = StrokeCap.Round,
                pathEffect = PathEffect.dashPathEffect(floatArrayOf(12f, 14f), 0f),
            ),
        )

        val tip = measure.getPosition(measure.length * p)
        if (tip != Offset.Unspecified) {
            drawCircle(color.copy(alpha = 0.24f), radius = 8.dp.toPx(), center = tip)
            drawCircle(color, radius = 4.dp.toPx(), center = tip)
        }
    }
}

@Composable
private fun TourEmptyNexusPreview(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space5),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Text("Nexus", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        Text(
            "Your map starts quiet and fills in as you write and link notes.",
            color = sty.inkMuted,
            style = MaterialTheme.typography.bodySmall,
        )
        Box(
            Modifier
                .padding(top = StySize.space2)
                .size(18.dp)
                .clip(CircleShape)
                .background(sty.honeyTint)
                .border(2.dp, sty.honey, CircleShape),
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TourTabulariumPreview(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4)
            .verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        Text("Sample library", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalArrangement = Arrangement.spacedBy(StySize.space2),
        ) {
            listOf("Work", "Reading", "Ideas").forEach { folder ->
                Row(
                    Modifier
                        .clip(StyShapes.Md)
                        .background(sty.bg)
                        .border(1.dp, sty.border, StyShapes.Md)
                        .padding(horizontal = StySize.space3, vertical = StySize.space2),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                ) {
                    Box(Modifier.size(8.dp).clip(CircleShape).background(sty.honey))
                    Text(folder, color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
        Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            TourSampleRow("Weekly plan.md", "Markdown · Work")
            TourSampleRow("Project sketch.ink", "Handwritten · Ideas")
        }
    }
}

private data class DemoNode(val label: String, val x: Float, val y: Float, val topic: String)

private val DEMO_NODES = listOf(
    DemoNode("Weekly plan", 0.22f, 0.26f, "Work"),
    DemoNode("Project sketch", 0.54f, 0.22f, "Design"),
    DemoNode("Reading notes", 0.80f, 0.34f, "Reading"),
    DemoNode("Team standup", 0.28f, 0.68f, "Work"),
    DemoNode("Design review", 0.64f, 0.66f, "Design"),
    DemoNode("Ideas", 0.84f, 0.74f, "Design"),
)

private val DEMO_EDGES = listOf(0 to 1, 1 to 2, 0 to 3, 1 to 4, 3 to 4, 4 to 5)
private val DEMO_PATH = listOf(0, 1, 4)

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TourNexusPreview(showPath: Boolean, reduced: Boolean, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    var visibleCount by remember(showPath) { mutableIntStateOf(if (showPath || reduced) DEMO_NODES.size else 0) }
    val pathAnim = remember(showPath) { Animatable(if (reduced) 1f else 0f) }

    LaunchedEffect(showPath) {
        if (!showPath && !reduced) {
            visibleCount = 0
            for (i in 1..DEMO_NODES.size) {
                delay(320)
                visibleCount = i
            }
        } else if (showPath) {
            visibleCount = DEMO_NODES.size
            if (reduced) pathAnim.snapTo(1f)
            else {
                pathAnim.snapTo(0f)
                delay(140)
                pathAnim.animateTo(1f, tween(900, easing = FastOutSlowInEasing))
            }
        }
    }

    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            listOf("All topics", "Work", "Design", "Reading").forEachIndexed { idx, topic ->
                val active = (showPath && topic == "Design") || (!showPath && idx == 0)
                Box(
                    Modifier
                        .clip(StyShapes.Crumb)
                        .background(if (active) sty.honeyTint else sty.bg)
                        .padding(horizontal = StySize.space3, vertical = 4.dp),
                ) {
                    Text(
                        topic,
                        color = if (active) sty.honeyText else sty.inkMuted,
                        style = MaterialTheme.typography.labelMedium,
                    )
                }
            }
        }

        Box(
            Modifier
                .fillMaxWidth()
                .height(175.dp)
                .clip(StyShapes.Md)
                .background(sty.bg),
        ) {
            Canvas(Modifier.fillMaxSize()) {
                val w = size.width
                val h = size.height

                // Edges between visible nodes
                DEMO_EDGES.forEach { (a, b) ->
                    if (a < visibleCount && b < visibleCount) {
                        val pa = Offset(DEMO_NODES[a].x * w, DEMO_NODES[a].y * h)
                        val pb = Offset(DEMO_NODES[b].x * w, DEMO_NODES[b].y * h)
                        drawLine(sty.border, pa, pb, strokeWidth = 2.dp.toPx())
                    }
                }

                // Animated honey Path across DEMO_PATH stops
                if (showPath && pathAnim.value > 0.01f) {
                    val route = Path().apply {
                        val p0 = DEMO_NODES[DEMO_PATH[0]]
                        val p1 = DEMO_NODES[DEMO_PATH[1]]
                        val p2 = DEMO_NODES[DEMO_PATH[2]]
                        moveTo(p0.x * w, p0.y * h)
                        quadraticTo(
                            ((p0.x + p1.x) / 2f) * w,
                            (minOf(p0.y, p1.y) - 0.12f) * h,
                            p1.x * w,
                            p1.y * h,
                        )
                        quadraticTo(
                            ((p1.x + p2.x) / 2f + 0.08f) * w,
                            ((p1.y + p2.y) / 2f) * h,
                            p2.x * w,
                            p2.y * h,
                        )
                    }
                    val pm = PathMeasure().apply { setPath(route, false) }
                    val partial = Path()
                    pm.getSegment(0f, pm.length * pathAnim.value, partial, true)
                    drawPath(
                        partial,
                        color = sty.honey,
                        style = Stroke(
                            width = 3.dp.toPx(),
                            cap = StrokeCap.Round,
                            pathEffect = PathEffect.dashPathEffect(floatArrayOf(10f, 10f), 0f),
                        ),
                    )
                }

                // Nodes popping in one by one
                DEMO_NODES.take(visibleCount).forEachIndexed { idx, node ->
                    val center = Offset(node.x * w, node.y * h)
                    val onPath = showPath && idx in DEMO_PATH
                    if (onPath) {
                        drawCircle(sty.honeyTint, radius = 14.dp.toPx(), center = center)
                    }
                    drawCircle(
                        color = if (onPath) sty.honey else sty.honeyText.copy(alpha = 0.78f),
                        radius = if (onPath) 8.dp.toPx() else 6.5.dp.toPx(),
                        center = center,
                    )
                }
            }

            // Labels for the last revealed nodes
            Row(
                Modifier
                    .align(Alignment.BottomStart)
                    .padding(StySize.space2),
                horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            ) {
                Text(
                    if (showPath) "Path: Weekly plan -> Project sketch -> Design review"
                    else "$visibleCount of ${DEMO_NODES.size} notes linked",
                    color = sty.inkMuted,
                    style = MaterialTheme.typography.labelSmall,
                )
            }
        }

        if (showPath) {
            Column(
                Modifier
                    .fillMaxWidth()
                    .clip(StyShapes.Md)
                    .background(sty.honeyTint.copy(alpha = 0.45f))
                    .padding(StySize.space3),
                verticalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                Text("Stop 2 · Project sketch", color = sty.honeyText, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
                Text("Note: Check the curved trail timing", color = sty.ink, style = MaterialTheme.typography.bodySmall)
                Text("[ ] Sketch the mobile layout", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
            }
        }
    }
}

@Composable
private fun TourAudirePreview(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Text("Sample recordings", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        TourSampleRow("Team standup · 12 min", "Speakers: You, Dana · Summary ready")
        TourSampleRow("Design review · 28 min", "Speakers: You, Sam · Transcript saved")
    }
}

@Composable
private fun TourTrashPreview(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Text("Sample trash", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        TourSampleRow("Old draft.md", "28 days left · Tap to restore")
        TourSampleRow("Scratch pad.ink", "14 days left · Tap to restore")
    }
}

@Composable
private fun TourMeshPreview(reduced: Boolean, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val pulse by if (reduced) {
        remember { mutableStateOf(0.45f) }
    } else {
        rememberInfiniteTransition(label = "mesh pulse").animateFloat(
            initialValue = 0f,
            targetValue = 1f,
            animationSpec = infiniteRepeatable(tween(2800, easing = LinearEasing), RepeatMode.Restart),
            label = "mesh t",
        )
    }

    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            Text("Your Styli mesh", color = sty.honeyText, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
            Text("Great standalone · even better linked", color = sty.inkMuted, style = MaterialTheme.typography.labelSmall)
        }

        Box(
            Modifier
                .fillMaxWidth()
                .height(195.dp)
                .clip(StyShapes.Md)
                .background(sty.bg),
        ) {
            Canvas(Modifier.fillMaxSize()) {
                val cx = size.width * 0.5f
                val cy = size.height * 0.5f
                val rx = minOf(size.width * 0.34f, 150.dp.toPx())
                val ry = minOf(size.height * 0.36f, 72.dp.toPx())

                // Concentric Roman compass rings & cardinal ticks
                drawOval(
                    color = sty.border.copy(alpha = 0.7f),
                    topLeft = Offset(cx - rx * 1.12f, cy - ry * 1.12f),
                    size = androidx.compose.ui.geometry.Size(rx * 2.24f, ry * 2.24f),
                    style = Stroke(width = 1.dp.toPx()),
                )
                drawOval(
                    color = sty.border.copy(alpha = 0.65f),
                    topLeft = Offset(cx - rx * 0.62f, cy - ry * 0.62f),
                    size = androidx.compose.ui.geometry.Size(rx * 1.24f, ry * 1.24f),
                    style = Stroke(width = 1.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(6f, 8f), 0f)),
                )

                val angles = listOf(-Math.PI * 0.78, -Math.PI * 0.22, Math.PI * 0.5)
                val colors = listOf(sty.honey, Color(0xFF4F7FC4), Color(0xFF5E9E73))
                val pts = angles.map { a ->
                    Offset(cx + (kotlin.math.cos(a) * rx).toFloat(), cy + (kotlin.math.sin(a) * ry).toFloat())
                }

                fun quadPt(a: Offset, c: Offset, b: Offset, t: Float): Offset {
                    val u = 1f - t
                    return Offset(
                        u * u * a.x + 2f * u * t * c.x + t * t * b.x,
                        u * u * a.y + 2f * u * t * c.y + t * t * b.y,
                    )
                }

                // Peer-to-peer curved Roman arcs around the ring
                listOf(0 to 1, 1 to 2, 2 to 0).forEachIndexed { idx, (i, j) ->
                    val a = pts[i]
                    val b = pts[j]
                    val ctrl = Offset(cx + ((a.x + b.x) / 2f - cx) * 1.38f, cy + ((a.y + b.y) / 2f - cy) * 1.38f)
                    val arc = Path().apply { moveTo(a.x, a.y); quadraticTo(ctrl.x, ctrl.y, b.x, b.y) }
                    drawPath(
                        arc,
                        color = sty.inkMuted.copy(alpha = 0.28f),
                        style = Stroke(width = 1.4.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(8f, 10f), 0f)),
                    )
                    val t = (pulse + idx * 0.33f) % 1f
                    drawCircle(sty.honey.copy(alpha = 0.75f), radius = 3.dp.toPx(), center = quadPt(a, ctrl, b, t))
                }

                // Curved honey spokes connecting each device to the central Atrium hub
                pts.forEachIndexed { idx, p ->
                    val dx = p.x - cx
                    val dy = p.y - cy
                    val ctrl = Offset((cx + p.x) / 2f - dy * 0.14f, (cy + p.y) / 2f + dx * 0.14f)
                    val spoke = Path().apply { moveTo(cx, cy); quadraticTo(ctrl.x, ctrl.y, p.x, p.y) }
                    drawPath(spoke, color = sty.honey.copy(alpha = 0.48f), style = Stroke(width = 2.dp.toPx()))

                    val phase = (pulse + idx * 0.34f) % 1f
                    val t = if (phase < 0.5f) phase * 2f else (1f - phase) * 2f
                    val dot = quadPt(Offset(cx, cy), ctrl, p, t)
                    drawCircle(sty.honey.copy(alpha = 0.25f), radius = 7.dp.toPx(), center = dot)
                    drawCircle(sty.honey, radius = 3.5.dp.toPx(), center = dot)
                }

                // Central Roman Atrium medallion
                drawCircle(sty.surface, radius = 28.dp.toPx(), center = Offset(cx, cy))
                drawCircle(sty.honey, radius = 28.dp.toPx(), center = Offset(cx, cy), style = Stroke(width = 2.2.dp.toPx()))
                drawCircle(sty.honey.copy(alpha = 0.35f), radius = 33.dp.toPx(), center = Offset(cx, cy), style = Stroke(width = 1.dp.toPx()))

                // Orbiting device medallions
                pts.forEachIndexed { idx, p ->
                    drawCircle(sty.surface, radius = 13.dp.toPx(), center = p)
                    drawCircle(colors[idx], radius = 13.dp.toPx(), center = p, style = Stroke(width = 2.dp.toPx()))
                    drawCircle(colors[idx], radius = 4.5.dp.toPx(), center = p)
                }
            }

            // Crisp Roman labels positioned around the medallions
            Text("ATRIUM", Modifier.align(Alignment.Center), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.SemiBold)
            Text("Tablet · Ink", Modifier.align(Alignment.TopStart).padding(StySize.space2), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.labelSmall)
            Text("Laptop · Heavy AI", Modifier.align(Alignment.TopEnd).padding(StySize.space2), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.labelSmall)
            Text("Phone · Voice & local AI", Modifier.align(Alignment.BottomCenter).padding(bottom = 4.dp), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.labelSmall)
        }

        Text(
            "No third-party cloud: your devices sync, offload heavier AI, and back up directly over Wi-Fi, LAN, or VPN.",
            color = sty.inkMuted,
            style = MaterialTheme.typography.labelSmall,
        )
    }
}

@Composable
private fun TourFirstLinkPreview(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(
        modifier
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Text("How to set up your mesh", color = sty.honeyText, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
        TourRomanStep("I", "Choose your Atrium", "Open Settings on your desktop, server, or always-on tablet to host your home vault.")
        TourRomanStep("II", "Pair your devices", "Tap Pair a device, enter the short code, and confirm the matching emoji.")
        TourRomanStep("III", "Sync, offload AI & back up", "Notes flow between Phone, Tablet, and Laptop automatically — on your own network.")
    }
}

@Composable
private fun TourRomanStep(num: String, title: String, desc: String) {
    val sty = LocalSty.current
    Row(
        Modifier
            .fillMaxWidth()
            .clip(StyShapes.Md)
            .background(sty.bg)
            .padding(horizontal = StySize.space3, vertical = StySize.space2),
        horizontalArrangement = Arrangement.spacedBy(StySize.space3),
        verticalAlignment = Alignment.Top,
    ) {
        Box(
            Modifier.size(26.dp).clip(CircleShape).background(sty.honeyTint),
            contentAlignment = Alignment.Center,
        ) {
            Text(num, color = sty.honeyText, fontFamily = DisplayFont, style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold)
        }
        Column(Modifier.weight(1f)) {
            Text(title, color = sty.ink, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Text(desc, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
private fun TourSampleRow(title: String, subtitle: String) {
    val sty = LocalSty.current
    Column(
        Modifier
            .fillMaxWidth()
            .clip(StyShapes.Md)
            .background(sty.bg)
            .border(1.dp, sty.border, StyShapes.Md)
            .padding(horizontal = StySize.space3, vertical = StySize.space2),
    ) {
        Text(title, color = sty.ink, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
        Text(subtitle, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    }
}
