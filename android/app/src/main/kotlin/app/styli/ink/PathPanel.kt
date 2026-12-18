package app.styli.ink

import android.content.Context
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/**
 * The path picked in the Nexus (DESIGN.md, Nexus paths): what the Paths panel shows and edits and what the map draws.
 * Every change saves the whole path against the version it was opened at; a path changed on two devices is only read here
 * until it is settled in the editor. Where this device is on a path ("You are here") is kept in its settings, never in the file.
 */
class PathController(private val context: Context, private val scope: CoroutineScope, private val lib: Library, private val root: File?, private val ui: LibUi?) {
    /** The picked path, or null while the panel lists them all. */
    var id by mutableStateOf<String?>(null); private set
    var ready by mutableStateOf(false); private set
    var failed by mutableStateOf(""); private set
    var path by mutableStateOf(""); private set // the path's own file, which its links are relative to
    var title by mutableStateOf("")
    var description by mutableStateOf("")
    var conflict by mutableStateOf(false); private set
    var overview by mutableStateOf<PathOverview?>(null); private set
    /** Taps on the map add notes to the path, in the order tapped. */
    var adding by mutableStateOf(false)
    /** The note this device is at on the picked path, or "". */
    var here by mutableStateOf(""); private set
    /** Counts each time a path is opened afresh, so the map fits itself to it once and not on every save. */
    var opened by mutableIntStateOf(0); private set
    /** Counts each time the list of paths may have changed. */
    var listed by mutableIntStateOf(0); private set
    val entries = mutableStateListOf<SyncCore.PathEntry>()
    /** The notes on this device, by their path from the notes folder. */
    var local by mutableStateOf<Map<String, NoteFile>>(emptyMap()); private set

    private var version = ""
    private var saveGen = 0 // guards against stale reopen() clobbering newer rapid edits/adds
    private val saving = Mutex()
    private var loading: Job? = null
    private val prefs = context.getSharedPreferences(PathHere.PREFS, Context.MODE_PRIVATE)

    private fun core() = SyncCore.current ?: throw IOException("The sync core is still starting.")
    private fun toast(e: Exception, fallback: String) = Toast.makeText(context, e.message ?: fallback, Toast.LENGTH_LONG).show()

    /** Picks path [next] (null goes back to the list). [fit]: the map fits itself to it once it is open. */
    fun open(next: String?, fit: Boolean = true) {
        loading?.cancel()
        adding = false
        id = next; ready = false; failed = ""
        if (next == null) { entries.clear(); overview = null; listed++; return }
        here = PathHere.at(prefs.getString(PathHere.KEY, null), next)
        loading = scope.launch {
            try {
                val doc = withContext(Dispatchers.IO) { core().openPath(next) }
                if (id != next) return@launch
                take(doc)
                if (local.isEmpty() && root != null) local = withContext(Dispatchers.IO) {
                    lib.root.allFiles().mapNotNull { (_, f) -> f.disk?.let { ConvertState.relPath(root, it) }?.let { rel -> rel to f } }.toMap()
                }
                ready = true
                if (fit) opened++
            } catch (e: CancellationException) { throw e } catch (e: Exception) {
                if (id == next) failed = e.message ?: "This path could not be opened."
            }
        }
    }

    private fun take(doc: SyncCore.PathDoc) {
        path = doc.path; title = doc.title; description = doc.description; version = doc.version; conflict = doc.conflict
        overview = doc.overview?.takeIf { it.text.isNotBlank() }
        entries.clear(); entries.addAll(doc.entries)
    }

    /** Opens the picked path again where it is, without moving the map: after a save failed, or another device changed it. */
    fun reload() { id?.let { open(it, fit = false) } }

    /**
     * Saves the whole path. [newOverview] replaces the overview (one with no text removes it); null leaves it. [reopen]: read
     * it back afterwards, so a new stop gets its note's ID and state and the overview knows whether the stops changed.
     */
    fun save(newOverview: PathOverview? = null, reopen: Boolean = false) {
        val pid = id ?: return
        if (conflict || !ready) return
        val t = title; val d = description; val list = entries.toList()
        if (newOverview != null) overview = newOverview.takeIf { it.text.isNotBlank() }
        val gen = ++saveGen
        scope.launch {
            saving.withLock {
                if (id != pid) return@withLock
                if (gen != saveGen && newOverview == null) return@withLock
                try {
                    val base = version
                    val next = withContext(Dispatchers.IO) { core().savePath(pid, t, d, list, base, newOverview) }
                    if (id != pid) return@withLock
                    version = next
                    listed++
                    if (reopen && gen == saveGen) {
                        val doc = withContext(Dispatchers.IO) { core().openPath(pid) }
                        if (id == pid && gen == saveGen) take(doc)
                    }
                } catch (e: CancellationException) { throw e } catch (e: Exception) {
                    toast(e, "This path could not be saved.")
                    reload() // opened again, so nothing is overwritten
                }
            }
        }
    }

