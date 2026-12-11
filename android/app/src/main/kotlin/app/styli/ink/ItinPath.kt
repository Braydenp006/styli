@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.zIndex
import java.io.File
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

// ---- Itineraria on the tablet: links between a path file and the notes it names (see itinerarium.go). Pure: no Android. ----

private fun itinFolder(pathFile: String): List<String> = pathFile.split('/').dropLast(1).filter { it.isNotEmpty() }

private fun itinSegments(path: String): List<String> = path.split('/').filter { it.isNotEmpty() && it != "." }

/** The note [link], written in [pathFile], points at: a path from the notes folder. Null if it climbs above it. */
internal fun itinTarget(pathFile: String, link: String): String? {
    val out = ArrayList<String>(itinFolder(pathFile))
    for (seg in link.split('/')) when (seg) {
        "", "." -> {}
        ".." -> if (out.isEmpty()) return null else out.removeAt(out.size - 1)
        else -> out.add(seg)
    }
    return out.joinToString("/")
}

/** The link to write in [pathFile] for [target], relative to the path's own folder. */
internal fun itinLink(pathFile: String, target: String): String {
    val from = itinFolder(pathFile)
    val to = itinSegments(target)
    var same = 0
    while (same < from.size && same < to.size && from[same] == to[same]) same++
    val link = List(from.size - same) { ".." } + to.drop(same)
    return if (link.isEmpty()) "." else link.joinToString("/")
}

/**
 * Where the step at [from] lands after being dragged by [offset] pixels, with rows [rowHeight] tall among [size] steps:
 * rounded to the nearest row and kept within the list. Without a known height the step stays where it was.
 */
internal fun dragTarget(from: Int, offset: Float, rowHeight: Float, size: Int): Int {
    if (rowHeight <= 0f || size <= 0) return from
    return (from + (offset / rowHeight).roundToInt()).coerceIn(0, size - 1)
}

/** A copy of [list] with the item at [from] moved to [to]. */
internal fun <T> moved(list: List<T>, from: Int, to: Int): List<T> {
    if (from !in list.indices || to !in list.indices || from == to) return list.toList()
    val out = list.toMutableList()
    out.add(to, out.removeAt(from))
    return out
}

/**
 * What can be added to the path whose own file is [pathFile], for the query [q]: first the notes on this tablet whose name
 * matches, then the atrium's hits that are not here. [local] maps a rel path to the name shown on its card. A blank query
 * offers nothing. Entries found here carry no id: the core finds them by their link when the path is opened again.
 */
internal fun addChoices(
    q: String, local: Map<String, String>, atrium: List<SyncCore.AtriumHit>?, pathFile: String,
): List<SyncCore.PathEntry> {
    val query = q.trim()
    if (query.isEmpty()) return emptyList()
    val out = ArrayList<SyncCore.PathEntry>()
    local.entries
        .filter { it.key != pathFile && it.value.contains(query, ignoreCase = true) }
        .sortedBy { it.value.lowercase() }
        .take(30)
        .forEach { out.add(SyncCore.PathEntry(it.value, itinLink(pathFile, it.key), "", "")) }
    for (hit in atrium ?: emptyList()) {
        if (out.size >= 30) break
        if (hit.path == pathFile || local.containsKey(hit.path)) continue
        out.add(SyncCore.PathEntry(hit.title, itinLink(pathFile, hit.path), hit.id, ""))
    }
    return out
}

private const val HERE_PREFS = "styli.itinerarium"
private const val HERE_KEY = "here"
private const val QUIZ_KEY = "quiz" // the last quiz scores (ItinScores), in the same settings as HERE_KEY

private sealed interface ItinLoad {
    data object Loading : ItinLoad
    data class Failed(val why: String) : ItinLoad
    data object Ready : ItinLoad
}

/**
 * One path: its title, what it is for, and the notes it walks through, each with a note about that step. Steps are moved,
 * removed and commented here; a step whose note is not on this tablet says so and can be fetched or brought back from the
 * trash. Every change saves the whole path, so a path changed on another device is only read here until it is settled in the
 * editor.
 */
