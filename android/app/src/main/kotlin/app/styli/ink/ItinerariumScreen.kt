package app.styli.ink

import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

/** The folder a path file sits in, with " / " between its parts and "" at the top. */
internal fun itinPlace(path: String): String =
    path.substringBeforeLast('/', "").split('/').filter { it.isNotEmpty() }.joinToString(" / ")

/** A suggested step as the list shows it: its title, then its note when it has one. */
internal fun suggestedStepText(s: SyncCore.SuggestedStep): String =
    s.title + if (s.note.isBlank()) "" else " — " + s.note.trim()

/**
 * The Itinerarium tab: the paths on this tablet, by title, and a button to start one. A path
 * opens in place, over the list, and comes back here when it is closed.
 */
@Composable
fun ItinerariumScreen(lib: Library, root: File?, ui: LibUi, onOpen: (NoteFile) -> Unit, start: String? = null, onStarted: () -> Unit = {}) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var open by rememberSaveable { mutableStateOf<String?>(null) }
    var paths by remember { mutableStateOf<List<SyncCore.PathListed>?>(null) }
    var why by remember { mutableStateOf<String?>(null) }
    var naming by remember { mutableStateOf(false) }
    var name by remember { mutableStateOf("") }
    var suggested by remember { mutableStateOf<List<SyncCore.SuggestedPath>>(emptyList()) }
    var busy by remember { mutableStateOf(false) }
    val now = System.currentTimeMillis()

    LaunchedEffect(start) { if (start != null) { open = start; onStarted() } }

    if (open != null) {
        BackHandler { open = null }
        ItinPathView(open!!, lib, root, ui, onOpen) { open = null }
        return
    }

    LaunchedEffect(open, ui.version) {
        val core = SyncCore.current
        if (core == null) return@LaunchedEffect
        try {
            paths = withContext(Dispatchers.IO) { core.itineraria() }
            why = null
        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
            why = e.message ?: "The paths could not be read."
        }
    }

    // Asked of the atrium once each time the list shows, not on every change here (it is a network call).
    LaunchedEffect(open) {
        val core = SyncCore.current ?: return@LaunchedEffect
        suggested = withContext(Dispatchers.IO) { core.suggestedPaths() }
    }

    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text("Itinerarium", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
        Button({ name = ""; naming = true }) { Text("New path") }
    }
    Text(
        if (paths == null && why == null && SyncCore.current != null) "Reading your paths…"
        else if (paths.isNullOrEmpty()) "No paths yet. Make one with New path, or from a note in the Nexus."
        else "Paths you choose through your notes, in an order you set.",
        Modifier.padding(top = StySize.space2), color = sty.inkMuted,
    )

    if (SyncCore.current == null) {
        Text("The sync core is still starting.", Modifier.padding(top = StySize.space4), color = sty.inkMuted)
    } else why?.let { Text(it, Modifier.padding(top = StySize.space4), color = sty.inkMuted) }

    LazyColumn(Modifier.fillMaxSize().padding(top = StySize.space4)) {
        items(paths.orEmpty(), key = { it.id }) { p ->
            Column(Modifier.fillMaxWidth().clickable { open = p.id }.padding(vertical = StySize.space3)) {
                Text(p.title.ifBlank { "An untitled path" }, color = sty.honeyText, style = MaterialTheme.typography.titleMedium)
                val place = itinPlace(p.path)
                Text(
                    (if (place.isEmpty()) "" else place + " · ") + agoText(now, p.modified),
                    Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
                )
            }
            HorizontalDivider(color = sty.border)
        }
        if (suggested.isNotEmpty()) {
            item {
                Column(Modifier.fillMaxWidth().padding(top = StySize.space6)) {
                    Text("Suggested", color = sty.ink, style = MaterialTheme.typography.titleLarge)
                    Text(
                        "Paths the AI put together from notes that belong together. Nothing is saved until you accept one.",
                        color = sty.inkMuted,
                    )
                }
            }
            items(suggested, key = { "s-" + it.key }) { p ->
                Column(Modifier.fillMaxWidth().padding(vertical = StySize.space3)) {
                    Text(p.title, color = sty.honeyText, style = MaterialTheme.typography.titleMedium)
                    Text(p.about, Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    p.steps.forEachIndexed { i, step ->
                        Text("${i + 1}. " + suggestedStepText(step), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                    }
                    Row(Modifier.padding(top = StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                        Button({
                            scope.launch {
                                busy = true
                                try {
                                    val id = withContext(Dispatchers.IO) { SyncCore.current!!.acceptSuggested(p.key) }
                                    suggested = suggested.filter { it.key != p.key }
                                    open = id
                                } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                                    Toast.makeText(context, e.message ?: "That could not be done.", Toast.LENGTH_LONG).show()
                                } finally {
                                    busy = false
                                }
                            }
                        }, enabled = !busy) { Text("Accept") }
                        TextButton({
                            scope.launch {
                                busy = true
                                try {
                                    withContext(Dispatchers.IO) { SyncCore.current!!.dismissSuggested(p.key) }
                                    suggested = suggested.filter { it.key != p.key }
                                } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                                    Toast.makeText(context, e.message ?: "That could not be done.", Toast.LENGTH_LONG).show()
                                } finally {
                                    busy = false
                                }
                            }
                        }, enabled = !busy) { Text("Not now") }
                    }
                }
                HorizontalDivider(color = sty.border)
            }
        }
    }

    if (naming) {
        val focus = remember { FocusRequester() }
        LaunchedEffect(Unit) { focus.requestFocus() }
        AlertDialog(
            onDismissRequest = { naming = false },
            title = { Text("New path") },
            text = {
                OutlinedTextField(
                    name, { name = it }, Modifier.fillMaxWidth().focusRequester(focus), singleLine = true,
                    label = { Text("Name") },
                )
            },
            confirmButton = {
                Button({
                    val title = name.trim()
                    scope.launch {
                        try {
                            val id = withContext(Dispatchers.IO) { SyncCore.current!!.newPath(title) }
                            naming = false; open = id
                        } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                            Toast.makeText(context, e.message ?: "This path could not be made.", Toast.LENGTH_LONG).show()
                        }
                    }
                }, enabled = name.isNotBlank()) { Text("Make path") }
            },
            dismissButton = { TextButton({ naming = false }) { Text("Cancel") } },
        )
    }
}
