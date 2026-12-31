package app.styli.ink

import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.ui.graphics.asComposePath
import android.widget.Toast
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import kotlinx.coroutines.launch
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.layout.wrapContentWidth
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyGridScope
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.graphics.layer.drawLayer
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.animation.animateContentSize
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.styli.ink.proto.Template
import kotlinx.coroutines.delay
import kotlin.math.roundToInt

/** "Edited just now", "Edited 5 min ago", "Edited 3 h ago", "Edited 2 days ago". */
fun agoText(now: Long, then: Long): String {
    val min = (now - then).coerceAtLeast(0) / 60_000
    return "Edited " + when {
        min < 1 -> "just now"
        min < 60 -> "$min min ago"
        min < 24 * 60 -> "${min / 60} h ago"
        else -> "${min / (24 * 60)} days ago"
    }
}

/** Something that needs a dialog. Shared with the Manage folders screen. */
internal sealed interface Action {
    class RenameFile(val folder: Folder, val file: NoteFile) : Action
    class MoveFile(val folder: Folder, val file: NoteFile) : Action
    class DeleteFile(val folder: Folder, val file: NoteFile) : Action
    class RenameFolder(val folder: Folder) : Action
    class MoveFolder(val folder: Folder) : Action
    class DeleteFolder(val folder: Folder) : Action
    class ColourFolder(val folder: Folder) : Action
    class NewFolder(val parent: Folder) : Action
    object ViewOptions : Action
    object MoveSelected : Action
    object DeleteSelected : Action
}

/** Throwaway folder colours (not in `design/tokens.json` yet); null is the default. */
private val folderColours: List<Pair<String, Int?>> = listOf(
    "Default" to null, "Honey" to 0xFFC8902E.toInt(), "Red" to 0xFFC0504D.toInt(), "Orange" to 0xFFD9772B.toInt(),
    "Green" to 0xFF4F9A6B.toInt(), "Teal" to 0xFF3A9AA0.toInt(), "Blue" to 0xFF4A78C2.toInt(), "Purple" to 0xFF8A64B8.toInt(),
)

// On a phone, small covers are four to a row on any phone, filling the width of [screenDp] (its narrow side) less the 16 dp
// margins and the small gaps; medium fits three on a 360 dp screen and large two (PhoneTest checks it). Small is the
// default (2026-12-13), and it sits closer together ([gridGap]).
internal fun noteWidth(s: Size3, phone: Boolean = false, screenDp: Int = 360): Dp =
    if (phone) when (s) { Size3.SMALL -> phoneSmall(screenDp); Size3.MEDIUM -> 96.dp; Size3.LARGE -> 140.dp }
    else when (s) { Size3.SMALL -> 92.dp; Size3.MEDIUM -> 124.dp; Size3.LARGE -> 172.dp }
internal fun folderWidth(s: Size3, phone: Boolean = false, screenDp: Int = 360): Dp =
    if (phone) when (s) { Size3.SMALL -> phoneSmall(screenDp); Size3.MEDIUM -> 96.dp; Size3.LARGE -> 140.dp }
    else when (s) { Size3.SMALL -> 84.dp; Size3.MEDIUM -> 112.dp; Size3.LARGE -> 160.dp }
private fun phoneSmall(screenDp: Int): Dp = ((screenDp - 2 * 16 - 3 * gridGap(Size3.SMALL).value) / 4).toInt().dp
/** The gap between cards and tiles: tight at small, so more fit. */
internal fun gridGap(s: Size3): Dp = if (s == Size3.SMALL) StySize.space2 else StySize.space3
/** A card's inner margin: less on a narrow card, so its cover keeps most of the width. */
internal fun cardInset(w: Dp): Dp = if (w < 100.dp) StySize.space2 else StySize.space3
internal fun kindLabel(k: FileKind) = when (k) { FileKind.INK -> "Ink"; FileKind.MARKDOWN -> "Markdown"; FileKind.PDF -> "PDF" }

/** A stable key for a lazy-grid item. The same file can appear in Pinned, Recent and the folder list. */
private fun libKey(group: String, x: Any) = "$group:${System.identityHashCode(x)}"

/** Every folder of the library as a choice, indented by depth, leaving out [exclude] and what is inside it. */
internal fun folderChoices(lib: Library, exclude: Folder? = null): List<Pair<Folder, String>> {
    val skip = exclude?.allFolders() ?: emptyList()
    fun walk(f: Folder, depth: Int): List<Pair<Folder, String>> =
        if (f in skip) emptyList()
        else listOf(f to ("    ".repeat(depth) + if (f === lib.root) "Tabularium (top level)" else f.name)) + f.folders.flatMap { walk(it, depth + 1) }
    return walk(lib.root, 0)
}