    fun commitTitle(t: String) { if (t != title) { title = t; save() } }
    fun commitDescription(d: String) { if (d != description) { description = d; save() } }
    fun move(from: Int, to: Int) {
        if (from !in entries.indices || to !in entries.indices || from == to) return
        val next = moved(entries.toList(), from, to); entries.clear(); entries.addAll(next) // read before clearing
        save(reopen = overview != null)
    }
    fun remove(i: Int) { if (i in entries.indices) { entries.removeAt(i); save(reopen = overview != null) } }
    fun setComment(i: Int, c: String) { if (i in entries.indices && entries[i].comment != c) { entries[i] = entries[i].copy(comment = c); save() } }
    fun toggleParent(i: Int, parentId: String) {
        if (i !in entries.indices || conflict) return
        entries[i] = entries[i].copy(from = PathRules.toggleParent(entries.toList(), i, parentId))
        save()
    }

    /** Adds [e] at the end of the path, unless its note is on it already. */
    fun add(e: SyncCore.PathEntry) {
        if (conflict || !ready) return
        if (e.id.isNotEmpty() && entries.any { it.id == e.id } || entries.any { it.path == e.path }) {
            Toast.makeText(context, "Already on this path", Toast.LENGTH_SHORT).show(); return
        }
        entries.add(e)
        save(reopen = true)
    }

    /** Adds the map's note [noteId] (titled [title], [file] when it is on this device) to the end of the path. */
    fun addNote(noteId: String, title: String, file: NoteFile?) {
        if (entries.any { it.id == noteId }) { Toast.makeText(context, "Already on this path", Toast.LENGTH_SHORT).show(); return }
        val p = path
        scope.launch {
            try {
                val rel = withContext(Dispatchers.IO) { noteRel(noteId, title, file) }
                if (path == p) add(SyncCore.PathEntry(title, pathLink(p, rel), noteId, ""))
            } catch (e: CancellationException) { throw e } catch (e: Exception) { toast(e, "Couldn't add that note.") }
        }
    }

    /** The note's path from the notes folder: its file here, else the atrium's own path for it, else its title. Not on the UI thread. */
    fun noteRel(noteId: String, title: String, file: NoteFile?): String =
        file?.disk?.let { d -> root?.let { ConvertState.relPath(it, d) } }
            ?: core().notHere().firstOrNull { it.id == noteId }?.path
            ?: "$title.md"

    /** The file of stop [e] on this device, or null. */
    fun fileOf(e: SyncCore.PathEntry): NoteFile? = if (e.state == "here") pathTarget(path, e.path)?.let { local[it] } else null

    /** This device is now at the stop whose note is [noteId] on the picked path. */
    fun visited(noteId: String) {
        val pid = id ?: return
        if (noteId.isEmpty() || entries.none { it.id == noteId }) return
        prefs.edit().putString(PathHere.KEY, PathHere.set(prefs.getString(PathHere.KEY, null), pid, noteId)).apply()
        here = noteId
    }

    fun download(e: SyncCore.PathEntry) {
        scope.launch {
            val got = withContext(Dispatchers.IO) { runCatching { core().download(e.id) }.getOrDefault(false) }
            if (!got) Toast.makeText(context, "It will arrive at the next sync.", Toast.LENGTH_LONG).show()
            ui?.changed(); local = emptyMap(); reload()
        }
    }

    fun restore(e: SyncCore.PathEntry) {
        val u = ui
        val t = lib.trash.firstOrNull { it.coreId == e.id }
        if (u == null || t == null) { Toast.makeText(context, "Restore it from the Trash tab.", Toast.LENGTH_LONG).show(); return }
        scope.launch {
            u.working = true
            try { restoreItems(lib, listOf(t), u.disk) } finally { u.working = false }
            u.changed(); local = emptyMap(); reload()
        }
    }
}

/**
 * A stop of the picked path, as the map shows it: which stop it is, its note, and whether this device has that note yet.
 */
data class PathStopInfo(val stop: Int, val noteId: String, val folder: String, val file: NoteFile?, val looked: Boolean)

/**
 * The Paths section of the Nexus: the list of paths and the suggested ones, or the picked path with its overview and its
 * stops. [route] says which stops have a spot on the map; tapping one of those flies the map to it ([onFocusStop]). While
 * the map shows a stop ([stop]) the panel shows that stop on its own, and [onLeaveStop] goes back to the whole path.
 */
@Composable
fun PathsPanel(ctl: PathController, route: PathRules.Route?, onFocusStop: (Int) -> Unit, onOpen: (NoteFile) -> Unit, onClose: () -> Unit, modifier: Modifier = Modifier, suggest: Boolean = true, stop: PathStopInfo? = null, onLeaveStop: () -> Unit = {},
               grab: Modifier = Modifier, onTall: () -> Unit = {}) { // grab: a drag on the header moves the phone's sheet; onTall: the keyboard is coming
    Column(modifier) {
        if (ctl.id == null) PathList(ctl, onClose, suggest, grab, onTall) else PathView(ctl, route, onFocusStop, onOpen, onClose, stop, onLeaveStop, grab)
    }
}

