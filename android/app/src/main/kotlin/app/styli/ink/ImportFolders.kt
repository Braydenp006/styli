@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import app.styli.core.mobile.Mobile
import java.util.Locale
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock

/**
 * "Folders from other apps": a whole Obsidian vault, Logseq graph, Markdown export or folder of Notability/Samsung Notes
 * files is brought in as notes in the Imported folder. The Go core reads the folder and writes the notes (see
 * core/internal/importer); this side only asks it what is where, then has the library look at the disk.
 */
object FolderImport {
    /** What the person reads for a folder from [app]; an app we have no name for is shown as it is. */
    fun appLabel(app: String): String = when (app) {
        "obsidian" -> "Obsidian vault"
        "logseq" -> "Logseq graph"
        "joplin" -> "Joplin export"
        "markdown" -> "Markdown folder"
        "notability" -> "Notability notes"
        "samsung" -> "Samsung Notes"
        "goodnotes" -> "GoodNotes notebooks"
        "collanote" -> "CollaNote notes"
        "evernote" -> "Evernote exports"
        "notion" -> "Notion export"
        else -> app
    }

    /** A folder's size in words: small ones are "under 1 MB" rather than a rounded nought. */
    fun sizeText(bytes: Long): String = when {
        bytes < 1_000_000 -> "under 1 MB"
        bytes < 1_000_000_000 -> "${Math.round(bytes / 1e6)} MB"
        else -> String.format(Locale.ROOT, "%.1f GB", bytes / 1e9)
    }

    /** One line about a folder the core found: "Uni: Obsidian vault, 120 notes, 5 MB". */
    fun foundLine(name: String, app: String, notes: Int, bytes: Long): String =
        "$name: ${appLabel(app)}, ${plural(notes, "note")}, ${sizeText(bytes)}"

    /** One short message for a finished import: what came in, what was renamed, and what was left out. */
    fun summary(folder: String, md: Int, notebooks: Int, files: Int, kept: Int, renamed: Int, skipped: List<String>): String = buildString {
        val parts = ArrayList<String>()
        if (md > 0) parts.add(plural(md, "note"))
        if (notebooks > 0) parts.add(plural(notebooks, "notebook"))
        if (files > 0) parts.add(plural(files, "other file"))
        append("Brought in ").append(folder).append(": ").append(if (parts.isEmpty()) "nothing" else parts.joinToString(", ")).append('.')
        if (kept > 0) append(" ${plural(kept, "link")} named notes that weren't in the folder, so they stay as written.")
        if (renamed > 0) append(" ${plural(renamed, "name")} changed so every device can hold them.")
        if (skipped.isNotEmpty()) append(" Left out: ${skipped.joinToString(", ")}.")
    }

    /** "1 note", "3 notes". */
    private fun plural(n: Int, one: String): String = if (n == 1) "1 $one" else "$n ${one}s"

    /** What the person reads when a folder could not be brought in; [message] is the core's error text. */
    fun errorText(message: String?): String {
        val m = message.orEmpty().trim()
        for (code in listOf("refused: ", "not_recognised: ")) {
            if (m.startsWith(code)) return m.removePrefix(code)
        }
        return if (m.isEmpty()) "The folder could not be brought in." else m
    }
}

/** A folder on this tablet that holds notes from another app, as the core describes it. */
private data class FoundFolder(val path: String, val name: String, val app: String, val notes: Int, val bytes: Long, val canImport: Boolean, val why: String)

/** Brings in the folder at [path] (see [FolderImport]), then shows the new notes in the library. */
internal suspend fun importFolder(context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, path: String) {
    val io = kotlinx.coroutines.Dispatchers.IO
    Toast.makeText(context, "Bringing in the folder…", Toast.LENGTH_SHORT).show()
    // What the disk looks like before: the rescan below then takes only the brought-in notes as new, and leaves the rest alone.
    kotlinx.coroutines.withContext(io) { ui.disk.withLock { vault.mark() } }
    var text: String? = null
    var brought = false
    val answer = kotlinx.coroutines.withContext(io) {
        runCatching { ui.disk.withLock { Mobile.importNoteFolder(path, vault.root.path) } }
    }
    answer.onSuccess { json ->
        runCatching {
            val o = org.json.JSONObject(json)
            val skipped = ArrayList<String>()
            o.optJSONArray("skipped")?.let { a -> for (i in 0 until a.length()) skipped.add(a.getString(i)) }
            text = FolderImport.summary(
                o.optString("folder"), o.optInt("md_notes"), o.optInt("notebooks"), o.optInt("files"),
                o.optInt("links_kept"), o.optInt("renamed"), skipped,
            )
            brought = true
        }.onFailure { text = FolderImport.errorText(it.message) }
    }.onFailure { text = FolderImport.errorText(it.message) }
    if (brought) {
        SyncCore.current?.let { s -> Thread { runCatching { s.rescan() } }.start() } // the core looks at the folder too
        var tries = 0
        while (true) { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
            kotlinx.coroutines.delay(2500)
            val r = ui.disk.withLock { vault.rescan(lib, kotlinx.coroutines.withContext(io) { vault.look() }, null) }
            if (r.changed) ui.changed()
            if (!r.pending || ++tries > 3) break
        }
    }
    Toast.makeText(context, text ?: FolderImport.errorText(null), Toast.LENGTH_LONG).show()
}

