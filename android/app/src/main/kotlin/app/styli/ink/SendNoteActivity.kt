package app.styli.ink

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.core.content.FileProvider
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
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

/** One row of the picker: a file on disk, and what its preview card shows. */
private data class SharedNote(
    val file: File,
    val title: String,
    val folder: String,
    /** `"Markdown"`, `"Handwritten"` or `"PDF"`. */
    val kind: String,
    val snippet: String,
    val modified: Long,
    /** The folders it is in, from the top of the notes folder. */
    val path: List<String> = emptyList(),
)

/** Every `.md`, `.pdf` and `.ink` in [root], newest first, skipping hidden entries and `Trash`. */
private fun loadNotes(root: File): List<SharedNote> {
    val out = ArrayList<SharedNote>()
    fun noteOf(file: File, path: List<String>, title: String, kind: String, snippet: String) =
        SharedNote(file, title, path.joinToString(" / ").ifEmpty { "Library" }, kind, snippet, file.lastModified(), path)
    fun walk(dir: File, path: List<String>) {
        for (f in dir.listFiles()?.sortedBy { it.name.lowercase() } ?: return) {
            if (f.name.startsWith(".") || f.name == "Trash") continue
            val name = f.name
            val lower = name.lowercase()
            when {
                f.isDirectory && lower.endsWith(".ink") -> out.add(noteOf(f, path, name.dropLast(4), "Handwritten", "Handwritten note"))
                // A Markdown note kept in its own folder (`Title.md/Title.md`), the way the vault stores one that was renamed twice.
                f.isDirectory && lower.endsWith(".md") -> {
                    val inner = f.listFiles()?.firstOrNull { it.isFile && !it.name.startsWith(".") && it.name.lowercase().endsWith(".md") }
                    if (inner != null) out.add(noteOf(inner, path, name.dropLast(3), "Markdown", markdownSnippet(inner)))
                }
                f.isDirectory -> walk(f, path + name)
                lower.endsWith(".md") -> out.add(noteOf(f, path, name.dropLast(3), "Markdown", markdownSnippet(f)))
                lower.endsWith(".pdf") -> out.add(noteOf(f, path, name.dropLast(4), "PDF", "PDF document"))
                lower.endsWith(".ink") -> out.add(noteOf(f, path, name.dropLast(4), "Handwritten", "Handwritten note"))
            }
        }
    }
    walk(root, emptyList())
    return out.sortedByDescending { it.modified }
}

/** The four notes the screenshot picker shows when the folder has none. Sample data only, never a real vault. */
private fun sampleNotes(root: File): List<SharedNote> {
    val now = System.currentTimeMillis()
    fun sample(folder: String, title: String, kind: String, snippet: String, minutesAgo: Long) =
        SharedNote(File(root, "$folder/$title"), title, folder, kind, snippet, now - minutesAgo * 60_000, listOf(folder))
    return listOf(
        sample("Physics", "Formulas", "Handwritten", "v = u + at\ns = ut + ½at²\nv² = u² + 2as", 4),
        sample("Work", "Atrium sync notes", "Markdown", "Atrium sync notes\nChanges queue while a phone is away\nThe atrium merges when it returns", 40),
        sample("Reading", "Field architecture", "PDF", "PDF document", 180),
        sample("Physics", "Lecture 1", "Handwritten", "Handwritten note", 400),
        SharedNote(File(root, "Shopping list.md"), "Shopping list", "Library", "Markdown", "# Shopping list\n- Bread\n- Olive oil\n- Lemons\n- Coffee beans", now - 10 * 60_000),
        SharedNote(File(root, "Trip to Lisbon.md"), "Trip to Lisbon", "Library", "Markdown", "# Trip to Lisbon\nDay one: Alfama at sunrise, tram 28, pastel de nata at Manteigaria.", now - 90 * 60_000),
    )
}

/** The first lines of a Markdown file that say something: not blank, not a comment, headings without their `#`. */
private fun markdownSnippet(file: File): String {
    val lines = runCatching { file.bufferedReader().use { r -> generateSequence { r.readLine() }.take(400).toList() } }.getOrDefault(emptyList())
    return lines.asSequence()
        .map { it.trim() }
        .filter { it.isNotEmpty() && !it.startsWith("<!--") && !it.startsWith("-->") && !it.startsWith("//") }
        .map { it.trimStart('#').trim() }
        .filter { it.isNotEmpty() }
        .take(3)
        .joinToString("\n")
        .take(240)
}

