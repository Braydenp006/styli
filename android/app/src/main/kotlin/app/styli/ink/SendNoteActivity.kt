package app.styli.ink

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.RectangleShape
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Picks one note and hands its file to another app: a Markdown file or a PDF as it is, a handwritten note once it is
 * exported to a PDF. What is shared is a copy in `cacheDir/shared-notes`, offered through [FileProvider], so nothing
 * in the notes folder is ever handed out or changed. Opened for a picker (`ACTION_GET_CONTENT`, `ACTION_PICK`) it
 * returns the `content://` URI as the result instead of showing the chooser.
 */
class SendNoteActivity : ComponentActivity() {
    private lateinit var root: File

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        root = Storage.saved(this) ?: Storage.default(this)
        // Pictures for the docs, the press and the README only, and only in a debug build: `styliShots` stands sample
        // notes in for whatever is in the folder, `styliSendState` picks the screen, `styliSendQuery` fills the search.
        val shots = applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0 &&
            intent?.getBooleanExtra("styliShots", false) == true
        val state = if (shots) intent?.getStringExtra("styliSendState") else null
        val wanted = if (shots) intent?.getStringExtra("styliSendQuery").orEmpty() else ""
        val initialQuery = if (state == "search") wanted.ifBlank { "Physics" } else ""
        setContent {
            StyliTheme { SendNoteScreen(root, this@SendNoteActivity, shots, state, initialQuery) }
        }
    }
}

/** What the picker shows: the notes folder read as the Tabularium reads it. Nothing in it is ever changed or saved from here. */
private class Shelf(val lib: Library, val vault: Vault?, val loosePdfs: List<Pair<Folder, NoteFile>> = emptyList()) {
    val notes = (lib.root.allFiles() + loosePdfs).sortedByDescending { it.second.opened }
}

/** Reads the folders and the notes' details in [root]; each note's pages are read when its card shows ([Shelf.vault]). */
private fun loadShelf(root: File): Shelf {
    val vault = Vault(root)
    val lib = vault.load(pages = false)
    // A PDF lying in a folder as it is: the Tabularium doesn't list those, but they can be sent.
    val pdfs = lib.root.allFolders().flatMap { f ->
        val dir = if (f === lib.root) root else f.disk
        dir?.listFiles()?.filter { it.isFile && !it.name.startsWith(".") && it.extension.lowercase() == "pdf" }.orEmpty().map { x ->
            f to NoteFile(x.nameWithoutExtension, FileKind.PDF, null, x.lastModified(), x.lastModified()).also { it.disk = x }
        }
    }
    return Shelf(lib, vault, pdfs)
}

/** The made-up shelf the screenshot picker shows when the folder has no notes. Sample data only, never a real vault. */
private fun sampleShelf(cacheDir: File): Shelf {
    val now = System.currentTimeMillis()
    val lib = Library { now }
    val dir = File(cacheDir, "sample-notes").apply { mkdirs() }
    fun folder(name: String, color: Long) = Folder(name, color.toInt()).also { it.parent = lib.root; lib.root.folders.add(it) }
    fun ink(f: Folder, name: String, kind: FileKind, minutesAgo: Long) = f.files.add(NoteFile(name, kind, Notebook(PageModel()), now, now - minutesAgo * 60_000))
    fun markdown(f: Folder, name: String, text: String, minutesAgo: Long) = f.files.add(
        NoteFile(name, FileKind.MARKDOWN, null, now, now - minutesAgo * 60_000).also { it.disk = File(dir, "$name.md").apply { writeText(text) } },
    )
    val physics = folder("Physics", 0xFF6E8B4A); val work = folder("Work", 0xFF3F6DA8); val reading = folder("Reading", 0xFFC0632B)
    ink(physics, "Formulas", FileKind.INK, 4)
    ink(physics, "Lecture 1", FileKind.INK, 400)
    markdown(work, "Atrium sync notes", "# Atrium sync notes\nChanges queue while a phone is away.\nThe atrium merges when it returns.", 40)
    ink(reading, "Field architecture", FileKind.PDF, 180)
    markdown(lib.root, "Shopping list", "# Shopping list\n- Bread\n- Olive oil\n- Lemons\n- Coffee beans", 10)
    markdown(lib.root, "Trip to Lisbon", "# Trip to Lisbon\nDay one: Alfama at sunrise, tram 28, pastel de nata at Manteigaria.", 90)
    ink(lib.root, "Ideas", FileKind.INK, 25)
    return Shelf(lib, null)
}