/**
 * The Tabularium: a bottom bar (Tabularium, Nexus, Trash, Settings), folders as coloured icons, files as covers,
 * pinned and recent files, a kind filter, search, and drag and drop to move things.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun LibraryScreen(lib: Library, ui: LibUi, settings: AppSettings, storage: StorageControls, onImport: (Folder) -> Unit, onExport: (NoteFile) -> Unit, onExportChosen: (NoteFile) -> Unit, onExportMany: (List<Any>) -> Unit, covers: CoverControls, sync: SyncCore, onConflict: (NoteFile) -> Unit, root: java.io.File? = null, copyInk: ((NoteFile, Folder, String) -> NoteFile)? = null, coreOpen: Boolean = true, onOpen: (NoteFile, Int) -> Unit) {
    // While a tour step shows the sample (TourOverlay.kt), every tab is given it in place of the notes folder.
    val tour = TourState.shown
    val ownLib = lib; val ownUi = ui // the notes folder's own, whatever the tour shows
    @Suppress("NAME_SHADOWING") val lib = tour?.library ?: lib
    @Suppress("NAME_SHADOWING") val ui = tour?.ui ?: ui
    val sty = LocalSty.current
    val context = LocalContext.current
    val phone = isPhone()
    val searchBelow = phone || ui.panelOpen && androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp < 900
    val screenDp = androidx.compose.ui.platform.LocalConfiguration.current.let { minOf(it.screenWidthDp, it.screenHeightDp) }
    val drag = remember { DragState() }
    val hover by remember { derivedStateOf { drag.over() } }
    @Suppress("UNUSED_EXPRESSION") ui.version
    var query by remember { mutableStateOf("") }
    var creating by remember { mutableStateOf(false) }
    var coverFor by remember { mutableStateOf<NoteFile?>(null) } // the note whose cover menu is open
    var action by remember { mutableStateOf<Action?>(null) }
    var tab by remember { mutableIntStateOf(Shots.tab) } // 0 Tabularium, 1 Nexus (paths are in it), 2 Audire, 3 Trash, 4 Settings
    /** Settings, open at [g]: a phone opens its page too (SettingsScreen takes the ask). */
    fun settingsPage(g: SettingsSection) { settings.section = g; SectionAsk.settings = g; tab = 4 }
    // The Markdown editor's folder tab (FolderAsk): back in the Tabularium, with its folders out.
    LaunchedEffect(FolderAsk.open) { if (FolderAsk.open) { FolderAsk.open = false; tab = 0; ui.panelOpen = true } }
    var menuOpen by remember { mutableStateOf(false) }
    var plusOpen by remember { mutableStateOf(false) }
    var newMarkdown by remember { mutableStateOf<Folder?>(null) } // the folder a new Markdown file is being named for
    var picking by remember { mutableStateOf(false) } // choosing a template for a new note in [here]
    // "Edited 5 min ago" only needs to move once a minute; recomputing it on every scroll frame was wasted work.
    var minute by remember { mutableIntStateOf(0) }
    LaunchedEffect(Unit) {
        while (true) { delay(60_000); minute++ }
    }
    val now = remember(minute, ui.version) { System.currentTimeMillis() } // also after a change: the screen stays built while a note is open
    val inFolder = ui.openFolder?.takeIf { lib.contains(it) }
    val here = inFolder ?: lib.root

    androidx.activity.compose.BackHandler(tab == 0 && ui.selecting) { ui.stopSelect() }
    androidx.activity.compose.BackHandler(tab == 0 && !ui.selecting && inFolder != null) {
        ui.openFolder = inFolder?.parent?.takeIf { it !== lib.root }
    }

    // Closing a dialog must not leave the search box focused (that raises the keyboard).
    val focus = androidx.compose.ui.platform.LocalFocusManager.current
    androidx.compose.runtime.LaunchedEffect(creating, action) { if (!creating && action == null) focus.clearFocus() }

    fun open(f: NoteFile, page: Int = 0) {
        if (!f.hasPages && f.kind != FileKind.MARKDOWN) { ui.say("Styli can't open ${kindLabel(f.kind)} files yet."); return }
        lib.open(f); onOpen(f, page)
        val ext = when (f.kind) { FileKind.INK -> ".ink"; FileKind.MARKDOWN -> ".md"; else -> null }
        val folder = lib.root.allFiles().firstOrNull { it.second === f }?.first
        if (ext != null && folder != null) {
            val rel = (lib.path(folder) + (f.name + ext)).joinToString("/")
            Thread { sync.opened(rel) }.start()
        }
    }
    // CI's screenshots (Shots.kt): the panel, the Settings section and the note the workflow asked for, once.
    LaunchedEffect(Unit) {
        if (!Shots.on) return@LaunchedEffect
        if (Shots.panel) ui.panelOpen = true
        if (Shots.settingsSection == "localAI") settings.section = SettingsSection.LOCAL_AI
        if (Shots.note) lib.root.allFiles().map { it.second }.firstOrNull { it.kind == FileKind.INK }?.let { open(it) }
    }
    fun placeName(f: Folder): String = lib.path(f).lastOrNull() ?: "Tabularium"
    fun movedText(old: String, now: String, to: Folder): String =
        if (old == now) "\"$old\" moved to ${placeName(to)}."
        else "\"$old\" moved to ${placeName(to)} as \"$now\", since that name was taken there."
    fun clash(n: String, names: Collection<String>): Boolean {
        if (!Library.taken(n, names)) return false
        ui.say("\"${n.trim()}\" already exists here. Try another name.")
        return true
    }
    fun offerUndo(text: String, putBack: () -> Boolean) {
        ui.say(text) {
            ui.attempt(context, "undo it") {
                if (!putBack()) ui.say("It has changed since, so it was left as it is.")
            }
        }
    }
    fun moved(d: Dragged, to: Folder) {
        val file = d.file
        val folder = d.folder
        if (file != null && d.from != null && d.from !== to) {
            val old = file.name
            if (ui.attempt(context, "move it") { lib.moveFile(d.from, file, to) }) {
                val now = file.name
                offerUndo(movedText(old, now, to)) { lib.putBack(file, d.from, old, to, now) }
            }
        } else if (folder != null) {
            val from = folder.parent
            val old = folder.name
            var ok = false
            ui.attempt(context, "move it") { ok = lib.moveFolder(folder, to); if (!ok) ui.say("A folder cannot go inside itself") }
            if (ok && from != null && from !== to) {
                val now = folder.name
                offerUndo(movedText(old, now, to)) { lib.putBack(folder, from, old, to, now) }
            }
        }
    }
    fun parentOf(f: NoteFile): Folder? = lib.root.allFiles().firstOrNull { it.second === f }?.first
    val cscope = androidx.compose.runtime.rememberCoroutineScope()
    /** Asks the reader on the atrium to sum [files] up, and opens the Markdown file it writes beside them. */
    fun sumUp(folder: Folder, files: List<NoteFile>, name: String, sourceLine: String) {
        cscope.launch {
            ui.say("Summing up…")
            try {
                val text = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    val ids = files.filter { it.kind == FileKind.INK || it.kind == FileKind.MARKDOWN }.mapNotNull { file ->
                        val ext = if (file.kind == FileKind.INK) ".ink" else ".md"
                        val rel = (lib.path(folder) + (file.name + ext)).joinToString("/")
                        sync.noteId(rel).ifEmpty { null }
                    }.take(60)
                    if (ids.isEmpty()) null else sync.pathOverview(ids).text
                }
                if (text == null) { ui.say("Nothing here the reader can sum up yet."); return@launch }
                val f = lib.addFile(folder, summaryName(name), FileKind.MARKDOWN)
                kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                    MarkdownDoc(f.disk!!).also { it.load() }.save(summaryMarkdown(name, sourceLine, text))
                }
                ui.changed()
                open(f)
            } catch (e: Exception) {
                ui.say(e.message ?: "Something went wrong.")
            }
        }
    }
    /** A new note [name] in [folder] from the template [t]: an ink one is copied page for page, a Markdown one filled in. */
    fun fromTemplate(t: NoteFile, folder: Folder, name: String) {
        cscope.launch {
            try {
                val now = System.currentTimeMillis()
                val f = if (t.kind == FileKind.INK) {
                    kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { copyInk!!(t, folder, name) }
                } else {
                    val text = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { MarkdownDoc(t.disk!!).load() }
                    val made = lib.addFile(folder, name, FileKind.MARKDOWN)
                    kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                        MarkdownDoc(made.disk!!).also { it.load() }.save(fillTemplate(text, name, isoDate(now), hourMinute(now)))
                    }
                    made
                }
                ui.changed()
                open(f)
            } catch (e: Exception) {
                ui.say(e.message ?: "Something went wrong.")
            }
        }
    }
    /** The tour's first notes: a folder named for the subject, and a Markdown note for each part written (the core's tourFirstNotes says what goes in them). Any that were made before an error stay. */
    suspend fun makeFirst(first: FirstNotes): TourMine {
        val made = first.made()
        val folder = ownLib.newFolder(made.folder)
        try {
            return TourMine(first.name, folder, made.notes.map { (title, text) ->
                val f = ownLib.addFile(folder, title, FileKind.MARKDOWN)
                kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { MarkdownDoc(f.disk!!).also { it.load() }.save(text) }
                f.name to "${folder.name}/${f.name}.md"
            }).also { GettingStarted.complete(context, StartBranch.FOLDER) }
        } finally { ownUi.changed(); sync.rescan() }
    }
    /** Opens today's note in the Daily folder, making it (from the Daily template if there is one) when it is not there yet. */
    fun openToday() {
        cscope.launch {
            try {
                val kind = if (settings.dailyKind == 1 || (settings.dailyKind == 0 && !phone)) FileKind.INK else FileKind.MARKDOWN
                val now = System.currentTimeMillis()
                val name = isoDate(now)
                val folder = lib.folderAtPath(DAILY_FOLDER)
                folder.files.firstOrNull { it.name == name && it.kind == kind }?.let { open(it); GettingStarted.complete(context, StartBranch.DAILY); return@launch }
                val template = lib.root.folders.firstOrNull { it.name == TEMPLATES_FOLDER }?.files?.firstOrNull { it.name == "Daily" && it.kind == kind && !it.missing }
                val f = when {
                    kind == FileKind.INK && template != null && copyInk != null ->
                        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { copyInk(template, folder, name) }
                    kind == FileKind.INK -> lib.newFile(folder, name, defaultLook(settings))
                    else -> {
                        val text = template?.let { t -> kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { MarkdownDoc(t.disk!!).load() } }
                        val made = lib.addFile(folder, name, FileKind.MARKDOWN)
                        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { MarkdownDoc(made.disk!!).also { it.load() }.save(dailyText(text, now)) }
                        made
                    }
                }
                ui.changed()
                open(f)
                GettingStarted.complete(context, StartBranch.DAILY)
            } catch (e: Exception) {
                ui.say(e.message ?: "Something went wrong.")
            }
        }
    }
    androidx.compose.runtime.LaunchedEffect(MainActivity.pendingDeepLink) {
        when (MainActivity.pendingDeepLink) {
            "daily" -> { MainActivity.pendingDeepLink = null; tab = 0; openToday() }
            "nexus" -> { MainActivity.pendingDeepLink = null; tab = 1 }
        }
    }
    fun restoreFromTrash(list: List<Trashed>) {
        cscope.launch {
            ui.working = true
            val (folders, why) = try { restoreItems(lib, list, ui.disk) } finally { ui.working = false }
            val where = folders.map { lib.path(it).joinToString(" / ").ifEmpty { "Tabularium" } }.distinct()
            val done = if (folders.isEmpty()) "" else (if (folders.size == 1) "Restored" else "Restored ${folders.size} files") + " to " + where.joinToString(", ") + "."
            val msg = (if (done.isEmpty()) "" else done + (if (why == null) "" else " ")) + (why?.let { "Could not bring back $it" } ?: "")
            if (msg.isNotEmpty()) ui.say(msg)
            ui.changed()
        }
    }
    fun delete(items: List<Any>, scope: DeleteScope) {
        val files = items.flatMap { x -> (x as? NoteFile)?.let { listOf(it) } ?: ((x as? Folder)?.allFiles()?.map { it.second } ?: emptyList()) }
        val firstName = (items.firstOrNull() as? NoteFile)?.name ?: (items.firstOrNull() as? Folder)?.name ?: ""
        // The snappy rule: the page believes the delete at once (select mode closes, the cards go) and the work catches
        // up behind it; no waiting box. They come back if the disk refuses, and the undo toast is as before.
        ui.hidden.addAll(files)
        if (ui.selecting) ui.stopSelect()
        cscope.launch {
            val why = try { deleteItems(lib, items, scope, ui.disk) } finally { ui.hidden.removeAll(files) }
            ui.changed()
            if (why != null) { ui.say("Not everything was deleted. $why"); return@launch }
            val what = if (items.size == 1) "\"$firstName\"" else "${items.size} items"
            val text = if (scope == DeleteScope.EVERYWHERE) "Moved $what to the trash everywhere." else "Moved $what to the trash on this device."
            val trashed = lib.trash.filter { t -> files.any { it === t.file } }
            if (trashed.isEmpty()) ui.say(text) else ui.say(text) { restoreFromTrash(trashed) }
        }
    }
    if (ui.working) AlertDialog(onDismissRequest = {}, title = { Text("One moment…") }, text = { androidx.compose.material3.LinearProgressIndicator() }, confirmButton = {})
    fun trashed(d: Dragged) {
        val file = d.file
        if (file != null && d.from != null && sync.status.paired) action = Action.DeleteFile(d.from, file) // says where it reaches
        else if (file != null && d.from != null) {
            delete(listOf(file), DeleteScope.THIS_DEVICE)
        } else if (d.folder != null) action = Action.DeleteFolder(d.folder) // a folder takes many files with it, so it asks
    }
    fun visible(files: List<NoteFile>) = lib.sorted(files.filter { (ui.filter == null || it.kind == ui.filter) && it !in ui.hidden }, ui.sort)

    // Notes on the atrium that are not on this tablet (see NotHereUi.kt), read again after every change to the library and
    // after every sync pass (a note that arrives as not here changes no file, so the library does not see it).
    var notHere by remember { mutableStateOf(emptyList<SyncCore.NotHere>()) }
    LaunchedEffect(ui.version, sync.status.paired, sync.status.lastSync) {
        kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            // At a start as they were last time, until the core has opened and answered; one that can't answer changes nothing.
            if (notHere.isEmpty()) sync.lastShown("nothere")?.let { runCatching { sync.parseNotHere(it) }.getOrNull() }?.let { notHere = it }
            val json = runCatching { sync.notHereJson() }.getOrNull() ?: return@withContext
            val now = runCatching { sync.parseNotHere(json) }.getOrNull() ?: return@withContext
            if (now != notHere) { notHere = now; sync.keepShown("nothere", json) }
        }
    }
    // A switch to Full sync that the app stopped in the middle of (see SyncCore.Storage.fullSyncPending): asked once a run.
    var fullSyncUnfinished by remember { mutableStateOf(false) }
    var fullSyncAsked by remember { mutableStateOf(false) }
    LaunchedEffect(sync.status.paired) {
        if (!sync.status.paired || fullSyncAsked) return@LaunchedEffect
        fullSyncAsked = true
        fullSyncUnfinished = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { sync.storage().fullSyncPending }.getOrDefault(false) }
    }
    if (fullSyncUnfinished) AlertDialog(
        onDismissRequest = { fullSyncUnfinished = false },
        title = { Text("Full sync incomplete") },
        text = { Text("Some notes are not on this device yet. Return to Settings to continue.") },
        confirmButton = { Button({ fullSyncUnfinished = false; settingsPage(SettingsSection.STORAGE) }) { Text("Go to Settings") } },
        dismissButton = { TextButton({ fullSyncUnfinished = false }) { Text("Later") } },
    )
    AtriumMovedPrompt(sync) // a new atrium that replaces a lost one: follow it?

    // A note opened from that list is opened once the library has found its files.
    var openWhenHere by remember { mutableStateOf<Pair<String, Int>?>(null) }
    LaunchedEffect(ui.version, openWhenHere) {
        val target = openWhenHere ?: return@LaunchedEffect
        val f = fileAtPath(lib, target.first) ?: return@LaunchedEffect
        openWhenHere = null
        open(f, target.second)
    }
    /** Brings [n] here: to open it (cached, cleared again if room runs short) or, with [keep], for good. */
    fun fetch(n: SyncCore.NotHere, keep: Boolean, page: Int = 0) {
        cscope.launch {
            ui.working = true
            val r = try { kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { if (keep) sync.download(n.id) else sync.openNote(n.id) } } } finally { ui.working = false }
            r.onFailure { Toast.makeText(context, "Could not download \"${notHereName(n.path)}\". ${it.message}", Toast.LENGTH_LONG).show() }
            r.onSuccess { here ->
                when {
                    !here -> Toast.makeText(context, "The atrium can't be reached. It downloads at the next sync.", Toast.LENGTH_LONG).show()
                    keep -> Toast.makeText(context, "\"${notHereName(n.path)}\" is on this device now.", Toast.LENGTH_SHORT).show()
                    else -> openWhenHere = n.path to page
                }
            }
            ui.changed()
        }
    }
    // Search by meaning: the atrium's linking reader finds notes about the same thing, best first (null while it is asked).
    var byMeaning by remember { mutableStateOf(false) }
    var meaningHits by remember { mutableStateOf<Result<List<SyncCore.AtriumHit>>?>(null) }
    LaunchedEffect(query, byMeaning) {
        meaningHits = null
        if (!byMeaning || query.isBlank()) return@LaunchedEffect
        delay(400) // only once typing pauses
        meaningHits = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { sync.searchMeaning(query.trim()) }
    }
    // Search asks the atrium too, while it can be reached, so notes not on this tablet are found by their text.
    var atriumHits by remember { mutableStateOf(emptyList<SyncCore.AtriumHit>()) }
    LaunchedEffect(query) {
        atriumHits = emptyList()
        if (query.isBlank()) return@LaunchedEffect
        delay(400) // only once typing pauses
        atriumHits = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { sync.searchAtrium(query.trim()) } ?: emptyList()
    }

    @Composable
    fun Card(folder: Folder, file: NoteFile, page: Int = 0) {
        var menu by remember { mutableStateOf(false) }
        val w = noteWidth(ui.noteSize, phone, screenDp)
        val item = Dragged(null, file, folder, file.name, { CardFace(folder.color, file, w, cardSub(file, now), Modifier) })
        Box {
            CardFace(
                folder.color, file, w, cardSub(file, now),
                modifier = Modifier.alpha(if (drag.item?.file === file) 0.3f else 1f) // the one being carried leaves a faint ghost behind
                    .dragSource(drag, item, { if (ui.selecting) ui.toggle(file) else open(file, page) }, { menu = true }, { moved(item, it) }, enabled = !ui.selecting, onTrash = { trashed(item) }),
                picked = if (ui.selecting) file in ui.selected else null,
                onConflict = if (ui.selecting) null else ({ onConflict(file) }),
                refresh = ui.version,
            )
            DropdownMenu(menu, { menu = false }) {
                if (file.contested && !file.missing) DropdownMenuItem({ Text("Settle conflict") }, { menu = false; onConflict(file) })
                DropdownMenuItem({ Text("Select") }, { menu = false; ui.startSelect(file) })
                DropdownMenuItem({ Text(if (file.pinned) "Unpin" else "Pin") }, { menu = false; lib.setPinned(file, !file.pinned); ui.changed() })
                DropdownMenuItem({ Text("Rename") }, { menu = false; action = Action.RenameFile(folder, file) })
                DropdownMenuItem({ Text("Move to folder") }, { menu = false; action = Action.MoveFile(folder, file) })
                if (file.kind == FileKind.INK || file.kind == FileKind.MARKDOWN) {
                    val ext = if (file.kind == FileKind.INK) ".ink" else ".md"
                    DropdownMenuItem({ Text("Sum up") }, { menu = false; sumUp(folder, listOf(file), file.name, "From [" + file.name + "](" + (file.name + ext).replace(" ", "%20") + ")") })
                    if (AudireLive.note == null && !AudireLive.starting) DropdownMenuItem({ Text("Record into this note") }, {
                        menu = false
                        val granted = androidx.core.content.ContextCompat.checkSelfPermission(context, android.Manifest.permission.RECORD_AUDIO) == android.content.pm.PackageManager.PERMISSION_GRANTED
                        if (!granted) {
                            ui.say("Allow the microphone in Audire first, then record into any note.")
                        } else {
                            val rel = (lib.path(folder) + (file.name + ext)).joinToString("/")
                            AudireLive.starting = true
                            AudireService.start(context, find = rel)
                        }
                    })
                }
                if (file.hasPages) DropdownMenuItem({ Text("Cover...") }, { menu = false; coverFor = file })
                if (file.hasPages) DropdownMenuItem({ Text("Export as PDF") }, { menu = false; onExport(file) })
                if (file.hasPages) DropdownMenuItem({ Text("Export chosen pages as PDF") }, { menu = false; onExportChosen(file) })
                DropdownMenuItem({ Text("Delete") }, { menu = false; action = Action.DeleteFile(folder, file) }, danger = true)
            }
        }
    }

    var enterFolder: (Folder) -> Unit = { ui.openFolder = it } // set where the page is drawn (below)

    @Composable
    fun FolderTile(folder: Folder) {
        var menu by remember(folder) { mutableStateOf(false) }
        val w = folderWidth(ui.folderSize, phone, screenDp)
        val total = folder.allFiles().size
        val item = Dragged(folder, null, null, folder.name, { FolderFace(folder, w, total, false, Modifier) })
        val grow by androidx.compose.animation.core.animateFloatAsState(if (hover === folder) 1.1f else 1f, label = "folder grows under a drag")
        Box {
            FolderFace(
                folder, w, total, hover === folder,
                Modifier.alpha(if (drag.item?.folder === folder) 0.3f else 1f).graphicsLayer { scaleX = grow; scaleY = grow }
                    .dropTarget(drag, folder)
                    .dragSource(drag, item, { if (ui.selecting) ui.toggle(folder) else enterFolder(folder) }, { menu = true }, { moved(item, it) }, enabled = !ui.selecting, onTrash = { trashed(item) }),
                picked = if (ui.selecting) folder in ui.selected else null,
            )
            DropdownMenu(menu, { menu = false }) {
                DropdownMenuItem({ Text("Select") }, { menu = false; ui.startSelect(folder) })
                DropdownMenuItem({ Text(if (folder.pinned) "Unpin" else "Pin") }, { menu = false; lib.setPinned(folder, !folder.pinned); ui.changed() })
                DropdownMenuItem({ Text("Change colour") }, { menu = false; action = Action.ColourFolder(folder) })
                DropdownMenuItem({ Text("Rename folder") }, { menu = false; action = Action.RenameFolder(folder) })
                DropdownMenuItem({ Text("Move to folder") }, { menu = false; action = Action.MoveFolder(folder) })
                DropdownMenuItem({ Text("Sum up this folder") }, { menu = false; sumUp(folder, folder.files.toList(), folder.name, "From the notes in " + folder.name + ".") })
                DropdownMenuItem({ Text("Delete folder") }, { menu = false; action = Action.DeleteFolder(folder) }, danger = true)
            }
        }
    }

    // One full-width cell for headings, empty states and the two animated accordion bodies.
    fun LazyGridScope.fullWidth(key: Any, content: @Composable () -> Unit) =
        item(key = key, span = { GridItemSpan(maxLineSpan) }, content = { content() })

    fun LazyGridScope.gridTiles(values: List<Folder>, group: String) =
        items(values, key = { libKey(group, it) }) { FolderTile(it) }

    fun LazyGridScope.gridCards(values: List<Pair<Folder, NoteFile>>, group: String, pages: Map<NoteFile, Int> = emptyMap()) =
        items(values, key = { libKey(group, it.second) }) { (folder, file) -> Card(folder, file, pages[file] ?: 0) }

    fun LazyGridScope.notHereRows(list: List<SyncCore.NotHere>, group: String, showFolder: Boolean, pages: Map<String, Int> = emptyMap()) {
        if (list.isEmpty()) return
        fullWidth("$group-nothere-heading") { Box(Modifier.padding(top = StySize.space5)) { Section("Not on this device") } }
        items(list, key = { "$group-nothere-${it.id}" }) { n -> NotHereCard(n, noteWidth(ui.noteSize, phone, screenDp), showFolder, { fetch(n, keep = false, page = pages[n.id] ?: 0) }, { fetch(n, keep = true) }) }
    }

    var recordingBar by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) } // where the recording bar's glass is
    val cfg = androidx.compose.ui.platform.LocalConfiguration.current
    val sideBar = !phone && cfg.screenWidthDp > cfg.screenHeightDp
    // The section bar's footprint in tablet landscape: 12 dp in from the edge, then 52 dp of tabs.
    // Everything anchored to the left keeps this much clear of it (the pill itself is a floating overlay).
    val railW = if (sideBar) RAIL_W + StySize.space3 else 0.dp
    val panelW = if (phone) cfg.screenWidthDp.dp - DRAWER_TAB_W - StySize.space4 else PANEL_WIDE // open on a phone, the tab still fits beside it
    // A recording in the pill makes it taller (portrait); in tablet landscape it stands upright inside the pill, so the
    // pill does not widen. What is beside it moves to make room, in step with the pill's own growth. The full view covers
    // everything, so this stays put while it is open.
    val recRoom by androidx.compose.animation.core.animateDpAsState(
        if (AudireLive.note != null || AudireLive.starting) REC_ROW_H else 0.dp,
        androidx.compose.animation.core.spring(dampingRatio = 0.82f, stiffness = 380f), label = "recording room",
    )
    val pillDock = remember { PillDockState() }
    var barMinimized by remember { mutableStateOf(false) }
    val scrollMinimize = remember {
        object : androidx.compose.ui.input.nestedscroll.NestedScrollConnection {
            var accum = 0f // how far the scroll has run one way since it last turned round
            override fun onPostScroll(consumed: Offset, available: Offset, source: androidx.compose.ui.input.nestedscroll.NestedScrollSource): Offset {
                val locked = pillDock.item != null || (AudireLive.note != null || AudireLive.starting) && !AudireLive.expanded
                if (locked) {
                    accum = 0f
                    if (barMinimized) barMinimized = false
                } else if (consumed.y != 0f) {
                    // Only real scroll motion moves the pill (ignoring overscroll at the bottom or a short page that
                    // cannot scroll). A turn of direction starts the count again, and the two distances keep a small
                    // wobble from flipping it back and forth.
                    if ((consumed.y > 0f) != (accum > 0f)) accum = 0f
                    accum += consumed.y
                    if (accum < -28f) barMinimized = true else if (accum > 24f) barMinimized = false
                } else if (available.y > 0f) {
                    // Pulling down when already at the top brings the pill back if a filter or delete shrank the page.
                    accum = 0f
                    if (barMinimized) barMinimized = false
                }
                return Offset.Zero
            }
        }
    }
    androidx.compose.runtime.LaunchedEffect(tab, pillDock.item?.slot, AudireLive.note != null, AudireLive.starting) { barMinimized = false }
    val glassBackdrop = androidx.compose.ui.graphics.rememberGraphicsLayer()
    androidx.compose.runtime.CompositionLocalProvider(
        LocalPillDock provides pillDock,
        LocalPillVertical provides sideBar,
        LocalGlassBackdrop provides glassBackdrop,
        LocalBarTuck provides { away -> barMinimized = away && pillDock.item == null && !((AudireLive.note != null || AudireLive.starting) && !AudireLive.expanded) },
    ) {
    Box(Modifier.fillMaxSize().background(sty.bg)) {
        Box(
            Modifier.fillMaxSize().nestedScroll(scrollMinimize).drawWithContent {
                glassBackdrop.record { this@drawWithContent.drawContent() }
                drawLayer(glassBackdrop)
            },
        ) {
            // The folder panel slides in by moving its layer, and the page slides over with it at its old width; the page takes its new
            // width once, when the panel has opened (or as it starts to close). Animating the width re-measured every card on every frame.
            // An Animatable, not a target, so a swipe from the left can hold the panel part way and it carries on from there.
            val slideAnim = remember { androidx.compose.animation.core.Animatable(if (tab == 0 && ui.panelOpen) 1f else 0f) }
            val slideSpring = androidx.compose.animation.core.spring<Float>(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow)
            var panelDragging by remember { mutableStateOf(false) }
            LaunchedEffect(tab == 0 && ui.panelOpen) { if (!panelDragging) slideAnim.animateTo(if (tab == 0 && ui.panelOpen) 1f else 0f, slideSpring) }
            val slide = slideAnim.asState()
            val panelSeen by remember { derivedStateOf { slide.value > 0f } } // read in composition as yes or no, so the slide itself never recomposes
            val panelSettled by remember { derivedStateOf { slide.value == 1f } }
            Box(Modifier.fillMaxSize().clipToBounds()) {
            Box(
                // On a phone the panel would leave the page a sliver, so it lies over the page instead of pushing it aside.
                Modifier.fillMaxSize().then(if (panelSettled && !phone) Modifier.padding(start = panelW + railW) else Modifier)
                    .graphicsLayer { translationX = if (panelSettled || phone) 0f else slide.value * (panelW + railW).toPx() },
            ) {
                // The Tabularium stays built while another tab shows (only hidden), and Settings and the Nexus once opened: switching
                // back then shows them at once, where they were. The other tabs are built when shown and let go when left.
                // The Nexus runs to the screen's edges (its chart has its own frame); the other tabs keep a margin.
                // The Nexus too, once opened, so the view stays where it was (2026-12-15).
                var nexusKept by remember { mutableStateOf(false) }
                if (tab == 1 && !nexusKept) nexusKept = true
                if (nexusKept) Box(Modifier.fillMaxSize().statusBarsPadding().padding(start = railW).shownOnlyIf(tab == 1)) { NexusScreen(lib, root, settings, { onOpen(it, 0) }, ui, shown = tab == 1, onSettings = ::settingsPage, coreOpen = coreOpen) }
                // The glass section pill is a floating overlay, and the page runs behind it: the page keeps no clearance of
                // its own (the glass is see-through), only the scrolling lists pad their ends so their last row still comes
                // to rest clear of the pill and the floating buttons.
                Box(
                    Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(
                        start = if (sideBar) railW + StySize.space2 else if (phone) StySize.space4 else StySize.space6,
                        top = StySize.space5,
                        end = if (phone) StySize.space4 else StySize.space6,
                        bottom = 0.dp,
                    ),
                ) {
                    var settingsKept by remember { mutableStateOf(false) }
                    if (tab == 4 && !settingsKept) settingsKept = true
                    if (settingsKept) Column(Modifier.fillMaxSize().shownOnlyIf(tab == 4)) { SettingsScreen(settings, lib, ui, storage, sync, shown = tab == 4) }
                    if (tab == 2) Column(Modifier.fillMaxSize()) { AudireScreen(sync, ui, lib, onOpen = { path -> openWhenHere = path to 0; tab = 0 }) }
                    if (tab == 3) Column(Modifier.fillMaxSize()) {
                        TrashScreen(lib, ui) { settingsPage(SettingsSection.TRASH) }
                    }
                    val folderSwipeScope = androidx.compose.runtime.rememberCoroutineScope()
                    val pageLayer = androidx.compose.ui.graphics.rememberGraphicsLayer()
                    val pageShots = remember { java.util.IdentityHashMap<Folder, androidx.compose.ui.graphics.ImageBitmap>() }
                    LaunchedEffect(ui.version, sty, cfg) { pageShots.clear() } // a change to the library or the screen: the pictures no longer match
                    // A folder opened from the page: a picture of the page is taken first, for the swipe back.
                    enterFolder = { f ->
                        folderSwipeScope.launch {
                            runCatching { pageLayer.toImageBitmap() }.onSuccess { pageShots[inFolder ?: lib.root] = it }
                            ui.openFolder = f
                        }
                    }
                    val folderSwipeX = remember { androidx.compose.animation.core.Animatable(0f) }
                    val folderEnter = remember { androidx.compose.animation.core.Animatable(1f) } // the folder above fades in where it was left
                    val screenWidthPx = with(androidx.compose.ui.platform.LocalDensity.current) { screenDp.dp.toPx() }
                    // The page a swipe back uncovers: a picture of the folder above, kept as it was left (when its folder was opened),
                    // coming in from a quarter of the way over, as on the iPhone.
                    val behind = inFolder?.let { f -> pageShots[f.parent ?: lib.root] }
                    if (tab == 0 && behind != null) Canvas(Modifier.fillMaxSize().graphicsLayer {
                        alpha = if (folderSwipeX.value > 0f) 1f else 0f
                        translationX = -(screenWidthPx - folderSwipeX.value).coerceAtLeast(0f) * 0.25f
                    }) { drawImage(behind) }
                    Column(
                        Modifier.fillMaxSize().shownOnlyIf(tab == 0)
                            .graphicsLayer {
                                translationX = folderSwipeX.value
                                alpha = folderEnter.value
                            }
                            .then(if (behind != null) Modifier.drawBehind { if (folderSwipeX.value > 0f) drawRect(sty.bg, topLeft = Offset(-StySize.space6.toPx(), 0f), size = androidx.compose.ui.geometry.Size(size.width + 2 * StySize.space6.toPx(), size.height)) } else Modifier)
                            .drawWithContent { pageLayer.record { this@drawWithContent.drawContent() }; drawLayer(pageLayer) },
                    ) {
                        if (ui.selecting) Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                            val any = ui.selected.isNotEmpty()
                            val allPinned = ui.selected.all { (it as? NoteFile)?.pinned ?: (it as Folder).pinned }
                            Button({ ui.stopSelect() }) { Text("Done") }
                            Text("${ui.selected.size}\nselected", Modifier.weight(1f), color = sty.inkMuted, maxLines = 2, style = MaterialTheme.typography.bodySmall)
                            OutlinedButton({ ui.selected.forEach { if (it is NoteFile) lib.setPinned(it, !allPinned) else lib.setPinned(it as Folder, !allPinned) }; ui.changed() }, enabled = any) { SteadyText(if (allPinned && any) "Unpin" else "Pin", listOf("Unpin", "Pin")) }
                            OutlinedButton({ action = Action.MoveSelected }, enabled = any) { Text("Move") }
                            Box(
                                Modifier.size(StySize.touch).alpha(if (any) 1f else 0.4f).stySoft(StyShapes.Md)
                                    .clickable(any, role = androidx.compose.ui.semantics.Role.Button) { onExportMany(ui.selected.toList()); ui.stopSelect() }.semantics { contentDescription = "Export as PDF" },
                                contentAlignment = Alignment.Center,
                            ) { SvgIcon(Icons24.DOWNLOAD, sty.ink, 20.dp) }
                            Box(
                                Modifier.size(StySize.touch).alpha(if (any) 1f else 0.4f).clip(StyShapes.Md).background(sty.danger.copy(alpha = 0.14f)).border(1.dp, sty.danger.copy(alpha = 0.35f), StyShapes.Md)
                                    .clickable(any, role = androidx.compose.ui.semantics.Role.Button) { action = Action.DeleteSelected }.semantics { contentDescription = "Delete" },
                                contentAlignment = Alignment.Center,
                            ) { StyIcon(Ic.TRASH, sty.danger, 20.dp) }
                        } else Row(verticalAlignment = Alignment.CenterVertically) {
                            if (inFolder != null) Box(
                                // Also a place to drop things: a note dragged onto Back moves up a level.
                                Modifier.padding(end = StySize.space2).size(StySize.touch).dropTarget(drag, inFolder.parent ?: lib.root, key = "back" to inFolder)
                                    .stySoft(StyShapes.Md, fill = if (hover === (inFolder.parent ?: lib.root)) sty.honey else null)
                                    .clickable(onClickLabel = "Back") { ui.openFolder = inFolder.parent?.takeIf { it !== lib.root } },
                                contentAlignment = Alignment.Center,
                            ) { Box(Modifier.rotate(180f)) { StyIcon(Ic.CHEVRON, sty.ink, 24.dp) } }
                            // The way back up: each folder above this one is a link, and a place to drop things. A long way scrolls,
                            // and opens at its end, on the folder's own name.
                            val trail = generateSequence(inFolder) { it.parent }.takeWhile { it !== lib.root }.toList().reversed()
                            val trailScroll = rememberScrollState()
                            LaunchedEffect(inFolder, trailScroll.maxValue) { trailScroll.scrollTo(trailScroll.maxValue) }
                            Row(Modifier.weight(1f).horizontalScroll(trailScroll), verticalAlignment = Alignment.CenterVertically) {
                                if (inFolder == null) Text("Tabularium", color = sty.ink, fontFamily = DisplayFont, maxLines = 1, softWrap = false, style = MaterialTheme.typography.headlineLarge)
                                else {
                                    Crumb("Tabularium", hover === lib.root, Modifier.dropTarget(drag, lib.root)) { ui.openFolder = null }
                                    trail.forEachIndexed { i, f ->
                                        Text("/", Modifier.padding(horizontal = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.labelLarge)
                                        if (i == trail.lastIndex) {
                                            f.color?.let { Box(Modifier.padding(end = StySize.space1).size(14.dp).clip(CircleShape).background(Color(it))) }
                                            Text(f.name, color = sty.ink, fontFamily = DisplayFont, maxLines = 1, softWrap = false, style = MaterialTheme.typography.headlineSmall)
                                        } else Crumb(f.name, hover === f, Modifier.dropTarget(drag, f)) { ui.openFolder = f }
                                    }
                                }
                            }
                            // On a phone, and beside the open folders on a foldable, the search box has a line of its own, under the title (below).
                            if (!searchBelow) OutlinedTextField(query, { query = it }, Modifier.width(if (ui.panelOpen) 170.dp else 260.dp).tourTarget("tab.search"), singleLine = true, placeholder = { Text(if (ui.panelOpen) "Search" else "Search by name") })
                            Box(Modifier.padding(start = StySize.space2)) { HelpButton(0, "Tabularium") }
                            // The plus sits up here with the other buttons, as on the iPhone (it was a floating button by the
                            // write buttons on a tablet).
                            Box(Modifier.padding(start = StySize.space2)) {
                                Box(
                                    Modifier.size(StySize.touch).tourTarget("tab.add").stySoft(StyShapes.Md).clickable { plusOpen = !plusOpen; menuOpen = false },
                                    contentAlignment = Alignment.Center,
                                ) { Box(Modifier.rotate(androidx.compose.animation.core.animateFloatAsState(if (plusOpen) 45f else 0f, label = "plus turns").value)) { StyIcon(Ic.PLUS, sty.ink, 24.dp) } }
                                DropdownMenu(plusOpen, { plusOpen = false }, Modifier.width(220.dp)) {
                                    if (settings.dailyNotes) DropdownMenuItem({ Text("Today's note") }, { plusOpen = false; openToday() })
                                    DropdownMenuItem({ Text("New folder") }, { plusOpen = false; action = Action.NewFolder(here) })
                                    DropdownMenuItem({ Text("New Markdown file") }, { plusOpen = false; newMarkdown = here })
                                    DropdownMenuItem({ Text("New from template…") }, { plusOpen = false; picking = true })
                                    DropdownMenuItem({ Text("Import files") }, { plusOpen = false; onImport(here) })
                                }
                            }
                            Box(Modifier.padding(start = StySize.space2)) {
                                Box(
                                    Modifier.size(StySize.touch).stySoft(StyShapes.Md)
                                        .clickable { menuOpen = !menuOpen },
                                    contentAlignment = Alignment.Center,
                                ) { MenuIcon(menuOpen, sty.ink) }
                                DropdownMenu(menuOpen, { menuOpen = false }, Modifier.width(220.dp)) {
                                    DropdownMenuItem({ Text("Select") }, { menuOpen = false; ui.startSelect() })
                                    DropdownMenuItem({ Text("View options") }, { menuOpen = false; action = Action.ViewOptions })
                                }
                            }
                        }
                        // A lazy grid: only the cards and covers on screen are composed. The two accordion bodies
                        // stay as one cell each so their fold animation is unchanged; the big lists below are lazy.
                        val gridState = @OptIn(androidx.compose.foundation.ExperimentalFoundationApi::class) androidx.compose.foundation.lazy.grid.rememberLazyGridState(
                            cacheWindow = remember { androidx.compose.foundation.lazy.layout.LazyLayoutCacheWindow(aheadFraction = 1f, behindFraction = 1f) },
                        )
                        // Each folder keeps its own place: leaving one remembers where it was scrolled to, and coming back
                        // (by Back, a swipe or the panel) opens it there, from the first frame, so the page never jumps.
                        val scrollMemory = remember { java.util.IdentityHashMap<Folder, Pair<Int, Int>>() }
                        var shownFolder by remember { mutableStateOf(inFolder ?: lib.root) }
                        val nowFolder = inFolder ?: lib.root
                        if (nowFolder !== shownFolder) {
                            scrollMemory[shownFolder] = gridState.firstVisibleItemIndex to gridState.firstVisibleItemScrollOffset
                            val (i, off) = scrollMemory[nowFolder] ?: (0 to 0)
                            gridState.requestScrollToItem(i, off)
                            shownFolder = nowFolder
                        }
                        LaunchedEffect(TourState.active, TourState.step, MiniTour.running) {
                            if (TourState.active || MiniTour.running != null) {
                                ui.openFolder = null
                                gridState.scrollToItem(0)
                            }
                        }
                        LazyVerticalGrid(
                            columns = GridCells.Adaptive(minSize = maxOf(noteWidth(ui.noteSize, phone, screenDp), folderWidth(ui.folderSize, phone, screenDp))),
                            state = gridState,
                            modifier = Modifier.weight(1f).fillMaxWidth().then(Modifier.pointerInput(inFolder, ui.selecting, ui.panelOpen) {
                                if (ui.selecting) return@pointerInput
                                // At the top, a swipe in from the left edge brings the folder panel out with your finger: hold it
                                // part way, let go past the middle (or flick) to open it, short of that to put it back.
                                if (inFolder == null) {
                                    if (ui.panelOpen) return@pointerInput
                                    val panelPx = (panelW + railW).toPx()
                                    val edgePx = DRAWER_EDGE.toPx()
                                    val flick = androidx.compose.ui.input.pointer.util.VelocityTracker()
                                    var fromEdge = false // only a swipe that starts at the screen's left edge pulls the folders (Brayden, Dec 19)
                                    detectHorizontalDragGestures(
                                        onDragStart = { at -> fromEdge = at.x < edgePx; if (fromEdge) { flick.resetTracking(); panelDragging = true; folderSwipeScope.launch { slideAnim.stop() } } },
                                        onDragCancel = { if (fromEdge) { panelDragging = false; folderSwipeScope.launch { slideAnim.animateTo(0f, slideSpring) } } },
                                        onDragEnd = {
                                            if (!fromEdge) return@detectHorizontalDragGestures
                                            panelDragging = false
                                            val open = slideAnim.value > 0.4f || flick.calculateVelocity().x > 1200f
                                            ui.panelOpen = open
                                            folderSwipeScope.launch { slideAnim.animateTo(if (open) 1f else 0f, slideSpring) }
                                        },
                                    ) { change, d ->
                                        if (!fromEdge) return@detectHorizontalDragGestures
                                        flick.addPosition(change.uptimeMillis, change.position)
                                        val next = (slideAnim.value + d / panelPx).coerceIn(0f, 1f)
                                        if (next > 0f || slideAnim.value > 0f) {
                                            change.consume()
                                            folderSwipeScope.launch { slideAnim.snapTo(next) }
                                        }
                                    }
                                    return@pointerInput
                                }
                                // In a folder, a swipe from left to right slides the folder interactively with your finger:
                                // hold or release midway to cancel, or drag past the threshold to glide out to the parent.
                                val threshold = SWIPE_UP.toPx() * 1.35f
                                detectHorizontalDragGestures(
                                    onDragStart = { folderSwipeScope.launch { folderSwipeX.stop() } },
                                    onDragCancel = {
                                        folderSwipeScope.launch {
                                            folderSwipeX.animateTo(0f, androidx.compose.animation.core.spring(dampingRatio = 0.85f, stiffness = 420f))
                                        }
                                    },
                                    onDragEnd = {
                                        val go = folderSwipeX.value > threshold
                                        folderSwipeScope.launch {
                                            if (go) {
                                                folderSwipeX.animateTo(screenWidthPx, androidx.compose.animation.core.tween(170))
                                                val covered = pageShots[inFolder.parent ?: lib.root] != null // its picture is already in place: no fade
                                                if (!covered) folderEnter.snapTo(0f)
                                                ui.openFolder = inFolder.parent?.takeIf { it !== lib.root }
                                                folderSwipeX.snapTo(0f)
                                                folderEnter.animateTo(1f, androidx.compose.animation.core.tween(if (StyA11y.calm(context)) 0 else 180))
                                            } else {
                                                folderSwipeX.animateTo(0f, androidx.compose.animation.core.spring(dampingRatio = 0.85f, stiffness = 420f))
                                            }
                                        }
                                    },
                                ) { change, d ->
                                    val next = (folderSwipeX.value + d).coerceAtLeast(0f)
                                    if (next > 0f || folderSwipeX.value > 0f) {
                                        change.consume()
                                        folderSwipeScope.launch { folderSwipeX.snapTo(next) }
                                    }
                                }
                            }),
                            // The page runs behind the pill, so the list pads its own ends: the first row in from the edge,
                            // the last row past the floating buttons and the pill (a column of three buttons on a phone).
                            contentPadding = PaddingValues(
                                top = StySize.space4,
                                bottom = if (sideBar) 96.dp else (if (phone) 240.dp else 96.dp) + PILL_H + recRoom,
                            ),
                            horizontalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize)),
                            verticalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize)),
                        ) {
                            // The lists are plain lists, so what this block draws changes only when it is told: reading the version makes it run again after a change.
                            @Suppress("UNUSED_EXPRESSION") ui.version
                            // The search and the kinds go up with the list, as on the iPhone; the title and its buttons stay.
                            fullWidth("find") {
                                Column {
                                    if (searchBelow) OutlinedTextField(query, { query = it }, Modifier.fillMaxWidth().padding(bottom = StySize.space3).tourTarget("tab.search"), singleLine = true, placeholder = { Text("Search by name") })
                                    Row(Modifier.tourTarget("tab.kinds").horizontalScroll(rememberScrollState()).padding(top = StySize.space2, bottom = StySize.space2, end = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { // room for the soft shadows, which the scroll would clip
                                        if (query.isNotBlank()) SoftChip(byMeaning, "Match meaning") { byMeaning = !byMeaning }
                                        SoftChip(ui.filter == null, "All") { ui.filter = null }
                                        for (k in FileKind.entries) SoftChip(ui.filter == k, kindLabel(k)) { ui.filter = k }
                                    }
                                }
                            }
                            if (query.isNotBlank() && byMeaning) {
                                val found = meaningHits
                                when {
                                    found == null -> fullWidth("meaning-wait") { Text("Searching by meaning…", color = sty.inkMuted) }
                                    found.isFailure -> fullWidth("meaning-error") { Text(found.exceptionOrNull()?.message ?: "Something went wrong.", color = sty.inkMuted) }
                                    else -> {
                                        val list = found.getOrThrow()
                                        val files = lib.root.allFiles()
                                        val here = list.mapNotNull { h -> files.firstOrNull { (f, file) -> file.name == notHereName(h.path) && lib.path(f) == notHereFolder(h.path) } }
                                            .filter { ui.filter == null || it.second.kind == ui.filter }
                                        val elsewhere = list.mapNotNull { h -> notHere.firstOrNull { it.id == h.id } }
                                        if (here.isEmpty() && elsewhere.isEmpty()) fullWidth("meaning-empty") { Text("Nothing about that yet.", color = sty.inkMuted) }
                                        gridCards(here, "meaning")
                                        notHereRows(elsewhere, "meaning", showFolder = true)
                                    }
                                }
                            } else if (query.isNotBlank()) {
                                val files = lib.root.allFiles()
                                val hitPages = mutableMapOf<NoteFile, Int>()
                                val fromAtrium = atriumHits.mapNotNull { h ->
                                    files.firstOrNull { (f, file) -> file.name == notHereName(h.path) && lib.path(f) == notHereFolder(h.path) }
                                        ?.also { if (h.page > 0) hitPages.putIfAbsent(it.second, h.page) }
                                }.filter { ui.filter == null || it.second.kind == ui.filter }
                                val hits = (lib.search(query, ui.filter) + fromAtrium).distinctBy { it.second }
                                val elsewhere = atriumHits.mapNotNull { h -> notHere.firstOrNull { it.id == h.id } }
                                val elsewherePages = atriumHits.filter { it.page > 0 }.associate { it.id to it.page }
                                if (hits.isEmpty() && elsewhere.isEmpty()) fullWidth("search-empty") { Text("Nothing matched that.", color = sty.inkMuted) }
                                gridCards(hits, "search", hitPages)
                                notHereRows(elsewhere, "search", showFolder = true, pages = elsewherePages)
                            } else if (inFolder != null) {
                                val folders = inFolder.folders.sortedBy { it.name.lowercase() }
                                val files = visible(inFolder.files)
                                if (inFolder.folders.isEmpty() && inFolder.files.isEmpty()) {
                                    fullWidth("folder-empty") { Text("Empty folder. Tap the pen and paper to add a note.", color = sty.inkMuted) }
                                } else {
                                    if (files.isEmpty() && inFolder.files.isNotEmpty()) fullWidth("filter-empty") { Text("No ${ui.filter?.let(::kindLabel)} files here.", color = sty.inkMuted) }
                                    gridTiles(folders, "folder")
                                    gridCards(files.map { inFolder to it }, "folder")
                                }
                                notHereRows(notHereIn(notHere, lib.path(inFolder)), "folder", showFolder = false)
                            } else if (lib.root.allFolders().size == 1 && lib.root.files.isEmpty()) {
                                fullWidth("empty-title") { Text("Nothing here yet", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineMedium) }
                                fullWidth("empty-body") { Text("Tap the pen and paper to write your first note, or the plus to add a folder.", color = sty.inkMuted) }
                                notHereRows(notHere, "empty", showFolder = true)
                            } else {
                                val pinnedFolders = lib.pinnedFolders()
                                val pinnedFiles = lib.pinnedFiles().filter { ui.filter == null || it.second.kind == ui.filter }
                                if (pinnedFolders.isNotEmpty() || pinnedFiles.isNotEmpty()) {
                                    fullWidth("pinned-heading") { Section("Pinned", ui.pinnedOpen) { ui.pinnedOpen = !ui.pinnedOpen } }
                                    fullWidth("pinned-body") {
                                        Reveal(ui.pinnedOpen) {
                                            Column {
                                                if (pinnedFolders.isNotEmpty()) {
                                                    SubHeading("Pinned folders")
                                                    FlowRow(horizontalArrangement = Arrangement.spacedBy(gridGap(ui.folderSize)), verticalArrangement = Arrangement.spacedBy(gridGap(ui.folderSize))) {
                                                        pinnedFolders.forEach { folder -> key(libKey("pinned-folder", folder)) { FolderTile(folder) } }
                                                    }
                                                }
                                                if (pinnedFiles.isNotEmpty()) {
                                                    Box(Modifier.padding(top = if (pinnedFolders.isNotEmpty()) StySize.space4 else 0.dp)) { SubHeading("Pinned notes") }
                                                    FlowRow(horizontalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize)), verticalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize))) {
                                                        pinnedFiles.forEach { (folder, file) -> key(libKey("pinned-file", file)) { Card(folder, file) } }
                                                    }
                                                }
                                            }
                                        }
                                    }
                                }
                                val recent = lib.recent(6, ui.filter)
                                if (recent.isNotEmpty()) {
                                    fullWidth("recent-heading") { Box(Modifier.padding(top = StySize.space5)) { Section("Recent", ui.recentOpen) { ui.recentOpen = !ui.recentOpen } } }
                                    fullWidth("recent-body") {
                                        Reveal(ui.recentOpen) {
                                            Row(Modifier.tourTarget("tab.recent").horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize))) {
                                                recent.forEach { (folder, file) -> key(libKey("recent", file)) { Card(folder, file) } }
                                            }
                                        }
                                    }
                                }
                                if (lib.root.folders.isNotEmpty()) {
                                    fullWidth("folders-heading") { Box(Modifier.padding(top = StySize.space5).tourTarget("tab.folders")) { Section("Folders") } }
                                    gridTiles(lib.root.folders.sortedBy { it.name.lowercase() }, "folders")
                                }
                                val loose = visible(lib.root.files)
                                if (loose.isNotEmpty()) {
                                    fullWidth("files-heading") { Box(Modifier.padding(top = StySize.space5)) { Section("Files") } }
                                    gridCards(loose.map { lib.root to it }, "files")
                                }
                                notHereRows(notHere, "home", showFolder = true)
                            }
                        }
                    }
                }
                if (tab == 0 && !(phone && ui.panelOpen)) { // a phone's folder panel lies over them
                    // Both buttons write straight away, no chooser: the stylus makes a handwritten note, the lines a Markdown
                    // one. Holding either opens today's note when daily notes are on.
                    val tapView = androidx.compose.ui.platform.LocalView.current
                    val tapHaptic = { tapView.performHapticFeedback(android.view.HapticFeedbackConstants.VIRTUAL_KEY) } // a light tap felt on a new note button
                    val quickInk: () -> Unit = {
                        tapHaptic()
                        if (here === lib.root) ui.attempt(context, "make the quick note") { open(lib.quickNote(defaultLook(settings))) }
                        else ui.attempt(context, "make the note") { open(lib.newFile(here, quickNoteName(System.currentTimeMillis()), defaultLook(settings))) }
                    }
                    val quickMd: () -> Unit = {
                        tapHaptic()
                        if (here === lib.root) ui.attempt(context, "make the quick note") { open(lib.quickMarkdown()) }
                        else ui.attempt(context, "make the note") { open(lib.addFile(here, quickNoteName(System.currentTimeMillis()), FileKind.MARKDOWN)) }
                    }
                    val fabWrite: @Composable () -> Unit = {
                        if (phone) {
                            // One button on a phone, as on the iPhone: a tap is a Markdown quick note, a hold offers a
                            // handwritten note or today's note.
                            var holdMenu by remember { mutableStateOf(false) }
                            Box {
                                Box(
                                    Modifier.size(60.dp).tourTarget("tab.quick").styDepth(Depth.Card, StyShapes.Quick).clip(StyShapes.Quick).background(sty.honey)
                                        .semantics {
                                            contentDescription = if (here === lib.root) "Quick note" else "New note in ${here.name}"
                                            customActions = listOf(androidx.compose.ui.semantics.CustomAccessibilityAction("New handwritten note") { quickInk(); true })
                                        }
                                        .combinedClickable(
                                            onClick = quickMd,
                                            onLongClick = { tapView.performHapticFeedback(android.view.HapticFeedbackConstants.LONG_PRESS); holdMenu = true },
                                        ),
                                    contentAlignment = Alignment.Center,
                                ) { StyIcon(Ic.LINES, sty.onHoney, 26.dp) }
                                DropdownMenu(holdMenu, { holdMenu = false }, Modifier.width(230.dp)) {
                                    DropdownMenuItem({ Text("New ink note") }, { holdMenu = false; quickInk() }, leadingIcon = { StyIcon(Ic.STYLUS, sty.ink, 20.dp) })
                                    if (settings.dailyNotes) DropdownMenuItem({ Text("Today's daily note") }, { holdMenu = false; openToday() }, leadingIcon = { SvgIcon(CALENDAR, sty.ink, 20.dp) })
                                }
                            }
                        } else {
                            // A quick note: straight onto a page in Quick notes, no name to choose; the AI files it later.
                            Box(
                                Modifier.size(60.dp).tourTarget("tab.quick").styDepth(Depth.Card, StyShapes.Quick).clip(StyShapes.Quick).background(sty.surface).border(2.dp, sty.honeyText, StyShapes.Quick)
                                    .semantics { contentDescription = if (here === lib.root) "Quick note" else "New note in ${here.name}" }
                                    // The Markdown note, written straight away; inside a folder it is named by the time and not
                                    // a quick note, so the AI does not file it.
                                    .combinedClickable(
                                        onClick = quickMd,
                                        onLongClick = { if (settings.dailyNotes) openToday() }, // holding it opens today's note
                                    ),
                                contentAlignment = Alignment.Center,
                            ) { StyIcon(Ic.LINES, sty.ink, 26.dp) }
                            Box(
                                Modifier.size(60.dp).styDepth(Depth.Card, StyShapes.Quick).clip(StyShapes.Quick).background(sty.honey)
                                    .semantics { contentDescription = if (here === lib.root) "New handwritten note" else "New handwritten note in ${here.name}" }
                                    // Inside a folder: a handwritten note there, named by the time (ink has no title line to name it).
                                    .combinedClickable(onClick = quickInk, onLongClick = { if (settings.dailyNotes) openToday() }),
                                contentAlignment = Alignment.Center,
                            ) { StyIcon(Ic.STYLUS, sty.onHoney, 28.dp) }
                        }
                    }
                    // In portrait the buttons stand above the section pill (and above a recording bar in it); in tablet
                    // landscape the pill is along the left, so the usual corner.
                    if (phone) Column(Modifier.align(Alignment.BottomEnd).navigationBarsPadding().padding(end = StySize.space4, bottom = if (sideBar) StySize.space4 else PILL_H + StySize.space2 + StySize.space4 + recRoom), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) { fabWrite() }
                    }
                    else Row(Modifier.align(Alignment.BottomEnd).navigationBarsPadding().padding(end = StySize.space6, bottom = if (sideBar) StySize.space4 else PILL_H + StySize.space2 + StySize.space4 + recRoom), horizontalArrangement = Arrangement.spacedBy(StySize.space3)) { fabWrite() }
                }
            }
            val drawerScope = androidx.compose.runtime.rememberCoroutineScope()
            if (phone && tab == 0 && ui.panelOpen) { // over the page, a tap beside them or Back puts the folders away
                androidx.activity.compose.BackHandler { ui.panelOpen = false }
                Box(Modifier.fillMaxSize().clickable(remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, null, onClickLabel = "Close the folders") { ui.panelOpen = false })
            }
            // The panel stays composed (only unplaced while shut), so opening it the first time does not build the whole tree mid-slide.
            // In tablet landscape it runs under the section pill, so the pill frosts the panel's edge and the colours meet.
            // Brayden's folder tab: the panel is a drawer, always a little open at the left edge (beside the rail on a tablet in
            // landscape); shut, none of it shows, only the tab (Brayden, Dec 19).
            Box(Modifier.width(panelW + railW).fillMaxHeight().shownOnlyIf(tab == 0)
                .then(if (!ui.panelOpen) Modifier else Modifier.pointerInput(panelW) {
                    // A swipe left on the open folders puts them away, under the finger (only while open: shut, this lies over the page).
                    val panelPx = (panelW + railW).toPx()
                    val flick = androidx.compose.ui.input.pointer.util.VelocityTracker()
                    detectHorizontalDragGestures(
                        onDragStart = { flick.resetTracking(); panelDragging = true; drawerScope.launch { slideAnim.stop() } },
                        onDragCancel = { panelDragging = false; drawerScope.launch { slideAnim.animateTo(1f, slideSpring) } },
                        onDragEnd = {
                            panelDragging = false
                            val open = slideAnim.value > 0.5f && flick.calculateVelocity().x > -1200f
                            ui.panelOpen = open
                            drawerScope.launch { slideAnim.animateTo(if (open) 1f else 0f, slideSpring) }
                        },
                    ) { change, d ->
                        flick.addPosition(change.uptimeMillis, change.position)
                        change.consume()
                        drawerScope.launch { slideAnim.snapTo((slideAnim.value + d / panelPx).coerceIn(0f, 1f)) }
                    }
                })
                .graphicsLayer {
                    translationX = drawerShownPx(slide.value, (panelW + railW).toPx(), (railW + DRAWER_REST).toPx()) - (panelW + railW).toPx()
                    alpha = (slide.value * 12f).coerceIn(0f, 1f) // shut, nothing of it or its shadow shows, under the bar either
                }) {
                Box(Modifier.then(if (panelSeen) Modifier else Modifier.clearAndSetSemantics { })) {
                    FolderPanel(lib, ui, drag, hover, here, onOpen = ::open, onAction = { action = it }, onTrash = ::trashed, covers = phone, width = panelW, startPad = if (sideBar) railW else 0.dp, bottomPad = if (sideBar) 0.dp else PILL_H + StySize.space2 + recRoom)
                }
            }
            }
            // The folder tab rides the drawer's right edge, low down: drag it and the folders come out under the finger (past
            // half way, or a flick, they open; short of it they go back to the sliver), tap it to open or close them.
            if (tab == 0) {
                val tabScope = androidx.compose.runtime.rememberCoroutineScope()
                androidx.compose.foundation.layout.BoxWithConstraints(Modifier.fillMaxSize()) {
                    val tabY = maxHeight * DRAWER_TAB_AT - DRAWER_TAB_H / 2
                    Box(
                        Modifier.offset { IntOffset(drawerShownPx(slide.value, (panelW + railW).toPx(), (railW + DRAWER_REST).toPx()).roundToInt(), tabY.roundToPx()) }
                            .size(50.dp, DRAWER_TAB_H)
                            .systemGestureExclusion() // gesture navigation's back swipe leaves the tab to the drag
                            .pointerInput(railW) {
                                val panelPx = (panelW + railW).toPx()
                                val flick = androidx.compose.ui.input.pointer.util.VelocityTracker()
                                detectHorizontalDragGestures(
                                    onDragStart = { flick.resetTracking(); panelDragging = true; tabScope.launch { slideAnim.stop() } },
                                    onDragCancel = { panelDragging = false; tabScope.launch { slideAnim.animateTo(if (ui.panelOpen) 1f else 0f, slideSpring) } },
                                    onDragEnd = {
                                        panelDragging = false
                                        val v = flick.calculateVelocity().x
                                        val open = if (kotlin.math.abs(v) > 1200f) v > 0f else slideAnim.value > 0.5f
                                        ui.panelOpen = open
                                        tabScope.launch { slideAnim.animateTo(if (open) 1f else 0f, slideSpring) }
                                    },
                                ) { change, d ->
                                    change.consume()
                                    flick.addPosition(change.uptimeMillis, change.position)
                                    tabScope.launch { slideAnim.snapTo((slideAnim.value + d / panelPx).coerceIn(0f, 1f)) }
                                }
                            }
                            .clickable(remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, null) { ui.panelOpen = !ui.panelOpen }
                            .semantics { contentDescription = if (ui.panelOpen) "Close the folders" else "Folders" },
                        contentAlignment = Alignment.CenterStart,
                    ) {
                        // A tab on the side of the screen, raised like the plus and menu buttons, square where it meets the edge
                        // and rounded on its free side (Brayden, Dec 20).
                        Box(
                            Modifier.size(DRAWER_TAB_W, DRAWER_TAB_H).stySoft(StyShapes.EdgeTab),
                            contentAlignment = Alignment.Center,
                        ) { Box(Modifier.graphicsLayer { rotationZ = 180f * slide.value }) { StyIcon(Ic.CHEVRON, sty.ink, 18.dp) } }
                    }
                }
            }
            if (tab == 0) {
                Row(Modifier.align(Alignment.BottomStart).navigationBarsPadding().padding(start = if (sideBar) railW + StySize.space2 else if (phone) StySize.space4 else StySize.space6, bottom = if (sideBar) StySize.space4 else PILL_H + StySize.space2 + StySize.space4 + recRoom), horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                    // While something is dragged, the bin shows beside it: let go of a file or folder on it to send it to the trash.
                    androidx.compose.animation.AnimatedVisibility(
                        drag.item != null,
                        enter = androidx.compose.animation.scaleIn() + androidx.compose.animation.fadeIn() + androidx.compose.animation.expandHorizontally(),
                        exit = androidx.compose.animation.scaleOut() + androidx.compose.animation.fadeOut() + androidx.compose.animation.shrinkHorizontally(),
                    ) {
                        val over by remember { derivedStateOf { drag.overTrash() } }
                        val grow by androidx.compose.animation.core.animateFloatAsState(if (over) 1.15f else 1f, label = "bin grows")
                        androidx.compose.runtime.DisposableEffect(Unit) { onDispose { drag.trashBox = null } }
                        Box(
                            Modifier.size(60.dp).graphicsLayer { scaleX = grow; scaleY = grow }.shadow(8.dp, StyShapes.Fab).clip(StyShapes.Fab)
                                .background(sty.bg.copy(alpha = 0.7f)).background(if (over) sty.danger.copy(alpha = 0.4f) else sty.danger.copy(alpha = 0.22f)).border(2.dp, sty.danger, StyShapes.Fab)
                                .onGloballyPositioned { drag.trashBox = it.boundsInRoot() },
                            contentAlignment = Alignment.Center,
                        ) { StyIcon(Ic.TRASH, sty.ink, 28.dp) }
                    }
                }
            }
        }
        // Floating glass section pill: along the bottom in portrait/phone, vertical along the left on tablet landscape.
        // Integrates recording (pure glass) and docked cards/sheets (tinted glass), shrinks to a compact icon-only pill on scroll.
        val tabs = remember { listOf(Ic.LIBRARY to "Tabularium", Ic.NEXUS to "Nexus", Ic.MIC to "Audire", Ic.TRASH to "Trash", Ic.SETTINGS to "Settings") }
        val barView = androidx.compose.ui.platform.LocalView.current
        val recording = (AudireLive.note != null || AudireLive.starting) && !AudireLive.expanded
        val docked = pillDock.item
        val heavyTint = docked?.tinted == true
        var holdTab by remember { mutableStateOf<Int?>(null) }
        // What holding a section offers: its own making, so it need not be open first. The bar grows up into it (SectionBar's
        // menu in AppShell.swift); it fades out before the bar closes round the tabs, so nothing slides behind them.
        var shownHold by remember { mutableStateOf<Int?>(null) }
        val holdFade = remember { androidx.compose.animation.core.Animatable(0f) }
        LaunchedEffect(holdTab) {
            if (holdTab != null) { shownHold = holdTab; holdFade.animateTo(1f, androidx.compose.animation.core.tween(180)) }
            else { holdFade.animateTo(0f, androidx.compose.animation.core.tween(100)); shownHold = null }
        }
        LaunchedEffect(tab) { holdTab = null }
        val holdItems: @Composable (Int, Modifier) -> Unit = { idx, mod ->
            when (idx) {
                0 -> {
                    HoldItem("New Markdown", mod, icon = { StyIcon(Ic.LINES, it, 18.dp) }) { holdTab = null; tab = 0; newMarkdown = here }
                    HoldItem("New ink note", mod, icon = { StyIcon(Ic.STYLUS, it, 18.dp) }) { holdTab = null; tab = 0; creating = true }
                }
                1 -> HoldItem("New path", mod, icon = { StyIcon(Ic.ROUTE, it, 18.dp) }) { holdTab = null; tab = 1; SectionAsk.newPath = true }
                2 -> if (AudireLive.note != null) {
                    HoldItem(if (AudireLive.paused) "Resume" else "Pause", mod, icon = { SvgIcon(if (AudireLive.paused) "M8 5v14l11-7z" else "M8 5v14M16 5v14", it, 18.dp) }) { holdTab = null; AudireService.pause(context, !AudireLive.paused) }
                    HoldItem("Stop recording", mod, icon = { SvgIcon("M6 6h12v12H6z", it, 18.dp) }) { holdTab = null; AudireService.stop(context) }
                } else HoldItem("Start recording", mod, enabled = !AudireLive.starting, icon = { StyIcon(Ic.MIC, it, 18.dp) }) { holdTab = null; tab = 2; SectionAsk.record = true }
                3 -> HoldItem("Clear trash", mod, enabled = lib.trash.isNotEmpty(), danger = true, icon = { StyIcon(Ic.TRASH, it, 18.dp) }) { holdTab = null; tab = 3; SectionAsk.clearTrash = true }
            }
        }
        val expanded = recording || docked != null || shownHold != null
        // While the keyboard is up the tabs step aside, as on the iPhone: a search or a name being typed needs the room, and
        // the pill would only sit over the keyboard. A card docked in the pill (the Paths sheet) stays, without the tabs.
        val typing = @OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class) androidx.compose.foundation.layout.WindowInsets.isImeVisible
        val pillGone = typing && docked == null && !recording
        val pillAlign = if (sideBar) Alignment.CenterStart else Alignment.BottomCenter
        val pillOuterMod = if (sideBar) Modifier.align(pillAlign).padding(start = StySize.space3, top = StySize.space6, bottom = StySize.space6)
        else Modifier.align(pillAlign).navigationBarsPadding().padding(horizontal = if (phone) StySize.space3 else StySize.space6).padding(bottom = PILL_GAP)
        if (holdTab != null) {
            androidx.activity.compose.BackHandler { holdTab = null }
            Box(Modifier.fillMaxSize().pointerInput(Unit) { detectTapGestures { holdTab = null } }) // a tap anywhere on the page closes it
        }
        if (!pillGone) Box(pillOuterMod) {
            // Shrunk by a scroll (portrait only): landscape standing pill is always icon-only and never resizes on scroll.
            val mini = barMinimized && !expanded && !sideBar
                // The iPhone's bar (AppShell.swift SectionBar): a rounded rectangle, not a capsule, with a rounded-square lens.
                val pillShape = androidx.compose.foundation.shape.RoundedCornerShape(if (expanded) 28.dp else if (sideBar) 26.dp else 24.dp)
                val lensShape = androidx.compose.foundation.shape.RoundedCornerShape(16.dp)
                val spots = remember(sideBar) { androidx.compose.runtime.mutableStateMapOf<Int, androidx.compose.ui.unit.IntOffset>() }
                var spotSize by remember(sideBar) { mutableStateOf(androidx.compose.ui.unit.IntSize.Zero) }
                var tabsAt by remember(sideBar) { mutableStateOf(Offset.Zero) }
                val haptic = androidx.compose.ui.platform.LocalHapticFeedback.current
                // One spring drives both the pill's width/height and the labels' collapse, so the icons and glass shrink
                // together smoothly (never snapping the icons inward before the capsule resizes).
                val glassSpring = androidx.compose.animation.core.spring<Float>(dampingRatio = 0.84f, stiffness = 360f)
                val miniT by androidx.compose.animation.core.animateFloatAsState(if (mini) 1f else 0f, glassSpring, label = "pill mini")
                val itemH = (56f - (if (phone) 12f else 8f) * miniT).dp
                val labelH = if (sideBar) 0.dp else (14f * (1f - miniT)).dp
                val labelAlpha = if (sideBar) 0f else (1f - miniT * 1.4f).coerceIn(0f, 1f)
                val tabItems: @Composable () -> Unit = {
                    val tabRowMod = (if (sideBar) Modifier.width(RAIL_W).heightIn(max = 560.dp).fillMaxHeight() else Modifier.height(itemH + StySize.space1 * 2))
                        .padding(StySize.space1)
                        .onGloballyPositioned { tabsAt = it.positionInRoot() }
                        .pointerInput(sideBar, tabs.size) {
                            if (sideBar) {
                                detectVerticalDragGestures { change, _ ->
                                    // The tab under the finger, from where each one was placed: the recording strip stands
                                    // between two of them, and dividing the height evenly would jump a tab over it.
                                    val y = change.position.y
                                    val next = tabs.indices.firstOrNull { i -> spots[i]?.let { at -> y >= at.y && y <= at.y + spotSize.height } == true }
                                    if (next != null && next != tab) {
                                        tab = next
                                        haptic.performHapticFeedback(androidx.compose.ui.hapticfeedback.HapticFeedbackType.TextHandleMove)
                                    }
                                }
                            } else {
                                detectHorizontalDragGestures { change, _ ->
                                    val slot = size.width.toFloat() / tabs.size
                                    if (slot > 0f) {
                                        val next = (change.position.x / slot).toInt().coerceIn(0, tabs.lastIndex)
                                        if (next != tab) {
                                            tab = next
                                            haptic.performHapticFeedback(androidx.compose.ui.hapticfeedback.HapticFeedbackType.TextHandleMove)
                                        }
                                    }
                                }
                            }
                        }
                    Box(tabRowMod) {
                        spots[tab]?.let { target ->
                            val at by androidx.compose.animation.core.animateIntOffsetAsState(
                                target, androidx.compose.animation.core.spring(dampingRatio = 0.78f, stiffness = 400f), label = "tab highlight",
                            )
                            val d = androidx.compose.ui.platform.LocalDensity.current
                            Box(
                                Modifier.offset { at }.size(with(d) { spotSize.width.toDp() }, with(d) { spotSize.height.toDp() })
                                    .clip(lensShape).background(sty.honeyTint).border(1.dp, sty.honey.copy(alpha = 0.35f), lensShape),
                            )
                        }
                        val renderItem: @Composable (Int, Modifier) -> Unit = { i, itemMod ->
                            val (ic, label) = tabs[i]
                            val labelColour by androidx.compose.animation.animateColorAsState(if (tab == i) sty.honeyText else sty.ink, label = "tab label")
                            Box(itemMod, contentAlignment = Alignment.Center) {
                                Column(
                                    Modifier.fillMaxSize().tourTarget("bar.$i").clip(lensShape)
                                        .then(if (sideBar || mini) Modifier.semantics { contentDescription = label } else Modifier) // the name is the label, which an icon-only tab does not show
                                        .onGloballyPositioned {
                                            spots[i] = (it.positionInRoot() - tabsAt).let { p -> IntOffset(p.x.roundToInt(), p.y.roundToInt()) }
                                            spotSize = it.size
                                        }
                                        // No ripple: the honey spot sliding over is the feedback (a grey wash over the
                                        // icon is what made a held tab's icon seem to pop out).
                                        .combinedClickable(
                                            interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() },
                                            indication = null,
                                            onClick = {
                                                if (holdTab == i) { holdTab = null; return@combinedClickable }
                                                if (tab != i) barView.performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK) // a light tick on switching section
                                                tab = i; if (i == 0) ui.openFolder = null
                                            },
                                            onLongClick = if (i == 4) null else ({ holdTab = i }), // Settings makes nothing: nothing to offer
                                            onLongClickLabel = "More",
                                        ),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                    verticalArrangement = Arrangement.Center,
                                ) {
                                    StyIcon(ic, if (tab == i) sty.honeyText else sty.ink, 22.dp, bold = tab == i)
                                    if (!sideBar && labelH > 0.5.dp) Box(Modifier.height(labelH), contentAlignment = Alignment.TopCenter) {
                                        Text(label, Modifier.alpha(labelAlpha), color = labelColour, style = MaterialTheme.typography.labelSmall, fontSize = 10.sp, lineHeight = 13.sp, maxLines = 1, softWrap = false)
                                    }
                                }
                            }
                        }
                        if (sideBar) Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                            tabs.indices.forEach { i -> renderItem(i, Modifier.fillMaxWidth().weight(1f)) } // spread evenly down the bar
                        } else {
                            // Interpolate each tab slot width smoothly between full width and compact icon width so the
                            // pill and icons shrink in lockstep. On tablets keep the shrink subtle (440 -> 358 dp) like iPhone.
                            val fullW = minOf(screenDp - (if (phone) 24f else 64f), 440f)
                            val minSlot = if (phone) 52f else 70.4f
                            val slotW = ((fullW - 8f) / tabs.size).coerceAtLeast(minSlot)
                            val curSlotW = (slotW + (minSlot - slotW) * miniT).dp
                            Row(Modifier.fillMaxHeight()) {
                                tabs.indices.forEach { i -> renderItem(i, Modifier.width(curSlotW).fillMaxHeight()) }
                            }
                        }
                    }
                }
                val glassMod = Modifier
                    .then(if (sideBar) Modifier else Modifier.widthIn(max = minOf(screenDp - (if (phone) 24f else 64f), 440f).dp)) // a phone on its side keeps the upright width: a docked card grows the pill upward, not across (AppShell.swift)
                    .onGloballyPositioned { if (recording) recordingBar = it.boundsInRoot() }
                    .styPaper(pillShape, tinted = heavyTint)
                    // A docked card that sizes itself under a finger is followed exactly; anything else grows and shuts on a spring.
                    .animateContentSize(if (docked?.sizesItself == true) androidx.compose.animation.core.snap() else androidx.compose.animation.core.spring(dampingRatio = 0.82f, stiffness = 380f))
                if (sideBar) {
                    Row(glassMod, verticalAlignment = Alignment.CenterVertically) {
                        // What the bar holds stands over its tabs: a held section's menu, a recording on its end.
                        if (!typing) Column {
                            shownHold?.let { h ->
                                Column(Modifier.graphicsLayer { alpha = holdFade.value }.width(220.dp).padding(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) { holdItems(h, Modifier.fillMaxWidth()) }
                                Box(Modifier.width(220.dp).padding(horizontal = StySize.space3).height(1.dp).background(sty.edge))
                            }
                            if (recording) {
                                Box(Modifier.width(RAIL_W).padding(vertical = StySize.space2), contentAlignment = Alignment.Center) {
                                    if (AudireLive.starting) RecordingSkeleton(vertical = true) else RecordingBarVerticalContent(Modifier.fillMaxWidth())
                                }
                                Box(Modifier.width(RAIL_W).padding(horizontal = StySize.space2).height(1.dp).background(sty.edge))
                            }
                            tabItems()
                        }
                        docked?.let { item ->
                            Box(Modifier.width(1.dp).height(200.dp).background(sty.edge))
                            item.content()
                        }
                    }
                } else {
                    Column(glassMod) {
                        shownHold?.let { h ->
                            Row(Modifier.graphicsLayer { alpha = holdFade.value }.width(minOf(screenDp - (if (phone) 24f else 64f), 440f).dp).padding(StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { holdItems(h, Modifier.weight(1f)) }
                            Box(Modifier.fillMaxWidth().padding(horizontal = StySize.space3).height(1.dp).background(sty.edge))
                        }
                        docked?.let { item ->
                            item.content()
                            Box(Modifier.fillMaxWidth().padding(horizontal = StySize.space3).height(1.dp).background(sty.edge))
                        }
                        if (recording) {
                            if (AudireLive.starting) RecordingSkeleton(vertical = false)
                            else Box(Modifier.fillMaxWidth().clickable(onClickLabel = "Show full screen") { AudireLive.expanded = true }) {
                                RecordingBarContent()
                            }
                            Box(Modifier.fillMaxWidth().padding(horizontal = StySize.space3).height(1.dp).background(sty.edge))
                        }
                        if (!typing) tabItems()
                    }
                }
        }
        // What is being dragged follows the finger.
        drag.item?.let { d -> DragGhost(drag, d) }
        // The recording bar grown to the whole screen, over everything (it grows out of the bar and back into it).
        RecordingFullView(recordingBar)
        // The first-run tour, offered once on an empty notes folder (TourOverlay.kt).
        androidx.compose.runtime.LaunchedEffect(lib.root) {
            Shots.tour?.let(TourState::showForShots)
            TourState.maybeOffer(context, lib.root.files.isEmpty() && lib.root.folders.isEmpty())
        }
        fun trialOver() { settingsPage(SettingsSection.DEVELOPERS); ownUi.say("That was a trial. Nothing in it was kept.") }
        TourOverlay(
            onSelectTab = { tab = it },
            onSettingsSync = { settingsPage(SettingsSection.SYNC) },
            onMakeFirst = { makeFirst(it) },
            onJoin = { mine, order, done ->
                cscope.launch {
                    done(kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { sync.joinFirstNotes(mine.subject, order.map { mine.notes[it].second }) } }.isSuccess)
                }
            },
            onOpenMine = { ownUi.openFolder = it },
            onTrialOver = ::trialOver,
        )
        MiniTourOverlay { it.tab != null }
        androidx.compose.runtime.LaunchedEffect(MiniTour.running) {
            val b = MiniTour.running ?: return@LaunchedEffect
            if (b == StartBranch.MARKDOWN) context.startActivity(MarkdownActivity.practice(context))
            b.tab?.let { tab = it; ownUi.openFolder = null }
            if (b == StartBranch.IMPORT) settingsPage(SettingsSection.IMPORT)
            if (b == StartBranch.PAIR) settingsPage(SettingsSection.SYNC)
        }
        androidx.compose.runtime.LaunchedEffect(MiniTour.trialOver) { if (MiniTour.trialOver) { MiniTour.trialOver = false; trialOver() } }
        // A getting-started branch, asked for at the end of its mini tour, carried out here.
        androidx.compose.runtime.LaunchedEffect(Unit) { GettingStarted.attach(context) }
        androidx.compose.runtime.LaunchedEffect(GettingStarted.request) {
            val b = GettingStarted.request ?: return@LaunchedEffect
            GettingStarted.request = null
            when (b) {
                StartBranch.MARKDOWN -> { tab = 0; newMarkdown = here }
                StartBranch.INK -> { tab = 0; creating = true }
                StartBranch.FOLDER -> { tab = 0; action = Action.NewFolder(here) }
                StartBranch.DAILY -> { tab = 0; openToday() }
                StartBranch.IMPORT -> storage.onImport()
                StartBranch.PAIR -> settingsPage(SettingsSection.SYNC)
                StartBranch.RECORD -> tab = 2
            }
        }
        GettingStartedCard()
        androidx.compose.runtime.LaunchedEffect(Unit) { UpdateChecker.checkIfNeeded(context) }
        if (!TourState.active) { UpdateCardOverlay(); ReviewCardOverlay(); ArtCardOverlay(); EmptyCardOverlay() }
        // The 113 and 1,000 notes pages, and View All Notes / Restart App back to the top of the library.
        val noteCount = lib.root.allFiles().size
        androidx.compose.runtime.LaunchedEffect(noteCount) { ArtCards.count(context, noteCount) }
        androidx.compose.runtime.LaunchedEffect(ArtCards.goHome) { if (ArtCards.goHome > 0) { tab = 0; ui.openFolder = null } }
        // Top message card (8 seconds, screen-reader announced, swipe up to dismiss, with optional Undo action).
        val msg = ui.notice
        val onUndo = ui.undo
        var noticeDragY by remember(ui.noticeId) { mutableStateOf(0f) }
        androidx.compose.runtime.LaunchedEffect(ui.noticeId) {
            if (ui.notice != null) {
                kotlinx.coroutines.delay(8000)
                ui.clearNotice()
            }
        }
        val calm = StyA11y.calm(context)
        androidx.compose.animation.AnimatedVisibility(
            visible = msg != null,
            modifier = Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = StySize.space2, start = StySize.space4, end = StySize.space4),
            enter = androidx.compose.animation.fadeIn(androidx.compose.animation.core.tween(if (calm) 0 else 160)),
            exit = androidx.compose.animation.fadeOut(androidx.compose.animation.core.tween(if (calm) 0 else 140)),
        ) {
            if (msg != null) {
                Row(
                    Modifier
                        .widthIn(max = 560.dp)
                        .graphicsLayer { translationY = noticeDragY.coerceAtMost(0f) }
                        .pointerInput(ui.noticeId) {
                            detectVerticalDragGestures(
                                onDragEnd = {
                                    if (noticeDragY < -28f) ui.clearNotice()
                                    noticeDragY = 0f
                                },
                                onDragCancel = { noticeDragY = 0f },
                            ) { _, dy ->
                                if (dy < 0f || noticeDragY < 0f) noticeDragY = (noticeDragY + dy).coerceAtMost(0f)
                            }
                        }
                        .styDepth(Depth.Card, StyShapes.Md)
                        .clip(StyShapes.Md)
                        .background(sty.surface)
                        .border(1.dp, sty.edge, StyShapes.Md)
                        .padding(horizontal = StySize.space4, vertical = StySize.space3)
                        .semantics { liveRegion = LiveRegionMode.Polite },
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(StySize.space3),
                ) {
                    Text(msg, Modifier.weight(1f, fill = false), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                    if (onUndo != null) {
                        TextButton({ ui.clearNotice(); onUndo() }) { Text("Undo", color = sty.honeyText) }
                    }
                }
            }
        }
    }
    }

    coverFor?.let { f -> CoverPicker(f, covers) { coverFor = null } }

    newMarkdown?.let { folder ->
        // No name to ask for: the note opens on its "# " title line, and what is typed there names it on the way out.
        androidx.compose.runtime.LaunchedEffect(folder) { newMarkdown = null; ui.attempt(context, "make the file") { open(lib.addFile(folder, "Untitled", FileKind.MARKDOWN)) } }
    }

    if (picking) TemplateDialog(lib, inkToo = copyInk != null, onDismiss = { picking = false }) { t, name ->
        picking = false
        if (clash(name, here.files.map { it.name })) return@TemplateDialog
        fromTemplate(t, here, name)
    }

    if (creating) NewFileDialog(lib, here, settings, onDismiss = { creating = false }) { name, folder, look ->
        if (clash(name, folder.files.map { it.name })) return@NewFileDialog
        creating = false
        ui.attempt(context, "make the note") { open(lib.newFile(folder, name, look)) }
    }

    when (val a = action) {
        is Action.RenameFile -> NameDialog("Rename file", a.file.name, { action = null }) { n ->
            if (clash(n, a.folder.files.filter { it !== a.file }.map { it.name })) return@NameDialog
            action = null
            val old = a.file.name
            if (ui.attempt(context, "rename it") { lib.renameFile(a.folder, a.file, n) } && a.file.name != old) {
                val now = a.file.name
                offerUndo("Renamed \"$old\" to \"$now\".") { lib.putBack(a.file, a.folder, old, a.folder, now) }
            }
        }
        is Action.RenameFolder -> NameDialog("Rename folder", a.folder.name, { action = null }) { n ->
            if (clash(n, (a.folder.parent?.folders ?: emptyList()).filter { it !== a.folder }.map { it.name })) return@NameDialog
            action = null
            val old = a.folder.name
            val parent = a.folder.parent
            if (ui.attempt(context, "rename it") { lib.renameFolder(a.folder, n) } && a.folder.name != old && parent != null) {
                val now = a.folder.name
                offerUndo("Renamed \"$old\" to \"$now\".") { lib.putBack(a.folder, parent, old, parent, now) }
            }
        }
        is Action.MoveFile -> MoveDialog(lib, null, { action = null }) { to ->
            action = null
            val old = a.file.name
            if (ui.attempt(context, "move it") { lib.moveFile(a.folder, a.file, to) } && to !== a.folder) {
                val now = a.file.name
                offerUndo(movedText(old, now, to)) { lib.putBack(a.file, a.folder, old, to, now) }
            }
        }
        is Action.MoveFolder -> MoveDialog(lib, a.folder, { action = null }) { to ->
            action = null
            val from = a.folder.parent
            val old = a.folder.name
            var ok = false
            ui.attempt(context, "move it") { ok = lib.moveFolder(a.folder, to); if (!ok) ui.say("A folder cannot go inside itself") }
            if (ok && from != null && from !== to) {
                val now = a.folder.name
                offerUndo(movedText(old, now, to)) { lib.putBack(a.folder, from, old, to, now) }
            }
        }
        is Action.DeleteFile -> DeleteDialog("Delete \"${a.file.name}\"?", sync.status.paired, sync.status.notebooks, listOf(a.file), { action = null }) { action = null; delete(listOf(a.file), it) }
        is Action.DeleteFolder -> DeleteDialog(
            "Delete the folder \"${a.folder.name}\" and everything in it (${a.folder.allFiles().size} file(s))?", sync.status.paired, sync.status.notebooks, listOf(a.folder), { action = null },
        ) { action = null; delete(listOf(a.folder), it) }
        is Action.ColourFolder -> AlertDialog(
            onDismissRequest = { action = null }, title = { Text("Colour for \"${a.folder.name}\"") },
            text = {
                Swatches(a.folder.color) { c ->
                    val old = a.folder.color
                    a.folder.color = c; action = null; ui.changed()
                    if (old != c) offerUndo("Changed the colour of \"${a.folder.name}\".") {
                        if (a.folder.color != c) false else { a.folder.color = old; true }
                    }
                }
            },
            confirmButton = {}, dismissButton = { TextButton({ action = null }) { Text("Cancel") } },
        )
        is Action.NewFolder -> NewFolderDialog({ action = null }) { name, color ->
            if (clash(name, a.parent.folders.map { it.name })) return@NewFolderDialog
            action = null
            if (ui.attempt(context, "make the folder") { lib.newFolder(name, color, a.parent) }) GettingStarted.complete(context, StartBranch.FOLDER)
        }
        Action.ViewOptions -> ViewOptionsDialog(ui) { action = null }
        Action.MoveSelected -> MoveDialog(lib, null, { action = null }) { to ->
            val items = ui.selected.toList()
            var done = 0; var refused = 0; var why: String? = null
            val back = mutableListOf<() -> Boolean>()
            for (x in items) {
                try {
                    if (x is NoteFile) {
                        val from = parentOf(x)
                        if (from != null && from !== to) {
                            val old = x.name
                            lib.moveFile(from, x, to)
                            val now = x.name
                            back.add { lib.putBack(x, from, old, to, now) }
                        }
                    } else if (x is Folder) {
                        val from = x.parent
                        val old = x.name
                        if (!lib.moveFolder(x, to)) refused++
                        else if (from != null && from !== to) {
                            val now = x.name
                            back.add { lib.putBack(x, from, old, to, now) }
                        }
                    }
                    done++
                } catch (e: java.io.IOException) { why = e.message }
            }
            action = null; ui.stopSelect(); ui.changed()
            when {
                why != null -> ui.say("Moved $done of ${items.size}. Could not do the rest: $why")
                refused > 0 -> ui.say("A folder cannot go inside itself")
                back.isNotEmpty() -> offerUndo("Moved ${if (back.size == 1) "1 item" else "${back.size} items"} to ${placeName(to)}.") {
                    var all = true
                    for (b in back.asReversed()) if (!b()) all = false
                    all
                }
            }
        }
        Action.DeleteSelected -> DeleteDialog("Delete ${ui.selected.size} selected item(s)?", sync.status.paired, sync.status.notebooks, ui.selected.toList(), { action = null }) {
            val items = ui.selected.toList()
            action = null; delete(items, it)
        }
        null -> {}
    }
}

