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
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

// The mini tours, as MiniTour.swift: one behind each row of "Where to next?", a few short points told on the real screen, with
// the thing itself offered at the end. The editors open on a practice note of their own, which goes when the tour ends. Parts
// are spotlit where the screens mark them with tourTarget (the Markdown page says where its own parts are, see
// MarkdownActivity). In a trial, from For developers, the Tabularium and Audire show the sample, and nothing is recorded,
// imported, paired or ticked off.

object MiniTour {
    var running by mutableStateOf<StartBranch?>(null)
        private set
    var step by mutableIntStateOf(0)
    var trial by mutableStateOf(false)
        private set
    var feed by mutableStateOf<TourFeed?>(null) // what a trial's tabs show in place of the notes folder
        private set
    var page by mutableStateOf<NoteFile?>(null) // the ink editor's practice page: in no library, so never saved
        private set
    var trialOver by mutableStateOf(false) // a trial has just ended: LibraryScreen goes back to For developers

    fun start(b: StartBranch, trial: Boolean = false) {
        if (running != null) return
        this.trial = trial
        feed = if (trial) runCatching { TourFeed.make(app.styli.core.mobile.Mobile.tourSample()) }.getOrNull() else null
        page = if (b == StartBranch.INK) practicePage() else null
        step = 0
        running = b
    }

    /** Ends it; [act] goes on to the thing itself (LibraryScreen). */
    fun end(act: Boolean = false) {
        val b = running ?: return
        running = null; feed = null; page = null
        if (trial) { trialOver = true; return }
        if (b.tab == null) GettingStarted.complete(null, b) // an editor; the other rows are ticked where the thing itself is done
        if (act) GettingStarted.request = b
    }
}

const val PRACTICE_NOTE = """# Practice note

A Markdown note is **plain text** with a few marks in it, so any app can read it.

## What goes in one

- Lists, and to-dos you can tick
- [ ] Try the format bar
- [x] Open a note

> A quote stands out like this.

| Day | Plan |
| --- | --- |
| Friday | The tile museum |
"""

private class MiniPoint(val target: String?, val title: String, val text: String)

/** [name] stands over each point's title; [act] is the button for the thing itself, on the last point. */
private class MiniSteps(val name: String, val act: String?, vararg val points: MiniPoint)

/** The tab its tour is told on; null for the editors, which have a screen of their own. */
val StartBranch.tab: Int? get() = when (this) {
    StartBranch.MARKDOWN, StartBranch.INK -> null
    StartBranch.FOLDER, StartBranch.DAILY -> 0
    StartBranch.RECORD -> 2
    StartBranch.IMPORT, StartBranch.PAIR -> 4
}

private val StartBranch.tour: MiniSteps get() = when (this) {
    StartBranch.MARKDOWN -> MiniSteps("The Markdown editor", "New note",
        MiniPoint(null, "A Markdown note", "This is a practice note, and it goes when the tour ends. In your own notes, type as you would anywhere. Styli saves as you go."),
        MiniPoint("md.modes", "Three ways to see it", "Document shows the note formatted as you type, Markdown shows the plain text, and Read shows it finished. Pick one here."),
        MiniPoint("md.format", "The format bar", "It sets headings, bold, lists, tables, code blocks and dividers. On a phone it sits over the keyboard while you type."),
        MiniPoint("md.back", "Back to your notes", "This takes you back to the Tabularium. Your note is already saved."),
    )
    StartBranch.INK -> MiniSteps("The ink editor", "New page",
        MiniPoint("ink.rail", "Your tools",
            "Pens, highlighter, eraser, lasso, shapes, text boxes and more. Tap the tool in use again for its colours and widths. Hold the bar and drag it to another edge to move it."),
        MiniPoint(null, "Two pen gestures",
            "Hold the pen still at the end of a line or shape to draw it clean. Scribble back and forth over ink to erase it. Settings, Penmanship turns either off."),
        MiniPoint("ink.rail", "Pick up what you wrote",
            "Choose the lasso and draw a loop round some ink. Drag it to move it, or copy, duplicate or delete it from the bar that comes up."),
        MiniPoint("ink.add", "Add to the page", "Bring in a picture, a photo from the camera or a PDF."),
        MiniPoint("ink.convert", "Your handwriting as text", "Convert reads what you wrote into Markdown, on your atrium or on this device."),
        MiniPoint("ink.pages", "Pages", "Once a note has more than one page, a bar down here steps through them or shows them all at once."),
        MiniPoint(null, "Zoom", "Pinch to zoom. Fit to screen in the menu fills the screen with the page, edge to edge."),
    )
    StartBranch.FOLDER -> MiniSteps("Your first folder", "Make a folder",
        MiniPoint("tab.folders", "What folders are for", "Folders keep related notes together, with folders inside them as deep as you like. Swipe right to see them all."),
        MiniPoint("tab.add", "Making one", "Tap plus, then New folder. Give it a name and a colour."),
        MiniPoint("tab.recent", "Putting notes in it", "Hold a note, then drag it onto the folder."),
    )
    StartBranch.DAILY -> MiniSteps("Today's daily note", "Today's note",
        MiniPoint("tab.add", "One note a day", "Tap plus, then Today's note. It's named for the date and kept in a folder called Daily."),
        MiniPoint("tab.quick", "The quick way", "You can also hold Quick note to get to it."),
        MiniPoint(null, "Make it yours", "Settings, under Tabularium, says whether it's handwritten or Markdown. A note called Daily in a folder called Templates becomes the start of every new one."),
    )
    StartBranch.IMPORT -> MiniSteps("Importing notes", "Choose files",
        MiniPoint("import.files", "From another notes app", "Choose files brings in what other apps export: Notability, GoodNotes, Samsung Notes, Evernote, Notion and PDFs, or a zip of them."),
        MiniPoint("import.folder", "A whole folder", "This is for Obsidian and other apps that keep notes as files. The folders inside it are kept as they are."),
        MiniPoint(null, "Where they go", "What you bring in from files goes in a folder called Imported. Your own files are only read, never changed."),
    )
    StartBranch.RECORD -> MiniSteps("Your first recording", null,
        MiniPoint("audire.record", "Starting one", "Tap Record. The first time, Styli asks for the microphone and reminds you to let people know."),
        MiniPoint("bar.2", "While it runs", "The recording sits in this bar on every screen. Tap it there to pause, stop or read along."),
        MiniPoint("audire.list", "When you stop", "The recording is kept here with its transcript and who said what. With an AI of your own set up, Styli writes up a note from it too."),
    )
    StartBranch.PAIR -> MiniSteps("Linking another device", null,
        MiniPoint("settings.pair", "Find your atrium", "The atrium is the computer or server that holds every note. Set Styli up there first. On the same Wi-Fi this device finds it by itself, or you can type its address."),
        MiniPoint(null, "Four magic words", "On the atrium, open File, then Pair new device. It shows four words: type them here."),
        MiniPoint(null, "Six symbols", "Both screens then show six symbols. If they're the same, tap They match here and approve it on the atrium. Your notes start to sync."),
    )
}

