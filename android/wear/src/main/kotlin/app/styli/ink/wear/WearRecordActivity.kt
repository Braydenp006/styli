package app.styli.ink.wear

import android.Manifest
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.min
import kotlinx.coroutines.delay

/** Warm charcoal, cream ink and honey: the palette every Styli screen uses, on both watches. */
private val Background = Color(0xFF13110E)
private val Surface = Color(0xFF221E18)
private val Hairline = Color(0xFF3A342B)
private val Cream = Color(0xFFF5F1EA)
private val Muted = Color(0xFFA39B8F)
private val Honey = Color(0xFFE6A21E)
private val OnHoney = Color(0xFF1F1600)
private val Recording = Color(0xFFD64545)

/**
 * The whole watch app: one round screen with a record button.
 *
 * Pressing it records a meeting; [WearTransfer] hands the file to the phone, which is where notes are
 * made and read. A recording that cannot reach the phone stays on the watch and is retried next launch.
 */
class WearRecordActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        // Screenshot hook for the Play Store pictures: debug builds only, never a build the store ships.
        val shotState = if (
            (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE) != 0 &&
            intent.getBooleanExtra("styliShots", false)
        ) {
            intent.getStringExtra("styliWearState")
        } else {
            null
        }
        // Anything left from a previous meeting (the phone was away, or the watch was shut down).
        WearTransfer.flushPending(this)
        setContent {
            WatchTheme {
                RecordScreen(shotState)
            }
        }
    }
}

@Composable
private fun WatchTheme(content: @Composable () -> Unit) = MaterialTheme(
    colorScheme = darkColorScheme(
        primary = Honey,
        onPrimary = OnHoney,
        background = Background,
        onBackground = Cream,
        surface = Surface,
        onSurface = Cream,
        outline = Hairline
    ),
    content = content
)

@Composable
private fun RecordScreen(shotState: String?) {
    val context = LocalContext.current
    val recorder = remember { WearRecorder(context) }
    var permitted by remember {
        mutableStateOf(
            // A screenshot needs no microphone, so it never asks for one.
            shotState != null ||
                context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
        )
    }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        permitted = granted
    }
    LaunchedEffect(permitted) {
        if (!permitted) ask.launch(Manifest.permission.RECORD_AUDIO)
    }
    LaunchedEffect(shotState) {
        if (shotState != null) recorder.applyShotState(shotState)
    }

    // A meeting is longer than the screen timeout, so the screen stays on while recording.
    val view = LocalView.current
    LaunchedEffect(recorder.recording) { view.keepScreenOn = recorder.recording }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .styliBackdrop()
            .padding(horizontal = 10.dp, vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Eyebrow(recording = recorder.recording, paused = recorder.paused)
        Clock(recorder)
        Spacer(Modifier.height(4.dp))
        RecordButton(
            recording = recorder.recording,
            level = recorder.level,
            enabled = permitted,
            onClick = { if (recorder.recording) recorder.stop() else recorder.start() }
        )
        Spacer(Modifier.height(6.dp))
        if (recorder.recording) {
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                TactileButton(
                    hint = if (recorder.paused) "Resume recording" else "Pause recording",
                    onClick = { recorder.pause(!recorder.paused) }
                ) {
                    PausePlayIcon(paused = recorder.paused, color = Cream, modifier = Modifier.size(15.dp))
                }
                TactileButton(hint = "Discard this recording", onClick = { recorder.discard() }) {
                    TrashIcon(color = Muted, modifier = Modifier.size(15.dp))
                }
            }
            Spacer(Modifier.height(4.dp))
        }
        if (!permitted) {
            Text(
                text = "Microphone permission needed",
                color = Muted,
                fontSize = 10.sp,
                textAlign = TextAlign.Center
            )
        } else {
            Caption(paused = recorder.paused, shotState = shotState)
        }
    }
}

/** Warm charcoal with a honey glow at the top. Never stark black. */
private fun Modifier.styliBackdrop(): Modifier = drawBehind {
    drawRect(Background)
    val glowCenter = Offset(size.width / 2f, size.height * 0.05f)
    val glowRadius = size.maxDimension * 0.85f
    drawCircle(
        brush = Brush.radialGradient(
            colors = listOf(Honey.copy(alpha = 0.10f), Honey.copy(alpha = 0f)),
            center = glowCenter,
            radius = glowRadius
        ),
        radius = glowRadius,
        center = glowCenter
    )
}

