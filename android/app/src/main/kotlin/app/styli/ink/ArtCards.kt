package app.styli.ink

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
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
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.io.File
import kotlin.math.max

/**
 * The honey pages drawn from Brayden's mockups that are not the update or review page, as on the iPhone (ArtCards.swift):
 * the 113 and 1,000 notes milestones and the crash page. One shows at a time; For developers shows each one.
 */
object ArtCards {
    enum class Kind { MILESTONE_113, MILESTONE_1000, CRASH }

    var showing by mutableStateOf<Kind?>(null)
        private set
    /** Bumped by View All Notes and Restart App: the library goes back to its top. */
    var goHome by mutableIntStateOf(0)
        private set

    private const val PREFS = "styli_art_cards"
    private const val CRASH_FILE = "last-crash.txt"

    fun preview(k: Kind) { showing = k }
    fun dismiss() { showing = null }
    fun home() { goHome++; showing = null }

    /**
     * Called with the number of notes whenever the library changes. A milestone shows once, when the count first reaches
     * it here: a library already past it when Styli first counted (an import, a new device) is not congratulated.
     */
    fun count(context: Context, notes: Int) {
        if (Shots.on || notes <= 0) return
        val p = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (!p.contains("base")) { p.edit().putInt("base", notes).apply(); return }
        val base = p.getInt("base", 0)
        val seen = p.getStringSet("seen", emptySet())!!.toMutableSet()
        for ((k, at) in listOf(Kind.MILESTONE_1000 to 1000, Kind.MILESTONE_113 to 113)) {
            if (notes >= at && base < at && k.name !in seen) {
                seen += k.name
                p.edit().putStringSet("seen", seen).apply()
                if (showing == null) showing = k
                return
            }
        }
    }

    /**
     * Keeps a crash's report for the next start: what went wrong in the code (the stack), the device and the versions,
     * never a note. Then Android's own handling goes on as before.
     */
    fun watchCrashes(context: Context) {
        val app = context.applicationContext
        val before = Thread.getDefaultUncaughtExceptionHandler()
        Thread.setDefaultUncaughtExceptionHandler { thread, e ->
            runCatching { File(app.filesDir, CRASH_FILE).writeText(header(app) + e.stackTraceToString().take(60_000)) }
            before?.uncaughtException(thread, e)
        }
        if (File(app.filesDir, CRASH_FILE).exists() && showing == null) showing = Kind.CRASH
    }

    private fun header(context: Context): String {
        val v = runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull() ?: ""
        return "Styli $v\n${Build.MANUFACTURER} ${Build.MODEL} on Android ${Build.VERSION.RELEASE}\n\n"
    }

    /** Opens an email to Styli's privacy contact with the report in it: nothing goes until the person sends it. */
    fun send(context: Context) {
        val f = File(context.filesDir, CRASH_FILE)
        val report = if (f.exists()) f.readText() else header(context) + "No crash was recorded: this is the preview from For developers.\n"
        val mail = Intent(Intent.ACTION_SENDTO, Uri.parse("mailto:")).apply {
            putExtra(Intent.EXTRA_EMAIL, arrayOf("brayden@styli.ink"))
            putExtra(Intent.EXTRA_SUBJECT, "Styli crash report")
            putExtra(Intent.EXTRA_TEXT, "Styli closed unexpectedly. The report is below; it holds no notes.\n\nWhat I was doing (optional):\n\n$report")
        }
        val any = Intent(Intent.ACTION_SEND).apply { type = "text/plain"; putExtra(Intent.EXTRA_TEXT, report) }
        runCatching { context.startActivity(mail) }.onFailure { runCatching { context.startActivity(Intent.createChooser(any, "Send crash report")) } }
        forget(context)
    }

    /** The report is offered once: sent or put aside, it goes. */
    fun forget(context: Context) {
        File(context.filesDir, CRASH_FILE).delete()
        showing = null
    }
}

