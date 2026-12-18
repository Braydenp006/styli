package app.styli.ink

import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathMeasure
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sin

/** Checks public release metadata once every 12 hours (no user data sent) to see if a newer Styli is available. */
object UpdateChecker {
    data class Available(val version: String, val storeUrl: String)

    var available by mutableStateOf<Available?>(null)
        private set

    private const val PREFS = "styli_update"
    private const val KEY_CHECKED = "checked_at"
    private const val KEY_DISMISSED = "dismissed_version"
    private const val RELEASE_API = "https://api.github.com/repos/Braydenp006/styli/releases/latest"
    private const val PLAY_STORE_URL = "https://play.google.com/store/apps/details?id=app.styli.ink"
    private var checking = false

    suspend fun checkIfNeeded(context: Context) {
        if (Shots.on || checking || available != null) return
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val now = System.currentTimeMillis()
        val last = prefs.getLong(KEY_CHECKED, 0L)
        if (last > 0L && now - last < 12L * 3600L * 1000L) return
        val current = runCatching {
            context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: "0.0"
        }.getOrDefault("0.0")

        checking = true
        try {
            val found = withContext(Dispatchers.IO) {
                runCatching {
                    val conn = (URL(RELEASE_API).openConnection() as HttpURLConnection).apply {
                        connectTimeout = 5000
                        readTimeout = 5000
                        setRequestProperty("Accept", "application/vnd.github+json")
                    }
                    try {
                        if (conn.responseCode !in 200..299) return@runCatching null
                        val body = conn.inputStream.bufferedReader().use { it.readText() }
                        val obj = JSONObject(body)
                        val tag = obj.optString("tag_name").removePrefix("v").trim()
                        val html = obj.optString("html_url").ifBlank { PLAY_STORE_URL }
                        if (tag.isNotEmpty()) Available(tag, html) else null
                    } finally {
                        conn.disconnect()
                    }
                }.getOrNull()
            }
            prefs.edit().putLong(KEY_CHECKED, now).apply()
            val dismissed = prefs.getString(KEY_DISMISSED, null)
            if (found != null && isNewer(found.version, current) && dismissed != found.version) {
                available = found
            }
        } finally {
            checking = false
        }
    }

    fun dismiss(context: Context) {
        available?.version?.let { v ->
            context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY_DISMISSED, v).apply()
        }
        available = null
    }

    private fun isNewer(a: String, b: String): Boolean {
        val pa = a.split(".").map { it.takeWhile(Char::isDigit).toIntOrNull() ?: 0 }
        val pb = b.split(".").map { it.takeWhile(Char::isDigit).toIntOrNull() ?: 0 }
        for (i in 0 until max(pa.size, pb.size)) {
            val va = pa.getOrElse(i) { 0 }
            val vb = pb.getOrElse(i) { 0 }
            if (va != vb) return va > vb
        }
        return false
    }
}

/**
 * Editorial hand-drawn update card styled after Styli's search preview: an animated ink landscape draws itself in the
 * background behind a centered "Go to update" ink button whose sketched border gently shifts to catch the eye.
 */
@Composable
fun UpdateCardOverlay() {
    val update = UpdateChecker.available ?: return
    val context = LocalContext.current
    val sty = LocalSty.current
    val calm = StyA11y.calm(context)
    val progress = remember { Animatable(if (calm) 1f else 0f) }

    LaunchedEffect(update.version) {
        if (calm) progress.snapTo(1f)
        else progress.animateTo(1f, tween(1350, easing = FastOutSlowInEasing))
    }

    Box(
        Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.42f))
            .clickable(remember { MutableInteractionSource() }, null) { UpdateChecker.dismiss(context) },
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .padding(StySize.space4)
                .widthIn(max = 420.dp)
                .fillMaxWidth()
                .heightIn(min = 390.dp, max = 440.dp)
                .styDepth(Depth.Focal, StyShapes.Lg)
                .clip(StyShapes.Lg)
                .background(sty.surface)
                .border(1.dp, sty.border, StyShapes.Lg)
                .clickable(remember { MutableInteractionSource() }, null) {},
        ) {
            UpdateLandscapeCanvas(progress.value, Modifier.matchParentSize())

            Column(
                Modifier.fillMaxSize().padding(StySize.space5),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(StySize.space3),
            ) {
                Text(
                    "UPDATE AVAILABLE",
                    Modifier.clip(CircleShape).background(sty.honeyTint).padding(horizontal = StySize.space3, vertical = 5.dp),
                    color = sty.honeyText,
                    style = MaterialTheme.typography.labelSmall,
                )
                Text(
                    "A newer Styli is ready",
                    color = sty.ink,
                    fontFamily = DisplayFont,
                    style = MaterialTheme.typography.headlineMedium,
                    textAlign = TextAlign.Center,
                )
                Text(
                    "Version ${update.version} is out with the latest improvements.",
                    color = sty.inkMuted,
                    style = MaterialTheme.typography.bodyMedium,
                    textAlign = TextAlign.Center,
                )
                Spacer(Modifier.weight(1f))

                ShiftingInkUpdateButton(calm) {
                    runCatching {
                        context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(update.storeUrl)))
                    }
                    UpdateChecker.dismiss(context)
                }

                TextButton({ UpdateChecker.dismiss(context) }) {
                    Text("Not now", color = sty.inkMuted)
                }
            }
        }
    }
}

