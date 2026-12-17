package app.styli.ink.wear

import android.Manifest
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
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
import kotlinx.coroutines.delay

/** Honey, the accent every Styli screen uses for the one action that matters. */
private val Honey = Color(0xFFF2A20F)
private val Ink = Color(0xFF0C0B0A)
private val Panel = Color(0xFF181613)
private val Muted = Color(0xFFB8B2A8)
private val Stop = Color(0xFFC6453A)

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
        onPrimary = Ink,
        background = Ink,
        onBackground = Color(0xFFF6F1E8),
        surface = Panel,
        onSurface = Color(0xFFF6F1E8),
        outline = Muted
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
            .background(MaterialTheme.colorScheme.background)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Clock(recorder)
        Spacer(Modifier.height(8.dp))
        RecordButton(
            recording = recorder.recording,
            level = recorder.level,
            enabled = permitted,
            onClick = { if (recorder.recording) recorder.stop() else recorder.start() }
        )
        Spacer(Modifier.height(8.dp))
        if (recorder.recording) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                OutlinedButton(
                    onClick = { recorder.pause(!recorder.paused) },
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp)
                ) {
                    Text(if (recorder.paused) "Resume" else "Pause", fontSize = 11.sp)
                }
                OutlinedButton(
                    onClick = { recorder.discard() },
                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 2.dp)
                ) {
                    Text("Discard", fontSize = 11.sp)
                }
            }
            Spacer(Modifier.height(6.dp))
        }
        if (!permitted) {
            Text(
                text = "Microphone permission needed",
                color = Muted,
                fontSize = 10.sp,
                textAlign = TextAlign.Center
            )
        } else {
            Caption(shotState)
        }
    }
}

@Composable
private fun Clock(recorder: WearRecorder) {
    val wall = rememberWallClock()
    Text(
        text = if (recorder.recording) formatDuration(recorder.elapsedMs) else wall,
        fontFamily = FontFamily.Monospace,
        fontSize = 18.sp,
        fontWeight = FontWeight.Medium,
        color = if (recorder.recording) Honey else MaterialTheme.colorScheme.onBackground
    )
    Text(
        text = when {
            recorder.paused -> "Paused"
            recorder.recording -> "Recording"
            else -> "Ready"
        },
        fontSize = 10.sp,
        color = if (recorder.recording && !recorder.paused) Honey else Muted
    )
}

@Composable
private fun RecordButton(recording: Boolean, level: Float, enabled: Boolean, onClick: () -> Unit) {
    val ring by animateFloatAsState(
        targetValue = if (recording) level else 0f,
        animationSpec = tween(durationMillis = 150),
        label = "level"
    )
    Box(modifier = Modifier.size(128.dp), contentAlignment = Alignment.Center) {
        Canvas(modifier = Modifier.fillMaxSize()) {
            val stroke = 4.dp.toPx()
            val radius = size.minDimension / 2f - stroke
            drawCircle(color = Honey.copy(alpha = 0.18f), radius = radius, style = Stroke(width = stroke))
            if (ring > 0.02f) {
                // The ring grows and brightens with the voice, so a quiet room and a loud one look different.
                drawCircle(
                    color = Honey.copy(alpha = 0.3f + 0.55f * ring),
                    radius = radius * (0.74f + 0.26f * ring),
                    style = Stroke(width = stroke * (1f + ring))
                )
            }
        }
        Box(
            modifier = Modifier
                .size(if (recording) 68.dp else 80.dp)
                .clip(CircleShape)
                .background(if (recording) Stop else Honey)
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
                        .size(20.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(Color.White)
                )
            } else {
                Box(
                    Modifier
                        .size(26.dp)
                        .clip(CircleShape)
                        .background(Ink.copy(alpha = 0.28f))
                )
            }
        }
    }
}

@Composable
private fun Caption(shotState: String?) {
    val pending = WearTransfer.pendingCount
    val status = WearTransfer.lastStatus
    val text = when {
        shotState == "synced" -> "Saved · synced to atrium"
        pending == 1 -> "1 recording waiting for the phone"
        pending > 1 -> "$pending recordings waiting for the phone"
        else -> status
    }
    if (text.isNotEmpty()) {
        Text(
            text = text,
            color = Muted,
            fontSize = 10.sp,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(horizontal = 20.dp)
        )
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
