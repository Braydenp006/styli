package app.styli.ink

import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.draw.alpha
import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.pm.PackageManager
import android.media.MediaPlayer
import android.media.PlaybackParams
import android.os.Build
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.zIndex
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.text.DateFormat
import java.util.Date

// The Audire tab on the tablet and phone (DESIGN.md, Audire): record, the recordings in every note, and one note's
// recordings with the player, the transcript, the speakers and Write it up. Recording itself is AudireService's.

private const val CHAT_LINE = "Just so you know, I'm recording this to take notes."

/** CI's screenshots (Shots.kt): a made-up note, so Audire's sheet is photographed with a transcript and two speakers. */
private const val SAMPLE_AUDIRE = "__sample__"
private val SAMPLE_AUDIRE_JSON = """{"recordings":[{"note":"Design review","title":"Design review — Atrium sync","path":"Audire/Design review","audio":"design-review.opus","audio_file":1,"length_ms":184000,"made":1767225600000,"state":"transcribed",
"cues":[{"start_ms":0,"end_ms":21000,"speaker":"Speaker 1","text":"The atrium has been up a week and nothing has come back broken."},
{"start_ms":21000,"end_ms":58000,"speaker":"Speaker 2","text":"Two devices were offline for an hour and both merged to the same page."},
{"start_ms":58000,"end_ms":112000,"speaker":"Speaker 1","text":"Good. The stroke log stays append-only, so a conflict is two logs to join."},
{"start_ms":112000,"end_ms":184000,"speaker":"Speaker 2","text":"I'll write that up as a note, with the queue diagram beside it."}],
"names":{"1":"Maya","2":"Sam"}}],"section":null,"filling":false}"""
private val RECORD_RED = Color(0xFFD64545)

/** What Import audio files offers: every sound, and Ogg by the name some file apps give it. */
private val AUDIO_TYPES = arrayOf("audio/*", "application/ogg")

/** The Audire tab. [onOpen] opens a note by its path in the notes folder. */
@Composable
fun AudireScreen(sync: SyncCore, ui: LibUi? = null, lib: Library? = null, onOpen: (String) -> Unit) {
    var open by remember { mutableStateOf<String?>(if (Shots.on && Shots.audireOpen) SAMPLE_AUDIRE else null) } // the note whose recordings show
    androidx.activity.compose.BackHandler(open != null) { open = null }
    val context = LocalContext.current
    LaunchedEffect(AudireLive.problem) {
        AudireLive.problem?.let {
            if (ui != null) ui.say(it) else Toast.makeText(context, it, Toast.LENGTH_LONG).show()
            AudireLive.problem = null
        }
    }
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(StySize.space4)) {
        val id = open
        if (id == null) AudireList(sync, ui, lib, onShow = { open = it }) else AudireNoteView(sync, ui, lib, id, onBack = { open = null }, onOpen = onOpen)
    }
}

/**
 * Along the bottom of the app on every tab while recording: the red dot, the time and the level, Pause and Stop, and
 * under them the last few seconds as live transcription heard them (a guide: the transcript is made at Stop).
 */
@Composable
fun RecordingBar(modifier: Modifier = Modifier, onGlass: (androidx.compose.ui.geometry.Rect) -> Unit = {},
                 currentNoteId: String? = null, onAttach: () -> Unit = {}) {
    Column(
        modifier.fillMaxWidth().padding(horizontal = StySize.space3, vertical = StySize.space2) // floats off the edges
            .onGloballyPositioned { onGlass(it.boundsInRoot()) } // where RecordingFullView grows from and shrinks back to
            // Grown into the full view, the bar keeps its place under it, unseen.
            .graphicsLayer { alpha = if (AudireLive.expanded) 0f else 1f }
            // Squarer once the live words show under the row, so the two lines read as one pill.
            .styGlass(androidx.compose.foundation.shape.RoundedCornerShape(if (AudireLive.liveText.isEmpty()) 32.dp else 24.dp))
            .clickable(onClickLabel = "Show full screen") { AudireLive.expanded = true },
    ) { RecordingBarContent(currentNoteId = currentNoteId, onAttach = onAttach) }
}

/**
 * The row the floating pill holds: the red dot, the time and the level, Pause and Stop, and under them the last few seconds
 * as live transcription heard them (a guide: the transcript is made at Stop). No glass of its own: the pill brings it.
 */