/** True for a note that must be made into a PDF first: its pages are Styli's own files. */
private fun NoteFile.needsExport() = hasPages && disk?.isFile != true

/** Reads [note]'s pages if they are not here yet. Call on the main thread. */
private suspend fun Shelf.readPages(note: NoteFile) {
    val dir = note.disk ?: return
    if (vault == null || note.notebook != null || !note.needsExport()) return
    val stamp = note.stamp
    withContext(Dispatchers.IO) { runCatching { vault.readPages(dir) } }
        .onSuccess { vault.attachPages(note, dir, it, stamp) }.onFailure { vault.pagesFailed(note, dir, it.message) }
}

/** [name] with only the characters a shared file name needs; other characters are the dash. */
private fun safeName(name: String): String =
    name.trim().map { if (it.isLetterOrDigit() || it == '-' || it == '_' || it == ' ') it else '-' }.joinToString("")
        .trim().ifEmpty { "note" }

/** Copies [note]'s file into `cacheDir/shared-notes` and returns the copy. */
private fun stage(note: NoteFile, ext: String, cacheDir: File): File {
    val dir = File(cacheDir, "shared-notes").apply { mkdirs() }
    val out = File(dir, "${safeName(note.name)}.$ext")
    (note.disk ?: throw IOException("the note is not in the library")).inputStream().use { input -> FileOutputStream(out).use { input.copyTo(it) } }
    return out
}

/** Writes [note]'s pages to a PDF in `cacheDir/shared-notes`. The page views are made on the main thread, as [PdfExport.write] asks. */
private suspend fun exportInkPdf(context: Context, shelf: Shelf, note: NoteFile, onProgress: (Int, Int) -> Unit): File {
    shelf.readPages(note)
    if (note.notebook == null) throw IOException("its pages could not be read")
    val target = withContext(Dispatchers.IO) {
        val dir = File(context.cacheDir, "shared-notes").apply { mkdirs() }
        File(dir, "${safeName(note.name)}.pdf")
    }
    val out = withContext(Dispatchers.IO) { FileOutputStream(target) }
    try {
        PdfExport.write(context, note, out, onProgress = onProgress)
    } finally {
        withContext(Dispatchers.IO) { runCatching { out.close() } }
    }
    return target
}

