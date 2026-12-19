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
import androidx.compose.material3.OutlinedTextField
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
)

/** Every `.md`, `.pdf` and `.ink` in [root], newest first, skipping hidden entries and `Trash`. */
private fun loadNotes(root: File): List<SharedNote> {
    val out = ArrayList<SharedNote>()
    fun noteOf(file: File, path: List<String>, title: String, kind: String, snippet: String) =
        SharedNote(file, title, path.joinToString(" / ").ifEmpty { "Library" }, kind, snippet, file.lastModified())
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
        SharedNote(File(root, "$folder/$title"), title, folder, kind, snippet, now - minutesAgo * 60_000)
    return listOf(
        sample("Physics", "Formulas", "Handwritten", "v = u + at\ns = ut + ½at²\nv² = u² + 2as", 4),
        sample("Work", "Atrium sync notes", "Markdown", "Atrium sync notes\nChanges queue while a phone is away\nThe atrium merges when it returns", 40),
        sample("Reading", "Field architecture", "PDF", "PDF document", 180),
        sample("Physics", "Lecture 1", "Handwritten", "Handwritten note", 400),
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

    Scaffold(snackbarHost = { SnackbarHost(snackbar) }, containerColor = scheme.background) { inner ->
        Column(Modifier.fillMaxSize().padding(inner)) {
            Column(Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 12.dp)) {
                Text("Send a note", style = MaterialTheme.typography.headlineSmall, color = scheme.onBackground)
                Spacer(Modifier.height(4.dp))
                Text("Tap a note to hand its file to another app.", style = MaterialTheme.typography.bodyMedium, color = sty.inkMuted)
                Spacer(Modifier.height(12.dp))
                OutlinedTextField(
                    value = query,
                    onValueChange = { query = it },
                    singleLine = true,
                    label = { Text("Search notes") },
                    modifier = Modifier.fillMaxWidth(),
                )
                Spacer(Modifier.height(8.dp))
                val recs = recordings.filter { query.isBlank() || it.title.contains(query.trim(), true) }
                if (recs.isNotEmpty()) {
                    Text("Recordings", style = MaterialTheme.typography.titleSmall, color = sty.ink)
                    Text("Sends the audio together with its note.", style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                    Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(vertical = 8.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        for (r in recs) Row(
                            Modifier.clip(StyShapes.Md).background(sty.surface).clickable { shareRecording(r) }.padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            StyIcon(Ic.MIC, sty.inkMuted, 18.dp)
                            Column {
                                Text(r.title, style = MaterialTheme.typography.bodyMedium, color = sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.width(150.dp))
                                Text(Audire.clock(r.lengthMs), style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                            }
                        }
                    }
                }
            }
            when {
                loading -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(color = sty.honey)
                }
                found.isEmpty() -> Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
                    Text(
                        if (query.isBlank()) "There are no notes to send yet." else "No note matches “$query”.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = sty.inkMuted,
                    )
                }
                else -> LazyVerticalGrid(
                    columns = GridCells.Fixed(2),
                    contentPadding = PaddingValues(start = 20.dp, end = 20.dp, top = 4.dp, bottom = 24.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.fillMaxSize(),
                ) {
                    items(found, key = { it.file.absolutePath }) { note -> NoteCard(note) { pick(note) } }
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

/** A note as a preview card: its first lines over honey, its title, and the kind it would be sent as. */
@Composable
private fun NoteCard(note: SharedNote, onClick: () -> Unit) {
    val sty = LocalSty.current
    val scheme = MaterialTheme.colorScheme
    Column(
        Modifier.fillMaxWidth()
            .clip(StyShapes.Md)
            .background(scheme.surface)
            .clickable(onClick = onClick)
            .padding(10.dp)
    ) {
        Box(Modifier.fillMaxWidth().height(92.dp).clip(StyShapes.Md).background(sty.honeyTint).padding(10.dp)) {
            Text(
                note.snippet,
                style = MaterialTheme.typography.bodySmall,
                color = sty.ink,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.align(Alignment.TopStart),
            )
        }
        Spacer(Modifier.height(8.dp))
        Text(
            note.title,
            style = MaterialTheme.typography.titleSmall,
            fontWeight = FontWeight.SemiBold,
            color = scheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(2.dp))
        Text(
            "${note.kind} in ${note.folder}",
            style = MaterialTheme.typography.labelSmall,
            color = scheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