@Composable
fun RecordingBarContent(modifier: Modifier = Modifier, currentNoteId: String? = null, onAttach: () -> Unit = {}) {
    val sty = LocalSty.current
    val context = LocalContext.current
    Column(
        modifier.padding(horizontal = StySize.space4, vertical = StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space1),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
            Box(Modifier.size(12.dp).clip(CircleShape).background(if (AudireLive.paused) sty.inkMuted else RECORD_RED))
            Text(if (AudireLive.paused) "Paused" else "Recording", color = sty.ink, fontWeight = FontWeight.SemiBold, maxLines = 1, softWrap = false)
            Text(Audire.clock(AudireLive.elapsedMs), color = sty.inkMuted, maxLines = 1, softWrap = false)
            Box(Modifier.weight(1f).height(8.dp).clip(CircleShape).background(sty.border)) {
                val level by androidx.compose.animation.core.animateFloatAsState(
                    if (AudireLive.paused) 0f else AudireLive.level.coerceIn(0f, 1f), androidx.compose.animation.core.tween(100), label = "level",
                )
                Box(Modifier.fillMaxHeight().fillMaxWidth(level).background(sty.honey))
            }
            RecordCircle(
                if (AudireLive.paused) "Resume recording" else "Pause recording",
                if (AudireLive.paused) "M6 4l14 8-14 8z" else "M6 4h4v16H6zM14 4h4v16h-4z",
                sty.raise.copy(alpha = 0.8f), sty.ink,
            ) { AudireService.pause(context, !AudireLive.paused) }
            RecordCircle("Stop recording", "M6 6h12v12H6z", sty.honey, sty.onHoney) { AudireService.stop(context) }
        }
        if (AudireLive.liveText.isNotEmpty()) {
            Text(Audire.lastWords(AudireLive.liveText, 120), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        // Recording somewhere else while a note is open: the person can move the recording into that note without stopping it.
        if (!AudireLive.starting && !currentNoteId.isNullOrBlank() && AudireLive.note != null) {
            if (AudireLive.note == currentNoteId) {
                Text("Attached to this note", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            } else {
                Text(
                    "Attach to this note", color = sty.onHoney, style = MaterialTheme.typography.labelLarge, maxLines = 1, softWrap = false,
                    modifier = Modifier.clip(androidx.compose.foundation.shape.RoundedCornerShape(99)).background(sty.honey)
                        .clickable(onClickLabel = "Attach the recording to this note", onClick = onAttach)
                        .padding(horizontal = StySize.space3, vertical = StySize.space1),
                )
            }
        }
    }
}

/**
 * The bar standing up in the pill dock: the dot, the time, a meter that fills from the bottom, and the same Pause and Stop.
 * A tap anywhere on it grows the recording to the whole screen.
 */
@Composable
fun RecordingBarVerticalContent(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val level by androidx.compose.animation.core.animateFloatAsState(
        if (AudireLive.paused) 0f else AudireLive.level.coerceIn(0f, 1f), androidx.compose.animation.core.tween(100), label = "level",
    )
    Column(
        modifier.clickable(onClickLabel = "Show full screen") { AudireLive.expanded = true },
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Box(Modifier.size(10.dp).clip(CircleShape).background(if (AudireLive.paused) sty.inkMuted else RECORD_RED))
        Text(Audire.clock(AudireLive.elapsedMs), color = sty.inkMuted, maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelSmall)
        Box(Modifier.width(6.dp).height(52.dp).clip(CircleShape).background(sty.border), contentAlignment = Alignment.BottomCenter) {
            Box(Modifier.fillMaxWidth().fillMaxHeight(level).background(sty.honey))
        }
        RecordCircle(
            if (AudireLive.paused) "Resume recording" else "Pause recording",
            if (AudireLive.paused) "M6 4l14 8-14 8z" else "M6 4h4v16H6zM14 4h4v16h-4z",
            sty.raise.copy(alpha = 0.8f), sty.ink,
        ) { AudireService.pause(context, !AudireLive.paused) }
        RecordCircle("Stop recording", "M6 6h12v12H6z", sty.honey, sty.onHoney) { AudireService.stop(context) }
    }
}

/** The recording's icon buttons: a 34 dp themed squircle inside the 44 dp touch target (every button themed, Dec 19). */
@Composable
private fun RecordCircle(label: String, d: String, face: Color, icon: Color, onClick: () -> Unit) {
    Box(
        Modifier.size(44.dp).clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick).semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) {
        Box(Modifier.size(34.dp).clip(StyShapes.Md).background(face).border(1.dp, LocalSty.current.borderStrong.copy(alpha = if (face == LocalSty.current.honey) 0f else 1f), StyShapes.Md), contentAlignment = Alignment.Center) { SvgIcon(d, icon) }
    }
}

/**
 * What the pill shows between Record being tapped and the microphone really recording: the row it will be
 * ([RecordingBarContent], or standing [RecordingBarVerticalContent]), with grey bars for its words and empty buttons. It
 * cannot be tapped (there is nothing to pause or stop yet).
 */
@Composable
fun RecordingSkeleton(modifier: Modifier = Modifier, vertical: Boolean = false) {
    val sty = LocalSty.current
    val pulse = skeletonPulse()
    val button = @Composable { Box(Modifier.size(44.dp), contentAlignment = Alignment.Center) { Box(Modifier.size(34.dp).clip(StyShapes.Md).background(sty.raise).border(1.dp, sty.border, StyShapes.Md)) } }
    if (vertical) Column(modifier.graphicsLayer { alpha = pulse.value }, horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Box(Modifier.size(10.dp).clip(CircleShape).background(sty.borderStrong))
        SkeletonText("0:00", MaterialTheme.typography.labelSmall)
        Box(Modifier.width(6.dp).height(52.dp).clip(CircleShape).background(sty.border))
        button(); button()
    }
    else Row(modifier.graphicsLayer { alpha = pulse.value }.padding(horizontal = StySize.space4, vertical = StySize.space3), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Box(Modifier.size(12.dp).clip(CircleShape).background(sty.borderStrong))
        SkeletonText("Recording", androidx.compose.material3.LocalTextStyle.current.copy(fontWeight = FontWeight.SemiBold))
        SkeletonText("0:00", androidx.compose.material3.LocalTextStyle.current)
        Box(Modifier.weight(1f).height(8.dp).clip(CircleShape).background(sty.border))
        button(); button()
    }
}

/** The quiet breathing of a page that stands in for itself while it loads; still when motion is off. */
@Composable
internal fun skeletonPulse(): androidx.compose.runtime.State<Float> {
    val low = if (StyA11y.calm(LocalContext.current)) 0.95f else 0.5f
    return rememberInfiniteTransition(label = "skeleton").animateFloat(
        0.95f, low, androidx.compose.animation.core.infiniteRepeatable(androidx.compose.animation.core.tween(700), androidx.compose.animation.core.RepeatMode.Reverse), label = "skeleton",
    )
}

/** A grey bar in the place of words still to come: as tall and as wide as [text] in [style], so nothing moves when they arrive. */
@Composable
internal fun SkeletonText(text: String, style: androidx.compose.ui.text.TextStyle, modifier: Modifier = Modifier) {
    val bar = LocalSty.current.border
    Text(text, modifier.clearAndSetSemantics { }.drawBehind {
        val h = size.height * 0.6f
        drawRoundRect(bar, androidx.compose.ui.geometry.Offset(0f, (size.height - h) / 2), androidx.compose.ui.geometry.Size(size.width, h), androidx.compose.ui.geometry.CornerRadius(4.dp.toPx()))
    }, color = Color.Transparent, style = style, maxLines = 1, softWrap = false)
}

/** Every recording in the notes, newest first, with Record and Audire's settings. */
@OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class)
@Composable
private fun AudireList(sync: SyncCore, ui: LibUi?, lib: Library?, onShow: (String) -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    // As they were last time, until the core has answered.
    val kept = remember { if (TourState.shown != null) null else sync.lastShown("audire") }
    val last = remember { kept?.let { runCatching { sync.recordingsAndFolders(it) }.getOrNull() } }
    var list by remember { mutableStateOf(last?.first) }
    var settings by remember { mutableStateOf<AudireSettings?>(null) }
    var speech by remember { mutableStateOf<SpeechState?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var showSettings by remember { mutableStateOf(false) }
    var notice by remember { mutableStateOf(false) }
    var folders by remember { mutableStateOf(last?.third.orEmpty()) } // "Audire/Work"
    var inFolder by remember { mutableStateOf<String?>(null) } // the folder whose recordings show; null is every recording
    var audireOpen by remember { mutableStateOf(false) }
    var naming by remember { mutableStateOf<String?>(null) } // New folder: the folder it goes in ("Audire" for the top)
    var colouring by remember { mutableStateOf<String?>(null) } // the folder whose colour is being picked
    val unfolded = remember { androidx.compose.runtime.mutableStateListOf<String>() } // folders whose own folders show
    /** The Tabularium's folder at [path] ("Audire/Work"), which holds its colour; null until the library has it. */
    fun libFolder(path: String): Folder? = path.split("/").fold(lib?.root as Folder?) { f, n -> f?.folders?.firstOrNull { it.name == n } }
    var moving by remember { mutableStateOf<AudireListed?>(null) }
    var deleting by remember { mutableStateOf<AudireListed?>(null) }
    var reread by remember { mutableIntStateOf(0) }
    // Press and hold a recording, then drag it onto a folder (or onto "All recordings") to move it there.
    var dragged by remember { mutableStateOf<AudireListed?>(null) }
    var dragFrom by remember { mutableStateOf(androidx.compose.ui.geometry.Offset.Zero) } // where the finger picked it up, in the window
    var dragAt by remember { mutableStateOf(androidx.compose.ui.geometry.Offset.Zero) } // where the finger is now
    val targets = remember { androidx.compose.runtime.mutableStateMapOf<String, androidx.compose.ui.geometry.Rect>() } // folder to its box
    val over = dragged?.let { targets.entries.firstOrNull { e -> e.value.contains(dragAt) }?.key }
    androidx.activity.compose.BackHandler(inFolder != null) { inFolder = null }
    // Read again when a recording was saved, and every few seconds while shown (a transcript or a write-up from another device).
    val tour = TourState.shown // the first-run tour's sample recordings, shown in place of this device's
    LaunchedEffect(AudireLive.changes, reread, tour != null) {
        if (tour != null) {
            val (l, s) = Audire.parseList(tour.audire)
            list = l; settings = s; folders = emptyList(); inFolder = null; error = null
            return@LaunchedEffect
        }
        var misses = 0
        var shown = kept
        while (true) {
            val got = withContext(Dispatchers.IO) {
                runCatching {
                    val json = sync.audireJson()
                    sync.recordingsAndFolders(json).also { if (json != shown) { shown = json; sync.keepShown("audire", json) } }
                }
            }
            val sp = withContext(Dispatchers.IO) { runCatching { sync.speech() } }
            got.onSuccess { (l, s, f) -> list = l; settings = s; folders = f; error = null; misses = 0 }
                // The first asks can come while the core is still opening: the list's skeleton shows, not an error, for a few seconds.
                .onFailure { if (list != null || ++misses > 8) error = it.message }
            sp.onSuccess { speech = it }
            delay(if (list == null && error == null) 400 else if (speech?.download?.over == false) 1000 else 4000)
        }
    }

    var recordKind by remember { mutableStateOf<String?>(null) } // the kind chosen by holding Record, kept through the notice and the permission ask
    fun begin() {
        val kind = recordKind ?: ""
        recordKind = null
        AudireLive.starting = true // the pill shows the recording's place at once, while the microphone opens
        AudireService.start(context, kind = kind, folder = inFolder.orEmpty())
    }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { got ->
        if (got[Manifest.permission.RECORD_AUDIO] == true) begin()
        else Toast.makeText(context, "Styli needs the microphone to record.", Toast.LENGTH_LONG).show()
    }
    // The permission, then the note: a kind chosen before the notice was read is still the one begin() writes the note as.
    fun startRecording() {
        val want = buildList {
            if (context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) add(Manifest.permission.RECORD_AUDIO)
            if (Build.VERSION.SDK_INT >= 33 && context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) add(Manifest.permission.POST_NOTIFICATIONS)
        }
        if (want.isEmpty()) begin() else ask.launch(want.toTypedArray())
    }
    // A kind other than "" and "Meeting" is the person's own voice, and skips the notice. A plain record() clears the kind,
    // so one left over from an earlier, cancelled choice is never reused.
    fun record(kind: String = "") {
        recordKind = kind.ifEmpty { null }
        if ((recordKind == null || recordKind == "Meeting") && speech?.noticeSeen == false) notice = true else startRecording()
    }
    // Hold Record, or the plus menu's Write it as…: the kinds are read on Dispatchers.IO when the dialog is asked for,
    // and it opens once they are here; a failure says so.
    var writeAsLine by remember { mutableStateOf<String?>(null) } // the Write it as dialog's line, once its kinds are being read
    var speakKinds by remember { mutableStateOf<List<SpeakKind>?>(null) }
    fun askWriteAs() { writeAsLine = "Styli can choose for you, or pick a kind yourself." }
    LaunchedEffect(writeAsLine) {
        if (writeAsLine == null) return@LaunchedEffect
        withContext(Dispatchers.IO) { runCatching { sync.speakKinds() } }
            .onSuccess { speakKinds = it }
            .onFailure {
                writeAsLine = null
                Toast.makeText(context, "The kinds to write a recording as couldn't be read. ${it.message ?: ""}".trim(), Toast.LENGTH_LONG).show()
            }
    }

    val pickAudio = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val into = inFolder
        val appCtx = context.applicationContext
        // A thread of its own, not the screen's scope: leaving the tab must not cut a copy short.
        if (uris.isNotEmpty()) Thread({ AudireService.importFiles(appCtx, uris, into) }, "audire-import").start()
    }

    // Asked for by holding Audire in the section bar, once it is known whether the notice was read.
    LaunchedEffect(SectionAsk.record, speech != null) {
        if (!SectionAsk.record || speech == null) return@LaunchedEffect
        SectionAsk.record = false
        record()
    }

    // Select: taps pick recordings instead of opening them. Sort: the order the list shows in, kept between visits.
    var selecting by remember { mutableStateOf(false) }
    var picked by remember { mutableStateOf(setOf<String>()) }
    var deletingPicked by remember { mutableStateOf(false) }
    val sortPrefs = remember { context.getSharedPreferences("styli_audire", android.content.Context.MODE_PRIVATE) }
    var sortBy by remember { mutableIntStateOf(sortPrefs.getInt("sort", 0)) }
    fun shownNow(): List<AudireListed> = list.orEmpty().filter { Audire.folderOf(it, folders) == (inFolder ?: "") && it.note != AudireLive.note }
    // One row beside the title, the same four places in both modes: help, Select (Select all while selecting), the plus
    // (the trash while selecting) and Record (Done while selecting), so nothing jumps when selecting starts or ends.
    // Nothing recorded yet: Brayden's empty Audire in place of the page, its Record Audio starting a recording as Record does.
    val bare = list?.isEmpty() == true && folders.isEmpty() && tour == null && AudireLive.note == null && !AudireLive.starting && !showSettings && AudireLive.finishing.isEmpty()
    if (!bare) Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text("Audire", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge, maxLines = 1, softWrap = false, overflow = TextOverflow.Ellipsis)
        HelpButton(2, "Audire")
        if (selecting) {
            val can = shownNow().map { it.note }
            val all = can.isNotEmpty() && picked.containsAll(can)
            OutlinedButton({ picked = if (all) emptySet() else can.toSet() }, enabled = can.isNotEmpty()) { SteadyText("Select all", listOf("Select all", "Select")) }
            Box(
                Modifier.size(width = 40.dp, height = StySize.touch).alpha(if (picked.isEmpty()) 0.4f else 1f).clip(StyShapes.Md)
                    .background(sty.danger.copy(alpha = 0.14f)).border(1.dp, sty.danger.copy(alpha = 0.35f), StyShapes.Md)
                    .clickable(enabled = picked.isNotEmpty(), role = androidx.compose.ui.semantics.Role.Button) { deletingPicked = true }
                    .semantics { contentDescription = "Delete the selected recordings everywhere" },
                contentAlignment = Alignment.Center,
            ) { StyIcon(Ic.TRASH, sty.danger, 18.dp) }
            Button({ selecting = false; picked = emptySet() }) { SteadyText("Done", listOf("Done", "Record", "Starting")) }
        } else {
            OutlinedButton({ selecting = true; picked = emptySet() }, enabled = tour == null && !list.isNullOrEmpty()) { SteadyText("Select", listOf("Select all", "Select")) }
            // Beside Record: a new folder, Audire's own settings, and bringing in audio files from elsewhere.
            // A narrow squircle, no wider than the trash that takes its place, so the title keeps its room.
            Box {
                var adding by remember { mutableStateOf(false) }
                Box(
                    Modifier.size(width = 40.dp, height = StySize.touch).stySoft(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button) { adding = true }
                        .semantics { contentDescription = "Add" },
                    contentAlignment = Alignment.Center,
                ) { StyIcon(Ic.PLUS, sty.ink, 18.dp) }
                DropdownMenu(adding, { adding = false }) {
                    DropdownMenuItem({ Text("Write it as…") }, { adding = false; askWriteAs() }, enabled = AudireLive.note == null && !AudireLive.starting)
                    DropdownMenuItem({ Text(inFolder?.let { "New folder in ${Audire.folderName(it)}" } ?: "New folder") }, { adding = false; naming = inFolder ?: "Audire" }, enabled = list != null)
                    DropdownMenuItem({ Text("Audire settings") }, { adding = false; showSettings = true })
                    DropdownMenuItem({ Text("Import audio files") }, { adding = false; pickAudio.launch(AUDIO_TYPES) }, enabled = list != null)
                }
            }
            // The mic, the screen's one honey button: tap to record, hold to choose what the recording is written up as.
            // Faded when a recording can't start, as Record was; the tour's layer over it takes every touch, as for Record.
            Box(
                Modifier.size(width = 52.dp, height = 44.dp).alpha(if (AudireLive.note == null && !AudireLive.starting) 1f else 0.4f)
                    .tourTarget("audire.record").clip(StyShapes.Md).background(sty.honey)
                    .combinedClickable(
                        enabled = AudireLive.note == null && !AudireLive.starting, role = androidx.compose.ui.semantics.Role.Button,
                        onClickLabel = "Record", onLongClickLabel = "Write it as", onLongClick = { askWriteAs() },
                    ) { record() }
                    .semantics { contentDescription = if (AudireLive.starting) "Starting" else "Record" },
                contentAlignment = Alignment.Center,
            ) { SvgIcon(Icons24.MIC, sty.onHoney, 24.dp) }
        }
    }
    if (selecting) Text(if (picked.isEmpty()) "Tap recordings to select them" else if (picked.size == 1) "1 recording selected" else "${picked.size} recordings selected",
        color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    if (deletingPicked) AlertDialog(
        onDismissRequest = { deletingPicked = false },
        title = { Text(if (picked.size == 1) "Delete 1 recording everywhere?" else "Delete ${picked.size} recordings everywhere?") },
        text = { Text("The notes, their audio and their transcripts go to the trash on this device and, when they sync, on the atrium and your other devices. You can bring them back from the trash.") },
        confirmButton = {
            Button({
                val ids = picked.toList()
                deletingPicked = false; selecting = false; picked = emptySet()
                list = list?.filter { it.note !in ids } // the list believes it at once; the reread sets it straight
                scope.launch {
                    var done = 0; var why: String? = null
                    for (id in ids) withContext(Dispatchers.IO) { runCatching { sync.deleteRecordingNote(id) } }.onSuccess { done++ }.onFailure { why = it.message }
                    reread++
                    val msg = if (why != null) "${ids.size - done} of ${ids.size} recordings couldn't be deleted: $why" else if (done == 1) "1 recording went to the trash." else "$done recordings went to the trash."
                    if (ui != null) ui.say(msg) else Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
                }
            }, colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = Color.White)) { Text("Delete everywhere") }
        },
        dismissButton = { TextButton({ deletingPicked = false }) { Text("Cancel") } },
    )
    if (showSettings) Row(verticalAlignment = Alignment.CenterVertically) {
        Text("Audire settings", Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.titleMedium)
        OutlinedButton({ showSettings = false }) { Text("Done") }
    }
    if (notice) AlertDialog(
        onDismissRequest = { notice = false },
        title = { Text("Let people know you're recording") },
        text = { Text("Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices.") },
        confirmButton = {
            Button({
                notice = false
                scope.launch { withContext(Dispatchers.IO) { runCatching { sync.audireNoticeSeen() } }; speech = speech?.copy(noticeSeen = true); startRecording() }
            }) { Text("Record") }
        },
        dismissButton = {
            TextButton({
                context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText("Audire", CHAT_LINE))
                Toast.makeText(context, "Copied: $CHAT_LINE", Toast.LENGTH_SHORT).show()
            }) { Text("Copy a line for the chat") }
            TextButton({ notice = false }) { Text("Cancel") }
        },
    )
    val writeLine = writeAsLine
    val kinds = speakKinds
    if (writeLine != null && kinds != null) WriteItAs(
        kinds, writeLine, "Start recording",
        onDismiss = { writeAsLine = null },
        onPick = { kind -> writeAsLine = null; record(kind) },
    )

    if (showSettings) { AudireSettingsPanel(sync, settings, speech) { s, sp -> settings = s ?: settings; speech = sp ?: speech }; return }

    // Whether recordings are written up by themselves, in the page's head as on the iPhone (it was in Audire's settings).
    if (!bare && list != null) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text("Write recordings up by themselves", color = sty.ink, style = MaterialTheme.typography.labelLarge)
            Text("When off, a recording is written up only when you tap Write it up. It runs on your atrium, or on this device with the on-device model in Settings, On-device AI.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        }
        Switch(settings?.tapOnly == false, { on ->
            settings = settings?.copy(tapOnly = !on) // it moves at once; the reread sets it straight
            scope.launch {
                withContext(Dispatchers.IO) { runCatching { sync.setAudireTapOnly(!on) } }.onFailure { Toast.makeText(context, it.message ?: "That didn't change", Toast.LENGTH_LONG).show() }
                reread++
            }
        }, Modifier.semantics { contentDescription = "Write recordings up by themselves" }, enabled = settings != null && tour == null, colors = styleSwitchColors())
    }
    if (speech != null && speech?.model.isNullOrEmpty()) Text(
        "Download a speech model in Settings to transcribe here. Recordings are kept until then.",
        Modifier.clip(StyShapes.Md).background(sty.honeyTint).padding(StySize.space3).fillMaxWidth(), color = sty.honeyText,
    )
    error?.let { Text(it, color = sty.danger) }
    fun say(text: String, onUndo: (() -> Unit)? = null) {
        if (ui != null) ui.say(text, onUndo) else Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    }
    fun act(what: String, f: () -> Unit) = scope.launch {
        withContext(Dispatchers.IO) { runCatching(f) }.onFailure { say("$what ${it.message ?: ""}".trim()) }
        reread++
    }
    fun moveRecording(r: AudireListed, to: String) {
        val prev = Audire.folderOf(r, folders)
        val fromFolder = prev.ifEmpty { "Audire" }
        val toLabel = if (to == "Audire") "Audire" else Audire.folderName(to)
        scope.launch {
            val res = withContext(Dispatchers.IO) { runCatching { sync.moveNote(r.note, to) } }
            reread++
            res.onFailure { say("That recording couldn't be moved. ${it.message ?: ""}".trim()) }
                .onSuccess {
                    say("\"${r.title}\" moved to $toLabel.") {
                        scope.launch {
                            val undoRes = withContext(Dispatchers.IO) { runCatching { sync.moveNote(r.note, fromFolder) } }
                            reread++
                            undoRes.onFailure { say("Could not undo move. ${it.message ?: ""}".trim()) }
                        }
                    }
                }
        }
    }
    naming?.let { parent ->
        NewFolderDialog({ naming = null }) { name, color ->
            if (Library.taken(name, Audire.children(parent, folders).map { Audire.folderName(it) })) {
                say("\"${name.trim()}\" already exists here. Try another name."); return@NewFolderDialog
            }
            naming = null
            if (parent == "Audire") audireOpen = true else if (parent !in unfolded) unfolded.add(parent)
            val l = lib
            if (l != null && ui != null) { // through the Tabularium's library, which keeps the colour
                ui.attempt(context, "make the folder") { l.newFolder(name, color, l.folderAtPath(parent)) }
                reread++
            } else act("That folder couldn't be made.") { sync.makeAudireFolder(parent, name) }
        }
    }
    colouring?.let { f ->
        AlertDialog(
            onDismissRequest = { colouring = null }, title = { Text("Colour for \"${Audire.folderName(f)}\"") },
            text = { Swatches(libFolder(f)?.color) { c -> colouring = null; libFolder(f)?.color = c; ui?.changed() } },
            confirmButton = {}, dismissButton = { TextButton({ colouring = null }) { Text("Cancel") } },
        )
    }
    moving?.let { r ->
        val l = lib
        val top = libFolder("Audire")
        if (l == null || top == null) { moving = null; say("The Audire folder isn't ready yet. Try again in a moment.") }
        else MoveDialog(l, null, { moving = null }, top = top, topName = "Audire") { f -> moving = null; moveRecording(r, l.path(f).joinToString("/")) }
    }
    deleting?.let { r ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("Delete \"${r.title}\" everywhere?") },
            text = { Text("The note, its audio and its transcript go to the trash on this device and, when they sync, on the atrium and your other devices. You can bring them back from the trash.") },
            confirmButton = {
                Button(
                    { deleting = null; act("That recording couldn't be deleted.") { sync.deleteRecordingNote(r.note) } },
                    colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = Color.White),
                ) { Text("Delete everywhere") }
            },
            dismissButton = { TextButton({ deleting = null }) { Text("Cancel") } },
        )
    }
    val loading = list == null
    val l = list.orEmpty()
    when {
        list == null && error != null -> Unit
        bare -> {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2, Alignment.End)) {
                OutlinedButton({ pickAudio.launch(AUDIO_TYPES) }) { Text("Import audio files") }
                HelpButton(2, "Audire")
            }
            EmptyPage(EmptyCards.Kind.AUDIRE, Modifier.aboveBar(), onRecord = { record() })
        }
        !loading && l.isEmpty() && folders.isEmpty() && AudireLive.finishing.isEmpty() -> Text("No recordings yet. Record makes a note in the Audire folder and keeps the audio and its transcript in it.", color = sty.inkMuted)
        else -> {
            val rootCount = l.count { Audire.folderOf(it, folders).isEmpty() }
            val hasSubs = folders.isNotEmpty()
            val turn by androidx.compose.animation.core.animateFloatAsState(
                if (audireOpen) 90f else 0f,
                androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMedium),
                label = "audire folder arrow",
            )
            // Compact folder tree matching FolderPanel and MoveDialog: only the root Audire folder shows by default.
            Column(
                Modifier.fillMaxWidth().clip(StyShapes.Lg).background(sty.sidebar).border(1.dp, sty.edge, StyShapes.Lg).padding(StySize.space2),
            ) {
                DisposableEffect(Unit) { onDispose { targets.remove("Audire") } }
                val rootSelected = inFolder == null
                Row(
                    Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                        .onGloballyPositioned { targets["Audire"] = it.boundsInRoot() }
                        .background(if (over == "Audire" || rootSelected) sty.honeyTint else Color.Transparent)
                        .then(if (over == "Audire") Modifier.border(2.dp, sty.honeyText, StyShapes.Md) else Modifier)
                        .clickable { inFolder = null }
                        .padding(end = StySize.space2),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Box(
                        Modifier.size(StySize.touch).clip(StyShapes.Md)
                            .clickable(enabled = hasSubs) { audireOpen = !audireOpen }
                            .rotate(turn),
                        contentAlignment = Alignment.Center,
                    ) { if (hasSubs) StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp) }
                    FolderIcon(sty.honey, Modifier.size(width = 24.dp, height = 19.dp))
                    Text("Audire", Modifier.padding(start = StySize.space2).weight(1f), color = if (rootSelected) sty.honeyText else sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
                    if (loading) SkeletonText("12", MaterialTheme.typography.bodySmall) else Text("$rootCount", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                }
                // The folders inside [parent], each with its own when unfolded: the sidebar's look, a step in per level.
                @Composable
                fun Rows(parent: String, depth: Int) {
                    for (f in Audire.children(parent, folders)) {
                        val count = l.count { Audire.folderOf(it, folders) == f }
                        val selected = inFolder == f
                        val kids = Audire.children(f, folders).isNotEmpty()
                        val open = f in unfolded
                        var menu by remember(f) { mutableStateOf(false) }
                        DisposableEffect(f) { onDispose { targets.remove(f) } }
                        Box {
                            Row(
                                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                                    .onGloballyPositioned { targets[f] = it.boundsInRoot() }
                                    .background(if (over == f || selected) sty.honeyTint else Color.Transparent)
                                    .then(if (over == f) Modifier.border(2.dp, sty.honeyText, StyShapes.Md) else Modifier)
                                    .combinedClickable(onLongClick = { menu = true }) { inFolder = f }
                                    .padding(start = (20 * depth).dp, end = StySize.space2),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Box(
                                    Modifier.size(StySize.touch).clip(StyShapes.Md).clickable(enabled = kids) { if (open) unfolded.remove(f) else unfolded.add(f) }
                                        .rotate(if (open) 90f else 0f),
                                    contentAlignment = Alignment.Center,
                                ) { if (kids) StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp) }
                                FolderIcon(libFolder(f)?.color?.let { Color(it) } ?: sty.borderStrong, Modifier.size(width = 24.dp, height = 19.dp))
                                Text(Audire.folderName(f), Modifier.padding(start = StySize.space2).weight(1f), color = if (selected) sty.honeyText else sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
                                Text("$count", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                            }
                            DropdownMenu(menu, { menu = false }) {
                                DropdownMenuItem({ Text("New folder inside") }, { menu = false; naming = f })
                                DropdownMenuItem({ Text("Change colour") }, { menu = false; colouring = f }, enabled = libFolder(f) != null)
                            }
                        }
                        if (kids) Reveal(open) { Rows(f, depth + 1) }
                    }
                }
                if (hasSubs) Reveal(audireOpen) { Rows("Audire", 1) }
            }
            val sorts = listOf("Newest first", "Oldest first", "Name", "Longest first", "Shortest first")
            val shown = l.filter { Audire.folderOf(it, folders) == (inFolder ?: "") }.let { f ->
                when (sortBy) {
                    1 -> f.sortedBy { it.made }
                    2 -> f.sortedWith { a, b -> java.text.Collator.getInstance().compare(a.title, b.title) }
                    3 -> f.sortedByDescending { it.lengthMs }
                    4 -> f.sortedBy { it.lengthMs }
                    else -> f.sortedByDescending { it.made }
                }
            }
            // Under the folders, over the list: the list's name on the left and its order on the right, as a quiet pill menu.
            Row(Modifier.fillMaxWidth().padding(top = StySize.space2).tourTarget("audire.sort"), verticalAlignment = Alignment.CenterVertically) {
                Text(inFolder?.let { Audire.folderName(it) } ?: "All recordings", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont,
                    style = MaterialTheme.typography.titleLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Box {
                    var sortOpen by remember { mutableStateOf(false) }
                    Row(
                        Modifier.heightIn(min = 34.dp).stySoft(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button) { sortOpen = true }
                            .semantics { contentDescription = "Sort by, ${sorts[sortBy.coerceIn(0, sorts.lastIndex)]}" }
                            .padding(horizontal = StySize.space3),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        Text(sorts[sortBy.coerceIn(0, sorts.lastIndex)], color = sty.ink, style = MaterialTheme.typography.labelLarge, maxLines = 1)
                        Box(Modifier.rotate(90f)) { StyIcon(Ic.CHEVRON, sty.inkMuted, 12.dp) }
                    }
                    DropdownMenu(sortOpen, { sortOpen = false }) {
                        sorts.forEachIndexed { i, label ->
                            DropdownMenuItem({ Text(if (i == sortBy) "$label  \u2713" else label) }, {
                                sortOpen = false; sortBy = i; sortPrefs.edit().putInt("sort", i).apply()
                            })
                        }
                    }
                }
            }
            // Room at the end for the section pill, so the last recording is never under it.
            LazyColumn(Modifier.tourTarget("audire.list"), verticalArrangement = Arrangement.spacedBy(StySize.space2), contentPadding = androidx.compose.foundation.layout.PaddingValues(start = StySize.space1, end = StySize.space1, top = StySize.space1, bottom = 110.dp)) { // room for the soft shadows
                if (inFolder != null && shown.isEmpty()) item { Text("Nothing in this folder yet. Long press a recording to move it here, or drag it onto this folder.", color = sty.inkMuted) }
                // A recording that has just stopped is saved before its note can be listed: a skeleton row holds its place.
                if (inFolder == null) items(AudireLive.finishing.filter { id -> l.none { it.note == id } }, key = { "finishing/$it" }) {
                    CardSkeleton("A recording being saved", "Recording of today", Modifier.animateItem()) { Text("Saving", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
                }
                // Until they are read, the page is its own skeleton: its folders and order as they are, and cards for the recordings.
                if (loading) items(4) { i ->
                    CardSkeleton(if (i == 0) "Reading the recordings" else "", listOf("Meeting with the team", "Lecture", "Ideas for the garden", "Voice note")[i]) { SkeletonText("Written up", MaterialTheme.typography.bodySmall) }
                }
                items(shown, key = { it.note + "/" + it.audio }) { r ->
                    val origin = remember { floatArrayOf(0f, 0f) }
                    val lifted = dragged === r
                    // Lifting and letting go spring (Apple's feel, as the iPhone's system drag): it grows, and goes back to its place, smoothly.
                    val lift by androidx.compose.animation.core.animateFloatAsState(if (lifted) 1f else 0f, androidx.compose.animation.core.spring(dampingRatio = 0.8f), label = "lift")
                    val lastOff = remember { floatArrayOf(0f, 0f) }
                    val home = remember { androidx.compose.animation.core.Animatable(androidx.compose.ui.geometry.Offset.Zero, androidx.compose.ui.geometry.Offset.VectorConverter) }
                    LaunchedEffect(lifted) {
                        if (!lifted && (lastOff[0] != 0f || lastOff[1] != 0f)) {
                            home.snapTo(androidx.compose.ui.geometry.Offset(lastOff[0], lastOff[1])); lastOff[0] = 0f; lastOff[1] = 0f
                            home.animateTo(androidx.compose.ui.geometry.Offset.Zero, androidx.compose.animation.core.spring(dampingRatio = 0.8f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow))
                        }
                    }
                    SwipeRow(Modifier.animateItem(), enabled = !selecting, onMove = { moving = r }, onDelete = { deleting = r }) {
                        Row(
                            Modifier.fillMaxWidth().zIndex(if (lifted || home.isRunning) 1f else 0f)
                                .onGloballyPositioned { val p = it.positionInRoot(); origin[0] = p.x; origin[1] = p.y }
                                // Picked up, the row follows the finger, a little larger, until it is let go over a folder.
                                .graphicsLayer {
                                    val o = if (lifted) dragAt - dragFrom else home.value
                                    translationX = o.x; translationY = o.y; scaleX = 1f + 0.03f * lift; scaleY = scaleX
                                }
                                .styDepth(if (lifted) Depth.Card else Depth.Raised, StyShapes.Md).clip(StyShapes.Md).background(sty.surface).border(1.dp, sty.edge, StyShapes.Md)
                                .then(if (selecting && r.note in picked) Modifier.border(2.dp, sty.honeyText, StyShapes.Md) else Modifier)
                                .then(if (r === shown.firstOrNull()) Modifier.tourTarget("audire.row") else Modifier)
                                .semantics {
                                    onClick(if (selecting) "Select" else "Open") { if (selecting) { picked = if (r.note in picked) picked - r.note else picked + r.note } else onShow(r.note); true }
                                    if (!selecting) onLongClick("Move to a folder") { moving = r; true }
                                    selected = selecting && r.note in picked
                                }
                                .pointerInput(r.note, selecting) { detectTapGestures(onTap = {
                                    if (selecting) { if (r.note != AudireLive.note) picked = if (r.note in picked) picked - r.note else picked + r.note } else onShow(r.note)
                                }) }
                                .pointerInput(r.note, selecting) {
                                    if (selecting) return@pointerInput
                                    var travel = 0f
                                    detectDragGesturesAfterLongPress(
                                        onDragStart = { off ->
                                            travel = 0f
                                            dragFrom = androidx.compose.ui.geometry.Offset(origin[0], origin[1]) + off; dragAt = dragFrom; dragged = r
                                        },
                                        onDrag = { change, amount -> change.consume(); dragAt += amount; travel += amount.getDistance(); (dragAt - dragFrom).let { lastOff[0] = it.x; lastOff[1] = it.y } },
                                        onDragEnd = {
                                            val to = targets.entries.firstOrNull { e -> e.value.contains(dragAt) }?.key
                                            dragged = null
                                            val here = Audire.folderOf(r, folders).ifEmpty { "Audire" }
                                            if (travel < 24f) moving = r // held and let go without moving: the Move dialog, as before
                                            else if (to != null && to != here) moveRecording(r, to)
                                        },
                                        onDragCancel = { dragged = null },
                                    )
                                }
                                .padding(StySize.space3),
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
                        ) {
                            if (selecting) SelectHex(r.note in picked, Modifier) else StyIcon(Ic.MIC, sty.inkMuted, 20.dp)
                            // A note still being made (saved, transcribed or written up) shows the skeleton in place of its name and
                            // details, so the finished row settles in rather than popping in.
                            androidx.compose.animation.Crossfade(AudireLive.working[r.note] != null || r.state == "filling", Modifier.weight(1f), animationSpec = androidx.compose.animation.core.tween(300), label = "row being made") { making ->
                                if (making) RowSkeleton() else Column {
                                    Text(r.title, color = sty.ink, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    val when_ = if (r.made > 0) DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(r.made)) else ""
                                    val bits = listOfNotNull(when_.ifEmpty { null }, Audire.clock(r.lengthMs), if (!r.hasAudio) "Audio not on this device" else null)
                                    Text(bits.joinToString(" · "), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                }
                            }
                            Text(AudireLive.working[r.note] ?: Audire.stateWords(r.state), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                        }
                    }
                }
            }
        }
    }
}

/** A row's name and details while its note is still being made: the two lines they will be, as grey bars. */
@Composable
private fun RowSkeleton(modifier: Modifier = Modifier, title: String = "Recording of today") {
    val pulse = skeletonPulse()
    Column(modifier.graphicsLayer { alpha = pulse.value }) {
        SkeletonText(title, MaterialTheme.typography.titleMedium)
        SkeletonText("Jan 2, 2027 2:06 PM · 12:34", MaterialTheme.typography.bodySmall)
    }
}

/** A recording's card before the recordings are read (its own shape), or one being saved, which says so in [state]. */
@Composable
private fun CardSkeleton(says: String, title: String, modifier: Modifier = Modifier, state: @Composable () -> Unit) {
    val sty = LocalSty.current
    Row(
        modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Md).clip(StyShapes.Md).background(sty.surface).border(1.dp, sty.edge, StyShapes.Md)
            .semantics { contentDescription = says }.padding(StySize.space3),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        StyIcon(Ic.MIC, sty.inkMuted, 20.dp)
        RowSkeleton(Modifier.weight(1f), title)
        state()
    }
}

/** A row that slides left to show Delete and right to show Move; a long slide asks at once. Both ask before anything goes. */
@Composable
private fun SwipeRow(modifier: Modifier = Modifier, enabled: Boolean, onMove: () -> Unit, onDelete: () -> Unit, content: @Composable () -> Unit) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val offset = remember { androidx.compose.animation.core.Animatable(0f) }
    val reveal = with(androidx.compose.ui.platform.LocalDensity.current) { 104.dp.toPx() }
    LaunchedEffect(enabled) { if (!enabled) offset.animateTo(0f) }
    Box(modifier.fillMaxWidth()) {
        val under = offset.value
        if (under != 0f) Box(
            Modifier.matchParentSize().clip(StyShapes.Md).background(if (under < 0f) sty.danger else sty.honey)
                .clickable { scope.launch { offset.animateTo(0f) }; if (under < 0f) onDelete() else onMove() }.padding(horizontal = StySize.space4),
            contentAlignment = if (under < 0f) Alignment.CenterEnd else Alignment.CenterStart,
        ) { Text(if (under < 0f) "Delete" else "Move", color = if (under < 0f) Color.White else sty.onHoney, style = MaterialTheme.typography.titleMedium) }
        Box(
            Modifier.offset { androidx.compose.ui.unit.IntOffset(offset.value.toInt(), 0) }.pointerInput(enabled) {
                if (!enabled) return@pointerInput
                detectHorizontalDragGestures(
                    onDragEnd = {
                        scope.launch {
                            val at = offset.value
                            when {
                                kotlin.math.abs(at) > reveal * 1.8f -> { offset.animateTo(0f); if (at < 0f) onDelete() else onMove() }
                                kotlin.math.abs(at) > reveal / 2 -> offset.animateTo(if (at < 0f) -reveal else reveal)
                                else -> offset.animateTo(0f)
                            }
                        }
                    },
                    onDragCancel = { scope.launch { offset.animateTo(0f) } },
                ) { change, dx -> change.consume(); scope.launch { offset.snapTo((offset.value + dx).coerceIn(-reveal * 2.5f, reveal * 2.5f)) } }
            },
        ) { content() }
    }
}

/** Settings, Audire: the speech model. */
@Composable
private fun AudireSettingsPanel(sync: SyncCore, settings: AudireSettings?, speech: SpeechState?, changed: (AudireSettings?, SpeechState?) -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    fun act(f: () -> Unit) = scope.launch {
        withContext(Dispatchers.IO) { runCatching { f() } }.onFailure { Toast.makeText(context, it.message ?: "That didn't work", Toast.LENGTH_LONG).show() }
        val s = withContext(Dispatchers.IO) { runCatching { sync.recordings().second }.getOrNull() }
        val sp = withContext(Dispatchers.IO) { runCatching { sync.speech() }.getOrNull() }
        changed(s, sp)
    }
    LazyColumn(verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
        item { Text("Speech model", color = sty.ink, style = MaterialTheme.typography.titleMedium) }
        item { Text("Transcribing runs on this device with a whisper model, downloaded once. Downloading it sends nothing of yours anywhere.", color = sty.inkMuted) }
        val dl = speech?.download
        items(speech?.models.orEmpty(), key = { it.key }) { m ->
            Row(
                Modifier.fillMaxWidth().clip(StyShapes.Md).background(sty.surface).border(1.dp, if (m.inUse) sty.honey else sty.border, StyShapes.Md).padding(StySize.space3),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
            ) {
                Column(Modifier.weight(1f)) {
                    Text(m.key, color = sty.ink, fontWeight = FontWeight.SemiBold)
                    Text("${m.about} · ${Audire.size(m.size)}", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    if (dl != null && dl.key == m.key && !dl.over) {
                        LinearProgressIndicator({ if (dl.size > 0) dl.done.toFloat() / dl.size else 0f }, Modifier.fillMaxWidth().padding(top = StySize.space1))
                    }
                    if (dl != null && dl.key == m.key && dl.error.isNotEmpty()) Text(dl.error, color = sty.danger, style = MaterialTheme.typography.bodySmall)
                }
                when {
                    m.inUse -> Text("In use", color = sty.honeyText)
                    m.here -> OutlinedButton({ act { sync.useSpeechModel(m.key) } }) { Text("Use") }
                    dl != null && !dl.over -> Text(if (dl.key == m.key) "Downloading" else "", color = sty.inkMuted)
                    else -> OutlinedButton({ act { sync.downloadSpeechModel(m.key) } }) { Text("Download") }
                }
            }
        }
    }
}

/** One note's recordings: the player, the transcript (a tap plays from that line), its speakers, and Write it up. */
@Composable
private fun AudireNoteView(sync: SyncCore, ui: LibUi?, lib: Library?, id: String, onBack: () -> Unit, onOpen: (String) -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var note by remember { mutableStateOf<AudireNote?>(null) }
    var error by remember { mutableStateOf<String?>(null) }
    var which by remember(id) { mutableIntStateOf(0) }
    var askReplace by remember { mutableStateOf<String?>(null) } // the kind picked, held while the replace ask is answered
    var naming by remember { mutableStateOf(false) } // the recording's own name
    var hasModel by remember { mutableStateOf(true) }
    // Write it as…: the kinds are read on Dispatchers.IO when the dialog is asked for, and it opens once they are here.
    var writeAsLine by remember { mutableStateOf<String?>(null) } // the Write it as dialog's line, once its kinds are being read
    var speakKinds by remember { mutableStateOf<List<SpeakKind>?>(null) }
    LaunchedEffect(writeAsLine) {
        if (writeAsLine == null) return@LaunchedEffect
        withContext(Dispatchers.IO) { runCatching { sync.speakKinds() } }
            .onSuccess { speakKinds = it }
            .onFailure {
                writeAsLine = null
                Toast.makeText(context, "The kinds to write this recording as couldn't be read. ${it.message ?: ""}".trim(), Toast.LENGTH_LONG).show()
            }
    }
    LaunchedEffect(id, AudireLive.changes) {
        // The made-up note of CI's screenshots (Shots.kt) is never asked of the core.
        if (id == SAMPLE_AUDIRE) { note = Audire.parseNote(SAMPLE_AUDIRE_JSON); return@LaunchedEffect }
        while (true) {
            val got = withContext(Dispatchers.IO) { runCatching { sync.recordingsOf(id) } }
            got.onSuccess { note = it; error = null }.onFailure { error = it.message }
            hasModel = withContext(Dispatchers.IO) { runCatching { sync.speech().model.isNotEmpty() }.getOrDefault(true) }
            delay(4000)
        }
    }
    fun act(f: () -> Unit) = scope.launch {
        withContext(Dispatchers.IO) { runCatching { f() } }.onFailure { Toast.makeText(context, it.message ?: "That didn't work", Toast.LENGTH_LONG).show() }
        if (id != SAMPLE_AUDIRE) withContext(Dispatchers.IO) { runCatching { sync.recordingsOf(id) } }.onSuccess { note = it }
    }
    val n = note
    val rec = n?.recordings?.getOrNull(which)
    // Landscape, or any screen much wider than tall: the transcript on the left and the player, speakers and the note's
    // buttons in a fixed panel on the right (AudireView.swift's wide layout), instead of a pill stretched along the bottom.
    androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxSize()) {
    val wide = maxWidth >= 600.dp && maxWidth > maxHeight * 1.15f
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
    // The back arrow, and the name centred over the screen; a tap on the name renames the recording and its note (AudireView.swift).
    Box(Modifier.fillMaxWidth().heightIn(min = 44.dp)) {
        Text(
            rec?.listed?.title ?: "Recording",
            Modifier.align(Alignment.Center).padding(horizontal = 52.dp).clickable(enabled = rec != null) { naming = true },
            color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall, maxLines = 1, overflow = TextOverflow.Ellipsis,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        Box(
            Modifier.align(Alignment.CenterStart).size(44.dp).clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onBack)
                .semantics { contentDescription = "Back" },
            contentAlignment = Alignment.Center,
        ) { SvgIcon("M15 18l-6-6 6-6", sty.ink) }
    }
    askReplace?.let { kind ->
        AlertDialog(
            onDismissRequest = { askReplace = null },
            title = { Text("Replace the written-up notes?") },
            text = { Text("You've changed this note since it was written up. Writing it again replaces that text; your version is kept in the note's history, and the recording stays.") },
            confirmButton = { Button({ askReplace = null; act { sync.writeAs(id, kind, true) } }) { Text("Replace") } },
            dismissButton = { TextButton({ askReplace = null }) { Text("Cancel") } },
        )
    }
    val writeLine = writeAsLine
    val kinds = speakKinds
    if (writeLine != null && kinds != null) WriteItAs(
        kinds, writeLine, "Write it up",
        recommended = n?.best ?: "", current = n?.writtenAs ?: "",
        onDismiss = { writeAsLine = null },
        onPick = { kind ->
            writeAsLine = null
            val nn = n
            if (nn != null) { if (nn.edited) askReplace = kind else act { sync.writeAs(id, kind, false) } }
        },
    )
    if (naming && rec != null) {
        var name by remember { mutableStateOf(rec.listed.title) }
        val bad = name.isNotBlank() && !isPortableName(name.trim())
        AlertDialog(
            onDismissRequest = { naming = false },
            title = { Text("Rename recording") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                    Text("This renames its note too. The audio and the transcript stay as they are.", color = sty.inkMuted)
                    OutlinedTextField(name, { name = it }, singleLine = true, label = { Text("Name") }, isError = bad, supportingText = if (bad) { { Text(WINDOWS_NAME_HINT) } } else null)
                }
            },
            confirmButton = {
                Button({ naming = false; act { sync.renameNote(id, name.trim()) } }, enabled = name.isNotBlank() && !bad) { Text("Rename") }
            },
            dismissButton = { TextButton({ naming = false }) { Text("Cancel") } },
        )
    }
    error?.let { Text(it, color = sty.danger) }
    val player = rec?.let { rememberPlayer(sync, id, it.listed) }
    val todos = remember(n?.filled, rec?.listed?.path, ui?.version) {
        if (n == null || rec == null || !n.filled || lib == null) emptyList()
        else fileAtPath(lib, rec.listed.path)?.disk?.let { d ->
            val md = if (d.isDirectory) java.io.File(d, "note.md") else d
            runCatching { audireActionItems(md.readText()) }.getOrDefault(emptyList())
        }.orEmpty()
    }
    val summary = remember(wide, n?.filled, n?.filling, rec?.listed?.path, ui?.version) {
        if (!wide || n == null || rec == null || !n.filled || lib == null) ""
        else fileAtPath(lib, rec.listed.path)?.disk?.let { d ->
            val md = if (d.isDirectory) java.io.File(d, "note.md") else d
            runCatching { audireSummary(md.readText()) }.getOrDefault("")
        }.orEmpty()
    }
    val audioNote: String? = rec?.let {
        when {
            player != null -> null
            !it.listed.hasAudio -> "The audio of this recording was removed. Its transcript stays."
            it.listed.lengthMs == 0L -> "The audio of this recording isn't on this device yet."
            else -> "Reading the audio…"
        }
    }
    @Composable fun AddTodos() {
        if (rec != null && todos.isNotEmpty()) OutlinedButton({
            act {
                CoreCards(id).put(NoteCard("", NoteCards.TODO, "Action items", todos.map { CardItem(false, it) }), -1)
                ui?.say("Added ${todos.size} ${if (todos.size == 1) "to-do" else "to-dos"} to this note.")
            }
        }, Modifier.then(if (wide) Modifier.fillMaxWidth() else Modifier)) { Text("Add as to-dos") }
    }
    @Composable fun WriteAsButton() {
        if (n != null && n.recordings.any { it.cues.isNotEmpty() }) Button(
            // CI's made-up note (Shots.kt) is never asked of the core.
            { if (id != SAMPLE_AUDIRE) writeAsLine = "Written again from the same recording." },
            Modifier.then(if (wide) Modifier.fillMaxWidth() else Modifier), enabled = !n.filling,
        ) { ReservedLabel(if (n.filling) "Writing it up…" else if (n.writtenAs.isEmpty()) "Write it up" else "Write it as…", listOf("Write it up", "Writing it up…", "Write it as…")) }
    }
    if (wide) Row(Modifier.weight(1f).fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(StySize.space4)) {
        Column(Modifier.weight(1f).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
            if (n == null) Text("Reading the recording…", color = sty.inkMuted)
            else if (rec == null) Text("This note has no recordings now.", color = sty.inkMuted)
            else AudireNoteBody(sync, id, n, rec, player, hasModel, which, { which = it }, speakersHere = false) { f -> act(f) }
        }
        if (n != null && rec != null) Column(
            Modifier.width(320.dp).fillMaxHeight().padding(bottom = StySize.space2)
                .styGlass(androidx.compose.foundation.shape.RoundedCornerShape(26.dp))
                .verticalScroll(androidx.compose.foundation.rememberScrollState())
                .padding(StySize.space4),
            verticalArrangement = Arrangement.spacedBy(StySize.space3),
        ) {
            player?.let { PlayerBar(it, stacked = true) } ?: Text(audioNote ?: "", Modifier.fillMaxWidth(), color = sty.inkMuted)
            SpeakerChips(sync, id, rec, wrap = true) { f -> act(f) }
            WriteAsButton()
            OutlinedButton({ onOpen(rec.listed.path) }, Modifier.fillMaxWidth()) { Text("Open note") }
            AddTodos()
            if (summary.isNotEmpty()) Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                Text("Summary", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, fontWeight = FontWeight.SemiBold)
                Text(summary, color = sty.ink)
            }
        }
    } else Column(Modifier.weight(1f).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
        if (n == null) Text("Reading the recording…", color = sty.inkMuted)
        else if (rec == null) Text("This note has no recordings now.", color = sty.inkMuted)
        else AudireNoteBody(sync, id, n, rec, player, hasModel, which, { which = it }) { f -> act(f) }
    }
    // The pill along the bottom, two rows: the player, then Open note and Write it up (Write it up keeps the room of its longest label).
    // In the pill dock these controls go into the app's shared pill, which brings the glass; elsewhere they keep their own.
    val dock = LocalPillDock.current
    if (!wide && n != null && rec != null) {
        val controls: @Composable () -> Unit = {
            Column(if (dock != null) Modifier.padding(StySize.space3) else Modifier, verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                player?.let { PlayerBar(it) } ?: Text(
                    audioNote ?: "",
                    Modifier.fillMaxWidth().heightIn(min = 44.dp), color = sty.inkMuted, textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                )
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(StySize.space2, Alignment.CenterHorizontally)) {
                    OutlinedButton({ onOpen(rec.listed.path) }) { Text("Open note") }
                    AddTodos()
                    WriteAsButton()
                }
            }
        }
        if (dock != null) {
            // Re-registered when the controls change face (this recording, being written up, a player), not on every frame.
            val item = PillDockItem(id = "audire-ctl-$id-$which-${n.filling}-${n.filled}-${n.writtenAs}-${player != null}-${todos.size}", slot = "audire-ctl", tinted = false, content = controls)
            SideEffect { if (dock.item?.id != item.id) dock.item = item }
            DisposableEffect(Unit) { onDispose { if (dock.item?.slot == "audire-ctl") dock.item = null } }
        } else Column(
            Modifier.fillMaxWidth().padding(bottom = StySize.space2).styGlass(androidx.compose.foundation.shape.RoundedCornerShape(26.dp)).padding(StySize.space3),
        ) { controls() }
    }
    }
    }
}

