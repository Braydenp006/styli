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
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.draw.alpha
import androidx.compose.foundation.layout.size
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

    private var previewing = false

    /** Settings, Help, For developers: the update page as it looks, without asking for releases or keeping a dismissal. */
    fun preview(context: Context) {
        previewing = true
        val current = runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: "0.2" }.getOrDefault("0.2")
        available = Available(current, PLAY_STORE_URL)
    }

    fun dismiss(context: Context) {
        if (previewing) { previewing = false; available = null; return }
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
 * The update page, as on the iPhone: the honey page with the Colosseum drawn in charcoal as it appears (the same traced
 * strokes as the iPhone's), "Your current version of the app is out of date", the hand-drawn Update Now sign and
 * Update Later under it.
 */
@Composable
fun UpdateCardOverlay() {
    val update = UpdateChecker.available ?: return
    val context = LocalContext.current
    HoneyInkPage(
        key = "update-${update.version}",
        heading = "Your current version of\nthe app is out of date",
        action = "Update Now", later = "Update Later",
        art = UpdateColosseumArt.strokes, aspect = UpdateColosseumArt.ASPECT,
        onAction = {
            runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(update.storeUrl))) }
            UpdateChecker.dismiss(context)
        },
        onLater = { UpdateChecker.dismiss(context) },
    )
}

/** The review page's state: asked for after real use (as the iPhone's ReviewPrompt), or opened from Settings to see it. */
object ReviewCard {
    var showing by mutableStateOf(false)
        private set
    private const val PREFS = "styli_review"
    private const val MIN_ACTIONS = 5
    private const val MIN_AGE_MS = 3L * 24 * 3600 * 1000
    private const val COOLDOWN_MS = 90L * 24 * 3600 * 1000

    fun preview() { showing = true }
    fun dismiss() { showing = false }

    /** A finished note or recording: after five of them, three days in, at most once a version and every ninety days. */
    fun recordMoment(context: Context) {
        if (Shots.on) return
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val now = System.currentTimeMillis()
        if (p.getLong("firstSeen", 0L) == 0L) p.edit().putLong("firstSeen", now).apply()
        val count = p.getInt("actions", 0) + 1
        p.edit().putInt("actions", count).apply()
        if (count < MIN_ACTIONS || now - p.getLong("firstSeen", now) < MIN_AGE_MS) return
        val version = runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName ?: "" }.getOrDefault("")
        if (version.isNotEmpty() && p.getString("lastVersion", null) == version) return
        val last = p.getLong("lastAsked", 0L)
        if (last > 0L && now - last < COOLDOWN_MS) return
        p.edit().putLong("lastAsked", now).putString("lastVersion", version).apply()
        showing = true
    }

    /** The app's page in the Play Store, where a review is written. */
    fun leaveReview(context: Context) {
        showing = false
        val market = Intent(Intent.ACTION_VIEW, Uri.parse("market://details?id=${context.packageName}"))
        val web = Intent(Intent.ACTION_VIEW, Uri.parse("https://play.google.com/store/apps/details?id=${context.packageName}"))
        runCatching { context.startActivity(market) }.onFailure { runCatching { context.startActivity(web) } }
    }
}

/** "Enjoying the app? Leave us a review": the update page's twin, with the rostra drawn in charcoal. */
@Composable
fun ReviewCardOverlay() {
    if (!ReviewCard.showing) return
    val context = LocalContext.current
    HoneyInkPage(
        key = "review",
        heading = "Enjoying the app?\nLeave us a review",
        action = "Leave a Review", later = "Review Later",
        art = ReviewRostraArt.strokes, aspect = ReviewRostraArt.ASPECT,
        onAction = { ReviewCard.leaveReview(context) },
        onLater = { ReviewCard.dismiss() },
    )
}

private fun eased(t: Float, from: Float, to: Float): Float {
    val x = ((t - from) / max(to - from, 0.0001f)).coerceIn(0f, 1f)
    return x * x * (3 - 2 * x)
}