@Composable
private fun ShiftingInkUpdateButton(calm: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    var tick by remember { mutableIntStateOf(0) }
    LaunchedEffect(calm) {
        if (calm) return@LaunchedEffect
        while (true) {
            delay(150L)
            tick++
        }
    }
    Box(contentAlignment = Alignment.Center) {
        Canvas(Modifier.matchParentSize().padding(0.dp)) {
            val pad = 4.dp.toPx()
            val rect = Rect(-pad, -pad, size.width + pad, size.height + pad)
            for (pass in 0..1) {
                val seed = (tick * 7 + pass * 19).toDouble()
                val inset = if (pass == 0) -1.5.dp.toPx() else 1.dp.toPx()
                val r = Rect(rect.left + inset, rect.top + inset, rect.right - inset, rect.bottom - inset)
                val path = sketchyCapsulePath(r, seed, (if (pass == 0) 2.2f else 1.5f) * density)
                drawPath(
                    path,
                    color = sty.ink.copy(alpha = if (pass == 0) 0.88f else 0.45f),
                    style = Stroke(width = (if (pass == 0) 2.2f else 1.4f) * density, cap = StrokeCap.Round, join = StrokeJoin.Round),
                )
            }
            val cx = size.width / 2f
            val cy = size.height / 2f
            val rx = size.width / 2f + 10.dp.toPx()
            val ry = size.height / 2f + 10.dp.toPx()
            for (i in 0 until 6) {
                val a = i * (PI / 3.0) + 0.25 + sin((tick + i * 3) * 1.4) * 0.08
                val len = (5.5f + 2.5f * abs(sin((tick + i * 5) * 0.9)).toFloat()) * density
                val sx = cx + (cos(a) * rx).toFloat()
                val sy = cy + (sin(a) * ry).toFloat()
                val ex = cx + (cos(a) * (rx + len)).toFloat()
                val ey = cy + (sin(a) * (ry + len)).toFloat()
                drawLine(sty.honeyText.copy(alpha = 0.65f), Offset(sx, sy), Offset(ex, ey), strokeWidth = 1.8f * density, cap = StrokeCap.Round)
            }
        }
        Box(
            Modifier.clip(CircleShape).background(sty.honey).clickable(onClick = onClick)
                .padding(horizontal = 34.dp, vertical = 15.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text("Go to update", color = sty.onHoney, style = MaterialTheme.typography.titleSmall)
        }
    }
}

private fun sketchyCapsulePath(rect: Rect, seed: Double, wobble: Float): Path {
    val r = rect.height / 2f
    val straight = max(0f, rect.width - 2f * r)
    val perim = 2f * straight + (2.0 * PI * r).toFloat()
    val steps = 48
    val path = Path()
    for (i in 0..steps) {
        val d = perim * i / steps
        val px: Float; val py: Float; val nx: Float; val ny: Float
        when {
            d < straight -> { px = rect.left + r + d; py = rect.top; nx = 0f; ny = -1f }
            d < straight + (PI * r).toFloat() -> {
                val a = -PI / 2.0 + (d - straight) / r
                px = rect.right - r + (cos(a) * r).toFloat()
                py = rect.center.y + (sin(a) * r).toFloat()
                nx = cos(a).toFloat(); ny = sin(a).toFloat()
            }
            d < 2f * straight + (PI * r).toFloat() -> {
                val dd = d - straight - (PI * r).toFloat()
                px = rect.right - r - dd; py = rect.bottom; nx = 0f; ny = 1f
            }
            else -> {
                val a = PI / 2.0 + (d - 2f * straight - (PI * r).toFloat()) / r
                px = rect.left + r + (cos(a) * r).toFloat()
                py = rect.center.y + (sin(a) * r).toFloat()
                nx = cos(a).toFloat(); ny = sin(a).toFloat()
            }
        }
        val w = (sin(i * 1.7 + seed) * 0.6 + cos(i * 0.9 - seed * 0.7) * 0.4).toFloat() * wobble
        val x = px + nx * w
        val y = py + ny * w
        if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
    }
    path.close()
    return path
}

@Composable
private fun UpdateLandscapeCanvas(progress: Float, modifier: Modifier) {
    val sty = LocalSty.current
    Canvas(modifier) {
        val w = size.width
        val h = size.height

        drawRect(
            Brush.radialGradient(
                listOf(sty.honey.copy(alpha = 0.16f), Color.Transparent),
                center = Offset(w * 0.78f, h * 0.34f),
                radius = w * 0.72f,
            ),
        )

        val hillBack = Path().apply {
            moveTo(-10f, h * 0.64f)
            cubicTo(w * 0.32f, h * 0.48f, w * 0.68f, h * 0.68f, w + 10f, h * 0.56f)
        }
        val hillFront = Path().apply {
            moveTo(-10f, h * 0.76f)
            cubicTo(w * 0.36f, h * 0.84f, w * 0.64f, h * 0.58f, w + 10f, h * 0.72f)
        }

        val fillBack = Path().apply { addPath(hillBack); lineTo(w + 10f, h + 10f); lineTo(-10f, h + 10f); close() }
        drawPath(fillBack, sty.sidebar.copy(alpha = 0.45f * progress))
        val fillFront = Path().apply { addPath(hillFront); lineTo(w + 10f, h + 10f); lineTo(-10f, h + 10f); close() }
        drawPath(fillFront, sty.honey.copy(alpha = 0.09f * progress))

        fun drawTrimmed(src: Path, frac: Float, color: Color, widthDp: Float) {
            val f = frac.coerceIn(0f, 1f)
            if (f <= 0f) return
            val dst = Path()
            val pm = PathMeasure().apply { setPath(src, false) }
            pm.getSegment(0f, pm.length * f, dst, true)
            drawPath(dst, color, style = Stroke(width = widthDp * density, cap = StrokeCap.Round, join = StrokeJoin.Round))
        }

        val p1 = min(1f, max(0f, progress * 1.4f))
        val p2 = min(1f, max(0f, (progress - 0.15f) * 1.4f))
        val p3 = min(1f, max(0f, (progress - 0.35f) * 1.5f))

        drawTrimmed(hillBack, p1, sty.inkMuted.copy(alpha = 0.32f), 1.8f)
        drawTrimmed(hillFront, p2, sty.inkMuted.copy(alpha = 0.46f), 2.0f)

        val sunR = 16.dp.toPx()
        val sun = Path().apply {
            addOval(Rect(w * 0.80f - sunR, h * 0.36f - sunR, w * 0.80f + sunR, h * 0.36f + sunR))
        }
        drawTrimmed(sun, p3, sty.honey.copy(alpha = 0.55f), 1.8f)

        val ax = w * 0.22f
        val ay = h * 0.565f
        val atrium = Path().apply {
            moveTo(ax - 24 * density, ay - 10 * density)
            lineTo(ax, ay - 26 * density)
            lineTo(ax + 24 * density, ay - 10 * density)
            close()
            for (dx in listOf(-15f, -5f, 5f, 15f)) {
                moveTo(ax + dx * density, ay - 10 * density)
                lineTo(ax + dx * density, ay + 8 * density)
            }
            moveTo(ax - 26 * density, ay + 9 * density)
            lineTo(ax + 26 * density, ay + 9 * density)
        }
        drawTrimmed(atrium, p3, sty.inkMuted.copy(alpha = 0.38f), 1.6f)
    }
}