/** The page, with its drawing inked along the foot as it appears, as the update and review pages draw theirs. */
@Composable
fun ArtCardOverlay() {
    val kind = ArtCards.showing ?: return
    val context = LocalContext.current
    val sty = LocalSty.current
    val calm = StyA11y.calm(context)
    val progress = remember(kind) { Animatable(if (calm) 1f else 0f) }
    LaunchedEffect(kind) { if (calm) progress.snapTo(1f) else progress.animateTo(1f, tween(2600, easing = LinearEasing)) }
    val t = progress.value
    val (title, line, button, link) = when (kind) {
        ArtCards.Kind.MILESTONE_113 -> listOf("You've written here 113 times, the same year Trajan's Column was built", "I appreciate it, thank you", "Keep Writing", "View All Notes")
        ArtCards.Kind.MILESTONE_1000 -> listOf("You've written here 1,000 times, at the Golden Milestone", "I appreciate it, thank you", "Keep Writing", "View All Notes")
        ArtCards.Kind.CRASH -> listOf("Something went wrong", "I'm sorry that happened", "Send Crash Report", "Restart App")
    }
    val (art, aspect) = when (kind) {
        ArtCards.Kind.MILESTONE_113 -> MilestoneColumnArt.strokes to MilestoneColumnArt.ASPECT
        ArtCards.Kind.MILESTONE_1000 -> MilestoneGoldenArt.strokes to MilestoneGoldenArt.ASPECT
        ArtCards.Kind.CRASH -> CrashCircusArt.strokes to CrashCircusArt.ASPECT
    }
    BoxWithConstraints(Modifier.fillMaxSize().background(sty.honey).clickable(remember { MutableInteractionSource() }, null) {}) {
        val w = maxWidth
        val h = maxHeight
        val artW = if (w < 720.dp) w else 720.dp
        Box(Modifier.align(Alignment.BottomCenter).padding(bottom = max(12f, h.value * 0.03f).dp).size(artW, artW * aspect)) {
            Canvas(Modifier.fillMaxSize()) { drawTraced(art, eased(t, 0.16f, 1f), sty.onHoney) }
            if (kind == ArtCards.Kind.MILESTONE_1000) {
                // The milestone's inscription, set in the app's own face rather than traced.
                Text("M\n1,000", color = sty.onHoney, fontFamily = DisplayFont, textAlign = TextAlign.Center,
                    fontSize = (artW.value * 0.052f).sp, lineHeight = (artW.value * 0.06f).sp,
                    modifier = Modifier.align(Alignment.TopStart)
                        .offset(x = artW * 0.603f - artW * 0.07f, y = artW * aspect * 0.565f - artW * 0.06f)
                        .widthIn(min = artW * 0.14f).alpha(eased(t, 0.7f, 0.9f)))
            }
        }
        Column(
            Modifier.align(Alignment.TopCenter).padding(top = h * 0.1f).widthIn(max = 520.dp).padding(horizontal = StySize.space4),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Text(title, color = sty.onHoney, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineMedium,
                textAlign = TextAlign.Center, modifier = Modifier.alpha(eased(t, 0f, 0.16f)))
            Spacer(Modifier.height(StySize.space3))
            Text(line, color = sty.onHoney.copy(alpha = 0.7f), fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge,
                textAlign = TextAlign.Center, modifier = Modifier.alpha(eased(t, 0.08f, 0.22f)))
            Spacer(Modifier.height(h * 0.045f))
            HoneyBlockButton(button, onHoney = true, width = 260.dp, modifier = Modifier.alpha(eased(t, 0.12f, 0.3f))) {
                if (kind == ArtCards.Kind.CRASH) ArtCards.send(context) else ArtCards.dismiss()
            }
            Spacer(Modifier.height(StySize.space2))
            TextButton({ if (kind == ArtCards.Kind.CRASH) ArtCards.forget(context); ArtCards.home() }, Modifier.alpha(eased(t, 0.3f, 0.46f))) {
                Text(link, color = sty.onHoney.copy(alpha = 0.62f), style = MaterialTheme.typography.bodyLarge)
            }
        }
    }
}