/** A recording's transcript and its speakers, between the name and the player (a tap on a line plays from it). */
@Composable
private fun AudireNoteBody(sync: SyncCore, id: String, n: AudireNote, rec: AudireRecording, player: Player?, hasModel: Boolean,
                           which: Int, onWhich: (Int) -> Unit, speakersHere: Boolean = true, act: (() -> Unit) -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    if (n.recordings.size > 1) Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        n.recordings.forEachIndexed { i, r ->
            val chosen = i == which
            Text(
                "Recording ${i + 1} · ${Audire.clock(r.listed.lengthMs)}",
                Modifier.clip(CircleShape).background(if (chosen) sty.honeyTint else sty.surface).clickable { onWhich(i) }.padding(horizontal = StySize.space3, vertical = 6.dp),
                color = if (chosen) sty.honeyText else sty.inkMuted, style = MaterialTheme.typography.labelMedium,
            )
        }
    }
    val working = AudireLive.working[id]
    if (rec.cues.isEmpty()) {
        Text(working ?: "Not transcribed yet.", color = sty.inkMuted)
        if (working == null && rec.listed.hasAudio && rec.listed.lengthMs > 0) {
            if (hasModel) Button({ AudireService.transcribeAgain(context, id, rec.listed.audio) }) { Text("Transcribe") }
            else Text("Download a speech model in Audire's settings to transcribe it here.", color = sty.inkMuted)
        }
        return
    }
    working?.let { Text(it, color = sty.inkMuted) }
    if (speakersHere) SpeakerChips(sync, id, rec, act = act)
    val listState = rememberLazyListState()
    val now = player?.positionMs ?: -1L
    val playing = rec.cues.indexOfLast { it.startMs <= now }
    TranscriptList(rec, player, listState, now, playing)
}