/** Asks the core what note folders sit under [path], looking [depth] folders down. */
private suspend fun findFolders(path: String, notesDir: String, depth: Long = 3): List<FoundFolder> =
    kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
        val o = org.json.JSONObject(Mobile.findNoteFolders(path, depth, notesDir))
        val out = ArrayList<FoundFolder>()
        o.optJSONArray("found")?.let { a ->
            for (i in 0 until a.length()) {
                val f = a.getJSONObject(i)
                out.add(
                    FoundFolder(
                        f.optString("path"), f.optString("name"), f.optString("app"), f.optInt("notes"), f.optLong("bytes"),
                        f.optBoolean("can_import"), f.optString("why"),
                    ),
                )
            }
        }
        out
    }

/** Settings, Import notes: whole folders of notes from other apps (see [FolderImport]). */
@Composable
fun ImportFolderSection(storage: StorageControls) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    var found by remember { mutableStateOf<List<FoundFolder>?>(null) }
    var looking by remember { mutableStateOf(false) }
    var problem by remember { mutableStateOf("") }
    // What the core finds under a folder.
    val scan: (String) -> Unit = { path ->
        scope.launch {
            looking = true; problem = ""
            runCatching { findFolders(path, storage.notesDir) }
                .onSuccess { found = it }
                .onFailure { found = emptyList(); problem = FolderImport.errorText(it.message) }
            looking = false
        }
    }
    val pick = androidx.activity.compose.rememberLauncherForActivityResult(
        androidx.activity.result.contract.ActivityResultContracts.OpenDocumentTree(),
    ) { uri ->
        // Without "all files" access (Google Play), the picked folder is copied into Styli's own space first, and read there.
        if (uri != null) scope.launch {
            looking = true; problem = ""
            val stage = java.io.File(context.cacheDir, "import-folder").also { it.deleteRecursively(); it.mkdirs() }
            val got = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { FolderCopy.copyIn(context, uri, java.io.File(stage, Storage.treeName(uri).substringAfterLast('/').ifEmpty { "Folder" })) } }
            looking = false
            got.onSuccess { r ->
                if (r.failed.isNotEmpty()) Toast.makeText(context, "${r.failed.size} files in that folder couldn't be read.", Toast.LENGTH_LONG).show()
                scan(stage.path)
            }.onFailure { found = emptyList(); problem = "That folder couldn't be read." }
        }
    }
    Text("Folders from other apps", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Note("Obsidian and Logseq vaults, Markdown exports and folders of Notability, Samsung Notes, GoodNotes or Evernote files, with the folders inside them kept as they are. Your folders are only read: nothing in them is changed.")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2), itemVerticalAlignment = Alignment.CenterVertically) {
        Button({ pick.launch(null) }, Modifier.tourTarget("import.folder")) { Text("Choose a folder") }
        if (looking) Text("Looking…", color = sty.inkMuted)
    }
    if (problem.isNotEmpty()) Note(problem)
    val rows = found
    if (rows != null) {
        if (rows.isEmpty() && problem.isEmpty()) Note("Styli found no notes from other apps there.")
        for (f in rows) {
            Column(Modifier.padding(top = StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(FolderImport.foundLine(f.name, f.app, f.notes, f.bytes), color = sty.ink, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                    if (f.canImport) TextButton({ storage.onImportFolder(f.path) }) { Text("Bring in") }
                }
                if (!f.canImport && f.why.isNotEmpty()) Note(f.why)
            }
        }
    }
    Note("Brought-in notes go in the ${NoteImport.FOLDER} folder. Anything Styli can't show yet is left out, and the summary says what.")
}
