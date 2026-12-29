package app.styli.ink

import androidx.compose.animation.core.animateRectAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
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
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

// The editors' own tours, a branch of the first-run tour (Where to next?), as EditorTour.swift: choosing "See the ink
// editor" or "See the Markdown editor" makes a note and opens it, and the editor walks through its parts on the real
// screen. Parts are spotlit where the screen marks them with tourTarget; the Markdown editor's points are told over a
// light dim.

enum class EditorTourKind { INK, MARKDOWN }

object EditorTour {
    var running by mutableStateOf<EditorTourKind?>(null)
        private set
    var step by mutableIntStateOf(0)
    private var pending: Pair<EditorTourKind, Long>? = null

    /** The next editor of this kind to open (within a few minutes) starts its tour. */
    fun expect(k: EditorTourKind) { pending = k to System.currentTimeMillis() }

    fun startIfExpected(k: EditorTourKind) {
        val p = pending ?: return
        if (p.first != k || System.currentTimeMillis() - p.second > 300_000) return
        pending = null
        step = 0
        running = k
    }

    fun end() {
        running?.let { GettingStarted.complete(null, if (it == EditorTourKind.INK) StartBranch.INK else StartBranch.MARKDOWN) }
        running = null
    }
}

private class EditorTourPoint(val target: String?, val title: String, val text: String)

private val INK_TOUR = listOf(
    EditorTourPoint("ink.rail", "Your tools",
        "Pens, highlighter, eraser, lasso, shapes, text boxes and more. Tap the tool in use again for its colours and widths. Hold the bar and drag it to another edge to move it."),
    EditorTourPoint(null, "Two pen gestures",
        "Hold the pen still at the end of a line or shape to draw it clean. Scribble back and forth over ink to erase it. Settings, Penmanship turns either off."),
    EditorTourPoint("ink.rail", "Pick up what you wrote",
        "Choose the lasso and draw a loop round some ink. Drag it to move it, or copy, duplicate or delete it from the bar that comes up."),
    EditorTourPoint("ink.add", "Add to the page", "Bring in a picture, a photo from the camera or a PDF."),
    EditorTourPoint("ink.convert", "Your handwriting as text", "Convert reads what you wrote into Markdown, on your atrium or on this device."),
    EditorTourPoint("ink.pages", "Pages", "Step through the pages, or see them all at once to move between them."),
    EditorTourPoint(null, "Zoom", "Pinch to zoom. Fit to screen in the menu fills the screen with the page, edge to edge."),
)

private val MARKDOWN_TOUR = listOf(
    EditorTourPoint(null, "A Markdown note", "Type as you would anywhere. Styli saves as you go, so there is nothing to save by hand."),
    EditorTourPoint(null, "Three ways to see it",
        "Document shows it formatted as you type, Markdown shows the plain text, and Read shows it finished. Pick one from the bar at the top."),
    EditorTourPoint(null, "The format bar",
        "While you type, the bar above the keyboard sets bold, italics, headings, lists, tables, code blocks and dividers."),
    EditorTourPoint(null, "Recordings and folders",
        "While you record, the recording bar can attach the recording to this note. Back takes you to the Tabularium."),
)

/** The tour's layer over an editor: the dim (with a hole round the part it is about), the card, Back, Next and Skip. */
@Composable
fun EditorTourOverlay(kind: EditorTourKind) {
    if (EditorTour.running != kind) return
    val points = if (kind == EditorTourKind.INK) INK_TOUR else MARKDOWN_TOUR
    val step = EditorTour.step.coerceIn(0, points.lastIndex)
    val p = points[step]
    val sty = LocalSty.current
    val d = LocalDensity.current.density
    val context = LocalContext.current
    val calm = remember(context) { StyA11y.calm(context) }
    var origin by remember { mutableStateOf(Offset.Zero) }
    var size by remember { mutableStateOf(Rect.Zero) }
    val found = p.target?.let { TourState.frames[it] }?.translate(-origin)?.inflate(6 * d)?.takeIf { it.overlaps(size) }
    val hole by animateRectAsState(found ?: Rect.Zero, tween(if (calm) 0 else 350), label = "the editor tour's spotlight")
    val cardOnTop = found != null && found.center.y > size.height * 0.55f
    val last = step == points.lastIndex
    Box(
        Modifier.fillMaxSize()
            .onGloballyPositioned { val b = it.boundsInRoot(); origin = b.topLeft; size = Rect(Offset.Zero, b.size) }
            // The editor under the tour takes no touches while it runs.
            .pointerInput(Unit) { awaitEachGesture { while (true) { val e = awaitPointerEvent(); e.changes.forEach { it.consume() }; if (e.changes.all { !it.pressed }) break } } },
    ) {
        Canvas(Modifier.fillMaxSize()) {
            if (found == null) { drawRect(Color.Black.copy(alpha = 0.28f)); return@Canvas }
            val r = CornerRadius(14 * d)
            clipPath(Path().apply { addRoundRect(RoundRect(hole, r)) }, ClipOp.Difference) { drawRect(Color.Black.copy(alpha = 0.5f)) }
            drawRoundRect(sty.honey, hole.topLeft, hole.size, r, style = Stroke(2 * d))
        }
        Column(
            Modifier.align(if (cardOnTop) Alignment.TopCenter else Alignment.BottomCenter)
                .statusBarsPadding().navigationBarsPadding().padding(StySize.space4).widthIn(max = 480.dp).fillMaxWidth()
                .shadow(8.dp, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.border, StyShapes.Lg)
                .padding(StySize.space5),
            verticalArrangement = Arrangement.spacedBy(StySize.space2),
        ) {
            Text(if (kind == EditorTourKind.INK) "The ink editor" else "The Markdown editor", color = sty.inkMuted, style = MaterialTheme.typography.labelSmall)
            Text(p.title, Modifier.semantics { heading() }, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
            Text(p.text, color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
            Row(Modifier.padding(top = StySize.space2), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                for (i in points.indices) {
                    Box(Modifier.width(if (i == step) 18.dp else 6.dp).height(6.dp).clip(RoundedCornerShape(3.dp))
                        .background(if (i == step) sty.honey else if (i < step) sty.borderStrong else sty.border))
                }
                Spacer(Modifier.weight(1f))
                if (!last) TextButton({ EditorTour.end() }) { Text("Skip", color = sty.inkMuted) }
                if (step > 0) TextButton({ EditorTour.step = step - 1 }) { Text("Back", color = sty.ink) }
                Button({ if (last) EditorTour.end() else EditorTour.step = step + 1 }) { Text(if (last) "Done" else "Next") }
            }
        }
    }
}