@Composable
private fun Crumb(text: String, hovered: Boolean, modifier: Modifier, onClick: () -> Unit) {
    val sty = LocalSty.current
    Text(
        text, modifier.clip(StyShapes.Md).background(if (hovered) sty.honeyTint else Color.Transparent)
            .clickable(onClick = onClick).heightIn(min = StySize.touch).wrapContentHeight().padding(horizontal = StySize.space2),
        color = sty.honeyText, maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelLarge,
    )
}

@Composable
internal fun Swatches(chosen: Int?, onPick: (Int?) -> Unit) {
    val sty = LocalSty.current
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(0.dp)) {
        folderColours.forEach { (label, c) ->
            Column(Modifier.clip(StyShapes.Md).clickable { onPick(c) }.padding(StySize.space1), horizontalAlignment = Alignment.CenterHorizontally) {
                Box(
                    Modifier.size(40.dp).clip(CircleShape).background(c?.let { Color(it) } ?: sty.surface)
                        .border(if (c == chosen) 3.dp else 1.dp, if (c == chosen) sty.ink else sty.borderStrong, CircleShape),
                )
                Text(label, color = sty.inkMuted, style = MaterialTheme.typography.labelSmall)
            }
        }
    }
}

@Composable
internal fun NewFolderDialog(onDismiss: () -> Unit, onOk: (String, Int?) -> Unit) {
    var name by remember { mutableStateOf("") }
    var color by remember { mutableStateOf<Int?>(null) }
    val bad = name.isNotBlank() && !isPortableName(name)
    AlertDialog(
        onDismissRequest = onDismiss, title = { Text("New folder") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                OutlinedTextField(
                    name, { name = it }, label = { Text("Name") }, singleLine = true,
                    isError = bad,
                    supportingText = if (bad) { { Text(WINDOWS_NAME_HINT) } } else null,
                )
                Swatches(color) { color = it }
            }
        },
        confirmButton = { Button({ onOk(name, color) }, enabled = name.isNotBlank() && !bad) { Text("Create") } },
        dismissButton = { TextButton(onDismiss) { Text("Cancel") } },
    )
}