/** A mini tour's layer over the screen it is about ([told] on it): the dim (with a hole round the part), the card, Back, Next and Skip. */
@Composable
fun MiniTourOverlay(told: (StartBranch) -> Boolean) {
    val b = MiniTour.running?.takeIf(told) ?: return
    val tour = b.tour
    val points = tour.points
    val step = MiniTour.step.coerceIn(0, points.lastIndex)
    val p = points[step]
    val sty = LocalSty.current
    val d = LocalDensity.current.density
    val context = LocalContext.current
    val calm = remember(context) { StyA11y.calm(context) }
    var origin by remember { mutableStateOf(Offset.Zero) }
    var size by remember { mutableStateOf(Rect.Zero) }
    val found = p.target?.let { TourState.frames[it] }?.takeIf { it.width > 0 && it.height > 0 }?.translate(-origin)?.inflate(6 * d)?.takeIf { it.overlaps(size) }
    val hole by animateRectAsState(found ?: Rect.Zero, tween(if (calm) 0 else 350), label = "the mini tour's spotlight")
    val cardOnTop = found != null && found.center.y > size.height * 0.55f
    val last = step == points.lastIndex
    val act = tour.act.takeIf { last && !MiniTour.trial }
    androidx.activity.compose.BackHandler { MiniTour.end() }
    Box(
        Modifier.fillMaxSize()
            .onGloballyPositioned { val b = it.boundsInRoot(); origin = b.topLeft; size = Rect(Offset.Zero, b.size) }
            // The screen under the tour takes no touches while it runs.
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
            Text(tour.name, color = sty.inkMuted, style = MaterialTheme.typography.labelSmall)
            Text(p.title, Modifier.semantics { heading() }, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
            Text(p.text, color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
            Row(Modifier.padding(top = StySize.space2), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (LocalConfiguration.current.screenWidthDp >= (if (act == null) 400 else 480)) for (i in points.indices) { // the dots go where they and the buttons don't fit
                    Box(Modifier.width(if (i == step) 18.dp else 6.dp).height(6.dp).clip(RoundedCornerShape(3.dp))
                        .background(if (i == step) sty.honey else if (i < step) sty.borderStrong else sty.border))
                }
                Spacer(Modifier.weight(1f))
                if (!last) TextButton({ MiniTour.end() }) { Text("Skip", color = sty.inkMuted) }
                if (act != null) TextButton({ MiniTour.end() }) { Text("Done", color = sty.inkMuted) }
                if (step > 0) TextButton({ MiniTour.step = step - 1 }) { Text("Back", color = sty.ink) }
                Button({ if (last) MiniTour.end(act = act != null) else MiniTour.step = step + 1 }) { Text(act ?: if (last) "Done" else "Next", maxLines = 1) }
            }
        }
    }
}

/** The page the ink editor's tour is told over: a few wavy pen lines, in a library of its own that is kept nowhere. */
private fun practicePage(): NoteFile {
    val library = Library()
    val file = library.newFile(library.root, "Practice page", NewFileLook(template = app.styli.ink.proto.Template.TEMPLATE_LINED))
    val page = file.notebook?.pages?.firstOrNull() ?: return file
    val w = page.page.width.toFloat()
    for (line in 0 until 6) {
        val n = 400 // as dense as a real pen's points
        val pts = (0..n).map { k ->
            val x = 2200f + k * (w - 6000f) / n * (if (line % 3 == 2) 0.6f else 1f)
            Pt(x, 3500f + line * 2800f + 260f * kotlin.math.sin(k * 0.07f + line), k * 4L, 0.8f)
        }
        page.add(app.styli.ink.proto.Tool.TOOL_PEN, if (line == 0) 0xFF1B3A8A.toInt() else 0xFF222222.toInt(), 40, pts)
    }
    return file
}
