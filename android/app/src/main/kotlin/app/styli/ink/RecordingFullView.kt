package app.styli.ink

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.clipRect
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.util.lerp
import kotlinx.coroutines.launch
import kotlin.math.roundToInt

/**
 * The recording bar grown to the whole screen (a tap on the bar; RecordingFullView.swift on the iPhone): the live transcript
 * so far, a microphone that fills with the sound level, and Discard, Pause and Stop. It grows out of the bar's own shape
 * ([bar], where the bar's glass is on the screen) and shrinks back into it, on a spring that can be caught at any point; a
 * drag down from the top half shrinks it under the finger, and letting go finishes the fold or springs it back.
 */
@Composable
fun RecordingFullView(bar: Rect) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val density = LocalDensity.current
    val scope = rememberCoroutineScope()
    val grown = remember { Animatable(0f) } // 0: the bar, 1: the whole screen
    var discarding by remember { mutableStateOf(false) }
    // A slow, soft grow that eases past the whole screen and settles back a touch (the Liquid Glass give). The spring
    // is allowed to overshoot: clamping t at 1 landed the glass at full speed, a hard stop that read as a snap.
    val morph = spring<Float>(dampingRatio = 0.75f, stiffness = 120f)
    // Back into the bar with no give: overshooting past the bar's size and back was the flicker at the end (2026-12-15).
    val fold = spring<Float>(dampingRatio = 1f, stiffness = Spring.StiffnessMediumLow)
    var pull by remember { mutableStateOf<Float?>(null) } // while a finger pulls it: how grown, set straight from the drag
    LaunchedEffect(AudireLive.expanded) {
        pull?.let { grown.snapTo(it); pull = null } // carries on from where the finger let go
        grown.animateTo(if (AudireLive.expanded) 1f else 0f, if (AudireLive.expanded) morph else fold)
    }
    if (AudireLive.note == null || (!AudireLive.expanded && grown.value == 0f && !grown.isRunning && pull == null)) return
    androidx.activity.compose.BackHandler(AudireLive.expanded) { AudireLive.expanded = false }

    BoxWithConstraints(
        Modifier.fillMaxSize()
            // On this still layer, not the moving view: measured on the view, the finger would seem to move less as it shrinks.
            .pointerInput(Unit) {
                var pulling = false
                detectVerticalDragGestures(
                    onDragStart = { at -> pulling = AudireLive.expanded && at.y < size.height * 0.45f },
                    // Set straight from each move, not through a coroutine per event, which arrived late and out of step (the stutter).
                    onVerticalDrag = { change, dy ->
                        if (pulling) { change.consume(); pull = ((pull ?: grown.value) - dy / size.height * 1.4f).coerceIn(0f, 1f) }
                    },
                    onDragEnd = {
                        val at = pull
                        if (pulling && at != null) {
                            if (at < 0.82f) AudireLive.expanded = false
                            else scope.launch { grown.snapTo(at); pull = null; grown.animateTo(1f, morph) }
                        }
                        pulling = false
                    },
                    onDragCancel = { val at = pull; if (pulling && at != null) scope.launch { grown.snapTo(at); pull = null; grown.animateTo(1f, morph) }; pulling = false },
                )
            },
    ) {
        val w = constraints.maxWidth.toFloat()
        val h = constraints.maxHeight.toFloat()
        // t is not clamped: while the spring settles it may pass 1 a touch, and the glass breathes past the screen
        // edges and comes back. Only the parts that need a fraction (the corner radius) clamp it themselves.
        val t = pull ?: grown.value
        val start = if (bar.isEmpty) Rect(0f, h - 200f, w, h) else bar
        val left = lerp(start.left, 0f, t); val top = lerp(start.top, 0f, t)
        val right = lerp(start.right, w, t); val bottom = lerp(start.bottom, h, t)
        val shape = RoundedCornerShape(lerp(22f, 36f, t.coerceIn(0f, 1f)).dp)
        Box(
            Modifier.offset { IntOffset(left.roundToInt(), top.roundToInt()) }
                .size(with(density) { (right - left).toDp() }, with(density) { (bottom - top).toDp() })
                .styGlass(shape, tinted = true).background(sty.bg.copy(alpha = 0.45f)),
            contentAlignment = Alignment.TopStart,
        ) {
            // Laid out at full size and cut by the growing shape, so nothing reflows; it shows over the second half of the grow.
            Column(
                Modifier.requiredSize(with(density) { w.toDp() }, with(density) { h.toDp() })
                    .graphicsLayer { alpha = ((t - 0.5f) * 2f).coerceIn(0f, 1f) }
                    .statusBarsPadding().navigationBarsPadding().padding(horizontal = StySize.space5, vertical = StySize.space3)
                    .semantics { contentDescription = "Recording, full screen" },
                verticalArrangement = Arrangement.spacedBy(StySize.space4),
            ) {
                Box(Modifier.align(Alignment.CenterHorizontally).size(width = 40.dp, height = 5.dp).clip(CircleShape).background(sty.borderStrong))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                    Box(Modifier.size(12.dp).clip(CircleShape).background(if (AudireLive.paused) sty.inkMuted else Color(0xFFD64545)))
                    Text(if (AudireLive.paused) "Paused" else "Recording", color = sty.ink, fontWeight = FontWeight.SemiBold)
                    Text(Audire.clock(AudireLive.elapsedMs), color = sty.inkMuted)
                    Spacer(Modifier.weight(1f))
                    Box(Modifier.size(StySize.touch).stySoft(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button) { AudireLive.expanded = false }.semantics { contentDescription = "Back to the recording bar" }, contentAlignment = Alignment.Center) { SvgIcon("M6 9l6 6 6-6", sty.ink) } // the themed squircle (Dec 19)
                }
                LevelMic(if (AudireLive.paused) 0f else AudireLive.level.coerceIn(0f, 1f), Modifier.align(Alignment.CenterHorizontally))
                Text("Live. The final transcript is made when you stop.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                val scroll = rememberScrollState()
                LaunchedEffect(AudireLive.liveText) { scroll.animateScrollTo(scroll.maxValue) } // the newest words in view as they come
                Text(
                    AudireLive.liveText.ifEmpty { "Listening…" }, color = if (AudireLive.liveText.isEmpty()) sty.inkMuted else sty.ink,
                    modifier = Modifier.weight(1f).fillMaxWidth().verticalScroll(scroll).semantics { contentDescription = "Heard so far: ${AudireLive.liveText}" },
                )
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                    Button({ discarding = true }, colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = Color.White)) { Text("Discard") }
                    Spacer(Modifier.weight(1f))
                    OutlinedButton({
                        if (AudireLive.note == null) return@OutlinedButton
                        val stamp = Audire.clock(AudireLive.elapsedMs)
                        Thread {
                            AudireLive.making?.join() // a moment, while the note is still being made
                            val noteId = AudireLive.note?.ifEmpty { null } ?: return@Thread
                            runCatching { CoreCards(noteId).put(NoteCard("", NoteCards.STICKY, "Marked moment: $stamp"), -1) }
                        }.start()
                        android.widget.Toast.makeText(context, "Marked $stamp", android.widget.Toast.LENGTH_SHORT).show()
                    }) { Text("Mark") }
                    OutlinedButton({ AudireService.pause(context, !AudireLive.paused) }) { SteadyText(if (AudireLive.paused) "Resume" else "Pause", listOf("Resume", "Pause")) }
                    Button({ AudireService.stop(context) }) { Text("Stop") }
                }
            }
        }
    }

    if (discarding) AlertDialog(
        onDismissRequest = { discarding = false },
        title = { Text("Discard this recording?") },
        text = { Text(if (AudireLive.madeNote) "The sound is deleted. Its note goes to the trash on this device and, when it syncs, everywhere. You can bring the note back from the trash, but not the sound."
            else "The sound is deleted and can't be brought back. The note stays as it is.") },
        confirmButton = {
            Button({ discarding = false; AudireService.discard(context) }, colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = Color.White)) { Text("Discard") }
        },
        dismissButton = { TextButton({ discarding = false }) { Text("Keep recording") } },
    )
}

/** Sound waves that fill with honey from left to right as the sound gets louder. */
@Composable
private fun LevelMic(level: Float, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val shown by androidx.compose.animation.core.animateFloatAsState(level, spring(stiffness = Spring.StiffnessMedium), label = "mic level")
    Box(modifier.size(150.dp).clearAndSetSemantics {}) {
        StyIcon(Ic.MIC, sty.border, 150.dp)
        Box(Modifier.size(150.dp).drawWithContent { clipRect(right = size.width * shown) { this@drawWithContent.drawContent() } }) {
            StyIcon(Ic.MIC, sty.honey, 150.dp)
        }
    }
}