/** A heading. With [open] set it is an accordion: tap to fold the section up or down. */
@Composable
private fun Section(text: String, open: Boolean? = null, onToggle: () -> Unit = {}) {
    val sty = LocalSty.current
    val turn by androidx.compose.animation.core.animateFloatAsState(if (open == true) 90f else 0f, label = "chevron")
    Row(
        Modifier.then(if (open != null) Modifier.clip(StyShapes.Md).clickable(onClick = onToggle) else Modifier).padding(bottom = StySize.space2),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (open != null) Box(Modifier.rotate(turn)) { StyIcon(Ic.CHEVRON, sty.inkMuted, 22.dp) }
        Text(text, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
    }
}

@Composable
private fun SubHeading(text: String) =
    Text(text, color = LocalSty.current.inkMuted, style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(start = StySize.space2, bottom = StySize.space2))

/**
 * The pin mark: a small wax seal, pressed on the lower-left corner of a card (the selection mark has the top right) and
 * after the name in a list. Honey-text wax, a honey ring, and a carved S when there is room for it (2026-12-15).
 */
@Composable
internal fun PinBadge(size: androidx.compose.ui.unit.Dp = 30.dp) {
    val sty = LocalSty.current
    Box(Modifier.size(size).semantics { contentDescription = "Pinned" }, contentAlignment = Alignment.Center) {
        androidx.compose.foundation.Canvas(Modifier.matchParentSize()) {
            val r = this.size.minDimension / 2
            val edge = androidx.compose.ui.graphics.Path().apply {
                for (k in 0..96) {
                    val a = k / 96.0 * 2 * Math.PI
                    val rr = r * (0.92f + 0.08f * kotlin.math.cos(a * 13).toFloat())
                    val x = center.x + rr * kotlin.math.sin(a).toFloat(); val y = center.y - rr * kotlin.math.cos(a).toFloat()
                    if (k == 0) moveTo(x, y) else lineTo(x, y)
                }
                close()
            }
            drawPath(edge, sty.honeyText)
            val ring = maxOf(1.dp.toPx(), this.size.minDimension / 26)
            drawCircle(sty.honey, radius = r * 0.6f - ring / 2, style = androidx.compose.ui.graphics.drawscope.Stroke(ring))
        }
        if (size >= 22.dp) Text("S", color = sty.bg, fontFamily = DisplayFont, fontSize = (size.value * 0.4f).sp, lineHeight = (size.value * 0.4f).sp)
    }
}

private fun cardSub(file: NoteFile, now: Long) = if (file.hasPages) agoText(now, file.opened) else kindLabel(file.kind)

/** A file as a card (cover, name, when it was opened). Also what is shown lifted while it is dragged. */
@Composable
internal fun CardFace(color: Int?, file: NoteFile, w: Dp, sub: String, modifier: Modifier, picked: Boolean? = null, onConflict: (() -> Unit)? = null, refresh: Int = 0) {
    val sty = LocalSty.current
    Box(Modifier.width(w)) {
    Column(
        Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).border(if (picked == true) 2.dp else 1.dp, if (picked == true) sty.honeyText else sty.border, StyShapes.Lg)
            .background(sty.surface).then(modifier).padding(cardInset(w)),
    ) {
        color?.let { Box(Modifier.fillMaxWidth().height(4.dp).clip(StyShapes.Stripe).background(Color(it))) }
        Box {
            Cover(file, w - cardInset(w) * 2, w * 1.1f - StySize.space2, Modifier.padding(top = StySize.space2), refresh) // the card's width less its padding
            if (file.pinned) Box(Modifier.align(Alignment.BottomStart).padding(StySize.space1)) { PinBadge() } // clear of the selection mark, top right
            (if (file.missing) "Missing" else if (file.contested) "Conflict" else null)?.let { label -> Box(
                Modifier.align(Alignment.Center).clip(StyShapes.Md).background(sty.surface.copy(alpha = 0.9f)).border(1.dp, sty.danger, StyShapes.Md)
                    .then(if (onConflict != null && file.contested && !file.missing) Modifier.clickable(onClickLabel = "Settle the conflict", onClick = onConflict).heightIn(min = StySize.touch).wrapContentHeight() else Modifier)
                    .padding(horizontal = StySize.space3, vertical = StySize.space1),
            ) { Text(label, color = sty.danger, style = MaterialTheme.typography.titleSmall) } }
        }
        Text(file.name, Modifier.padding(top = StySize.space2), color = sty.ink, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
        Text(sub, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    }
    picked?.let { SelectHex(it, Modifier.align(Alignment.TopEnd).padding(StySize.space2)) }
    }
}

/** A folder tile: coloured icon, name, file count. Also what is shown lifted while it is dragged. */
@Composable
internal fun FolderFace(folder: Folder, w: Dp, total: Int, hovered: Boolean, modifier: Modifier, picked: Boolean? = null) {
    val sty = LocalSty.current
    Box(Modifier.width(w)) {
    Column(
        Modifier.fillMaxWidth().clip(StyShapes.Lg).background(if (hovered || picked == true) sty.honeyTint else if (picked == false) sty.surface else Color.Transparent)
            .then(if (picked != null) Modifier.border(if (picked) 2.dp else 1.dp, if (picked) sty.honeyText else sty.edge, StyShapes.Lg) else Modifier)
            .then(modifier).padding(start = cardInset(w), end = cardInset(w), bottom = cardInset(w), top = cardInset(w)),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box {
            FolderIcon(folder.color?.let { Color(it) } ?: sty.borderStrong, Modifier.width(w * 0.73f).height(w * 0.59f))
            if (folder.pinned) Box(Modifier.align(Alignment.BottomStart).offset((-4).dp, 4.dp)) { PinBadge() }
        }
        Text(folder.name, Modifier.padding(top = StySize.space2), color = sty.ink, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
        Text(if (total == 1) "1 file" else "$total files", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    }
    picked?.let { SelectHex(it, Modifier.align(Alignment.TopEnd).padding(StySize.space2)) }
    }
}

/**
 * The selection mark in the top-right corner of a card in select mode: an empty honeycomb hexagon, or a honey one with a
 * tick once picked (SelectHex in LibraryCards.swift; the canvas draws the same for pages being chosen).
 */
@Composable
internal fun SelectHex(picked: Boolean, modifier: Modifier) {
    val sty = LocalSty.current
    Canvas(modifier.size(width = 26.dp, height = 28.dp).semantics { contentDescription = if (picked) "Selected" else "Not selected" }) {
        val inset = 1.dp.toPx()
        val r = (size.height - 2 * inset) / 2
        val c = Offset(size.width / 2, size.height / 2)
        val hex = hexagonPath(c.x, c.y, r).asComposePath()
        drawPath(hex, if (picked) sty.honey else sty.surface)
        drawPath(hex, if (picked) sty.honeyText else sty.borderStrong, style = Stroke(1.5.dp.toPx(), join = androidx.compose.ui.graphics.StrokeJoin.Round))
        if (picked) {
            val tick = androidx.compose.ui.graphics.Path().apply { hexTick(c.x, c.y, r) { x, y, first -> if (first) moveTo(x, y) else lineTo(x, y) } }
            drawPath(tick, sty.onHoney, style = Stroke(2.5.dp.toPx(), cap = androidx.compose.ui.graphics.StrokeCap.Round, join = androidx.compose.ui.graphics.StrokeJoin.Round))
        }
    }
}

/**
 * The thing being dragged, picked up like an icon on a phone: it grows a little, throws a shadow, and follows the
 * finger on a spring so it trails behind and swings a few degrees in the direction of travel.
 */
@Composable
private fun DragGhost(drag: DragState, d: Dragged) {
    val sty = LocalSty.current
    val target = drag.pos - drag.grab
    val at by androidx.compose.animation.core.animateOffsetAsState(target, androidx.compose.animation.core.spring(0.65f, 220f), label = "trail")
    var lifted by remember { mutableStateOf(false) }
    androidx.compose.runtime.LaunchedEffect(Unit) { lifted = true }
    val grow by androidx.compose.animation.core.animateFloatAsState(
        if (lifted) 1.1f else 1f, androidx.compose.animation.core.spring(0.5f, 400f), label = "lift",
    )
    val swing = ((target.x - at.x) * 0.1f).coerceIn(-12f, 12f) // it lags behind, so this leans into the move
    val width = with(androidx.compose.ui.platform.LocalDensity.current) { drag.size.width.toDp() }
    Box(
        Modifier.offset { IntOffset(at.x.roundToInt(), at.y.roundToInt()) }.width(width)
            .graphicsLayer { scaleX = grow; scaleY = grow; rotationZ = swing; clip = false }.styDepth(Depth.Card, StyShapes.Lg), // a card under the finger floats
    ) {
        val look = d.preview
        if (look != null) look()
        else Text(d.label, Modifier.clip(StyShapes.Md).background(sty.honey).padding(horizontal = StySize.space3, vertical = StySize.space2), color = sty.onHoney, maxLines = 1)
    }
}

/**
 * A tiny picture of the file: its first page for ink, text lines for Markdown, a page with a tag for a PDF. [refresh] is the library's change
 * count: what the picture depends on is not watched by Compose, so a new count is what makes a kept card look again.
 */
@Composable
internal fun Cover(file: NoteFile, width: Dp, height: Dp, modifier: Modifier, @Suppress("UNUSED_PARAMETER") refresh: Int = 0) {
    // The size is given, not measured (BoxWithConstraints): measuring first built each cover in a second pass, and a hard fling brings
    // in many cards in one frame.
    if (file.kind == FileKind.MARKDOWN) { MarkdownCover(file, width, height, modifier); return }
    val sty = LocalSty.current
    val p = Covers.shown(file)?.page
    val context = LocalContext.current
    val version = Covers.version(file)
    val density = LocalDensity.current
    Box(modifier.size(width, height)) {
        val aspect = if (p == null) 0.75f else if (p.infinite) 1f else p.width.toFloat() / p.height
        val targetPx = with(density) {
            val maxW = width.toPx()
            val maxH = height.toPx()
            (minOf(maxH, maxW / aspect) * aspect).roundToInt().coerceAtLeast(1)
        }
        val bucket = Covers.bucket(targetPx)
        // A cache hit is available in the first frame, so changing the card size does not flash a placeholder.
        val initial = remember(file, version, bucket) { Covers.peek(file, bucket, version) }
        val picture by produceState(initial, file, version, bucket) { value = Covers.of(context, file, bucket) }
        Canvas(Modifier.fillMaxSize()) {
            val h = minOf(size.height, size.width / aspect)
            val w = h * aspect
            val x0 = (size.width - w) / 2; val y0 = (size.height - h) / 2
            drawRect(if (p != null && p.color != 0) Color(p.color) else Color.White, Offset(x0, y0), androidx.compose.ui.geometry.Size(w, h))
            drawRect(sty.border, Offset(x0, y0), androidx.compose.ui.geometry.Size(w, h), style = Stroke(1f))
            val pic = picture?.pick(w.roundToInt())
            if (pic != null) {
                drawImage(pic, dstOffset = androidx.compose.ui.unit.IntOffset(x0.roundToInt(), y0.roundToInt()), dstSize = androidx.compose.ui.unit.IntSize(w.roundToInt(), h.roundToInt()), filterQuality = androidx.compose.ui.graphics.FilterQuality.Medium)
                drawRect(sty.border, Offset(x0, y0), androidx.compose.ui.geometry.Size(w, h), style = Stroke(1f))
                return@Canvas
            }
            val step = h / 14
            val ruling = Color(0xFFC9D3E6) // the paper is white in both themes, so its lines are too
            when {
                p == null -> { // Markdown or PDF: grey bars like a page of text
                    var y = y0 + step * 2; var i = 0
                    while (y < y0 + h - step) { drawLine(Color(0xFFB8B8B8), Offset(x0 + step, y), Offset(x0 + w - step * (if (i % 3 == 2) 4 else 1), y), 3f); y += step; i++ }
                }
                p.template == Template.TEMPLATE_BLANK -> {}
                p.template in listOf(Template.TEMPLATE_LINED, Template.TEMPLATE_LINED_NARROW, Template.TEMPLATE_LINED_WIDE) -> { var y = y0 + step * 2; while (y < y0 + h) { drawLine(ruling, Offset(x0, y), Offset(x0 + w, y)); y += step } }
                else -> { // every other style looks like a grid at this size
                    var y = y0 + step; while (y < y0 + h) { drawLine(ruling, Offset(x0, y), Offset(x0 + w, y)); y += step }
                    var x = x0 + step; while (x < x0 + w) { drawLine(ruling, Offset(x, y0), Offset(x, y0 + h)); x += step }
                }
            }
        }
    }
}

@Composable
internal fun NameDialog(title: String, start: String, onDismiss: () -> Unit, onOk: (String) -> Unit) {
    var text by remember { mutableStateOf(start) }
    val bad = text.isNotBlank() && !isPortableName(text)
    AlertDialog(
        onDismissRequest = onDismiss, title = { Text(title) },
        text = {
            OutlinedTextField(
                text, { text = it }, singleLine = true,
                isError = bad,
                supportingText = if (bad) { { Text(WINDOWS_NAME_HINT) } } else null,
            )
        },
        confirmButton = { Button({ onOk(text) }, enabled = text.isNotBlank() && !bad) { Text("Save") } },
        dismissButton = { TextButton(onDismiss) { Text("Cancel") } },
    )
}

/** Deletes always say where they reach. Everywhere needs an atrium ([paired]); "this device" is the default button. */
@Composable
private fun DeleteDialog(title: String, paired: Boolean, notebooks: Boolean, items: List<Any>, onDismiss: () -> Unit, onDelete: (DeleteScope) -> Unit) {
    val sty = LocalSty.current
    AlertDialog(
        onDismissRequest = onDismiss, title = { Text(title) },
        text = {
            Text(
                if (paired && !canDeleteEverywhere(items, notebooks)) "Only Markdown files sync for now, so this can only be deleted from this device. It goes to the trash first, so you can bring it back."
                else if (paired) "From this device only: it is removed here once the atrium has this exact version, and stays on the atrium. Everywhere: it goes to the trash here and on the atrium, and on your other devices when they sync. Either way it goes to the trash first, so you can bring it back."
                else "It goes to the trash on this device first, so you can bring it back. \"Delete everywhere\" is not available until this device is paired with an atrium.",
            )
        },
        confirmButton = { Button({ onDelete(DeleteScope.THIS_DEVICE) }, colors = ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = androidx.compose.ui.graphics.Color.White)) { Text("Delete from this device") } },
        dismissButton = { TextButton({ onDelete(DeleteScope.EVERYWHERE) }, enabled = paired && canDeleteEverywhere(items, notebooks)) { Text("Delete everywhere") }; TextButton(onDismiss) { Text("Cancel") } },
    )
}

@Composable
private fun ViewOptionsDialog(ui: LibUi, onDone: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDone, title = { Text("View options") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Chips("File size", Size3.entries.map { it.label }, ui.noteSize.ordinal) { ui.noteSize = Size3.entries[it] }
                Chips("Folder size", Size3.entries.map { it.label }, ui.folderSize.ordinal) { ui.folderSize = Size3.entries[it] }
                Chips("Sort files by", listOf("Name", "Last opened", "Created"), ui.sort.ordinal) { ui.sort = Sort.entries[it] }
            }
        },
        confirmButton = { Button(onDone) { Text("Done") } },
    )
}


/** A new ink file: name, folder, and the first page's starting look (each page can change it later). */
@Composable
private fun NewFileDialog(lib: Library, start: Folder, settings: AppSettings, onDismiss: () -> Unit, onCreate: (String, Folder, NewFileLook) -> Unit) {
    var name by remember { mutableStateOf("") }
    var folder by remember { mutableStateOf(start) }
    var picking by remember { mutableStateOf(false) }
    var look by remember { mutableStateOf(defaultLook(settings)) }
    val bad = name.isNotBlank() && !isPortableName(name.trim())
    AlertDialog(
        onDismissRequest = onDismiss, title = { Text("New file") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                OutlinedTextField(name, { name = it }, label = { Text("Name") }, singleLine = true, isError = bad, supportingText = if (bad) { { Text(WINDOWS_NAME_HINT) } } else null)
                Text("Folder", color = LocalSty.current.inkMuted, style = MaterialTheme.typography.labelMedium)
                Box {
                    TextButton({ picking = true }) { Text(lib.path(folder).joinToString(" / ").ifEmpty { "Tabularium (top level)" }, color = LocalSty.current.honeyText) }
                    DropdownMenu(picking, { picking = false }) {
                        folderChoices(lib).forEach { (f, label) -> DropdownMenuItem({ Text(label.replace("    ", " ")) }, { folder = f; picking = false }) }
                    }
                }
                Chips("Paper", PageSizes.Paper.entries.map { it.label }, look.paper.ordinal) { look = look.copy(paper = PageSizes.Paper.entries[it]) }
                CyclePicker("Orientation", listOf("Portrait", "Landscape"), if (look.landscape) 1 else 0) { look = look.copy(landscape = it == 1) }
                CyclePicker("Pages", listOf("Fixed", "Infinite canvas"), if (look.infinite) 1 else 0) { look = look.copy(infinite = it == 1) }
                TemplatePicker(look) { look = look.copy(template = it) }
            }
        },
        confirmButton = { Button({ onCreate(name, folder, look) }, enabled = name.isNotBlank() && !bad) { Text("Create") } },
        dismissButton = { TextButton(onDismiss) { Text("Cancel") } },
    )
}