/** The honey page both cards share: the drawing inks itself from its highest line down, the words and the sign arrive with it. */
@Composable
private fun HoneyInkPage(key: String, heading: String, action: String, later: String, art: List<IntArray>, aspect: Float,
                         onAction: () -> Unit, onLater: () -> Unit) {
    val context = LocalContext.current
    val sty = LocalSty.current
    val calm = StyA11y.calm(context)
    val progress = remember(key) { Animatable(if (calm) 1f else 0f) }
    LaunchedEffect(key) {
        if (calm) progress.snapTo(1f) else progress.animateTo(1f, tween(2600, easing = androidx.compose.animation.core.LinearEasing))
    }
    val t = progress.value
    androidx.compose.foundation.layout.BoxWithConstraints(
        Modifier.fillMaxSize().background(sty.honey)
            .clickable(remember { MutableInteractionSource() }, null) { onLater() },
    ) {
        val w = maxWidth
        val h = maxHeight
        val artW = if (w < 720.dp) w else 720.dp
        Canvas(
            Modifier.align(Alignment.BottomCenter).padding(bottom = max(12f, h.value * 0.03f).dp)
                .size(artW, artW * aspect)
        ) { drawTraced(art, eased(t, 0.16f, 1f), sty.onHoney) }
        Column(
            Modifier.align(Alignment.TopCenter).padding(top = h * 0.285f).widthIn(max = 520.dp).padding(horizontal = StySize.space4),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(
                heading, color = sty.onHoney, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineMedium,
                textAlign = TextAlign.Center,
                modifier = Modifier.alpha(eased(t, 0f, 0.16f)),
            )
            Spacer(Modifier.height(h * 0.05f))
            val signW = if (w * 0.5f < 300.dp) w * 0.5f else 300.dp
            Box(
                Modifier.size(signW, signW * 0.319f).clickable(onClick = onAction)
                    .semantics { contentDescription = action },
                contentAlignment = Alignment.Center,
            ) {
                Canvas(Modifier.fillMaxSize()) { drawSign(eased(t, 0.04f, 0.34f), sty.onHoney) }
                Text(action, color = sty.onHoney, style = MaterialTheme.typography.titleMedium,
                    modifier = Modifier.padding(bottom = signW * 0.319f * 0.1f).alpha(eased(t, 0.28f, 0.4f)))
            }
            Spacer(Modifier.height(h * 0.03f))
            TextButton(onLater, Modifier.alpha(eased(t, 0.4f, 0.56f))) {
                Text(later, color = sty.onHoney.copy(alpha = 0.62f), style = MaterialTheme.typography.bodyLarge)
            }
        }
    }
}

/** The traced strokes, each drawn from its first point to its last as the pen reaches it ([p] from 0 to 1). */
private fun DrawScope.drawTraced(art: List<IntArray>, p: Float, ink: Color) {
    if (art.isEmpty() || p <= 0f) return
    val kx = size.width / 1000f
    val ky = size.height / 1000f
    val pen = Stroke(width = max(1.4f, size.width * 0.0046f), cap = StrokeCap.Round, join = StrokeJoin.Round)
    val span = 0.035f
    val travel = (1f - span) / max(art.size - 1, 1)
    art.forEachIndexed { i, flat ->
        val t = (p - i * travel) / span
        if (t <= 0f || flat.size < 4) return@forEachIndexed
        val path = Path().apply {
            moveTo(flat[0] * kx, flat[1] * ky)
            var k = 2
            while (k + 1 < flat.size) { lineTo(flat[k] * kx, flat[k + 1] * ky); k += 2 }
        }
        if (t >= 1f) drawPath(path, ink, style = pen) else {
            val m = PathMeasure().apply { setPath(path, false) }
            val part = Path()
            m.getSegment(0f, m.length * t, part, true)
            drawPath(part, ink, style = pen)
        }
    }
}

/** The hand-drawn sign: a front face with a facet down either side, inked edge by edge as [p] goes from 0 to 1. */
private fun DrawScope.drawSign(p: Float, ink: Color) {
    if (p <= 0f) return
    val w = size.width
    val h = size.height
    fun pt(x: Float, y: Float) = Offset(x * w, y * h)
    val edges = listOf(
        pt(0.02f, 0.12f) to pt(0.98f, 0.10f), pt(0.98f, 0.10f) to pt(0.97f, 0.82f), pt(0.97f, 0.82f) to pt(0.03f, 0.84f),
        pt(0.03f, 0.84f) to pt(0.02f, 0.12f), pt(0.06f, 0.20f) to pt(0.94f, 0.19f), pt(0.94f, 0.19f) to pt(0.93f, 0.72f),
        pt(0.93f, 0.72f) to pt(0.07f, 0.74f), pt(0.07f, 0.74f) to pt(0.06f, 0.20f),
        pt(0.02f, 0.12f) to pt(0.06f, 0.20f), pt(0.98f, 0.10f) to pt(0.94f, 0.19f),
        pt(0.97f, 0.82f) to pt(0.93f, 0.72f), pt(0.03f, 0.84f) to pt(0.07f, 0.74f),
    )
    val stroke = max(1.3f, w * 0.0135f)
    val each = 1f / edges.size
    edges.forEachIndexed { i, (a, b) ->
        val t = ((p - i * each) / each).coerceIn(0f, 1f)
        if (t > 0f) drawLine(ink, a, Offset(a.x + (b.x - a.x) * t, a.y + (b.y - a.y) * t), strokeWidth = stroke, cap = StrokeCap.Round)
    }
}