@Composable
fun ItinPathView(id: String, lib: Library, root: File?, ui: LibUi, onOpen: (NoteFile) -> Unit, onBack: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val saving = remember { Mutex() }
    var reload by remember { mutableIntStateOf(0) }
    var load by remember { mutableStateOf<ItinLoad>(ItinLoad.Loading) }
    var local by remember { mutableStateOf<Map<String, NoteFile>>(emptyMap()) }
    val entries = remember { mutableStateListOf<SyncCore.PathEntry>() }
    var path by remember { mutableStateOf("") }
    var title by remember { mutableStateOf("") }
    var description by remember { mutableStateOf("") }
    var version by remember { mutableStateOf("") }
    var conflict by remember { mutableStateOf(false) }
    var titleSaved by remember { mutableStateOf("") }
    var descriptionSaved by remember { mutableStateOf("") }
    // The board (Arrange). A path that has none stays without one until a card is added, so Read alone never writes one.
    val board = remember { mutableStateListOf<BoardCard>() }
    var hasBoard by remember { mutableStateOf(false) }
    // The ending, kept in the path's file. Null: none, and saves leave the file's as it is.
    var ending by remember { mutableStateOf<PathEnding?>(null) }
    // A quiz open: at stop index, or on the whole path when the index is null.
    var quizAt by remember { mutableStateOf<Int?>(null) }
    var quizOpen by remember { mutableStateOf(false) }
    var scoresJson by remember { mutableStateOf<String?>(null) }
    var arrange by remember { mutableStateOf(false) }
    // Where this tablet is on the path: kept on this tablet only, as the web keeps it in its browser.
    val prefs = remember { context.getSharedPreferences(HERE_PREFS, android.content.Context.MODE_PRIVATE) }
    var hereNote by remember(id) { mutableStateOf(ItinHere.at(prefs.getString(HERE_KEY, null), id)) }
    fun markHere(noteId: String) {
        if (noteId.isEmpty()) return
        prefs.edit().putString(HERE_KEY, ItinHere.set(prefs.getString(HERE_KEY, null), id, noteId)).apply()
        hereNote = noteId
    }
    LaunchedEffect(Unit) { scoresJson = prefs.getString(QUIZ_KEY, null) }
    fun lastScore(stop: String) = ItinScores.last(scoresJson, id, stop)
    fun quiz(at: Int?) { quizAt = at; quizOpen = true }

    fun save(then: () -> Unit = {}) {
        if (conflict) return
        val t = title; val d = description; val list = entries.toList(); val end = ending
        val cards = if (hasBoard || board.isNotEmpty()) board.toList() else null
        if (cards != null) hasBoard = true
        scope.launch {
            saving.withLock {
                try {
                    val next = withContext(Dispatchers.IO) { SyncCore.current?.savePath(id, t, d, list, version, cards, end) }
                    if (next != null) { version = next; then() }
                } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                    Toast.makeText(context, e.message ?: "This path could not be saved.", Toast.LENGTH_LONG).show()
                    reload++ // opened again, so nothing is overwritten
                }
            }
        }
    }

    fun download(e: SyncCore.PathEntry) {
        scope.launch {
            val got = withContext(Dispatchers.IO) { SyncCore.current?.download(e.id) }
            if (got != true) Toast.makeText(context, "It comes at the next sync.", Toast.LENGTH_LONG).show()
            ui.changed(); reload++
        }
    }

    fun restore(e: SyncCore.PathEntry) {
        val t = lib.trash.firstOrNull { it.coreId == e.id }
        if (t == null) { Toast.makeText(context, "Restore it from the Trash tab.", Toast.LENGTH_LONG).show(); return }
        scope.launch {
            ui.working = true
            try { restoreItems(lib, listOf(t), ui.disk) } finally { ui.working = false }
            ui.changed(); reload++
        }
    }

    LaunchedEffect(id, reload) {
        load = ItinLoad.Loading
        try {
            val doc = withContext(Dispatchers.IO) { SyncCore.current?.openPath(id) } ?: throw java.io.IOException("This path could not be opened.")
            path = doc.path; title = doc.title; description = doc.description; version = doc.version; conflict = doc.conflict
            titleSaved = doc.title; descriptionSaved = doc.description
            entries.clear(); entries.addAll(doc.entries)
            board.clear(); board.addAll(doc.board.orEmpty()); hasBoard = doc.board != null
            ending = doc.ending
            load = ItinLoad.Ready
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            load = ItinLoad.Failed(e.message ?: "This path could not be opened.")
        }
        if (load is ItinLoad.Ready) local = if (root == null) emptyMap() else withContext(Dispatchers.IO) {
            lib.root.allFiles().mapNotNull { (_, f) -> f.disk?.let { ConvertState.relPath(root, it) }?.let { rel -> rel to f } }.toMap()
        }
    }

    when (val l = load) {
        ItinLoad.Loading -> ItinMessage("Opening the path…")
        is ItinLoad.Failed -> ItinMessage(l.why, onBack)
        ItinLoad.Ready -> Column(Modifier.fillMaxSize().padding(horizontal = StySize.space4)) {
            if (quizOpen) {
                val at = quizAt
                val (notes, focus) = ItinQuiz.quizNotes(entries, at)
                val stop = if (at == null) ItinQuiz.END else entries.getOrNull(at)?.id.orEmpty()
                fun titleOf(noteId: String) = entries.firstOrNull { it.id == noteId }?.title.orEmpty()
                ItinQuizDialog(
                    if (at == null) "Quiz on the whole path" else "Quiz up to ${titleOf(stop)}", notes, focus, ::titleOf,
                    onOpenStop = { noteId ->
                        entries.firstOrNull { it.id == noteId && it.state == "here" }?.let { e -> itinTarget(path, e.path)?.let { local[it] } }
                            ?.let { f -> quizOpen = false; markHere(noteId); onOpen(f) }
                    },
                    onScore = { right, of ->
                        val next = ItinScores.set(prefs.getString(QUIZ_KEY, null), id, stop, right, of)
                        prefs.edit().putString(QUIZ_KEY, next).apply()
                        scoresJson = next
                    },
                    onClose = { quizOpen = false },
                )
            }
            Row(Modifier.fillMaxWidth().padding(vertical = StySize.space2), verticalAlignment = Alignment.CenterVertically) {
                TextButton(onBack) { Text("Back") }
                Spacer(Modifier.weight(1f))
                // Read is the list of steps; Arrange is the same path as a board.
                if (arrange) OutlinedButton({ arrange = false }) { Text("Read") } else Button({}) { Text("Read") }
                Spacer(Modifier.width(StySize.space2))
                if (arrange) Button({}) { Text("Arrange") } else OutlinedButton({ arrange = true }) { Text("Arrange") }
            }
            if (arrange) {
                if (conflict) Text(
                    "This path was changed on two devices, so the board is read only until it is settled in the editor.",
                    Modifier.padding(bottom = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
                )
                ItinBoardView(
                    id, path, entries, board, local, conflict, hereNote,
                    onOpenStop = { e, f -> markHere(e.id); onOpen(f) }, onOpen = onOpen, save = { save() },
                    ending = ending, onQuiz = { at -> quiz(at) }, lastScore = { lastScore(it) },
                    onShowEnding = { arrange = false },
                )
                return@Column
            }
            OutlinedTextField(
                title, { title = it },
                Modifier.fillMaxWidth().onFocusChanged { if (!it.isFocused && title != titleSaved) { titleSaved = title; save() } },
                readOnly = conflict, singleLine = true,
                textStyle = MaterialTheme.typography.headlineMedium.copy(fontFamily = DisplayFont, color = sty.ink),
            )
            OutlinedTextField(
                description, { description = it },
                Modifier.fillMaxWidth().padding(top = StySize.space2).onFocusChanged { if (!it.isFocused && description != descriptionSaved) { descriptionSaved = description; save() } },
                readOnly = conflict, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                placeholder = { Text("What this path is for", color = sty.inkMuted) },
            )
            if (!conflict) {
                var adding by remember { mutableStateOf(false) }
                Button({ adding = true }, Modifier.padding(top = StySize.space2)) { Text("Add a note") }
                if (adding) ItinAddDialog(
                    local.mapValues { it.value.name }, path, sty,
                    { adding = false },
                    { e -> entries.add(e); adding = false; save { reload++ } }, // opened again, so the new entry gets its id and state
                )
            }
            if (conflict) {
                Text(
                    "This path was changed on two devices. Settle it in the editor first.",
                    Modifier.padding(top = StySize.space3), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
                )
                local[path]?.let { f -> Button({ onOpen(f) }, Modifier.padding(top = StySize.space2)) { Text("Open in the editor") } }
            }
            if (entries.isEmpty()) {
                Text("No notes on this path yet.", Modifier.padding(top = StySize.space3), color = sty.inkMuted)
            } else LazyColumn(Modifier.weight(1f).fillMaxWidth().padding(top = StySize.space2)) {
                itemsIndexed(entries) { i, e ->
                    val canQuiz = ItinQuiz.quizNotes(entries, i).second.isNotEmpty()
                    ItinRow(
                        i, e, path, local, sty, conflict, entries, e.id.isNotEmpty() && e.id == hereNote, { f -> markHere(e.id); onOpen(f) },
                        { download(e) }, { restore(e) }, { save() },
                        onQuiz = if (canQuiz) ({ quiz(i) }) else null, last = if (canQuiz) lastScore(e.id) else null,
                    )
                }
                item {
                    ItinEndingSection(ending, entries, conflict, lastScore(ItinQuiz.END), { e -> ending = e; save() }, { quiz(null) })
                }
            }
        }
    }
}