@Composable
private fun Eyebrow(recording: Boolean, paused: Boolean) {
    val live = recording && !paused
    val breath by rememberInfiniteTransition(label = "eyebrow").animateFloat(
        initialValue = 1f,
        targetValue = 0.3f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 900, easing = LinearEasing),
            repeatMode = RepeatMode.Reverse
        ),
        label = "breath"
    )
    Row(
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp)
    ) {
        Box(
            Modifier
                .size(4.dp)
                .clip(CircleShape)
                .background(if (live) Recording else Muted)
                .alpha(if (live) breath else 0.8f)
        )
        Text(
            text = "AUDIRE",
            color = Muted,
            fontSize = 9.sp,
            fontWeight = FontWeight.SemiBold,
            letterSpacing = 2.sp
        )
    }
}

@Composable
private fun Clock(recorder: WearRecorder) {
    val wall = rememberWallClock()
    Text(
        text = if (recorder.recording) formatDuration(recorder.elapsedMs) else wall,
        fontFamily = FontFamily.Monospace,
        fontSize = 20.sp,
        fontWeight = FontWeight.Medium,
        letterSpacing = 0.5.sp,
        color = Cream
    )
}

@Composable
private fun RecordButton(recording: Boolean, level: Float, enabled: Boolean, onClick: () -> Unit) {
    val ring by animateFloatAsState(
        targetValue = if (recording) level.coerceIn(0f, 1f) else 0f,
        animationSpec = tween(durationMillis = 150),
        label = "level"
    )
    Box(modifier = Modifier.size(118.dp), contentAlignment = Alignment.Center) {
        Canvas(modifier = Modifier.fillMaxSize()) {
            val stroke = 4.dp.toPx()
            val radius = size.minDimension / 2f - stroke
            val topLeft = Offset(center.x - radius, center.y - radius)
            val side = Size(radius * 2f, radius * 2f)
            // Soft honey track, so the ring reads as a level meter even in a silent room.
            drawCircle(color = Honey.copy(alpha = 0.20f), radius = radius, style = Stroke(width = stroke))
            if (ring > 0.02f) {
                // The arc grows and brightens with the voice: a quiet room and a loud one look different.
                drawArc(
                    color = Honey.copy(alpha = 0.18f),
                    startAngle = -90f,
                    sweepAngle = 360f * ring,
                    useCenter = false,
                    topLeft = topLeft,
                    size = side,
                    style = Stroke(width = stroke + 8.dp.toPx())
                )
                drawArc(
                    color = Honey,
                    startAngle = -90f,
                    sweepAngle = 360f * ring,
                    useCenter = false,
                    topLeft = topLeft,
                    size = side,
                    style = Stroke(width = stroke, cap = StrokeCap.Round)
                )
            }
        }
        Box(
            modifier = Modifier
                .size(if (recording) 62.dp else 74.dp)
                .background(if (recording) Surface else Honey, CircleShape)
                .then(if (recording) Modifier.border(1.dp, Hairline, CircleShape) else Modifier)
                .clickable(
                    enabled = enabled,
                    onClickLabel = if (recording) "Stop recording" else "Start recording",
                    onClick = onClick
                ),
            contentAlignment = Alignment.Center
        ) {
            if (recording) {
                Box(
                    Modifier
                        .size(18.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(Honey)
                )
            } else {
                AudireWaveIcon(color = OnHoney, modifier = Modifier.size(32.dp))
            }
        }
    }
}

@Composable
private fun TactileButton(hint: String, onClick: () -> Unit, content: @Composable () -> Unit) {
    Box(
        modifier = Modifier
            .size(36.dp)
            .background(Surface, CircleShape)
            .border(1.dp, Hairline, CircleShape)
            .clickable(onClickLabel = hint, onClick = onClick),
        contentAlignment = Alignment.Center
    ) {
        content()
    }
}

/**
 * Seven rounded bars over a hand-drawn baseline, on a 24-unit grid: the ink-drawn sound wave Styli uses
 * wherever a recording is shown. watchOS draws the same mark from the same numbers.
 */
@Composable
private fun AudireWaveIcon(modifier: Modifier = Modifier, color: Color = OnHoney) {
    Canvas(modifier = modifier) {
        val unit = min(size.width, size.height) / 24f
        val originX = (size.width - 24f * unit) / 2f
        val originY = (size.height - 24f * unit) / 2f
        fun at(x: Float, y: Float) = Offset(originX + x * unit, originY + y * unit)

        val stroke = 1.55f * unit
        val bars = listOf(
            3f to 2.2f, 6f to 4.6f, 9f to 7.0f, 12f to 3.2f, 15f to 6.6f, 18f to 4.2f, 21f to 2.6f
        )
        bars.forEach { (x, half) ->
            drawLine(
                color = color,
                start = at(x, 9.5f - half),
                end = at(x, 9.5f + half),
                strokeWidth = stroke,
                cap = StrokeCap.Round
            )
        }

        // Three shallow arcs under the bars, hand-drawn rather than ruled.
        val baseline = Path()
        val start = at(2f, 19.6f)
        baseline.moveTo(start.x, start.y)
        var x = 2f
        while (x < 20f) {
            val up = at(x + 2f, 17.2f)
            val down = at(x + 4f, 22.0f)
            val end = at(x + 6f, 19.6f)
            baseline.cubicTo(up.x, up.y, down.x, down.y, end.x, end.y)
            x += 6f
        }
        drawPath(baseline, color = color, style = Stroke(width = stroke, cap = StrokeCap.Round))
    }
}

@Composable
private fun PausePlayIcon(paused: Boolean, color: Color, modifier: Modifier = Modifier) {
    Canvas(modifier = modifier) {
        if (paused) {
            val play = Path().apply {
                moveTo(size.width * 0.24f, size.height * 0.12f)
                lineTo(size.width * 0.90f, size.height * 0.5f)
                lineTo(size.width * 0.24f, size.height * 0.88f)
                close()
            }
            drawPath(play, color = color)
        } else {
            val bar = size.width * 0.22f
            val corner = CornerRadius(bar * 0.3f, bar * 0.3f)
            drawRoundRect(
                color = color,
                topLeft = Offset(size.width * 0.24f, size.height * 0.14f),
                size = Size(bar, size.height * 0.72f),
                cornerRadius = corner
            )
            drawRoundRect(
                color = color,
                topLeft = Offset(size.width * 0.54f, size.height * 0.14f),
                size = Size(bar, size.height * 0.72f),
                cornerRadius = corner
            )
        }
    }
}

@Composable
private fun TrashIcon(color: Color, modifier: Modifier = Modifier) {
    Canvas(modifier = modifier) {
        val width = size.width
        val height = size.height
        val stroke = 1.4.dp.toPx()
        val line = Stroke(width = stroke, cap = StrokeCap.Round, join = StrokeJoin.Round)
        // Lid and handle.
        drawLine(color, Offset(width * 0.10f, height * 0.30f), Offset(width * 0.90f, height * 0.30f), stroke, StrokeCap.Round)
        drawLine(color, Offset(width * 0.38f, height * 0.30f), Offset(width * 0.38f, height * 0.14f), stroke, StrokeCap.Round)
        drawLine(color, Offset(width * 0.38f, height * 0.14f), Offset(width * 0.62f, height * 0.14f), stroke, StrokeCap.Round)
        drawLine(color, Offset(width * 0.62f, height * 0.14f), Offset(width * 0.62f, height * 0.30f), stroke, StrokeCap.Round)
        // Tapered body.
        val body = Path().apply {
            moveTo(width * 0.22f, height * 0.38f)
            lineTo(width * 0.30f, height * 0.88f)
            lineTo(width * 0.70f, height * 0.88f)
            lineTo(width * 0.78f, height * 0.38f)
        }
        drawPath(body, color = color, style = line)
    }
}

@Composable
private fun Caption(paused: Boolean, shotState: String?) {
    val pending = WearTransfer.pendingCount
    val status = WearTransfer.lastStatus
    val text = when {
        shotState == "synced" -> "Saved · synced to atrium"
        pending == 1 -> "1 recording waiting for the phone"
        pending > 1 -> "$pending recordings waiting for the phone"
        else -> status
    }
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        if (paused) {
            Text(text = "Paused", color = Honey, fontSize = 10.sp, fontWeight = FontWeight.Medium)
        }
        if (text.isNotEmpty()) {
            Text(
                text = text,
                color = Muted,
                fontSize = 10.sp,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(horizontal = 16.dp)
            )
        }
    }
}

@Composable
private fun rememberWallClock(): String {
    val format = remember { SimpleDateFormat("HH:mm", Locale.getDefault()) }
    var time by remember { mutableStateOf(format.format(Date())) }
    LaunchedEffect(format) {
        while (true) {
            delay(1000)
            time = format.format(Date())
        }
    }
    return time
}

private fun formatDuration(ms: Long): String {
    val seconds = (ms / 1000L).toInt()
    return "%02d:%02d".format(Locale.US, seconds / 60, seconds % 60)
}
