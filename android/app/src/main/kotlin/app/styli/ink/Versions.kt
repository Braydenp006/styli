package app.styli.ink

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.io.File
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** One saved version on the atrium: its id and when its editing window started (RFC 3339). */
data class VersionRow(val id: String, val time: String)

/** A note's saved versions, newest first, and whether new ones are kept. */
data class VersionsInfo(val rows: List<VersionRow>, val keep: Boolean)

/** The decisions behind the versions in the sheet, as plain functions so they can be tested without a device. The words match the web's. */
object VersionsState {
    const val HEADING = "Version history"
    const val KEEP = "Keep older versions"
    const val NONE = "No saved versions yet"
    const val RESTORE = "Restore this version"
    const val SURE = "Restore this version?"
    const val SURE_TEXT = "It becomes the note's converted text on the atrium and comes here with the next sync. The text it replaces is still in the history, and anything not synced yet is merged in, not lost."

    /** What the switch sends: keep older versions, or stop (the saved ones stay). */
    fun word(on: Boolean): String = if (on) "on" else "off"

    /** When a version was saved, in this tablet's time zone: "2 Dec, 14:38" (the RFC 3339 text itself if it cannot be read). */
    fun date(row: VersionRow): String = runCatching {
        java.time.OffsetDateTime.parse(row.time).atZoneSameInstant(java.time.ZoneId.systemDefault()).format(java.time.format.DateTimeFormatter.ofPattern("d MMM, HH:mm", java.util.Locale.ENGLISH))
    }.getOrDefault(row.time)

    /** A row of the list: "2 Dec, 14:38 · 6 days ago", so versions saved close together can be told apart. */
    fun label(row: VersionRow): String = "${date(row)} · ${relativeTimeText(row.time)}"

    fun title(row: VersionRow): String = "The version from ${date(row)}"

    fun restored(row: VersionRow): String = "Restored the version from ${date(row)}. The text it replaced is still in the history."
}

/**
 * The open notebook's versions on the atrium, asked when the note view is shown: never on a loop, nothing kept on this tablet. A restore is made on the
 * atrium and comes back through a sync, so what the tablet has not synced is merged, never overwritten; nothing is queued when the atrium cannot be reached.
 */
class VersionsController(private val scope: CoroutineScope, root: File, folder: () -> File?) {
    private val note = AtriumNote(root, folder)
    var info by mutableStateOf<VersionsInfo?>(null); private set
    var error by mutableStateOf<String?>(null); private set
    var busy by mutableStateOf(false); private set
    var supported by mutableStateOf(true); private set
    var reading by mutableStateOf<VersionRow?>(null); private set // the version shown instead of the list
    var readText by mutableStateOf<String?>(null); private set

    private fun run(work: suspend () -> Unit) {
        if (busy || !supported) return
        busy = true
        scope.launch {
            try { work(); error = null } catch (e: CancellationException) { throw e } catch (e: Exception) {
                if (AiFlagsState.errorHides(e.message) && info == null) supported = false else error = e.message ?: "the versions could not be read"
            } finally { busy = false }
        }
    }

    fun load() { if (SyncCore.current?.status?.paired == true) run { info = note.ask { s, id -> s.history(id) } } }

    fun keep(on: Boolean) = run { info = note.ask { s, id -> s.setHistory(id, VersionsState.word(on)) } }

    fun read(row: VersionRow) {
        reading = row; readText = null
        run { readText = note.ask { s, id -> s.version(id, row.id) } }
    }

    fun back() { reading = null; readText = null; error = null }

    /** Restores the version being read, then syncs so it shows here; [notice] says how it went. */
    fun restore(notice: (String) -> Unit) {
        val row = reading ?: return
        run {
            note.ask { s, id -> s.restore(id, row.id) }
            withContext(Dispatchers.IO) { SyncCore.current?.syncNow() }
            back()
            notice(VersionsState.restored(row))
            info = note.ask { s, id -> s.history(id) }
        }
    }
}

/** The versions part of the sheet's note view: the switch, then the versions, newest first; a version opens in place. */
@Composable
fun VersionsSection(c: VersionsController) {
    val sty = LocalSty.current
    val info = c.info
    Column(Modifier.fillMaxWidth()) {
        AiSwitchRow(VersionsState.KEEP, null, info?.keep == true, info != null && !c.busy) { c.keep(it) }
        when {
            info == null && c.error == null -> Text("Asking the atrium…", Modifier.padding(vertical = 8.dp), color = sty.inkMuted, fontSize = 13.sp)
            info != null && info.rows.isEmpty() -> Text(VersionsState.NONE, Modifier.padding(vertical = 8.dp), color = sty.inkMuted, fontSize = 13.sp)
            info != null -> info.rows.forEach { row ->
                Text(VersionsState.label(row), Modifier.fillMaxWidth().heightIn(min = 44.dp).clickable(role = Role.Button) { c.read(row) }.padding(vertical = 12.dp),
                    color = sty.ink, fontSize = 14.sp)
            }
        }
        c.error?.let { Text("Needs the atrium: $it", Modifier.padding(vertical = 6.dp), color = sty.danger, fontSize = 13.sp) }
    }
}

/** One version, read in place of the note view, with Back and Restore (which asks first). */
@Composable
fun VersionView(c: VersionsController, notice: (String) -> Unit) {
    val sty = LocalSty.current
    val row = c.reading ?: return
    var sure by remember { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            TextButton({ c.back() }) { Text("Back", color = sty.ink, fontSize = 14.sp) }
            Text(VersionsState.title(row), Modifier.weight(1f), color = sty.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            TextButton({ sure = true }, enabled = c.readText != null && !c.busy) { Text(VersionsState.RESTORE, fontSize = 14.sp) }
        }
        c.error?.let { Text("Needs the atrium: $it", Modifier.padding(vertical = 6.dp), color = sty.danger, fontSize = 13.sp) }
        Text(c.readText ?: if (c.error == null) "Asking the atrium…" else "", Modifier.padding(vertical = 8.dp),
            color = if (c.readText == null) sty.inkMuted else sty.ink, style = MaterialTheme.typography.bodyMedium)
        Spacer(Modifier.heightIn(min = 8.dp))
    }
    if (sure) AlertDialog(
        onDismissRequest = { sure = false },
        title = { Text(VersionsState.SURE) },
        text = { Text(VersionsState.SURE_TEXT) },
        confirmButton = { Button({ sure = false; c.restore(notice) }, colors = ButtonDefaults.buttonColors(containerColor = sty.honey, contentColor = sty.onHoney)) { Text("Restore") } },
        dismissButton = { TextButton({ sure = false }) { Text("Cancel") } },
    )
}