/** Speakers, when the transcript is split into them (on a computer's call recordings): a tap names one. [wrap] lets the
 *  names run onto more lines, as in the wide layout's narrow panel. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun SpeakerChips(sync: SyncCore, id: String, rec: AudireRecording, wrap: Boolean = false, act: (() -> Unit) -> Unit) {
    val sty = LocalSty.current
    var renaming by remember { mutableStateOf<String?>(null) } // the speaker key being named
    val keys = rec.cues.map { Audire.speakerKey(it.speaker) }.filter { it.isNotEmpty() }.distinct()
    if (keys.isNotEmpty()) {
        val chips: @Composable () -> Unit = {
            Text("Speakers", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
            keys.forEach { k ->
                val shown = rec.names[k] ?: Audire.unnamed(k)
                Text(shown, Modifier.clip(CircleShape).background(sty.surface).border(1.dp, sty.edge, CircleShape).clickable { renaming = k }.padding(horizontal = StySize.space3, vertical = 6.dp), color = sty.ink, style = MaterialTheme.typography.labelMedium)
            }
        }
        if (wrap) androidx.compose.foundation.layout.FlowRow(
            horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2),
            itemVerticalAlignment = Alignment.CenterVertically,
        ) { chips() }
        else Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalAlignment = Alignment.CenterVertically) { chips() }
    }
    renaming?.let { k ->
        var name by remember(k) { mutableStateOf(rec.names[k] ?: "") }
        AlertDialog(
            onDismissRequest = { renaming = null },
            title = { Text("Name this speaker") },
            text = { OutlinedTextField(name, { name = it }, singleLine = true, placeholder = { Text(Audire.unnamed(k)) }) },
            confirmButton = {
                Button({
                    val names = rec.names.toMutableMap().apply { if (name.isBlank()) remove(k) else put(k, name.trim()) }
                    renaming = null
                    act { sync.setSpeakers(id, rec.listed.audio, names) }
                }) { Text("Save") }
            },
            dismissButton = { TextButton({ renaming = null }) { Text("Cancel") } },
        )
    }
}

/** The transcript's lines: a tap on a line plays from its start, on a word from that word. */
@Composable
private fun TranscriptList(rec: AudireRecording, player: Player?, listState: androidx.compose.foundation.lazy.LazyListState, now: Long, playing: Int) {
    val sty = LocalSty.current
    LaunchedEffect(playing, player?.playing) { if (player?.playing == true && playing >= 0) listState.animateScrollToItem(playing) }
    LazyColumn(state = listState, verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
        items(rec.cues.size) { i ->
            val c = rec.cues[i]
            Row(
                Modifier.fillMaxWidth().clip(StyShapes.Md).background(if (i == playing && player?.playing == true) sty.honeyTint else Color.Transparent)
                    .clickable { player?.seek(c.startMs, play = true) }.padding(StySize.space2),
                horizontalArrangement = Arrangement.spacedBy(StySize.space3),
            ) {
                Text(Audire.clock(c.startMs), Modifier.width(56.dp), color = sty.honeyText, style = MaterialTheme.typography.bodySmall)
                Column(Modifier.weight(1f)) {
                    if (c.speaker.isNotEmpty()) Text(Audire.shownSpeaker(c.speaker, rec.names), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                    // A tap on a word plays from that word; on the rest of the line, from the line's start.
                    var layout by remember { mutableStateOf<androidx.compose.ui.text.TextLayoutResult?>(null) }
                    Text(
                        if (i == playing && player?.playing == true) spoken(c.text, c.startMs, c.endMs, now, sty.honeyTint, sty.honeyText) else AnnotatedString(c.text),
                        Modifier.pointerInput(c) {
                            detectTapGestures { at -> layout?.let { player?.seek(wordMs(c.text, c.startMs, c.endMs, it.getOffsetForPosition(at)), play = true) } }
                        },
                        color = sty.ink, onTextLayout = { layout = it },
                    )
                }
            }
        }
    }
}

/** A recording's audio, played by Android itself (Ogg Opus), with where it is and how fast. */
internal class Player(val mp: MediaPlayer, val lengthMs: Long) {
    var playing by mutableStateOf(false)
    var positionMs by mutableLongStateOf(0L)
    var speed by mutableFloatStateOf(1f)
    fun toggle() { if (playing) mp.pause() else { mp.start(); applySpeed() }; playing = mp.isPlaying }
    fun seek(ms: Long, play: Boolean = false) {
        mp.seekTo(ms.coerceIn(0, lengthMs), MediaPlayer.SEEK_CLOSEST); positionMs = ms
        if (play && !mp.isPlaying) { mp.start(); applySpeed() }
        playing = mp.isPlaying
    }
    fun nextSpeed() { speed = when (speed) { 1f -> 1.25f; 1.25f -> 1.5f; 1.5f -> 2f; else -> 1f }; if (mp.isPlaying) applySpeed() }
    private fun applySpeed() = runCatching { mp.playbackParams = PlaybackParams().setSpeed(speed) }
}

@Composable
private fun rememberPlayer(sync: SyncCore, id: String, r: AudireListed): Player? {
    var player by remember(id, r.audio) { mutableStateOf<Player?>(null) }
    LaunchedEffect(id, r.audio, r.hasAudio) {
        if (!r.hasAudio || player != null) return@LaunchedEffect
        val p = withContext(Dispatchers.IO) {
            runCatching {
                val f = sync.recordingFile(id, r.audio)
                val mp = MediaPlayer().apply { setDataSource(f.path); prepare() }
                Player(mp, mp.duration.toLong().takeIf { it > 0 } ?: r.lengthMs)
            }.getOrNull()
        }
        if (p != null) p.mp.setOnCompletionListener { p.playing = false }
        player = p
    }
    DisposableEffect(id, r.audio) { onDispose { player?.mp?.release(); player = null } }
    val p = player
    LaunchedEffect(p, p?.playing) { while (p != null && p.playing) { p.positionMs = p.mp.currentPosition.toLong(); delay(200) } }
    return p
}

@Composable
internal fun PlayerBar(p: Player, stacked: Boolean = false) {
    val sty = LocalSty.current
    var dragging by remember { mutableStateOf<Float?>(null) }
    if (stacked) {
        // The wide layout's panel: the bar across the top, then where it is, play and pause, the speed and the length.
        Column(Modifier.fillMaxWidth()) {
            Slider(
                dragging ?: (if (p.lengthMs > 0) p.positionMs.toFloat() / p.lengthMs else 0f),
                { dragging = it }, Modifier.fillMaxWidth(),
                onValueChangeFinished = { dragging?.let { p.seek((it * p.lengthMs).toLong()) }; dragging = null },
            )
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Text(Audire.clock(p.positionMs), color = sty.inkMuted, style = androidx.compose.ui.text.TextStyle(fontFeatureSettings = "tnum"))
                Spacer(Modifier.weight(1f))
                TextButton({ p.nextSpeed() }) { Text(if (p.speed == 1f) "1×" else "${p.speed}×") }
                Box(
                    Modifier.size(52.dp).clip(StyShapes.Md).background(sty.honey)
                        .clickable(role = androidx.compose.ui.semantics.Role.Button) { p.toggle() }.semantics { contentDescription = if (p.playing) "Pause" else "Play" },
                    contentAlignment = Alignment.Center,
                ) { SvgIcon(if (p.playing) "M7 5h3v14H7zM14 5h3v14h-3z" else "M8 5v14l11-7z", sty.onHoney) }
                Spacer(Modifier.weight(1f))
                Text(Audire.clock(p.lengthMs), color = sty.inkMuted, style = androidx.compose.ui.text.TextStyle(fontFeatureSettings = "tnum"))
            }
        }
        return
    }
    Row(
        Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        Box(
            Modifier.size(44.dp).clip(StyShapes.Md).background(sty.honey)
                .clickable(role = androidx.compose.ui.semantics.Role.Button) { p.toggle() }.semantics { contentDescription = if (p.playing) "Pause" else "Play" },
            contentAlignment = Alignment.Center,
        ) { SvgIcon(if (p.playing) "M7 5h3v14H7zM14 5h3v14h-3z" else "M8 5v14l11-7z", sty.onHoney) }
        Text(Audire.clock(p.positionMs), color = sty.inkMuted)
        Slider(
            dragging ?: (if (p.lengthMs > 0) p.positionMs.toFloat() / p.lengthMs else 0f),
            { dragging = it }, Modifier.weight(1f),
            onValueChangeFinished = { dragging?.let { p.seek((it * p.lengthMs).toLong()) }; dragging = null },
        )
        Text(Audire.clock(p.lengthMs), color = sty.inkMuted)
        TextButton({ p.nextSpeed() }) { Text(if (p.speed == 1f) "1×" else "${p.speed}×") }
    }
}

