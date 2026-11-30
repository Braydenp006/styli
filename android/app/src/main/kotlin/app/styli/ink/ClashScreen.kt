package app.styli.ink

import android.graphics.Bitmap
import android.widget.Toast
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

private const val PICTURE_PX = 1400

/** A page's log as a picture, drawn as the covers are. Null if it cannot be read. Call on the main thread; reading is done elsewhere. */
private suspend fun picture(context: android.content.Context, dir: File, read: () -> ByteArray): Bitmap? {
    val sources = PdfSources(dir)
    return try {
        val book = withContext(Dispatchers.IO) {
            val page = InkLogReader.read(read()).page
            val nb = Notebook(page)
            for (p in page.pictures) File(dir, p.file).takeIf { it.isFile }?.let { nb.pictureFiles.put(it.readBytes()) }
            if (page.page.pdfPage > 0) sources.get(page.page.pdfSource)?.now(page.page.pdfPage, PICTURE_PX)
            nb
        }
        InkCanvasView(context, book).also { it.pdf = sources }.snapshot(PICTURE_PX)
    } catch (e: CancellationException) { throw e } catch (_: Exception) { null } finally { sources.close() }
}

/**
 * Settles the conflicts of [note], one page at a time, from pictures of both versions. The note is not open: the core makes
 * the change, and only if the two are still what was shown here (see core/mobile/clash.go).
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ClashScreen(note: NoteFile, root: File, lib: Library, ui: LibUi, sync: SyncCore, onClose: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var round by remember { mutableIntStateOf(0) } // goes up to look again
    var found by remember { mutableStateOf<Clashes?>(null) }
    var total by remember { mutableIntStateOf(0) }
    var error by remember { mutableStateOf<String?>(null) }
    var mine by remember { mutableStateOf<Bitmap?>(null) } // the device's
    var theirs by remember { mutableStateOf<Bitmap?>(null) } // the atrium's
    var merged by remember { mutableStateOf<Bitmap?>(null) }
    var drawn by remember { mutableStateOf<Clash?>(null) } // what the pictures are of; nothing can be chosen before they show
    var busy by remember { mutableStateOf(false) }
    var sure by remember { mutableStateOf<Clash?>(null) }

    fun rel(): String? = note.disk?.let { if (it.startsWith(root)) it.relativeTo(root).invariantSeparatorsPath else null }

    LaunchedEffect(round) {
        drawn = null; mine = null; theirs = null; merged = null; error = null
        try {
            val at = rel() ?: throw IOException("the note is not there any more")
            val got = withContext(Dispatchers.IO) { sync.clashes(at) }
            found = got
            total = maxOf(total, got.list.size)
            if (got.list.isEmpty() && !got.flagged) { Toast.makeText(context, "\"${note.name}\" is settled", Toast.LENGTH_SHORT).show(); onClose(); return@LaunchedEffect }
            val c = got.list.firstOrNull() ?: return@LaunchedEffect
            val dir = note.disk ?: throw IOException("the note is not there any more")
            if (c.hasPage) theirs = picture(context, dir) { File(dir, c.page).readBytes() }
            mine = picture(context, dir) { File(dir, c.copy).readBytes() }
            if (c.canMerge) merged = picture(context, dir) { sync.merged(got.id, c) }
            drawn = c
        } catch (e: IOException) { error = e.message ?: "it could not be read" }
    }

    /** Does [what] with the core, with rescans kept out, and looks again. It is not cut short if the screen goes away. */
    fun act(what: () -> Unit) {
        if (busy) return
        busy = true
        scope.launch {
            val why = withContext(NonCancellable) {
                ui.disk.withLock {
                    lib.store?.saveAll() // the core is not given a note that is not wholly on disk
                    withContext(Dispatchers.IO) { try { what(); null } catch (e: IOException) { e.message ?: "the sync core refused" } }
                }
            }
            if (why != null) Toast.makeText(context, "Nothing was changed: $why", Toast.LENGTH_LONG).show()
            sync.changes.trySend(Unit) // the library follows what the core did
            busy = false; round++
        }
    }
    fun choose(c: Clash, choice: String) { val id = found?.id ?: return; act { sync.settle(id, c, choice) } }

    Surface(Modifier.fillMaxSize(), color = sty.bg) {
        Column(Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().verticalScroll(rememberScrollState()).padding(StySize.space5), verticalArrangement = Arrangement.spacedBy(StySize.space4)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Settle \"${note.name}\"", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineMedium)
                TextButton(onClose) { Text("Close") }
            }
            val got = found
            val c = got?.list?.firstOrNull()
            when {
                error != null -> {
                    Text("The conflicts could not be shown: $error", color = sty.ink)
                    OutlinedButton({ round++ }) { Text("Try again") }
                }
                got == null -> Text("Looking…", color = sty.inkMuted)
                c == null -> {
                    Text("A picture or a PDF was changed on two devices. Both are kept in the note's folder.", color = sty.ink)
                    Button({ act { sync.markSettled(got.id) } }, enabled = !busy) { Text("Mark as settled") }
                }
                else -> {
                    if (total > 1) Text("${total - got.list.size + 1} of $total", color = sty.inkMuted)
                    val number = note.notebook?.readingOrder()?.indexOfFirst { note.pageNames[it] == c.page }?.takeIf { it >= 0 }?.plus(1)
                    Text(c.what(number), color = sty.ink, style = MaterialTheme.typography.titleMedium)
                    if (drawn != c) Text("Drawing…", color = sty.inkMuted)
                    else {
                        Row(horizontalArrangement = Arrangement.spacedBy(StySize.space4)) {
                            if (c.hasPage) Shot(if (c.deleted) "As it is now" else "The atrium's", theirs, Modifier.weight(1f))
                            Shot(if (c.deleted) "When it was deleted, or before" else "The device's", mine, Modifier.weight(1f))
                        }
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                            for ((choice, label) in c.choices()) if (choice != "merge") {
                                // A version that cannot be drawn cannot be read: it is never made the page.
                                val can = !busy && !(choice in listOf("device", "both") && mine == null)
                                OutlinedButton(
                                    { if (choice == "delete") sure = c else choose(c, choice) }, Modifier, can,
                                    colors = if (choice == "delete") ButtonDefaults.outlinedButtonColors(contentColor = sty.danger) else ButtonDefaults.outlinedButtonColors(),
                                ) { Text(label) }
                            }
                        }
                        if (merged != null) {
                            Shot("Merged together", merged, Modifier.fillMaxWidth(0.5f))
                            OutlinedButton({ choose(c, "merge") }, enabled = !busy) { Text("Merge together") }
                        }
                        Text("A version you do not keep is put aside in the note's folder on every device, not erased.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    }
                }
            }
        }
    }
    sure?.let { c ->
        AlertDialog(
            onDismissRequest = { sure = null },
            title = { Text("Delete this page everywhere?") },
            text = { Text("It is removed from the note on this device, the atrium and your other devices. Its file is put aside in the note's folder.") },
            confirmButton = { Button({ sure = null; choose(c, "delete") }, colors = ButtonDefaults.buttonColors(containerColor = sty.danger)) { Text("Delete everywhere") } },
            dismissButton = { TextButton({ sure = null }) { Text("Cancel") } },
        )
    }
}

/** One version of the page, under what it is. */
@Composable
private fun Shot(label: String, bmp: Bitmap?, modifier: Modifier) {
    val sty = LocalSty.current
    Column(modifier, verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text(label, color = sty.inkMuted, style = MaterialTheme.typography.titleSmall)
        if (bmp == null) Text("This version cannot be shown.", color = sty.danger)
        else Box(Modifier.fillMaxWidth().aspectRatio(bmp.width.toFloat() / bmp.height).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.border, StyShapes.Lg)) {
            Image(bmp.asImageBitmap(), label, Modifier.fillMaxSize(), contentScale = ContentScale.Fit)
        }
    }
}