/** One step of the path: its number, its note, the state of that note, a note about the step, and the buttons that move it. */
@Composable
private fun ItinRow(
    index: Int, entry: SyncCore.PathEntry, path: String, local: Map<String, NoteFile>, sty: StyColors, conflict: Boolean,
    entries: androidx.compose.runtime.snapshots.SnapshotStateList<SyncCore.PathEntry>, here: Boolean,
    onOpen: (NoteFile) -> Unit, onDownload: () -> Unit, onRestore: () -> Unit, save: () -> Unit,
    onQuiz: (() -> Unit)? = null, last: QuizScore? = null,
) {
    fun move(from: Int, to: Int) { val next = moved(entries.toList(), from, to); entries.clear(); entries.addAll(next) } // read before clearing
    var offset by remember(index) { mutableFloatStateOf(0f) }
    var height by remember { mutableFloatStateOf(0f) }
    fun end() {
        val to = dragTarget(index, offset, height, entries.size)
        offset = 0f
        if (to != index) { move(index, to); save() }
    }
    Column(
        Modifier.fillMaxWidth().padding(vertical = StySize.space2)
            .onSizeChanged { height = it.height.toFloat() }
            .zIndex(if (offset != 0f) 1f else 0f)
            .graphicsLayer { translationY = offset },
    ) {
        val file = if (entry.state == "here") itinTarget(path, entry.path)?.let { local[it] } else null
        Row(verticalAlignment = Alignment.Top) {
            if (!conflict) Box(
                Modifier.size(48.dp).semantics { contentDescription = "Drag to reorder" }
                    .pointerInput(index, entries.size) {
                        detectDragGestures(onDragEnd = { end() }, onDragCancel = { offset = 0f }) { change, d ->
                            change.consume(); offset += d.y
                        }
                    },
                contentAlignment = Alignment.Center,
            ) { StyIcon(Ic.GRIP, sty.inkMuted, 24.dp) }
            Text("${index + 1}", Modifier.padding(end = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
            Text(
                entry.title,
                Modifier.weight(1f).then(if (file != null) Modifier.clickable { onOpen(file) } else Modifier),
                color = if (file != null) sty.honeyText else sty.ink,
                style = MaterialTheme.typography.titleMedium,
            )
            if (here) Text(
                "You are here", Modifier.clip(StyShapes.Badge).background(sty.honeyTint).padding(horizontal = StySize.space2, vertical = 2.dp),
                color = sty.honeyText, style = MaterialTheme.typography.labelMedium,
            )
        }
        when (entry.state) {
            "not_here" -> Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Not on this tablet", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                if (!conflict) TextButton(onDownload) { Text("Download") }
            }
            "trash" -> Row(verticalAlignment = Alignment.CenterVertically) {
                Text("This note is in the trash", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                if (!conflict) TextButton(onRestore) { Text("Restore") }
            }
            "missing" -> Text("This note could not be found", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
            else -> {}
        }
        var comment by remember(entry.path, entry.id, entry.comment) { mutableStateOf(entry.comment) }
        OutlinedTextField(
            comment, { comment = it },
            Modifier.fillMaxWidth().padding(top = StySize.space1).onFocusChanged {
                if (!it.isFocused && index in entries.indices && comment != entries[index].comment) {
                    entries[index] = entries[index].copy(comment = comment); save()
                }
            },
            readOnly = conflict, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            placeholder = { Text("A note about this step", color = sty.inkMuted) },
        )
        // A quiz saves nothing in the path, so it is there while the path is in conflict too.
        if (onQuiz != null) Row(verticalAlignment = Alignment.CenterVertically) {
            TextButton(onQuiz) { Text("Quiz me") }
            last?.let { Text(ItinQuiz.scoreText(it), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
        }
        if (!conflict) FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { // wraps on a phone
            TextButton({ move(index, index - 1); save() }, enabled = index > 0) { Text("Move up") }
            TextButton({ move(index, index + 1); save() }, enabled = index < entries.size - 1) { Text("Move down") }
            TextButton({ entries.removeAt(index); save() }) { Text("Remove") }
        }
        HorizontalDivider(Modifier.padding(top = StySize.space2), color = sty.border)
    }
}

@Composable
private fun ItinMessage(blurb: String, onBack: (() -> Unit)? = null) {
    val sty = LocalSty.current
    Column(Modifier.fillMaxSize().padding(horizontal = StySize.space6, vertical = StySize.space5)) {
        Text(blurb, color = sty.inkMuted)
        onBack?.let { back -> TextButton({ back() }, Modifier.padding(top = StySize.space2)) { Text("Back") } }
    }
}

/** Searching for a note to add to a path: what is on this tablet first, then what the atrium has. */
@Composable
internal fun ItinAddDialog(
    local: Map<String, String>, path: String, sty: StyColors,
    onDismiss: () -> Unit, onPick: (SyncCore.PathEntry) -> Unit,
) {
    var q by remember { mutableStateOf("") }
    var choices by remember { mutableStateOf<List<SyncCore.PathEntry>>(emptyList()) }
    val focus = remember { FocusRequester() }
    LaunchedEffect(Unit) { focus.requestFocus() }
    LaunchedEffect(q) {
        if (q.isBlank()) { choices = emptyList(); return@LaunchedEffect }
        delay(250)
        val hits = withContext(Dispatchers.IO) { SyncCore.current?.searchAtrium(q) }
        choices = addChoices(q, local, hits, path)
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Add a note") },
        text = {
            Column {
                OutlinedTextField(
                    q, { q = it }, Modifier.fillMaxWidth().focusRequester(focus), singleLine = true,
                    label = { Text("Search") },
                    textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                )
                if (choices.isEmpty() && q.isNotBlank()) {
                    Text("No notes match.", Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                }
                LazyColumn(Modifier.fillMaxWidth().padding(top = StySize.space2)) {
                    items(choices) { c ->
                        Column(Modifier.fillMaxWidth().clickable { onPick(c) }.padding(vertical = StySize.space2)) {
                            Text(c.title, color = sty.ink, style = MaterialTheme.typography.bodyLarge)
                            if (c.id.isNotEmpty()) {
                                Text("Not on this tablet", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onDismiss) { Text("Cancel") } },
    )
}