/**
 * The cards' raised button, as Brayden's mockups draw it: a block in charcoal ink lines with its right and bottom faces
 * drawn as depth, nothing filled in on the honey page; pressed, the face sinks onto its sides. The review button in Settings and
 * the cards' own buttons (HoneyBlockButton.swift on the iPhone).
 */
@Composable
fun HoneyBlockButton(title: String, onHoney: Boolean = false, width: Dp? = null, modifier: Modifier = Modifier, lines: Color? = null, onClick: () -> Unit) {
    val sty = LocalSty.current
    val src = remember { MutableInteractionSource() }
    val pressed by src.collectIsPressedAsState()
    val depth = 7.dp
    // As Brayden draws it: on the honey page the block is ink lines alone; on paper (Settings) honey with the same lines.
    // [lines]: in that colour's lines alone, on a page that is not honey (the empty Audire's Record Audio, in the theme's gold).
    val face = if (onHoney || lines != null) Color.Transparent else sty.honey
    val side = if (onHoney || lines != null) Color.Transparent else sty.honey
    val ink = lines ?: sty.onHoney
    val down = if (pressed) depth - 2.dp else 0.dp
    Box(
        modifier
            .let { if (width != null) it.widthIn(min = width) else it }
            .drawBehind {
                val d = depth.toPx()
                val w = size.width - d
                val hh = size.height - d
                val sides = Path().apply {
                    moveTo(w, 0f); lineTo(w + d, d); lineTo(w + d, hh + d); lineTo(d, hh + d); lineTo(0f, hh); lineTo(w, hh); close()
                }
                drawPath(sides, side)
                drawPath(sides, ink, style = Stroke(1.6.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round))
                drawLine(ink, Offset(w, hh), Offset(w + d, hh + d), 1.4.dp.toPx(), cap = StrokeCap.Round)
            }
            .padding(end = depth, bottom = depth)
            .clickable(src, null, role = Role.Button, onClick = onClick),
    ) {
        Box(
            Modifier.offset(down, down).heightIn(min = 54.dp)
                .let { if (width != null) it.widthIn(min = width - depth) else it }
                .drawBehind {
                    drawRect(face)
                    val s = 1.8.dp.toPx()
                    drawRect(ink, topLeft = Offset(s / 2, s / 2), size = androidx.compose.ui.geometry.Size(size.width - s, size.height - s), style = Stroke(s))
                }
                .padding(horizontal = StySize.space5),
            contentAlignment = Alignment.Center,
        ) {
            Text(title, color = ink, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold, maxLines = 1)
        }
    }
}

/**
 * The pages shown where there is nothing yet, drawn from Brayden's mockups: the empty Trash (a broken column, "Nothing in
 * here") and the empty Audire (a Roman cornu sounding, with Record Audio). They take the theme's own paper and its gold, so
 * they read in light and dark and in every colour theme. For developers can show each one (EmptyCards.swift on the iPhone).
 */
object EmptyCards {
    enum class Kind { TRASH, AUDIRE, NEXUS }
    var showing by mutableStateOf<Kind?>(null)
        private set
    fun preview(k: Kind) { showing = k }
    fun dismiss() { showing = null }
}