/** Hands [out] to another app: as the result of a picker, or through the system's share chooser. */
private fun deliver(activity: Activity, out: File, mime: String): Boolean {
    val uri: Uri = FileProvider.getUriForFile(activity, "${activity.packageName}.fileprovider", out)
    val action = activity.intent?.action
    return if (action == Intent.ACTION_GET_CONTENT || action == Intent.ACTION_PICK) {
        activity.setResult(Activity.RESULT_OK, Intent().setData(uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
        activity.finish()
        true
    } else {
        val send = Intent(Intent.ACTION_SEND).setType(mime).putExtra(Intent.EXTRA_STREAM, uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        activity.startActivity(Intent.createChooser(send, "Send note"))
        false
    }
}

/** A recording with its note, as the iPhone's Messages app sends one: the audio first, then the note (only the audio to a picker). */
private fun deliverRecording(activity: Activity, audio: File, note: File?) {
    val action = activity.intent?.action
    if (action == Intent.ACTION_GET_CONTENT || action == Intent.ACTION_PICK || note == null) { deliver(activity, audio, audioMime(audio)); return }
    val uris = arrayListOf(audio, note).map { FileProvider.getUriForFile(activity, "${activity.packageName}.fileprovider", it) }
    val send = Intent(Intent.ACTION_SEND_MULTIPLE).setType("*/*").putParcelableArrayListExtra(Intent.EXTRA_STREAM, ArrayList(uris))
        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    activity.startActivity(Intent.createChooser(send, "Send recording"))
}

private fun audioMime(f: File) = when (f.extension.lowercase()) { "m4a", "mp4", "aac" -> "audio/mp4"; "wav" -> "audio/wav"; else -> "audio/ogg" }

/** Copies a recording's audio, and its note when there is one, into `cacheDir/shared-notes`, named after the recording. */
private fun stageRecording(r: AudireListed, root: File, cacheDir: File): Pair<File, File?> {
    val dir = File(cacheDir, "shared-notes").apply { mkdirs() }
    val src = SyncCore.current?.recordingFile(r.note, r.audio) ?: throw IOException("the recordings are not open")
    val audio = File(dir, "${safeName(r.title)}.${src.extension.ifEmpty { "ogg" }}")
    src.inputStream().use { input -> FileOutputStream(audio).use { input.copyTo(it) } }
    val md = File(root, r.path).takeIf { r.path.isNotEmpty() && it.isFile }?.let { n ->
        File(dir, "${safeName(r.title)}.md").also { out -> n.inputStream().use { input -> FileOutputStream(out).use { input.copyTo(it) } } }
    }
    return audio to md
}

/**
 * As the iMessage app's shelf (MessagesPickerView in MessagesViewController.swift): the Tabularium's own folders and cards, a search
 * capsule, the recordings, and the folder tree in a drawer at the left edge. [shots] stands [sampleShelf] in for an empty folder, and
 * [sendState] (`"picker"`, `"confirm"` or `"search"`) opens the screen in one of the states a picture of it wants.
 */
@Composable
private fun SendNoteScreen(
    root: File,
    activity: ComponentActivity,
    shots: Boolean = false,
    sendState: String? = null,
    initialQuery: String = "",
) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val snackbar = remember { SnackbarHostState() }
    var shelf by remember { mutableStateOf<Shelf?>(null) }
    var query by remember { mutableStateOf(initialQuery) }
    var asking by remember { mutableStateOf<NoteFile?>(null) }
    var exporting by remember { mutableStateOf<NoteFile?>(null) }
    var progress by remember { mutableStateOf(0 to 0) }
    var here by remember { mutableStateOf<Folder?>(null) } // null is the top of the library
    var drawer by remember { mutableStateOf(false) }

    var recordings by remember { mutableStateOf<List<AudireListed>>(emptyList()) } // the newest with their audio here, when the app has them open
    LaunchedEffect(root, shots, sendState) {
        recordings = withContext(Dispatchers.IO) {
            runCatching { SyncCore.current?.recordings()?.first.orEmpty() }.getOrDefault(emptyList())
                .filter { it.hasAudio && it.lengthMs > 0 }.sortedByDescending { it.made }.take(20)
        }
        val read = withContext(Dispatchers.IO) { runCatching { loadShelf(root) }.getOrNull() }
        val s = if (shots && read?.notes.isNullOrEmpty()) withContext(Dispatchers.IO) { sampleShelf(activity.cacheDir) } else read ?: Shelf(Library(), null)
        if (sendState == "confirm") asking = s.notes.firstOrNull { it.second.kind == FileKind.INK }?.second
        shelf = s
    }

    fun shareFile(note: NoteFile, ext: String, mime: String) {
        scope.launch {
            val out = runCatching { withContext(Dispatchers.IO) { stage(note, ext, activity.cacheDir) } }.getOrNull()
            if (out == null) snackbar.showSnackbar("This note could not be copied") else deliver(activity, out, mime)
        }
    }

    fun shareInk(note: NoteFile) {
        exporting = note
        progress = 0 to 0
        scope.launch {
            val out = runCatching { exportInkPdf(activity, shelf!!, note) { done, total -> progress = done to total } }.getOrNull()
            exporting = null
            if (out == null) snackbar.showSnackbar("This note could not be exported") else deliver(activity, out, "application/pdf")
        }
    }

    fun shareRecording(r: AudireListed) {
        scope.launch {
            val staged = runCatching { withContext(Dispatchers.IO) { stageRecording(r, root, activity.cacheDir) } }.getOrNull()
            if (staged == null) snackbar.showSnackbar("This recording could not be copied") else deliverRecording(activity, staged.first, staged.second)
        }
    }

    fun pick(note: NoteFile) {
        if (note.kind == FileKind.MARKDOWN) shareFile(note, "md", "text/markdown")
        else if (note.needsExport()) asking = note
        else shareFile(note, "pdf", "application/pdf")
    }

    val term = query.trim()
    val searching = term.isNotEmpty()
    fun up() { here = here?.parent?.takeIf { it.parent != null } }
    androidx.activity.compose.BackHandler(enabled = here != null && !searching) { up() }
    androidx.activity.compose.BackHandler(enabled = drawer) { drawer = false }

    Scaffold(snackbarHost = { SnackbarHost(snackbar) }, containerColor = sty.bg) { inner ->
        Box(Modifier.fillMaxSize().padding(inner)) {
            Column(
                Modifier.fillMaxSize().pointerInput(Unit) { // a swipe right goes up out of a folder, as in the Tabularium
                    var gone = 0f
                    detectHorizontalDragGestures(onDragStart = { gone = 0f }, onDragEnd = { if (gone > 90.dp.toPx()) up() }) { _, d -> gone += d }
                },
            ) {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = StySize.space3, vertical = StySize.space2),
                    verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                ) {
                    here?.let { f ->
                        Box(
                            Modifier.size(32.dp).stySoft(StyShapes.Md).clickable(onClickLabel = "Back", onClick = ::up).semantics { contentDescription = "Back" },
                            contentAlignment = Alignment.Center,
                        ) { Box(Modifier.rotate(180f)) { StyIcon(Ic.CHEVRON, sty.ink, 16.dp) } }
                        Text(
                            generateSequence(f) { it.parent }.takeWhile { it.parent != null }.map { it.name }.toList().reversed().joinToString("/"),
                            Modifier.widthIn(max = 74.dp), style = MaterialTheme.typography.labelMedium, color = sty.inkMuted, maxLines = 1, overflow = TextOverflow.StartEllipsis,
                        )
                    }
                    SearchCapsule(query, { query = it }, Modifier.weight(1f))
                }
                val s = shelf
                val recs = recordings.filter { if (searching) it.title.contains(term, true) else here == null }
                if (s == null) Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator(color = sty.honey) }
                else if (s.notes.isEmpty() && recs.isEmpty()) EmptyShelf("No notes yet", "Notes you make in Styli show up here.")
                else Crossfade(here, animationSpec = tween(180), label = "the shelf") { at ->
                    val place = at ?: s.lib.root
                    val folders = if (searching) emptyList() else place.folders.sortedBy { it.name.lowercase() }
                    val shown = if (searching) s.notes.filter { (f, n) -> n.name.contains(term, true) || generateSequence(f) { it.parent }.any { it.parent != null && it.name.contains(term, true) } }
                    else s.notes.filter { it.first === place }
                    if (searching && shown.isEmpty() && recs.isEmpty()) EmptyShelf("No note matches “$term”", null)
                    else LazyVerticalGrid(
                        columns = GridCells.Adaptive(CARD_W),
                        contentPadding = PaddingValues(start = StySize.space3, end = StySize.space3, top = StySize.space1, bottom = 48.dp),
                        horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                        verticalArrangement = Arrangement.spacedBy(StySize.space3),
                        modifier = Modifier.fillMaxSize(),
                    ) {
                        if (recs.isNotEmpty()) item(span = { GridItemSpan(maxLineSpan) }) { Recordings(recs, ::shareRecording) }
                        items(folders) { f ->
                            Box(contentAlignment = Alignment.TopCenter) { FolderFace(f, FOLDER_W, f.allFiles().size, false, Modifier.clickable(onClickLabel = "Open ${f.name}") { here = f }) }
                        }
                        items(shown) { (_, note) ->
                            LaunchedEffect(note) { s.readPages(note) }
                            Box(contentAlignment = Alignment.TopCenter) {
                                CardFace(null, note, CARD_W, if (note.needsExport()) agoText(System.currentTimeMillis(), note.opened) else kindLabel(note.kind), Modifier.clickable(onClickLabel = "Send ${note.name}") { pick(note) })
                            }
                        }
                    }
                }
            }
            shelf?.takeIf { it.notes.isNotEmpty() }?.let { s -> FolderDrawer(s, here, drawer, { drawer = it }) { here = it; query = ""; drawer = false } }
        }
    }

    asking?.let { note ->
        AlertDialog(
            onDismissRequest = { asking = null },
            title = { Text("Export to PDF?") },
            text = { Text("\"${note.name}\" is a handwritten ink note. Export it to a PDF to send the full file?") },
            confirmButton = { Button({ asking = null; shareInk(note) }) { Text("Export and send") } },
            dismissButton = { TextButton({ asking = null }) { Text("Cancel") } },
        )
    }

    exporting?.let { note ->
        AlertDialog(
            onDismissRequest = {},
            title = { Text("Exporting to PDF") },
            text = {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp, color = sty.honey)
                    Spacer(Modifier.width(12.dp))
                    Text(
                        if (progress.second > 0) "Page ${progress.first.coerceAtMost(progress.second)} of ${progress.second}…" else "Writing “${note.name}”…",
                        style = MaterialTheme.typography.bodyMedium, color = sty.inkMuted, maxLines = 2, overflow = TextOverflow.Ellipsis,
                    )
                }
            },
            confirmButton = {},
        )
    }
}

