@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// Settings, Sync: notes whose files were all removed from the notes folder outside the app (a file manager, a
// computer). Nothing is deleted on its own (DESIGN.md, "Deleted outside the app"): the person gets each one back from
// the atrium or deletes it everywhere.

@Composable
internal fun MissingNotes(sync: SyncCore) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var reload by remember { mutableIntStateOf(0) }
    var missing by remember { mutableStateOf(emptyList<SyncCore.Missing>()) }
    var busy by remember { mutableStateOf<String?>(null) } // the note being acted on: one tap, one action
    var deleting by remember { mutableStateOf<SyncCore.Missing?>(null) }
    LaunchedEffect(sync.status.lastSync, reload) {
        missing = withContext(Dispatchers.IO) { runCatching { sync.missing() }.getOrDefault(emptyList()) }
    }
    if (missing.isEmpty()) return
    fun act(m: SyncCore.Missing, done: String, what: (String) -> Unit) {
        busy = m.id
        scope.launch {
            withContext(Dispatchers.IO) { runCatching { what(m.id) } }
                .onSuccess { Toast.makeText(context, done, Toast.LENGTH_SHORT).show() }
                .onFailure { Toast.makeText(context, "Not done: ${it.message}", Toast.LENGTH_LONG).show() }
            busy = null
            reload++
        }
    }

    Text("Missing from this tablet", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    Note("These notes were removed from the notes folder outside the app. Nothing was deleted anywhere: get each one back from the atrium, or delete it everywhere.")
    for (m in missing) {
        val name = m.paths.firstOrNull() ?: m.id
        Text(name, color = sty.ink)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2), itemVerticalAlignment = Alignment.CenterVertically) {
            OutlinedButton({ act(m, "\"$name\" is coming back from the atrium.", sync::getBack) }, enabled = busy == null) { Text("Get it back from the atrium") }
            TextButton({ deleting = m }, enabled = busy == null) { Text("Delete everywhere") }
        }
    }

    deleting?.let { m ->
        val name = m.paths.firstOrNull() ?: m.id
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("Delete everywhere?") },
            text = { Text("\"$name\" goes to the trash on every device. If it was changed on another device since, that version is kept on the atrium.") },
            confirmButton = { Button({ deleting = null; act(m, "\"$name\" was deleted everywhere.", sync::deleteMissing) }) { Text("Delete everywhere") } },
            dismissButton = { TextButton({ deleting = null }) { Text("Cancel") } },
        )
    }
}