/** [name] with only the characters a shared file name needs; other characters are the dash. */
private fun safeName(name: String): String =
    name.trim().map { if (it.isLetterOrDigit() || it == '-' || it == '_' || it == ' ') it else '-' }.joinToString("")
        .trim().ifEmpty { "note" }

/** Copies [note]'s file into `cacheDir/shared-notes` and returns the copy. */
private fun stage(note: SharedNote, ext: String, cacheDir: File): File {
    val dir = File(cacheDir, "shared-notes").apply { mkdirs() }
    val out = File(dir, "${safeName(note.title)}.$ext")
    note.file.inputStream().use { input -> FileOutputStream(out).use { input.copyTo(it) } }
    return out
}

/** The [NoteFile] of an ink note, with its pages read, or null if the vault does not have it any more. */
private fun inkNoteFile(note: SharedNote, root: File): NoteFile? =
    Vault(root).load().root.allFiles().firstOrNull { it.second.disk?.absolutePath == note.file.absolutePath }?.second

/** Writes [note]'s pages to a PDF in `cacheDir/shared-notes`. The page views are made on the main thread, as [PdfExport.write] asks. */
private suspend fun exportInkPdf(context: Context, note: SharedNote, root: File, onProgress: (Int, Int) -> Unit): File {
    val noteFile = withContext(Dispatchers.IO) { inkNoteFile(note, root) } ?: throw IOException("the note is not in the library")
    val target = withContext(Dispatchers.IO) {
        val dir = File(context.cacheDir, "shared-notes").apply { mkdirs() }
        File(dir, "${safeName(note.title)}.pdf")
    }
    val out = withContext(Dispatchers.IO) { FileOutputStream(target) }
    try {
        PdfExport.write(context, noteFile, out, onProgress = onProgress)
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
 * [shots] stands [sampleNotes] in for an empty folder, and [sendState] (`"picker"`, `"confirm"` or `"search"`) opens
 * the screen in one of the states a picture of it wants: the search pre-filled with [initialQuery], or the export
 * question already asked for the first handwritten note.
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
    val scheme = MaterialTheme.colorScheme
    val scope = rememberCoroutineScope()
    val snackbar = remember { SnackbarHostState() }
    var notes by remember { mutableStateOf<List<SharedNote>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var query by remember { mutableStateOf(initialQuery) }
    var asking by remember { mutableStateOf<SharedNote?>(null) }
    var exporting by remember { mutableStateOf<SharedNote?>(null) }
    var progress by remember { mutableStateOf(0 to 0) }

    var recordings by remember { mutableStateOf<List<AudireListed>>(emptyList()) } // the newest with their audio here, when the app has them open
    LaunchedEffect(root, shots, sendState) {
        recordings = withContext(Dispatchers.IO) {
            runCatching { SyncCore.current?.recordings()?.first.orEmpty() }.getOrDefault(emptyList())
                .filter { it.hasAudio && it.lengthMs > 0 }.sortedByDescending { it.made }.take(20)
        }
        notes = withContext(Dispatchers.IO) { runCatching { loadNotes(root) }.getOrDefault(emptyList()) }
        if (shots && notes.isEmpty()) notes = sampleNotes(root)
        when (sendState) {
            "confirm" -> asking = notes.firstOrNull { it.kind == "Handwritten" } ?: notes.firstOrNull()
        }
        loading = false
    }

    fun shareFile(note: SharedNote, ext: String, mime: String) {
        scope.launch {
            val out = runCatching { withContext(Dispatchers.IO) { stage(note, ext, activity.cacheDir) } }.getOrNull()
            if (out == null) snackbar.showSnackbar("This note could not be copied") else deliver(activity, out, mime)
        }
    }

    fun shareInk(note: SharedNote) {
        exporting = note
        progress = 0 to 0
        scope.launch {
            val out = runCatching { exportInkPdf(activity, note, root) { done, total -> progress = done to total } }.getOrNull()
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

    fun pick(note: SharedNote) {
        when (note.kind) {
            "Markdown" -> shareFile(note, "md", "text/markdown")
            "PDF" -> shareFile(note, "pdf", "application/pdf")
            else -> asking = note
        }
    }

    val found = remember(notes, query) {
        val q = query.trim().lowercase()
        if (q.isEmpty()) notes else notes.filter { it.title.lowercase().contains(q) || it.folder.lowercase().contains(q) || it.kind.lowercase().contains(q) }
    }

    // As the iMessage app's shelf (MessagesViewController.swift): a search capsule, the recordings, then the folders here
    // and the notes in them as small cards; a folder opens in place, and the chevron goes back up.
    var here by remember { mutableStateOf(listOf<String>()) }
    val searching = query.isNotBlank()
    val shown = if (searching) found else found.filter { it.path == here }
    val folders = if (searching) emptyList() else notes
        .filter { it.path.size > here.size && it.path.subList(0, here.size) == here }
        .groupBy { it.path[here.size] }.map { (name, inside) -> name to inside.size }.sortedBy { it.first.lowercase() }
    androidx.activity.compose.BackHandler(enabled = here.isNotEmpty() && !searching) { here = here.dropLast(1) }

    Scaffold(snackbarHost = { SnackbarHost(snackbar) }, containerColor = scheme.background) { inner ->
        Column(Modifier.fillMaxSize().padding(inner)) {
            Row(Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (here.isNotEmpty() && !searching) {
                    Box(
                        Modifier.size(36.dp).clip(StyShapes.Md).background(sty.raise).border(1.dp, sty.borderStrong, StyShapes.Md)
                            .clickable(onClickLabel = "Back") { here = here.dropLast(1) },
                        contentAlignment = Alignment.Center,
                    ) { Box(Modifier.rotate(180f)) { StyIcon(Ic.CHEVRON, sty.ink, 18.dp) } }
                    Spacer(Modifier.width(8.dp))
                    Text(here.last(), Modifier.widthIn(max = 90.dp), style = MaterialTheme.typography.labelMedium, color = sty.inkMuted, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Spacer(Modifier.width(8.dp))
                }
                SearchCapsule(query, { query = it }, Modifier.weight(1f))
            }
            val recs = recordings.filter { if (searching) it.title.contains(query.trim(), true) else here.isEmpty() }
            if (recs.isNotEmpty()) Column(Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp)) {
                Text("Recordings", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
                Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    for (r in recs) Row(
                        Modifier.widthIn(max = 200.dp).clip(RoundedCornerShape(12.dp)).background(sty.surface).border(1.dp, sty.edge, RoundedCornerShape(12.dp))
                            .clickable(onClickLabel = "Send the recording and its note") { shareRecording(r) }.padding(horizontal = 12.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        StyIcon(Ic.MIC, sty.honeyText, 18.dp)
                        Column {
                            Text(r.title, style = MaterialTheme.typography.bodySmall, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(Audire.clock(r.lengthMs), style = MaterialTheme.typography.labelSmall, color = sty.inkMuted)
                        }
                    }
                }
            }
            when {
                loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = sty.honey)
                }
                shown.isEmpty() && folders.isEmpty() -> Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(if (searching) "No note matches “$query”" else "No notes yet", style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.SemiBold, color = sty.ink)
                        if (!searching) Text("Notes you make in Styli show up here.", style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                    }
                }
                else -> LazyVerticalGrid(
                    columns = GridCells.Adaptive(88.dp),
                    contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 32.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    items(folders, key = { "folder/" + it.first }) { (name, count) ->
                        FolderShelfTile(name, count, if (shots) SAMPLE_FOLDER_COLOURS[name] else null) { here = here + name }
                    }
                    items(shown, key = { it.file.absolutePath }) { note -> NoteCard(note) { pick(note) } }
                }
            }
        }
    }

    asking?.let { note ->
        AlertDialog(
            onDismissRequest = { asking = null },
            title = { Text("Export to PDF?") },
            text = { Text("\"${note.title}\" is a handwritten ink note. Export it to a PDF to send the full file?") },
            confirmButton = {
                TextButton(onClick = { asking = null; shareInk(note) }) { Text("Export to PDF & Send", color = sty.honeyText) }
            },
            dismissButton = { TextButton(onClick = { asking = null }) { Text("Cancel") } },
            containerColor = scheme.surface,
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
                        if (progress.second > 0) "Page ${progress.first.coerceAtMost(progress.second)} of ${progress.second}…" else "Writing “${note.title}”…",
                        style = MaterialTheme.typography.bodyMedium,
                        color = scheme.onSurfaceVariant,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            },
            confirmButton = {},
            containerColor = scheme.surface,
        )
    }
}

/** The folders the screenshot picker colours, as the iMessage app's sample shelf does. Sample data only. */
private val SAMPLE_FOLDER_COLOURS = mapOf(
    "Physics" to androidx.compose.ui.graphics.Color(0xFF6E8B4A), "Work" to androidx.compose.ui.graphics.Color(0xFF3F6DA8),
    "Reading" to androidx.compose.ui.graphics.Color(0xFFC0632B), "Ideas" to androidx.compose.ui.graphics.Color(0xFF6E8B4A),
)

/** The search, as a capsule on the paper (the iMessage app's searchField). */
@Composable
private fun SearchCapsule(value: String, onChange: (String) -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Row(
        modifier.height(40.dp).clip(RoundedCornerShape(50)).background(sty.surface).border(1.dp, sty.edge, RoundedCornerShape(50)).padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        androidx.compose.foundation.Canvas(Modifier.size(14.dp)) {
            val w = 1.6.dp.toPx()
            drawCircle(sty.inkMuted, size.width * 0.36f, androidx.compose.ui.geometry.Offset(size.width * 0.42f, size.height * 0.42f), style = androidx.compose.ui.graphics.drawscope.Stroke(w))
            drawLine(sty.inkMuted, androidx.compose.ui.geometry.Offset(size.width * 0.68f, size.height * 0.68f), androidx.compose.ui.geometry.Offset(size.width * 0.95f, size.height * 0.95f), w, androidx.compose.ui.graphics.StrokeCap.Round)
        }
        Spacer(Modifier.width(8.dp))
        Box(Modifier.weight(1f), contentAlignment = Alignment.CenterStart) {
            if (value.isEmpty()) Text("Search notes and recordings", style = MaterialTheme.typography.bodyMedium, color = sty.inkMuted, maxLines = 1)
            androidx.compose.foundation.text.BasicTextField(
                value, onChange, Modifier.fillMaxWidth(), singleLine = true,
                textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                cursorBrush = androidx.compose.ui.graphics.SolidColor(sty.honeyText),
            )
        }
    }
}

/** A folder on the shelf: the Tabularium's bound folder, its name and how many notes are in it. */
@Composable
private fun FolderShelfTile(name: String, count: Int, colour: androidx.compose.ui.graphics.Color?, onClick: () -> Unit) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth().clip(StyShapes.Md).clickable(onClickLabel = "Open $name", onClick = onClick).padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        FolderIcon(colour ?: sty.borderStrong, Modifier.width(64.dp).height(49.dp))
        Text(name, Modifier.padding(top = 6.dp), style = MaterialTheme.typography.bodyMedium, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(if (count == 1) "1 file" else "$count files", style = MaterialTheme.typography.labelSmall, color = sty.inkMuted)
    }
}

/** A note as the shelf's card: its page (the first words of Markdown, the paper's ruling for ink and PDFs), its name and kind. */
@Composable
private fun NoteCard(note: SharedNote, onClick: () -> Unit) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth()
            .clip(StyShapes.Md)
            .background(sty.surface)
            .border(1.dp, sty.edge, StyShapes.Md)
            .clickable(onClickLabel = "Send ${note.title}", onClick = onClick)
            .padding(6.dp)
    ) {
        Box(
            Modifier.fillMaxWidth().aspectRatio(0.82f).clip(RoundedCornerShape(4.dp)).background(androidx.compose.ui.graphics.Color.White)
                .border(1.dp, sty.edge, RoundedCornerShape(4.dp)).padding(6.dp)
        ) {
            if (note.kind == "Markdown") Text(
                note.snippet, fontSize = 6.sp, lineHeight = 8.sp, color = androidx.compose.ui.graphics.Color(0xFF3A342B),
                maxLines = 8, overflow = TextOverflow.Clip,
            ) else Column(verticalArrangement = Arrangement.spacedBy(5.dp), modifier = Modifier.padding(top = 4.dp)) {
                repeat(6) { i -> Box(Modifier.fillMaxWidth(if (i % 3 == 2) 0.6f else 0.9f).height(2.dp).background(sty.edge)) }
            }
        }
        Text(note.title, Modifier.padding(top = 6.dp), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(if (note.kind == "Handwritten") "Ink" else note.kind, style = MaterialTheme.typography.labelSmall, color = sty.inkMuted, maxLines = 1)
    }
}