/**
 * A line's text with the word being said marked. Only a line's start and end are known, so the word is found by how far
 * through the line the audio is, spread over its letters (as AudireView.swift's spoken).
 * shortcut: the word is estimated from the line's timing, not heard; use per-word times once the transcript keeps them.
 */
internal fun spoken(text: String, startMs: Long, endMs: Long, now: Long, back: Color, ink: Color): AnnotatedString {
    val f = (now - startMs).toDouble() / maxOf(1L, endMs - startMs)
    if (f < 0 || f > 1 || text.isEmpty()) return AnnotatedString(text)
    val at = minOf(text.length - 1, (f * text.length).toInt())
    var a = at; var b = at
    while (a > 0 && !text[a - 1].isWhitespace()) a--
    while (b < text.length && !text[b].isWhitespace()) b++
    return buildAnnotatedString {
        append(text)
        if (a < b) addStyle(SpanStyle(background = back, color = ink), a, b)
    }
}

/** When the word holding letter [at] of a line is said, estimated by its place in the line (as [spoken] marks it). */
internal fun wordMs(text: String, startMs: Long, endMs: Long, at: Int): Long {
    var a = at.coerceIn(0, maxOf(0, text.length - 1))
    while (a > 0 && !text[a - 1].isWhitespace()) a--
    return startMs + ((endMs - startMs).coerceAtLeast(1L) * a / maxOf(1, text.length))
}