// The shelf's small card and tile (MessagesPickerView's cardWidth and folderTileWidth).
private val CARD_W = 96.dp
private val FOLDER_W = 92.dp

/** The line in the middle of an empty shelf. */
@Composable
private fun EmptyShelf(title: String, more: String?) = Box(Modifier.fillMaxSize().padding(StySize.space5), contentAlignment = Alignment.Center) {
    val sty = LocalSty.current
    Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text(title, style = MaterialTheme.typography.titleMedium, color = sty.ink)
        more?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = sty.inkMuted) }
    }
}

/** The recordings on the top shelf, in a row to swipe along; a tap sends one with its note. */
@Composable
private fun Recordings(recs: List<AudireListed>, onSend: (AudireListed) -> Unit) {
    val sty = LocalSty.current
    Column(Modifier.padding(bottom = StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text("Recordings", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            for (r in recs) Row(
                Modifier.widthIn(max = 200.dp).clip(StyShapes.Md).background(sty.surface).border(1.dp, sty.edge, StyShapes.Md)
                    .clickable(onClickLabel = "Send the recording and its note") { onSend(r) }.padding(horizontal = StySize.space3, vertical = StySize.space2),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            ) {
                StyIcon(Ic.MIC, sty.honeyText, 18.dp)
                Column {
                    Text(r.title, style = MaterialTheme.typography.bodySmall, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(Audire.clock(r.lengthMs), style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
                }
            }
        }
    }
}

/** [f] and every folder under it, each with how deep it is. */
private fun folderRows(f: Folder, depth: Int): List<Pair<Folder, Int>> =
    listOf(f to depth) + f.folders.sortedBy { it.name.lowercase() }.flatMap { folderRows(it, depth + 1) }

/**
 * The folder tree as a drawer, as in the Tabularium: shut, only the narrow tab shows at the left edge, low down; open, it rides
 * their right edge. Drag the tab and they come out under the finger; past half way they open.
 */
@Composable
private fun FolderDrawer(shelf: Shelf, here: Folder?, open: Boolean, onOpen: (Boolean) -> Unit, onGo: (Folder?) -> Unit) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val rows = remember(shelf) { folderRows(shelf.lib.root, -1) }
    val slide = remember { Animatable(0f) }
    val glide = spring<Float>(dampingRatio = 0.88f, stiffness = Spring.StiffnessMediumLow)
    LaunchedEffect(open) { slide.animateTo(if (open) 1f else 0f, glide) }
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val w = minOf(230.dp, maxWidth - 42.dp)
        if (open) Box(Modifier.fillMaxSize().clickable(remember { MutableInteractionSource() }, null, onClickLabel = "Close the folders") { onOpen(false) })
        val out by remember { derivedStateOf { slide.value > 0f } }
        if (out) Column(Modifier.width(w).fillMaxHeight().graphicsLayer { translationX = (slide.value - 1f) * size.width }.styDepth(Depth.Card, RectangleShape).background(sty.bg).pointerInput(Unit) {}) {
            Row(Modifier.fillMaxWidth().padding(start = StySize.space3, end = StySize.space1), verticalAlignment = Alignment.CenterVertically) {
                Text("Folders", Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, color = sty.ink)
                IconBtn("Close the folders", onClick = { onOpen(false) }) { SvgIcon(Icons24.CLOSE, sty.inkMuted, 16.dp) }
            }
            LazyColumn(Modifier.fillMaxWidth(), contentPadding = PaddingValues(start = StySize.space1, end = StySize.space1, bottom = StySize.space3), verticalArrangement = Arrangement.spacedBy(1.dp)) {
                items(rows.size) { i ->
                    val (f, depth) = rows[i]
                    val top = f.parent == null
                    val on = if (top) here == null else here === f
                    Row(
                        Modifier.fillMaxWidth().heightIn(min = 32.dp).clip(StyShapes.Sm).background(if (on) sty.honeyTint else Color.Transparent).clickable { onGo(f.takeIf { !top }) }
                            .padding(start = 10.dp * depth.coerceAtLeast(0) + StySize.space1, end = StySize.space2),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                    ) {
                        FolderIcon(f.color?.let { Color(it) } ?: sty.borderStrong, Modifier.size(17.dp, 13.dp))
                        Text(if (top) "Tabularium" else f.name, Modifier.weight(1f), style = MaterialTheme.typography.labelMedium, fontWeight = if (on) FontWeight.SemiBold else null, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Text("${f.allFiles().size}", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
                    }
                }
            }
        }
        val h = 54.dp
        Box(
            Modifier.offset { IntOffset((slide.value * w.toPx()).roundToInt(), (maxHeight * 0.74f - h / 2).roundToPx()) }.size(40.dp, h).systemGestureExclusion()
                .pointerInput(w) {
                    val flick = VelocityTracker()
                    fun settle(o: Boolean) { onOpen(o); scope.launch { slide.animateTo(if (o) 1f else 0f, glide) } }
                    detectHorizontalDragGestures(
                        onDragStart = { flick.resetTracking(); scope.launch { slide.stop() } },
                        onDragCancel = { settle(slide.value > 0.5f) },
                        onDragEnd = { val v = flick.calculateVelocity().x; settle(if (kotlin.math.abs(v) > 1200f) v > 0f else slide.value > 0.5f) },
                    ) { change, d ->
                        change.consume()
                        flick.addPosition(change.uptimeMillis, change.position)
                        scope.launch { slide.snapTo((slide.value + d / w.toPx()).coerceIn(0f, 1f)) }
                    }
                }
                .clickable(remember { MutableInteractionSource() }, null) { onOpen(!open) }.semantics { contentDescription = if (open) "Close the folders" else "Folders" },
        ) {
            Box(Modifier.size(26.dp, h).stySoft(StyShapes.EdgeTab), contentAlignment = Alignment.Center) {
                Box(Modifier.graphicsLayer { rotationZ = 180f * slide.value }) { StyIcon(Ic.CHEVRON, sty.ink, 16.dp) }
            }
        }
    }
}

/** The search, as a capsule on the paper (the iMessage app's searchField). */
@Composable
private fun SearchCapsule(value: String, onChange: (String) -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val style = MaterialTheme.typography.bodySmall
    Row(
        modifier.heightIn(min = 36.dp).clip(CircleShape).background(sty.surface).border(1.dp, sty.edge, CircleShape).padding(horizontal = StySize.space3, vertical = StySize.space2),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        SvgIcon(Icons24.SEARCH, sty.inkMuted, 14.dp)
        Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (value.isEmpty()) Text("Search notes and recordings", style = style, color = sty.inkMuted, maxLines = 1)
            BasicTextField(value, onChange, Modifier.fillMaxWidth(), singleLine = true, textStyle = style.copy(color = sty.ink), cursorBrush = SolidColor(sty.honeyText))
        }
    }
}
