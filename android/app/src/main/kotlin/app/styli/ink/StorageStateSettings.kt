@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// Settings, Storage, once paired: what this tablet keeps of notes from other devices, the room for notes opened while
// not kept here, and the maid on this tablet. See "Storage states in phase 5" in DESIGN.md.

/** The three storage choices, as the kinds of note each keeps on the atrium only. */
enum class StorageChoice(val label: String, val kinds: Set<String>, val help: String) {
    DEFAULT("Default", setOf("markdown", "ink", "pdf"), "Keeps the notes you make here. Other notes stay on the atrium until you open or download them."),
    KEEP_TEXT("Keep text on this device", setOf("ink", "pdf"), "Also keeps every Markdown note, so they can be read and searched offline. Notebooks and PDFs stay on the atrium until you open them."),
    FULL("Full sync", emptySet(), "Keeps every note on this device. Choosing it downloads every note that is not here yet."),
}

fun storageChoiceOf(kinds: Set<String>): StorageChoice? = StorageChoice.entries.firstOrNull { it.kinds == kinds }

fun cacheLimitText(mb: Int): String {
    if (mb == 0) return "No limit"
    val gb = mb / 1024.0
    return if (gb == Math.floor(gb)) "${gb.toLong()} GB" else "${"%.1f".format(java.util.Locale.ROOT, gb)} GB"
}

/** A limit typed in GB as MB: empty or 0 is no limit (0); null if it is not a number from 0 to 100000. */
fun parseCacheGb(text: String): Int? {
    val t = text.trim()
    if (t.isEmpty()) return 0
    val gb = t.toDoubleOrNull() ?: return null
    if (gb < 0 || gb > 100_000 || gb.isNaN()) return null
    return Math.round(gb * 1024).toInt()
}

/**
 * What the pairing form's setup step saves once paired: [current] with [choice] and the room for opened notes ([roomMb],
 * 0 for no limit), or null when nothing differs from what a newly paired device starts on. Full sync keeps every note,
 * so its room is 0 whatever was typed.
 */
fun setupStorage(current: SyncCore.Storage, choice: StorageChoice, roomMb: Int): SyncCore.Storage? {
    val mb = if (choice == StorageChoice.FULL) 0 else roomMb
    if (current.onlineOnly == choice.kinds && current.cacheLimitMb == mb) return null
    return current.copy(onlineOnly = choice.kinds, cacheLimitMb = mb)
}

@Composable
internal fun SyncStorageSettings(sync: SyncCore) {
    if (!sync.status.paired) return
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var st by remember { mutableStateOf<SyncCore.Storage?>(null) }
    var limitText by remember { mutableStateOf("") }
    var limitError by remember { mutableStateOf(false) }
    suspend fun load() {
        st = withContext(Dispatchers.IO) { runCatching { sync.storage() }.getOrNull() }
        limitText = st?.cacheLimitMb?.takeIf { it > 0 }?.let { cacheLimitText(it).removeSuffix(" GB") } ?: ""
    }
    LaunchedEffect(sync) { load() }
    val s = st ?: return
    fun save(next: SyncCore.Storage) {
        st = next
        scope.launch {
            withContext(Dispatchers.IO) { runCatching { sync.setStorage(next) } }.onFailure {
                Toast.makeText(context, "Could not save: ${it.message}", Toast.LENGTH_LONG).show()
            }
            load()
        }
    }

    Text("Notes from other devices", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    val choice = storageChoiceOf(s.onlineOnly)
    Chips("What this device keeps", StorageChoice.entries.map { it.label }, choice?.ordinal ?: -1) { save(s.copy(onlineOnly = StorageChoice.entries[it].kinds)) }
    choice?.let { Note(it.help) }
    if (s.fullSyncPending) {
        Note("Full sync is not finished: some notes are not on this device yet.", special = true)
        OutlinedButton({
            scope.launch {
                withContext(Dispatchers.IO) { runCatching { sync.continueFullSync() } }.onFailure {
                    Toast.makeText(context, "Could not continue: ${it.message}", Toast.LENGTH_LONG).show()
                }
                load()
            }
        }) { Text("Continue Full sync") }
    }

    Text("Room for opened notes", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    Note("Notes you open that are not kept here stay for later. When they take more than this, the ones opened longest ago are removed from this device; the atrium keeps them. Now: ${cacheLimitText(s.cacheLimitMb)}.")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2), itemVerticalAlignment = Alignment.CenterVertically) {
        OutlinedTextField(limitText, { limitText = it; limitError = false }, label = { Text("Limit in GB, empty for no limit") }, singleLine = true, isError = limitError,
            supportingText = if (limitError) ({ Text("Enter a number of GB, or leave it empty.") }) else null)
        OutlinedButton({ parseCacheGb(limitText)?.let { save(s.copy(cacheLimitMb = it)) } ?: run { limitError = true } }) { Text("Save limit") }
    }

    Text("Cleanup on this device", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalAlignment = Alignment.CenterVertically) {
        Switch(!s.maidOff, { save(s.copy(maidOff = !it)) })
        Text("Clean up old trash and versions", color = sty.ink)
    }
    Note("Once a day, deletes trash and old versions on this device as set below. Off keeps everything here until you delete it.")
    val atriumTrash = if (s.atriumTrashDays == 0) "Forever" else "${s.atriumTrashDays} days"
    val trashValues = listOf<Int?>(null, 0, 30, 90)
    Chips("Keep trash for", listOf("As the atrium ($atriumTrash)", "Forever", "30 days", "90 days"), trashValues.indexOf(s.trashDays)) { save(s.copy(trashDays = trashValues[it])) }
    val w = s.atriumHistory.windowMinutes
    val historyValues = listOf(null, SyncCore.History(true, w, 0, 0, 0, ""), SyncCore.History(true, w, 0, 90, 0, ""), SyncCore.History(true, w, 0, 30, 0, ""))
    Chips("Version history", listOf("As the atrium", "Keep all", "90 days", "30 days"), historyValues.indexOf(s.history)) { save(s.copy(history = historyValues[it])) }
}
