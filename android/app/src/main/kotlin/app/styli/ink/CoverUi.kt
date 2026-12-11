package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog

/** A small picture of a cover page, drawn by an off-screen canvas (a cover is white paper, light, whatever the theme). */
@Composable
internal fun CoverThumb(page: PageModel, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val bmp by produceState<ImageBitmap?>(null, page, page.revision) {
        value = try { InkCanvasView(context, Notebook(page)).snapshot(420, 1.5f).asImageBitmap() } catch (_: Exception) { null }
    }
    Box(modifier.aspectRatio(CoverPage.WIDTH.toFloat() / CoverPage.HEIGHT).background(Color.White).border(1.dp, sty.border)) {
        bmp?.let { Image(it, null, Modifier.fillMaxSize(), contentScale = ContentScale.FillBounds) }
    }
}

/**
 * The cover menu of one note: its own cover (edit it, or go back to the first page), the saved designs (tap one to use it; hold it to
 * rename or delete it), and a button for a new cover. Using a design copies it into the note, so the two are separate afterwards.
 */
@OptIn(ExperimentalLayoutApi::class, ExperimentalFoundationApi::class)
@Composable
internal fun CoverPicker(file: NoteFile, c: CoverControls, onDismiss: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    var renaming by remember { mutableStateOf<CoverTemplate?>(null) }
    var text by remember { mutableStateOf("") }
    fun attempt(what: String, block: () -> Unit) {
        try { block() } catch (e: Exception) { Toast.makeText(context, "Could not $what: ${e.message}", Toast.LENGTH_LONG).show() }
    }
    Dialog(onDismissRequest = onDismiss) {
        Surface(shape = StyShapes.Lg, color = sty.surface, border = BorderStroke(1.dp, sty.border)) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text("Cover of ${file.name}", color = sty.ink, style = MaterialTheme.typography.titleLarge)
                Text(if (file.cover == null) "Now showing: the first page." else "Now showing: its own cover.", color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (file.cover != null) {
                        TextButton({ onDismiss(); c.edit(file) }) { Text("Edit this cover") }
                        TextButton({ attempt("take the cover off") { c.vault.removeCover(file) }; onDismiss() }) { Text("Use the first page") }
                    }
                }
                Text("Your cover designs", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    // The button for a new cover comes first, so it is always in the same place.
                    Column(Modifier.width(96.dp).clip(StyShapes.Md).combinedClickable(onClick = {
                        attempt("make the cover") { c.vault.writeCover(file, CoverPage.blank()) }
                        onDismiss(); if (file.cover != null) c.edit(file)
                    }), horizontalAlignment = Alignment.CenterHorizontally) {
                        Box(Modifier.width(96.dp).aspectRatio(0.75f).clip(StyShapes.Md).border(1.dp, sty.honey, StyShapes.Md), contentAlignment = Alignment.Center) { Text("+", color = sty.honey, style = MaterialTheme.typography.headlineMedium) }
                        Text("New cover", Modifier.padding(top = 4.dp), color = sty.ink, style = MaterialTheme.typography.labelSmall)
                    }
                    for (t in c.shelf.templates) {
                        var menu by remember(t) { mutableStateOf(false) }
                        Box {
                            Column(Modifier.width(96.dp).clip(StyShapes.Md).combinedClickable(
                                onClick = { attempt("use the cover") { c.vault.writeCover(file, CoverPage.copy(t.page)) }; onDismiss() },
                                onLongClick = { menu = true },
                            ), horizontalAlignment = Alignment.CenterHorizontally) {
                                CoverThumb(t.page, Modifier.width(96.dp))
                                Text(t.name, Modifier.padding(top = 4.dp), color = sty.ink, style = MaterialTheme.typography.labelSmall, maxLines = 2)
                            }
                            DropdownMenu(menu, { menu = false }) {
                                DropdownMenuItem({ Text("Rename") }, { menu = false; text = t.name; renaming = t })
                                DropdownMenuItem({ Text("Delete this design") }, { menu = false; c.shelf.remove(t) })
                            }
                        }
                    }
                }
                if (c.shelf.templates.isEmpty()) Text("Make a cover with New cover, then Save as template in the editor, and it shows up here.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                Row(Modifier.fillMaxWidth()) { Spacer(Modifier.weight(1f)); TextButton(onDismiss) { Text("Close") } }
            }
        }
    }
    renaming?.let { t ->
        AlertDialog(
            onDismissRequest = { renaming = null }, title = { Text("Rename cover design") },
            text = { OutlinedTextField(text, { text = it }, singleLine = true) },
            confirmButton = { TextButton({ c.shelf.rename(t, text); renaming = null }, enabled = text.isNotBlank()) { Text("Save") } },
            dismissButton = { TextButton({ renaming = null }) { Text("Cancel") } },
        )
    }
}
