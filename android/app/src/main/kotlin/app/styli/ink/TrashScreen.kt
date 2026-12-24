package app.styli.ink

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.unit.dp
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.launch

/**
 * The Trash tab: files deleted on this device, newest first, as cards like the Tabularium's. Select picks several to
 * restore at once. A file goes back to the folder it came from (made again if it is gone); deleting for good always
 * asks first.
 */
@OptIn(ExperimentalLayoutApi::class, ExperimentalFoundationApi::class)
@Composable
fun TrashScreen(lib: Library, ui: LibUi, onSettings: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    @Suppress("UNUSED_EXPRESSION") ui.version
    var selecting by remember { mutableStateOf(false) }
    val picked = remember { mutableStateListOf<Trashed>() }
    var ask by remember { mutableStateOf<List<Trashed>?>(null) } // what a delete-for-good dialog is about
    val now = System.currentTimeMillis()
    val items = lib.trash.sortedByDescending { it.at }

    // Asked for by holding Trash in the section bar: the same question as Empty trash.
    androidx.compose.runtime.LaunchedEffect(SectionAsk.clearTrash) { if (SectionAsk.clearTrash) { SectionAsk.clearTrash = false; if (items.isNotEmpty()) ask = items } }

    fun stop() { selecting = false; picked.clear() }
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    fun restore(list: List<Trashed>) {
        val deleteScope = if (list.any { it.coreId != null && !it.stillOnAtrium }) DeleteScope.EVERYWHERE else DeleteScope.THIS_DEVICE
        scope.launch {
            ui.working = true
            val (folders, why) = try { restoreItems(lib, list, ui.disk) } finally { ui.working = false }
            val where = folders.map { lib.path(it).joinToString(" / ").ifEmpty { "Tabularium" } }.distinct()
            val done = if (folders.isEmpty()) "" else (if (folders.size == 1) "Restored" else "Restored ${folders.size} files") + " to " + where.joinToString(", ") + "."
            val msg = (if (done.isEmpty()) "" else done + (if (why == null) "" else " ")) + (why?.let { "Could not bring back $it" } ?: "")
            stop(); ui.changed()
            if (why == null && folders.isNotEmpty()) {
                val pairs = list.map { it.file }.zip(folders).map { (file, folder) -> Triple(file, folder, file.name) }
                ui.say(msg) {
                    val intact = pairs.all { (file, folder, name) -> folder.files.any { it === file } && file.name == name }
                    if (!intact) { ui.say("It has changed since, so it was left as it is."); return@say }
                    scope.launch {
                        ui.working = true
                        val err = try { deleteItems(lib, pairs.map { it.first }, deleteScope, ui.disk) } finally { ui.working = false }
                        ui.changed()
                        if (err != null) ui.say("Could not undo restore: $err")
                    }
                }
            } else if (msg.isNotEmpty()) {
                ui.say(msg)
            }
        }
    }
    androidx.activity.compose.BackHandler(selecting) { stop() }

    if (items.isEmpty() && !selecting) {
        // Nothing in the trash: Brayden's empty page, the broken column, with only the help button over it.
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) { HelpButton(3, "Trash") }
        EmptyPage(EmptyCards.Kind.TRASH, Modifier.aboveBar())
        return
    }

    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        if (selecting) {
            Button({ stop() }) { Text("Done") }
            Text("${picked.size}\nselected", Modifier.weight(1f), color = sty.inkMuted, maxLines = 2, style = MaterialTheme.typography.bodySmall)
            Button({ restore(picked.toList()) }, enabled = picked.isNotEmpty()) { Text("Restore") }
            OutlinedButton({ ask = picked.toList() }, enabled = picked.isNotEmpty()) { Text("Delete for good") }
        } else {
            Text("Trash", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, maxLines = 1, style = MaterialTheme.typography.headlineLarge)
            OutlinedButton({ selecting = true }) { Text("Select") }
            OutlinedButton({ ask = items }) { Text("Empty trash") }
            HelpButton(3, "Trash")
        }
    }
    if (!selecting) Text(
        "Trash settings", Modifier.clip(StyShapes.Md).clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onSettings).padding(vertical = StySize.space3),
        color = sty.honeyText, textDecoration = androidx.compose.ui.text.style.TextDecoration.Underline, style = MaterialTheme.typography.labelLarge,
    )
    Text("Deleted files stay here until you bring them back or delete them for good. Hold one for more.", Modifier.padding(top = StySize.space2), color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
    FlowRow(
        Modifier.tourTarget("trash.items").verticalScroll(rememberScrollState()).padding(top = StySize.space2, bottom = 110.dp),
        // The library's gap and card width for this screen, so as many fit to a row as there (four small on a phone; it showed three).
        horizontalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize)), verticalArrangement = Arrangement.spacedBy(gridGap(ui.noteSize)),
    ) {
        for (t in items) {
            var menu by remember(t) { mutableStateOf(false) }
            val from = "From " + (t.from.lastOrNull() ?: "Tabularium")
            Box {
                CardFace(
                    null, t.file, noteWidth(ui.noteSize, isPhone(), androidx.compose.ui.platform.LocalConfiguration.current.let { minOf(it.screenWidthDp, it.screenHeightDp) }), from + "\n" + agoText(now, t.at).replaceFirst("Edited", "Deleted") + (if (t.stillOnAtrium) "\nStill on the atrium" else ""),
                    Modifier.combinedClickable(onClick = { if (selecting && !picked.remove(t)) picked.add(t) }, onLongClick = { if (!selecting) menu = true }),
                    picked = if (selecting) t in picked else null,
                )
                DropdownMenu(menu, { menu = false }) {
                    DropdownMenuItem({ Text("Restore") }, { menu = false; restore(listOf(t)) })
                    DropdownMenuItem({ Text("Select") }, { menu = false; selecting = true; picked.add(t) })
                    DropdownMenuItem({ Text("Delete for good") }, { menu = false; ask = listOf(t) }, danger = true)
                }
            }
        }
    }

    ask?.let { list ->
        AlertDialog(
            onDismissRequest = { ask = null },
            title = { Text(if (list.size == 1) "Delete \"${list[0].file.name}\" for good?" else "Delete ${list.size} files for good?") },
            text = { Text("This removes ${if (list.size == 1) "it" else "them"} from this device and cannot be undone." + if (list.any { it.stillOnAtrium }) " What is marked \"Still on the atrium\" stays there." else if (list.any { it.coreId != null }) " The atrium keeps its own copy in its trash until it is emptied there." else "") },
            confirmButton = {
                Button({
                    ask = null; stop()
                    scope.launch {
                        ui.working = true
                        val why = try { purgeItems(lib, list, ui.disk) } finally { ui.working = false }
                        if (why != null) ui.say("Could not delete for good: $why")
                        ui.changed()
                    }
                }, colors = ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = androidx.compose.ui.graphics.Color.White)) { Text("Delete for good") }
            },
            dismissButton = { TextButton({ ask = null }) { Text("Cancel") } },
        )
    }
}