private const val SEARCH = "M11 4a7 7 0 100 14 7 7 0 100-14M20 20l-4.3-4.3"

/** A 44 dp icon button: the Paths panel's X and magnifier. */
@Composable
private fun PanelIcon(what: String, d: String, onClick: () -> Unit) {
    val sty = LocalSty.current
    androidx.compose.foundation.layout.Box(
        Modifier.size(44.dp).clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick).semantics { contentDescription = what },
        contentAlignment = Alignment.Center,
    ) { SvgIcon(d, sty.inkMuted) }
}

@Composable
private fun PathList(ctl: PathController, onClose: () -> Unit, suggest: Boolean, grab: Modifier, onTall: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var paths by remember { mutableStateOf<List<SyncCore.PathListed>?>(null) }
    var why by remember { mutableStateOf("") }
    var suggested by remember { mutableStateOf<List<SyncCore.SuggestedPath>>(emptyList()) }
    var busy by remember { mutableStateOf(false) }
    var naming by remember { mutableStateOf(false) }
    var searching by remember { mutableStateOf(false) } // the search field in place of the header
    var query by remember { mutableStateOf("") }

    LaunchedEffect(ctl.listed) {
        try {
            paths = withContext(Dispatchers.IO) { SyncCore.current?.paths() } ?: emptyList()
            why = ""
        } catch (e: CancellationException) { throw e } catch (e: Exception) {
            why = e.message ?: "The paths could not be read."
        }
    }
    // Asked of the atrium once each time the list shows, not on every change (it is a network call).
    // Settings, Nexus can turn suggestions off.
    LaunchedEffect(suggest) { suggested = if (!suggest) emptyList() else withContext(Dispatchers.IO) { runCatching { SyncCore.current?.suggestedPaths() }.getOrNull().orEmpty() } }

    Row(grab, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        if (searching) {
            val focus = remember { FocusRequester() }
            LaunchedEffect(Unit) { focus.requestFocus() }
            OutlinedTextField(
                query, { query = it },
                Modifier.weight(1f).focusRequester(focus).onFocusChanged { if (it.isFocused) onTall() },
                singleLine = true, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                placeholder = { Text("Find a path", color = sty.inkMuted) },
            )
            PanelIcon("Stop finding", Icons24.CLOSE) { searching = false; query = "" }
        } else {
            Text("Paths", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall)
            PanelIcon("Find a path", SEARCH) { searching = true }
            Button({ naming = true }) { Text("New path") }
            PanelIcon("Close", Icons24.CLOSE, onClose)
        }
    }
    val q = query.trim()
    val shown = paths.orEmpty().filter { q.isEmpty() || it.title.contains(q, ignoreCase = true) || it.about.contains(q, ignoreCase = true) }
    if (searching && q.isNotEmpty() && shown.isEmpty() && !paths.isNullOrEmpty()) Text("No paths match.", Modifier.padding(top = StySize.space2), color = sty.inkMuted)
    if (why.isNotEmpty()) Text(why, Modifier.padding(top = StySize.space2), color = sty.inkMuted)
    val list = paths
    when {
        list == null && why.isEmpty() -> Text("Loading…", Modifier.padding(top = StySize.space2), color = sty.inkMuted)
        list != null && list.isEmpty() -> Text(
            "No paths yet. A path is a way through your notes, in the order you choose.",
            Modifier.padding(top = StySize.space2), color = sty.inkMuted,
        )
    }
    LazyColumn(Modifier.fillMaxWidth().padding(top = StySize.space2)) {
        items(shown, key = { it.id }) { p ->
            Column(Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable { ctl.open(p.id) }.padding(vertical = StySize.space2)) {
                Text(p.title.ifBlank { "An untitled path" }, color = sty.honeyText, style = MaterialTheme.typography.titleMedium)
                Text(
                    PathRules.stopCount(p.stops) + if (p.about.isBlank()) "" else " · " + p.about,
                    Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 2,
                )
            }
            HorizontalDivider(color = sty.border)
        }
        if (suggested.isNotEmpty() && !searching) {
            item {
                Column(Modifier.fillMaxWidth().padding(top = StySize.space5)) {
                    Text("Suggested", color = sty.ink, style = MaterialTheme.typography.titleMedium)
                    Text("Paths put together from notes that belong together. Nothing is saved until you accept one.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                }
            }
            items(suggested, key = { "s-" + it.key }) { p ->
                Column(Modifier.fillMaxWidth().padding(vertical = StySize.space2)) {
                    Text(p.title, color = sty.honeyText, style = MaterialTheme.typography.titleMedium)
                    if (p.about.isNotBlank()) Text(p.about, Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    p.steps.forEachIndexed { i, step ->
                        Text(PathRules.roman(i + 1) + ". " + suggestedStepText(step), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                    }
                    Row(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                        fun act(work: (SyncCore) -> String?) {
                            busy = true
                            scope.launch {
                                try {
                                    val opened = withContext(Dispatchers.IO) { work(SyncCore.current ?: throw IOException("The sync core is still starting.")) }
                                    suggested = suggested.filter { it.key != p.key }
                                    if (opened != null) ctl.open(opened)
                                } catch (e: CancellationException) { throw e } catch (e: Exception) {
                                    Toast.makeText(context, e.message ?: "Something went wrong.", Toast.LENGTH_LONG).show()
                                } finally { busy = false }
                            }
                        }
                        Button({ act { it.acceptSuggested(p.key) } }, enabled = !busy) { Text("Accept") }
                        OutlinedButton({ act { it.dismissSuggested(p.key); null } }, enabled = !busy) { Text("Not now") }
                    }
                }
                HorizontalDivider(color = sty.border)
            }
        }
    }

    if (naming) {
        var name by remember { mutableStateOf("") }
        var making by remember { mutableStateOf(false) }
        val focus = remember { FocusRequester() }
        LaunchedEffect(Unit) { focus.requestFocus() }
        AlertDialog(
            onDismissRequest = { if (!making) naming = false },
            title = { Text("New path") },
            text = {
                Column {
                    Text("Next, tap notes on the map to add them in the order you tap.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth().padding(top = StySize.space2).focusRequester(focus), singleLine = true, label = { Text("Title") })
                }
            },
            confirmButton = {
                Button({
                    val t = name.trim()
                    making = true
                    scope.launch {
                        try {
                            val made = withContext(Dispatchers.IO) { (SyncCore.current ?: throw IOException("The sync core is still starting.")).newPath(t) }
                            naming = false
                            ctl.open(made)
                            ctl.adding = true
                        } catch (e: CancellationException) { throw e } catch (e: Exception) {
                            Toast.makeText(context, e.message ?: "This path could not be made.", Toast.LENGTH_LONG).show()
                        } finally { making = false }
                    }
                }, enabled = name.isNotBlank() && !making) { SteadyText(if (making) "Creating…" else "Create path", listOf("Creating…", "Create path")) }
            },
            dismissButton = { TextButton({ naming = false }, enabled = !making) { Text("Cancel") } },
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PathView(ctl: PathController, route: PathRules.Route?, onFocusStop: (Int) -> Unit, onOpen: (NoteFile) -> Unit, onClose: () -> Unit, stop: PathStopInfo?, onLeaveStop: () -> Unit, grab: Modifier) {
    val sty = LocalSty.current
    Row(grab, verticalAlignment = Alignment.CenterVertically) {
        // Back to the path's overview from a stop, else to every path (two taps from a stop to all paths).
        if (stop != null) TextButton(onLeaveStop) { Text("Path overview") }
        else TextButton({ onLeaveStop(); ctl.open(null) }) { Text("All paths") }
        var title by remember(ctl.id, ctl.title) { mutableStateOf(ctl.title) }
        OutlinedTextField(
            title, { title = it },
            Modifier.weight(1f).semantics { contentDescription = "Title" }.onFocusChanged { if (!it.isFocused) ctl.commitTitle(title) },
            readOnly = ctl.conflict, singleLine = true,
            textStyle = MaterialTheme.typography.headlineSmall.copy(fontFamily = DisplayFont, color = sty.ink, textAlign = TextAlign.Center),
            placeholder = { Text("Title", color = sty.inkMuted) },
        )
        if (stop != null && stop.stop in ctl.entries.indices) Text(
            "Stop ${PathRules.roman(stop.stop + 1)} of ${ctl.entries.size}", Modifier.padding(horizontal = StySize.space2),
            color = sty.honeyText, style = MaterialTheme.typography.bodySmall, maxLines = 1,
        )
        PanelIcon("Close", Icons24.CLOSE) { onLeaveStop(); ctl.open(null); onClose() }
    }
    if (ctl.failed.isNotEmpty()) {
        Text(ctl.failed, Modifier.padding(top = StySize.space2), color = sty.inkMuted)
        OutlinedButton({ ctl.reload() }, Modifier.padding(top = StySize.space2)) { Text("Try again") }
        return
    }
    if (!ctl.ready) { Text("Loading…", Modifier.padding(top = StySize.space2), color = sty.inkMuted); return }
    // A stop on the map takes the panel on its own; the map keeps the path's own page beside it.
    if (stop != null && stop.stop in ctl.entries.indices) { PathStopView(ctl, stop, onFocusStop, onOpen); return }
    val lock = ctl.conflict

    Column(Modifier.fillMaxWidth().verticalScroll(rememberScrollState())) { // scrolls on its own, so the stops can be long
        var finding by remember(ctl.id) { mutableStateOf(false) }
        if (!lock) FlowRow(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            if (ctl.adding) Button({ ctl.adding = false }) { Text("Done adding") } else Button({ ctl.adding = true }) { Text("Tap notes to add them") }
            OutlinedButton({ finding = true }) { Text("Find a note") }
        }
        if (ctl.adding) Text("Tap notes on the map to add them, in order.", Modifier.padding(top = StySize.space1), color = sty.honeyText, style = MaterialTheme.typography.bodySmall)
        if (finding) PathFindDialog(ctl) { finding = false }
        var description by remember(ctl.id, ctl.description) { mutableStateOf(ctl.description) }
        OutlinedTextField(
            description, { if (it.length <= 400) description = it },
            Modifier.fillMaxWidth().padding(top = StySize.space2).onFocusChanged { if (!it.isFocused) ctl.commitDescription(description) },
            readOnly = lock, minLines = 2, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            placeholder = { Text("What this path is for", color = sty.inkMuted) },
        )
        if (lock) {
            Text("This path was changed on two devices. Settle it in the editor first.", Modifier.padding(top = StySize.space3), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
            ctl.local[ctl.path]?.let { f -> OutlinedButton({ onOpen(f) }, Modifier.padding(top = StySize.space2)) { Text("Open in the editor") } }
        }

        PathOverviewSection(ctl)

        Text(if (ctl.entries.isEmpty()) "Stops" else PathRules.stopCount(ctl.entries.size), Modifier.padding(top = StySize.space3), color = sty.ink, style = MaterialTheme.typography.titleMedium)
        if (ctl.entries.isEmpty()) Text("No stops yet. Tap notes on the map, or find one by name.", Modifier.padding(top = StySize.space2), color = sty.inkMuted)
        // A stop dragged by its grip: which, how far, and its height (px), so the stops it passes step aside.
        var dragIndex by remember(ctl.id) { mutableIntStateOf(-1) }
        var dragDY by remember { mutableFloatStateOf(0f) }
        var dragH by remember { mutableFloatStateOf(0f) }
        val target = if (dragIndex < 0) -1 else dragTarget(dragIndex, dragDY, dragH, ctl.entries.size)
        ctl.entries.forEachIndexed { i, e ->
            val aside = when {
                dragIndex < 0 -> 0f
                i in dragIndex + 1..target -> -dragH
                i in target until dragIndex -> dragH
                else -> 0f
            }
            androidx.compose.runtime.key(i, e.path) {
                StopRow(ctl, i, e, route?.at?.getOrNull(i)?.let { it >= 0 } == true, lock, onFocusStop, onOpen,
                    offset = if (dragIndex == i) dragDY else aside, dragging = dragIndex == i,
                    onDrag = { dy, h -> dragIndex = i; dragDY = dy; dragH = h },
                    onDrop = {
                        // Keys change with the order, so the moved rows start afresh in their new places.
                        val from = dragIndex
                        if (from >= 0) { val to = dragTarget(from, dragDY, dragH, ctl.entries.size); dragIndex = -1; dragDY = 0f; ctl.move(from, to) }
                    })
            }
        }
    }
}

/** One stop: its numeral, its note (tap: show it on the map), where this device is, the note's state, a note about the stop. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun StopRow(ctl: PathController, i: Int, e: SyncCore.PathEntry, onMap: Boolean, lock: Boolean, onFocusStop: (Int) -> Unit, onOpen: (NoteFile) -> Unit,
                    offset: Float, dragging: Boolean, onDrag: (Float, Float) -> Unit, onDrop: () -> Unit) {
    val sty = LocalSty.current
    var height by remember { mutableFloatStateOf(0f) }
    val file = ctl.fileOf(e)
    // The dragged row follows the finger; the rest ease aside.
    val shownOffset by androidx.compose.animation.core.animateFloatAsState(
        offset, if (dragging) androidx.compose.animation.core.snap() else androidx.compose.animation.core.spring(stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow), label = "stop",
    )
    val drag by rememberUpdatedState(onDrag)
    val drop by rememberUpdatedState(onDrop)
    Column(
        Modifier.fillMaxWidth()
            .onSizeChanged { height = it.height.toFloat() }
            .zIndex(if (dragging) 1f else 0f)
            .graphicsLayer { translationY = shownOffset }
            .background(if (dragging) sty.surface else androidx.compose.ui.graphics.Color.Transparent) // lifted over the stops it passes
            .padding(vertical = StySize.space2),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            if (!lock) Box(
                Modifier.size(40.dp).semantics { contentDescription = "Drag to reorder" }
                    .pointerInput(i, ctl.entries.size) {
                        var dy = 0f
                        detectDragGestures(
                            onDragStart = { dy = 0f },
                            onDragEnd = { drop() },
                            onDragCancel = { drop() },
                        ) { change, d -> change.consume(); dy += d.y; drag(dy, height) }
                    },
                contentAlignment = Alignment.Center,
            ) { StyIcon(Ic.GRIP, sty.inkMuted, 20.dp) }
            Text(PathRules.roman(i + 1), Modifier.width(36.dp).semantics { contentDescription = "Stop ${i + 1}" }, color = sty.honeyText, fontFamily = DisplayFont, style = MaterialTheme.typography.titleSmall)
            // The note's cover, small, as the Nexus list shows it; the Nexus mark when it is not on this device.
            val md = RoundedCornerShape(StySize.radiusMd)
            androidx.compose.foundation.layout.Box(
                Modifier.padding(end = StySize.space2).size(30.dp, 40.dp).clip(md).background(sty.bg, md).border(1.dp, sty.edge, md),
                contentAlignment = Alignment.Center,
            ) { if (file != null) Cover(file, 30.dp, 40.dp, Modifier) else StyIcon(Ic.NEXUS, sty.inkMuted, 14.dp) }
            Text(
                e.title.ifBlank { "An untitled note" },
                Modifier.weight(1f).heightIn(min = StySize.touch).clickable(enabled = onMap || file != null) {
                    if (onMap) onFocusStop(i) else if (file != null) { ctl.visited(e.id); onOpen(file) }
                }.padding(vertical = StySize.space2),
                color = if (onMap || file != null) sty.honeyText else sty.ink, style = MaterialTheme.typography.titleSmall,
            )
            if (e.id.isNotEmpty() && e.id == ctl.here) Text(
                "You are here", Modifier.clip(StyShapes.Badge).background(sty.honeyTint).padding(horizontal = StySize.space2, vertical = 2.dp),
                color = sty.honeyText, style = MaterialTheme.typography.labelMedium,
            )
            if (!lock) PanelIcon("Remove ${e.title} from this path", Icons24.CLOSE) { ctl.remove(i) }
        }
        val earlier = if (!lock && i > 0) ctl.entries.take(i).mapIndexedNotNull { idx, pe -> if (pe.id.isNotEmpty()) idx to pe else null } else emptyList()
        if (earlier.size > 1) {
            val curParents = PathRules.parentsOf(ctl.entries, i)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space1), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                Text("From:", Modifier.align(Alignment.CenterVertically), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                for ((idx, pe) in earlier) {
                    val on = idx in curParents
                    Text(
                        PathRules.roman(idx + 1),
                        Modifier.clip(StyShapes.Badge)
                            .background(if (on) sty.honeyTint else sty.bg)
                            .border(1.dp, if (on) sty.honeyText else sty.edge, StyShapes.Badge)
                            .clickable { ctl.toggleParent(i, pe.id) }
                            .padding(horizontal = StySize.space2, vertical = 4.dp),
                        color = if (on) sty.honeyText else sty.inkMuted, fontFamily = DisplayFont, style = MaterialTheme.typography.labelMedium,
                    )
                }
            }
        }
        PathRules.stateText(e.state)?.let { s ->
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(s, Modifier.weight(1f, fill = false), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                if (!lock && e.state == "not_here") TextButton({ ctl.download(e) }) { Text("Download") }
                if (!lock && e.state == "trash") TextButton({ ctl.restore(e) }) { Text("Restore") }
            }
        }
        if (!onMap && e.state == "here") Text(PathRules.offMapText(e.state), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        var comment by remember(e.path, e.id, e.comment) { mutableStateOf(e.comment) }
        OutlinedTextField(
            comment, { comment = it },
            Modifier.fillMaxWidth().padding(top = StySize.space1).semantics { contentDescription = "About ${e.title} on this path" }
                .onFocusChanged { if (!it.isFocused) ctl.setComment(i, comment) },
            readOnly = lock, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            placeholder = { Text("About this stop", color = sty.inkMuted) },
        )
        HorizontalDivider(Modifier.padding(top = StySize.space1), color = sty.border)
    }
}

/**
 * The path's overview: a few lines that sum up the whole path, written by the reader when asked, with a notice when the stops
 * changed since and the stops it left out. Writing and editing are off while the path is in conflict.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PathOverviewSection(ctl: PathController) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val shown = ctl.overview
    val ids = PathRules.overviewNotes(ctl.entries)
    val tooMany = ids.size > PathRules.MAX_PATH_NOTES
    val lock = ctl.conflict
    var writing by remember(ctl.id) { mutableStateOf(false) }
    var problem by remember(ctl.id) { mutableStateOf("") }
    var editing by remember(ctl.id) { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().padding(top = StySize.space4)) {
        Text("Overview", color = sty.ink, style = MaterialTheme.typography.titleMedium)
        if (editing) {
            var text by remember { mutableStateOf(shown?.text.orEmpty()) }
            OutlinedTextField(text, { text = it }, Modifier.fillMaxWidth().padding(top = StySize.space2).semantics { contentDescription = "The overview" }, minLines = 4,
                textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink))
            Row(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Button({ editing = false; ctl.save(if (text.isBlank()) PathOverview("") else (shown ?: PathOverview("")).copy(text = text.trim())) }) { Text("Save") }
                TextButton({ editing = false }) { Text("Cancel") }
            }
            return@Column
        }
        if (shown != null) {
            shown.text.lines().filter { it.isNotBlank() }.forEach { Text(it, Modifier.padding(top = StySize.space2), color = sty.ink, style = MaterialTheme.typography.bodyMedium) }
            if (shown.stale) Text(
                "Stops changed since this was written", Modifier.padding(top = StySize.space2).clip(StyShapes.Badge).background(sty.honeyTint)
                    .padding(horizontal = StySize.space2, vertical = 2.dp), color = sty.honeyText, style = MaterialTheme.typography.labelMedium,
            )
            val left = PathRules.skippedTitles(ctl.entries, shown.skip)
            if (left.isNotEmpty()) Text("Left out because they are locked or empty: ${left.joinToString(", ")}.", Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        } else Text("A few lines that sum up the whole path, written by your reader when you ask.", Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (tooMany) Text("An overview takes up to ${PathRules.MAX_PATH_NOTES} stops.", Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (problem.isNotEmpty()) Text(problem, Modifier.padding(top = StySize.space1), color = sty.danger, style = MaterialTheme.typography.bodySmall)
        FlowRow(Modifier.padding(top = StySize.space1), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            OutlinedButton({
                writing = true; problem = ""
                val pid = ctl.id
                scope.launch {
                    try {
                        val o = withContext(Dispatchers.IO) { (SyncCore.current ?: throw IOException("Pair with the atrium to write an overview.")).pathOverview(ids) }
                        if (ctl.id == pid) ctl.save(o.copy(extra = shown?.extra.orEmpty()))
                    } catch (e: CancellationException) { throw e } catch (e: Exception) {
                        problem = e.message ?: "Something went wrong."
                    } finally { writing = false }
                }
            }, enabled = !lock && !tooMany && ids.isNotEmpty() && !writing) { Text(if (writing) "Writing…" else if (shown != null) "Write it again" else "Write an overview") }
            if (shown != null && !lock) {
                TextButton({ editing = true }) { Text("Edit") }
                TextButton({ ctl.save(PathOverview("")) }) { Text("Remove") }
            }
        }
    }
}

/** Finding a note by name to add to the path: what is on this device first, then what the atrium has. */
@Composable
private fun PathFindDialog(ctl: PathController, onDismiss: () -> Unit) {
    val sty = LocalSty.current
    var q by remember { mutableStateOf("") }
    var choices by remember { mutableStateOf<List<SyncCore.PathEntry>>(emptyList()) }
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    LaunchedEffect(q) {
        if (q.isBlank()) { choices = emptyList(); return@LaunchedEffect }
        delay(250)
        val hits = withContext(Dispatchers.IO) { SyncCore.current?.searchAtrium(q) }
        choices = addChoices(q, ctl.local.mapValues { it.value.name }, hits, ctl.path)
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Find a note") },
        text = {
            Column {
                OutlinedTextField(q, { q = it }, Modifier.fillMaxWidth().focusRequester(focus), singleLine = true, label = { Text("Find a note") },
                    textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink))
                if (choices.isEmpty() && q.isNotBlank()) Text("No notes found.", Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                LazyColumn(Modifier.fillMaxWidth().padding(top = StySize.space2)) {
                    items(choices) { c ->
                        val already = ctl.entries.any { (c.id.isNotEmpty() && it.id == c.id) || it.path == c.path }
                        Column(Modifier.fillMaxWidth().clickable(enabled = !already) { ctl.add(c) }.padding(vertical = StySize.space2)) {
                            Text(c.title, color = if (already) sty.inkMuted else sty.ink, style = MaterialTheme.typography.bodyLarge)
                            Text(if (already) "Already on this path" else if (c.id.isNotEmpty()) "Not on this device" else (pathTarget(ctl.path, c.path) ?: ""),
                                color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                        }
                    }
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onDismiss) { Text("Done") } },
    )
}

/**
 * A stop on the map, shown in the Paths panel: its note's title, its sticky notes and to-dos (they belong to the note, so
 * they show everywhere it does), what the path says about this stop, and the way to the stops either side. Its page preview
 * floats on the map beside its note. A sideways swipe moves to the stop either side.
 */
@Composable
fun PathStopView(ctl: PathController, info: PathStopInfo, onStop: (Int) -> Unit, onOpen: (NoteFile) -> Unit) {
    val sty = LocalSty.current
    val e = ctl.entries.getOrNull(info.stop) ?: return
    val file = info.file
    Column(
        Modifier.fillMaxWidth().verticalScroll(rememberScrollState()).pointerInput(info.stop) {
            var dx = 0f
            detectHorizontalDragGestures(
                onDragStart = { dx = 0f },
                onDragEnd = {
                    val thresh = 60.dp.toPx()
                    val prevs = PathRules.parentsOf(ctl.entries, info.stop)
                    val nexts = PathRules.childrenOf(ctl.entries, info.stop)
                    val to = if (dx < -thresh) nexts.singleOrNull() else if (dx > thresh) prevs.singleOrNull() else null
                    if (to != null && to in ctl.entries.indices) onStop(to)
                },
            ) { _, d -> dx += d }
        },
        verticalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        val prevs = PathRules.parentsOf(ctl.entries, info.stop)
        val nexts = PathRules.childrenOf(ctl.entries, info.stop)
        // The note's name on the left with its folder beside it (below it when they do not fit), arrows or Roman numeral fork choices on the right.
        Row(verticalAlignment = Alignment.CenterVertically) {
            FlowRow(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.Bottom) {
                Text(e.title, Modifier.alignByBaseline(), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
                if (info.folder.isNotEmpty() && info.folder != ".") Text(info.folder, Modifier.alignByBaseline(), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1)
            }
            if (prevs.size > 1) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    for (t in prevs) BranchArrow("Previous stop: ${ctl.entries[t].title}", "‹ ${PathRules.roman(t + 1)}") { onStop(t) }
                }
            } else {
                val p = prevs.firstOrNull()
                StopArrow("Previous stop", p != null, mirrored = false) { if (p != null) onStop(p) }
            }
            if (nexts.size > 1) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    for (t in nexts) BranchArrow("Next stop: ${ctl.entries[t].title}", "${PathRules.roman(t + 1)} ›") { onStop(t) }
                }
            } else {
                val n = nexts.firstOrNull()
                StopArrow("Next stop", n != null, mirrored = true) { if (n != null) onStop(n) }
            }
        }
        Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                if (e.id.isNotEmpty() && e.id == ctl.here) Text(
                    "You are here", Modifier.clip(StyShapes.Badge).background(sty.honeyTint).padding(horizontal = StySize.space2, vertical = 2.dp),
                    color = sty.honeyText, style = MaterialTheme.typography.labelMedium,
                )
                var comment by remember(e.path, e.id, e.comment) { mutableStateOf(e.comment) }
                OutlinedTextField(
                    comment, { comment = it },
                    Modifier.fillMaxWidth().onFocusChanged { if (!it.isFocused) ctl.setComment(info.stop, comment) },
                    readOnly = ctl.conflict, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                    label = { Text("About this stop") },
                )
        }
        NoteCardsSection(CoreCards(info.noteId), info.noteId)
        if (file != null) Button({ ctl.visited(e.id); onOpen(file) }) { Text("Go to this note") }
        else Text(if (!info.looked) "Finding it on this device…" else "This note is not on this device.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (!ctl.conflict) Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            OutlinedButton({ ctl.move(info.stop, info.stop - 1); onStop(info.stop - 1) }, enabled = info.stop > 0) { Text("Move up") }
            OutlinedButton({ ctl.move(info.stop, info.stop + 1); onStop(info.stop + 1) }, enabled = info.stop < ctl.entries.size - 1) { Text("Move down") }
        }
    }
}

/** A Roman numeral branch choice shown in place of a single arrow at a fork or rejoin. */
@Composable
private fun BranchArrow(what: String, label: String, onClick: () -> Unit) {
    val sty = LocalSty.current
    Box(
        Modifier.heightIn(min = 36.dp).clip(StyShapes.Badge).background(sty.honeyTint).border(1.dp, sty.honeyText, StyShapes.Badge)
            .clickable(onClick = onClick).semantics { contentDescription = what }.padding(horizontal = StySize.space2, vertical = 6.dp),
        contentAlignment = Alignment.Center,
    ) { Text(label, color = sty.honeyText, fontFamily = DisplayFont, style = MaterialTheme.typography.labelLarge) }
}

/** The way to the stop either side: a chevron beside the stop's name, greyed when there is no stop that way. */
@Composable
private fun StopArrow(what: String, enabled: Boolean, mirrored: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    androidx.compose.foundation.layout.Box(
        Modifier.size(StySize.touch).clickable(enabled = enabled, role = androidx.compose.ui.semantics.Role.Button, onClick = onClick)
            .semantics { contentDescription = what },
        contentAlignment = Alignment.Center,
    ) {
        Text("‹", modifier = if (mirrored) Modifier.graphicsLayer(scaleX = -1f) else Modifier, color = if (enabled) sty.ink else sty.inkMuted, style = MaterialTheme.typography.titleLarge)
    }
}