/** One choice at a time with an arrow each side that steps through the options and wraps around (CyclePicker in LibraryDialogs.swift). */
@Composable
private fun CyclePicker(label: String, options: List<String>, chosen: Int, onPick: (Int) -> Unit) {
    val sty = LocalSty.current
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Text(label, color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            IconBtn("Previous ${label.lowercase()}", onClick = { onPick((chosen - 1 + options.size) % options.size) }) { Box(Modifier.rotate(180f)) { StyIcon(Ic.CHEVRON, sty.ink, 20.dp) } }
            Text(options[chosen], Modifier.widthIn(min = 140.dp), color = sty.ink, textAlign = androidx.compose.ui.text.style.TextAlign.Center, style = MaterialTheme.typography.labelLarge)
            IconBtn("Next ${label.lowercase()}", onClick = { onPick((chosen + 1) % options.size) }) { StyIcon(Ic.CHEVRON, sty.ink, 20.dp) }
        }
    }
}

/** The paper styles as small pages, drawn as they will look, in a row to swipe through; the chosen one has the honey edge. */
@Composable
private fun TemplatePicker(look: NewFileLook, onPick: (Template) -> Unit) {
    val sty = LocalSty.current
    val (pageW, pageH) = PageSizes.of(look.paper, look.landscape)
    val paint = remember { android.graphics.Paint() }
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Text("Template", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        Row(Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = StySize.space1, vertical = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
            for (t in Paper.STYLES) {
                val on = t == look.template
                Column(
                    Modifier.width(76.dp).selectable(on, remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, null, role = androidx.compose.ui.semantics.Role.RadioButton) { onPick(t) },
                    horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(StySize.space1),
                ) {
                    val shape = androidx.compose.foundation.shape.RoundedCornerShape(4.dp)
                    Canvas(Modifier.size(64.dp, 64.dp * (pageH.toFloat() / pageW)).clip(shape).background(sty.surface).border(if (on) 3.dp else 1.dp, if (on) sty.honey else sty.edge, shape)) {
                        drawIntoCanvas { c -> Paper.draw(c.nativeCanvas, t, pageW, pageH, false, 0.0, 0.0, pageW.toDouble(), pageH.toDouble(), 0.0, 0.0, size.width / pageW.toDouble(), sty.dark, paint) }
                    }
                    Text(Paper.label(t), color = if (on) sty.honeyText else sty.inkMuted, maxLines = 2, textAlign = androidx.compose.ui.text.style.TextAlign.Center, style = MaterialTheme.typography.labelMedium)
                }
            }
        }
    }
}