/** One empty page; the drawing inks itself in once, from its highest line down. */
@Composable
fun EmptyPage(kind: EmptyCards.Kind, modifier: Modifier = Modifier, onRecord: () -> Unit = {}) {
    val context = LocalContext.current
    val sty = LocalSty.current
    val calm = StyA11y.calm(context)
    val progress = remember(kind) { Animatable(if (calm) 1f else 0f) }
    LaunchedEffect(kind) { if (calm) progress.snapTo(1f) else progress.animateTo(1f, tween(2200, easing = LinearEasing)) }
    val t = progress.value
    if (kind == EmptyCards.Kind.NEXUS) { EmptyNexus(t, modifier); return }
    val trash = kind == EmptyCards.Kind.TRASH
    val (art, aspect) = if (trash) EmptyTrashArt.strokes to EmptyTrashArt.ASPECT else EmptyAudireArt.strokes to EmptyAudireArt.ASPECT
    val gold = sty.honeyText
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val h = maxHeight
        // The drawing stands on the page's foot, as wide as the mockup has it, and never taller than half the page.
        val artW = minOf(w * (if (trash) 0.82f else 0.86f), 520.dp, h * 0.5f * aspect)
        Canvas(Modifier.align(Alignment.BottomCenter).padding(bottom = max(16f, h.value * 0.04f).dp).size(artW, artW / aspect)) {
            drawTraced(art, eased(t, 0.12f, 1f), gold)
        }
        Column(
            Modifier.align(Alignment.TopCenter).padding(top = h * (if (trash) 0.12f else 0.14f)).widthIn(max = 520.dp).padding(horizontal = StySize.space5).alpha(eased(t, 0f, 0.16f)),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            if (trash) {
                Text("Nothing in here", color = gold, fontFamily = DisplayFont, fontSize = minOf(48f, w.value * 0.12f).sp, textAlign = TextAlign.Center)
                Spacer(Modifier.height(StySize.space2))
                Text("Discarded notes", color = gold.copy(alpha = 0.85f), fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
            } else {
                Text("Audio recordings and voice notes", color = gold, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, textAlign = TextAlign.Center)
                Spacer(Modifier.height(StySize.space5))
                HoneyBlockButton("Record Audio", width = 220.dp, lines = gold, onClick = onRecord)
            }
        }
    }
}

/**
 * The empty Nexus, as Brayden drew it: the name, the line under it, and the star chart filling the page's middle.
 * The chart is his engraving kept as a mask, tinted the theme's gold; it fades in rather than inking itself (EmptyCards.swift).
 */
@Composable
private fun EmptyNexus(t: Float, modifier: Modifier) {
    val gold = LocalSty.current.honeyText
    BoxWithConstraints(modifier.fillMaxSize()) {
        val w = maxWidth
        val h = maxHeight
        val chartW = minOf(w * 0.91f, 620.dp, h * 0.56f)
        Column(Modifier.fillMaxSize().padding(horizontal = StySize.space5), horizontalAlignment = Alignment.CenterHorizontally) {
            Spacer(Modifier.height(h * 0.1f))
            Text("Nexus", color = gold, fontFamily = DisplayFont, fontSize = minOf(48f, w.value * 0.12f).sp, modifier = Modifier.alpha(eased(t, 0f, 0.16f)))
            Spacer(Modifier.height(StySize.space4))
            Text("Nothing here, start taking notes to make your chart", color = gold, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge,
                textAlign = TextAlign.Center, modifier = Modifier.widthIn(max = 360.dp).alpha(eased(t, 0f, 0.16f)))
            Spacer(Modifier.weight(1f).heightIn(min = StySize.space5))
            Image(painterResource(R.drawable.empty_nexus_chart), null, Modifier.width(chartW).aspectRatio(1000f / 1018f).alpha(eased(t, 0.1f, 0.7f)),
                contentScale = ContentScale.Fit, colorFilter = ColorFilter.tint(gold))
            Spacer(Modifier.weight(2f))
        }
    }
}

/** For developers' look at an empty page, over the app: Close takes it away. */
@Composable
fun EmptyCardOverlay() {
    val kind = EmptyCards.showing ?: return
    val sty = LocalSty.current
    Box(Modifier.fillMaxSize().background(sty.bg).clickable(remember { MutableInteractionSource() }, null) {}) {
        EmptyPage(kind, onRecord = { EmptyCards.dismiss() })
        TextButton({ EmptyCards.dismiss() }, Modifier.align(Alignment.TopEnd).padding(StySize.space4)) {
            Text("Close", color = sty.honeyText, style = MaterialTheme.typography.bodyLarge)
        }
    }
}
