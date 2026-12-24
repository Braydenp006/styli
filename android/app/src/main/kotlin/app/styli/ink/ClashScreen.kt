package app.styli.ink

import android.graphics.Bitmap
import android.widget.Toast
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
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
            for (p in page.pictures) File(File(dir, PICTURES.trimEnd('/')), p.file).takeIf { it.isFile }?.let { nb.pictureFiles.put(it.readBytes()) }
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
    val phone = isPhone()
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
        val got = found
        val c = got?.list?.firstOrNull()
        Column(
            Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().padding(StySize.space5),
            verticalArrangement = Arrangement.spacedBy(StySize.space4),
        ) {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                Box(
                    Modifier.size(StySize.touch).stySoft(StyShapes.Md).clickable(onClick = onClose).semantics { contentDescription = "Back" },
                    contentAlignment = Alignment.Center,
                ) {
                    Box(Modifier.rotate(180f)) { StyIcon(Ic.CHEVRON, sty.ink) }
                }
                Text(
                    note.name, Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont,
                    maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.headlineMedium,
                )
                if (got != null && c != null && total > 1) {
                    Text(
                        "Conflict ${total - got.list.size + 1} of $total",
                        Modifier.clip(StyShapes.Md).background(sty.honeyTint).padding(horizontal = StySize.space3, vertical = StySize.space1),
                        color = sty.ink, style = MaterialTheme.typography.labelMedium,
                    )
                }
            }
            when {
                error != null -> CenteredState(Modifier.weight(1f)) {
                    Text("The conflicts could not be shown: $error", color = sty.ink, textAlign = TextAlign.Center)
                    OutlinedButton({ round++ }) { Text("Try again") }
                }
                got == null -> CenteredState(Modifier.weight(1f)) {
                    Text("Looking…", color = sty.inkMuted, textAlign = TextAlign.Center)
                }
                c == null -> CenteredState(Modifier.weight(1f)) {
                    Text("A picture or a PDF was changed on two devices. Both are kept in the note's folder.", color = sty.ink, textAlign = TextAlign.Center)
                    Button({ act { sync.markSettled(got.id) } }, enabled = !busy) { Text("Mark as settled") }
                }
                drawn != c -> CenteredState(Modifier.weight(1f)) {
                    Text("Drawing…", color = sty.inkMuted, textAlign = TextAlign.Center)
                }
                else -> Column(
                    Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(StySize.space4),
                ) {
                    val number = note.notebook?.readingOrder()?.indexOfFirst { note.pageNames[it] == c.page }?.takeIf { it >= 0 }?.plus(1)
                    Text(c.what(number), color = sty.ink, style = MaterialTheme.typography.bodyLarge)
                    val choices = c.choices()
                    val atriumChoice = choices.firstOrNull { it.first == "atrium" }
                    val deviceChoice = choices.firstOrNull { it.first == "device" }
                    val pairCards = c.hasPage && atriumChoice != null && deviceChoice != null
                    val primaryChoice = when {
                        choices.any { it.first == "both" } -> "both"
                        choices.any { it.first == "merge" } -> "merge"
                        else -> null
                    }
                    // A version that cannot be drawn cannot be read: it is never made the page.
                    fun can(choice: String) = !busy && !(choice in listOf("device", "both") && mine == null) && !(choice == "merge" && merged == null)
                    fun pick(choice: String) {
                        if (choice == "delete") sure = c else choose(c, choice)
                    }
                    // Side by side; on a phone one above the other, so each is big enough to read.
                    val shots: @Composable RowScope.() -> Unit = {
                        if (c.hasPage) Shot(
                            if (c.deleted) "As it is now" else "The atrium's", theirs, Modifier.weight(1f),
                            action = if (pairCards) { {
                                OutlinedButton({ pick("atrium") }, Modifier.fillMaxWidth(), can("atrium")) { Text(atriumChoice!!.second) }
                            } } else null,
                        )
                        Shot(
                            if (c.deleted) "When it was deleted, or before" else "The device's", mine, Modifier.weight(1f),
                            action = if (pairCards) { {
                                OutlinedButton({ pick("device") }, Modifier.fillMaxWidth(), can("device")) { Text(deviceChoice!!.second) }
                            } } else null,
                        )
                    }
                    if (phone) FlowRow(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(StySize.space4), maxItemsInEachRow = 1) { shots() }
                    else Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(StySize.space4)) { shots() }
                    if (merged != null) Shot("Merged together", merged, Modifier.fillMaxWidth(if (phone) 1f else 0.5f))
                    val rowChoices = if (pairCards) choices.filter { it.first != "atrium" && it.first != "device" } else choices
                    if (rowChoices.isNotEmpty()) {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                            for ((choice, label) in rowChoices) {
                                if (choice == primaryChoice) {
                                    Button({ pick(choice) }, enabled = can(choice)) { Text(label) }
                                } else {
                                    OutlinedButton(
                                        { pick(choice) }, Modifier, can(choice),
                                        colors = if (choice == "delete") ButtonDefaults.outlinedButtonColors(contentColor = sty.danger) else ButtonDefaults.outlinedButtonColors(),
                                    ) { Text(label) }
                                }
                            }
                        }
                    }
                    Box(
                        Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface)
                            .border(1.dp, sty.edge, StyShapes.Lg).padding(StySize.space4),
                    ) {
                        Text(
                            "A version you do not keep is put aside in the note's folder on every device, not erased.",
                            color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
                        )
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
            confirmButton = { Button({ sure = null; choose(c, "delete") }, colors = ButtonDefaults.buttonColors(containerColor = sty.danger, contentColor = androidx.compose.ui.graphics.Color.White)) { Text("Delete everywhere") } },
            dismissButton = { TextButton({ sure = null }) { Text("Cancel") } },
        )
    }
}

/** Centred message and optional action with generous spacing for loading, empty and error states. */
@Composable
private fun CenteredState(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    Box(modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
        Column(
            Modifier.verticalScroll(rememberScrollState()).padding(StySize.space6),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(StySize.space5),
        ) { content() }
    }
}

/** One version of the page inside a surface card, with an optional full-width action directly below. */
@Composable
private fun Shot(label: String, bmp: Bitmap?, modifier: Modifier, action: (@Composable () -> Unit)? = null) {
    val sty = LocalSty.current
    Column(modifier, verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Column(
            Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface)
                .border(1.dp, sty.edge, StyShapes.Lg).padding(StySize.space4),
            verticalArrangement = Arrangement.spacedBy(StySize.space3),
        ) {
            Text(label, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleMedium)
            if (bmp == null) Text("This version cannot be shown.", color = sty.danger)
            else Image(
                bmp.asImageBitmap(), label,
                Modifier.fillMaxWidth().aspectRatio(bmp.width.toFloat() / bmp.height).clip(StyShapes.Md),
                contentScale = ContentScale.Fit,
            )
        }
        action?.invoke()
    }
}