/** One setting's choices: every one of them as a chip, or on a phone one row, the label and the choice, which opens the others. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
internal fun Chips(label: String, options: List<String>, chosen: Int, special: Boolean = false, onPick: (Int) -> Unit) {
    val sty = LocalSty.current
    if (!isPhone()) {
        Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
            Text(label, color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) { // wraps, so every option is in view
                options.forEachIndexed { i, o -> SoftChip(i == chosen, o, special) { onPick(i) } }
            }
        }
        return
    }
    var open by remember { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth().heightIn(min = StySize.touch), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Text(label, Modifier.weight(1f), color = sty.ink, textAlign = androidx.compose.ui.text.style.TextAlign.Start, style = MaterialTheme.typography.bodyLarge)
        Box {
            Row(
                Modifier.heightIn(min = StySize.touch - 8.dp).stySoft(StyShapes.Md).clickable(onClickLabel = label) { open = true }.padding(horizontal = StySize.space3),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space1),
            ) {
                Text(options.getOrNull(chosen) ?: "Choose", color = if (special) sty.honeyText else sty.inkMuted, style = MaterialTheme.typography.labelLarge)
                SvgIcon("M8 10l4-4 4 4M8 14l4 4 4-4", sty.inkMuted, 16.dp)
            }
            DropdownMenu(open, { open = false }) {
                options.forEachIndexed { i, o ->
                    DropdownMenuItem({ Text(o) }, { open = false; onPick(i) }, Modifier.semantics { selected = i == chosen }, trailingIcon = if (i == chosen) ({ SvgIcon("M20 6L9 17l-5-5", sty.honeyText, 18.dp) }) else null)
                }
            }
        }
    }
}

/**
 * One choice, raised softly off the page; the chosen one is sunk in with a honey edge (soft depth, 2026-12-13). A special
 * (important) setting picks in solid honey, so it stands out from the ordinary ones.
 */
@Composable
internal fun SoftChip(selected: Boolean, text: String, special: Boolean = false, onClick: () -> Unit) {
    val sty = LocalSty.current
    val shape = StyShapes.Md
    Box(
        Modifier.heightIn(min = StySize.touch)
            .stySoft(shape, sunk = selected, fill = if (selected && special) sty.honey else null)
            .then(if (selected && !special) Modifier.border(1.dp, sty.honey.copy(alpha = 0.6f), shape) else Modifier)
            .selectable(selected, role = androidx.compose.ui.semantics.Role.RadioButton, onClick = onClick)
            .padding(horizontal = StySize.space3),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, color = if (selected && special) sty.onHoney else sty.ink, style = MaterialTheme.typography.labelLarge)
    }
}

private val coverTexts = android.util.LruCache<NoteFile, Pair<Long, String>>(200)

/** A Markdown file's cover: a white page with the first lines of its text, read again whenever the file changes. */
@Composable
private fun MarkdownCover(file: NoteFile, width: Dp, height: Dp, modifier: Modifier) {
    val sty = LocalSty.current
    // The text read last time shows from the first frame, so a page come back to is not blank first.
    val text by produceState(coverTexts[file]?.takeIf { it.first == file.modified }?.second, file, file.modified) {
        value = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { markdownCoverText(file) }.also { coverTexts.put(file, file.modified to it) }
    }
    Box(modifier.size(width, height)) {
        val aspect = 0.75f
        val h = minOf(height, width / aspect)
        Box(Modifier.align(Alignment.Center).size(h * aspect, h).background(Color.White).border(1.dp, sty.border)) {
            Text(text ?: "", Modifier.padding(h * 0.07f), color = Color(0xFF3A3630), fontSize = (h.value * 0.065f).sp, lineHeight = (h.value * 0.085f).sp, overflow = androidx.compose.ui.text.style.TextOverflow.Clip)
        }
    }
}

/** The first lines of [file] for its cover (marks like # and ** left in, as the desktop's covers have them). Empty if it cannot be read. */
internal fun markdownCoverText(file: NoteFile): String = try {
    file.disk?.let { d -> if (d.isDirectory) d.listFiles()?.firstOrNull(Vault::isMd) else d }?.takeIf { it.isFile }?.inputStream()?.use { ins -> val b = ByteArray(2048); String(b, 0, maxOf(0, ins.read(b)), Charsets.UTF_8) }
        ?.let { NoteCards.split(it).first } // the note's sticky notes and to-dos are not part of its cover
        ?.replace(Regex("<!--[\\s\\S]*?-->"), "")?.lines()?.map { it.trimEnd() }?.fold(ArrayList<String>()) { out, l -> if (l.isNotEmpty() || (out.isNotEmpty() && out.last().isNotEmpty())) out.add(l); out }?.take(14)?.joinToString("\n") ?: ""
} catch (_: Exception) { "" }

private val PANEL_WIDE = 300.dp // the folder panel's width beside the page; on a phone it covers the page but for the tab
private val DRAWER_REST = 0.dp // how much of the folder panel shows when it is shut: none, only the tab
private val DRAWER_EDGE = 24.dp // a swipe that starts this close to the left edge pulls the folders out
private val DRAWER_TAB_W = 30.dp
private val DRAWER_TAB_H = 60.dp
private const val DRAWER_TAB_AT = 0.74f // how far down the screen the folder tab sits

/** One thing a held section offers, in the grown bar: its icon and its name on a raised piece of its own. */
@Composable
private fun HoldItem(text: String, modifier: Modifier, enabled: Boolean = true, danger: Boolean = false, icon: @Composable (Color) -> Unit, onClick: () -> Unit) {
    val sty = LocalSty.current
    val color = if (danger) sty.danger else sty.ink
    Row(
        modifier.heightIn(min = 40.dp).alpha(if (enabled) 1f else 0.5f).clip(StyShapes.Fab)
            .background(if (danger) sty.danger.copy(alpha = 0.12f) else sty.raise.copy(alpha = 0.85f))
            .border(1.dp, if (danger) sty.danger.copy(alpha = 0.35f) else sty.border, StyShapes.Fab)
            .clickable(enabled = enabled, role = androidx.compose.ui.semantics.Role.Button, onClick = onClick).padding(horizontal = StySize.space3),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2, Alignment.CenterHorizontally),
    ) {
        icon(color)
        Text(text, color = color, maxLines = 1, softWrap = false, style = MaterialTheme.typography.labelLarge)
    }
}

/** What a held section in the bar asks of its screen; the screen carries it out and takes the ask back. */
internal object SectionAsk {
    var newPath by mutableStateOf(false)
    var record by mutableStateOf(false)
    var clearTrash by mutableStateOf(false)
    var settings by mutableStateOf<SettingsSection?>(null)
}

/** How far out the folder drawer is, in pixels from the screen's left edge, at `slide` (0 shut, 1 open). */
private fun drawerShownPx(slide: Float, openPx: Float, restPx: Float) = restPx + slide * (openPx - restPx)
private const val CALENDAR = "M5 5h14a1 1 0 0 1 1 1v13a1 1 0 0 1 -1 1H5a1 1 0 0 1 -1 -1V6a1 1 0 0 1 1 -1zM4 10h16M8 3v4M16 3v4"
private val PILL_GAP = 10.dp // under the section bar along the bottom
/** Keeps a page that does not scroll clear of the section bar where it lies along the bottom (beside the page it covers nothing). */
@Composable
internal fun Modifier.aboveBar(): Modifier = androidx.compose.ui.platform.LocalConfiguration.current.let { if (!isPhone() && it.screenWidthDp > it.screenHeightDp) this else padding(bottom = PILL_H) }
internal val PILL_H = StySize.space1 * 2 + 56.dp + PILL_GAP // the section bar's height along the bottom, with the gap under it: 56 dp of tabs, padded
private val RAIL_W = 52.dp // the section bar's width standing at the left: 44 dp of tabs, padded
private val REC_ROW_H = 72.dp // what the recording bar adds to the pill's height in portrait (measured on the emulator)
private val SWIPE_UP = 96.dp // how far a left-to-right swipe in a folder must go to take it up a level

/** The look a new note starts with: the paper, template and colour chosen last in the new note dialog. */
internal fun defaultLook(settings: AppSettings) =
    NewFileLook(PageSizes.Paper.entries[settings.newPaper], settings.newLandscape, false, Template.forNumber(settings.newTemplate) ?: Paper.NEW_NOTE, settings.newColor)

/** Choose a template (a file in the top-level Templates folder) and a name for the note made from it. */
@Composable
private fun TemplateDialog(lib: Library, inkToo: Boolean, onDismiss: () -> Unit, onOk: (NoteFile, String) -> Unit) {
    val sty = LocalSty.current
    val templates = remember(lib) {
        lib.root.folders.firstOrNull { it.name == TEMPLATES_FOLDER }?.files.orEmpty()
            .filter { !it.missing && (it.kind == FileKind.MARKDOWN || (it.kind == FileKind.INK && inkToo)) }.sortedBy { it.name.lowercase() }
    }
    var chosen by remember { mutableStateOf(templates.firstOrNull()) }
    var name by remember { mutableStateOf("") }
    val bad = name.isNotBlank() && !isPortableName(name.trim())
    if (templates.isEmpty()) {
        AlertDialog(
            onDismissRequest = onDismiss, title = { Text("New from template") },
            text = { Text("Make a folder called Templates and put notes in it to use them as templates.") },
            confirmButton = { Button(onDismiss) { Text("OK") } },
        )
        return
    }
    AlertDialog(
        onDismissRequest = onDismiss, title = { Text("New from template") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                for (t in templates) {
                    Text(
                        t.name + if (t.kind == FileKind.INK) " (handwritten)" else "",
                        color = sty.ink,
                        modifier = Modifier.fillMaxWidth().clip(StyShapes.Md).background(if (t === chosen) sty.honeyTint else androidx.compose.ui.graphics.Color.Transparent)
                            .clickable { chosen = t }.padding(horizontal = StySize.space3, vertical = StySize.space2)
                            .semantics { selected = t === chosen },
                    )
                }
                OutlinedTextField(
                    name, { name = it }, label = { Text("Name") }, singleLine = true,
                    isError = bad, supportingText = if (bad) { { Text(WINDOWS_NAME_HINT) } } else null,
                )
            }
        },
        confirmButton = { Button({ chosen?.let { onOk(it, name.trim()) } }, enabled = chosen != null && name.isNotBlank() && !bad) { Text("Create") } },
        dismissButton = { TextButton(onDismiss) { Text("Cancel") } },
    )
}
