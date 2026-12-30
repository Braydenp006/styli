package app.styli.ink

import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.drop

import android.os.Bundle
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.rotate
import androidx.compose.foundation.layout.offset
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.layout.layout
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.AnimatedContent
import androidx.compose.ui.layout.positionInParent
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.ui.unit.sp
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Surface
import androidx.compose.runtime.remember
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.runtime.mutableStateOf
import androidx.activity.ComponentActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import android.widget.Toast
import androidx.compose.ui.platform.LocalContext
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.size
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.material3.Surface
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.foundation.layout.navigationBarsPadding
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.withLock
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import java.io.File
import androidx.compose.animation.togetherWith
import app.styli.ink.proto.PageSet
import app.styli.ink.proto.Template

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        Shots.read(this)
        ArtCards.watchCrashes(this) // a crash in the last run offers the crash page on this one
        handleDeepLink(intent)
        if (AppBackupPrefs.isEnabled(this)) StyliBackupAgent.changed(this) // settings changed since are sent at Android's next backup
        setContent { StyliTheme { Root() } }
        hideSystemNav()
    }

    // The bar along the bottom (the gesture handle, the three buttons, or a Samsung tablet's taskbar) stays hidden while
    // Styli is open; a swipe up from the edge shows it for a moment. Asked again on focus: a dialog or the keyboard can bring it back.
    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) hideSystemNav()
    }

    override fun onNewIntent(intent: android.content.Intent) {
        super.onNewIntent(intent)
        handleDeepLink(intent)
    }

    private fun handleDeepLink(intent: android.content.Intent?) {
        val data = intent?.data ?: return
        if (data.scheme?.equals("styli", ignoreCase = true) == true) {
            pendingDeepLink = data.host?.lowercase()
        }
    }

    companion object {
        var pendingDeepLink by mutableStateOf<String?>(null)
    }

    // The pen's side button is read here, before any view sees the event, so it works while the pen hovers too.
    // The pen button's own events (and key codes) are kept from the system, so Android does not pop up its own pen menu over the page.
    override fun dispatchTouchEvent(ev: android.view.MotionEvent): Boolean { PenButton.track(ev); return super.dispatchTouchEvent(ev) }
    override fun dispatchGenericMotionEvent(ev: android.view.MotionEvent): Boolean = if (PenButton.track(ev)) true else super.dispatchGenericMotionEvent(ev)
    override fun dispatchKeyEvent(ev: android.view.KeyEvent): Boolean = if (PenButton.isStylusKey(ev.keyCode)) true else super.dispatchKeyEvent(ev)
}

/** The Library first; opening a file shows its pages on the canvas, and Back returns to the Library. */
@Composable
private fun Root() {
    val context = androidx.compose.ui.platform.LocalContext.current
    val owner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    // Where the notes live: Styli's own folder (Storage), with a copy kept in a folder the person picks. A first start goes
    // straight in and asks about the copy after the tour; when an older Styli kept the notes in Documents/Tabularium, they are
    // brought over from the folder picked here first.
    var rootDir by remember {
        mutableStateOf(Storage.saved(context) ?: if (Shots.on || Storage.before(context) == null) Storage.default(context).also { Storage.save(context, it); Storage.setAskCopy(context, !Shots.on) } else null)
    }
    var reload by remember { mutableStateOf(0) } // notes brought in from a folder in Settings: the Tabularium reads its folder again
    var bringing by remember { mutableStateOf(false) }
    val io = androidx.compose.runtime.rememberCoroutineScope()
    /** Copies the notes in [tree] into Styli's folder (adding only what it lacks), keeps [tree] as the folder for the copy, then [done]. */
    fun bringIn(tree: android.net.Uri, done: () -> Unit) {
        bringing = true
        io.launch {
            val dest = Storage.default(context)
            val got = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { FolderCopy.copyIn(context, tree, dest) } }
            bringing = false
            got.onSuccess { r ->
                Storage.saveCopyTree(context, tree)
                val said = when {
                    r.failed.isNotEmpty() -> "Brought over ${r.copied} files; ${r.failed.size} couldn't be read, like ${r.failed.first()}. They are still in the folder you picked."
                    r.copied == 0 && r.skipped == 0 -> "That folder had no notes. Styli will keep a copy of your notes there."
                    else -> "Brought over ${r.copied} files. Styli keeps a copy of your notes in ${Storage.treeName(tree)}."
                }
                Toast.makeText(context, said, Toast.LENGTH_LONG).show()
                done()
            }.onFailure { Toast.makeText(context, "That folder couldn't be read: ${it.message}", Toast.LENGTH_LONG).show() }
        }
    }
    val pickStart = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) bringIn(uri) { Storage.default(context).also { Storage.save(context, it); rootDir = it } }
    }
    val root = rootDir ?: run {
        StartScreen(bringing = bringing,
            onDefault = { Storage.default(context).also { Storage.save(context, it); rootDir = it } }, onChoose = { pickStart.launch(null) })
        return
    }
    val vault = remember(root, reload) { Vault(root) }
    val library = remember(vault) {
        val fresh = !root.exists()
        vault.load(pages = false).also { // the ink of each note is read in the background, below
            // CI's screenshots show made-up folders and notes (SampleLibrary); a real first start is empty, and the tour begins.
            if (Shots.on && fresh && it.root.folders.isEmpty() && it.root.files.isEmpty() && it.trash.isEmpty() && vault.problems.isEmpty()) { it.addSamples(); vault.save(it) }
        }
    }
    val ui = remember { LibUi() }
    val settings = remember(vault) {
        AppSettings().also { s ->
            vault.readSettings()?.let(s::restore)
            if (Shots.on && Shots.settingsSection == "localAI") s.section = SettingsSection.LOCAL_AI
            AppSettings.current = s
        }
    }
    // Sync with the atrium, through the Go core: opened in the background, running while the app is in front.
    var editingMarkdown by remember { mutableStateOf<NoteFile?>(null) } // the Markdown note handed to MarkdownActivity
    val sync = remember(vault) { SyncCore(context, root, vault.lock).also { s -> vault.onLetGo = s::notebookClosed } }
    // The core is opened in the background: until it is, the Nexus shows its skeleton rather than saying it is needed.
    var coreOpen by remember(sync) { mutableStateOf(false) }
    LaunchedEffect(sync, library) {
        SyncCore.current = sync
        vault.coreTrash = sync // synced Markdown files are deleted through the core (refused while it is still opening)
        val opened = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { sync.open().also { if (it) sync.start() } }
        coreOpen = opened
        if (opened) runCatching { AudireService.leftovers(context) } // recordings an earlier run did not finish saving
        if (opened) ui.disk.withLock { // its trash shows beside the app's own
            val entries = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { sync.list() }.getOrNull() }
            if (entries != null && vault.applyCoreTrash(library, entries)) ui.changed()
        }
    }
    val shelf = remember(vault) { vault.loadClips() }
    androidx.compose.runtime.DisposableEffect(owner, sync) {
        val obs = androidx.lifecycle.LifecycleEventObserver { _, e ->
            when (e) {
                androidx.lifecycle.Lifecycle.Event.ON_START -> {
                    // Back from the Markdown editor: a new note (or a quick note) takes the name of its title line.
                    editingMarkdown?.let { f ->
                        editingMarkdown = null
                        val name = MarkdownActivity.renameTo; MarkdownActivity.renameTo = null
                        if (name == null) ui.attempt(context, "name it after its title") { if (library.nameFromTitle(f)) ui.changed() }
                        else { // renamed from its editor: it opens again under its new name
                            library.root.allFolders().firstOrNull { x -> x.files.any { it === f } }?.let { folder -> ui.attempt(context, "rename it") { library.renameFile(folder, f, name) } }
                            f.disk?.let { editingMarkdown = f; context.startActivity(MarkdownActivity.intent(context, it)) }
                        }
                    }
                    Thread { sync.enter() }.start()
                }
                androidx.lifecycle.Lifecycle.Event.ON_STOP -> { sync.leave(); copyNow(context, vault, library, settings, shelf, root, quiet = true) } // the copy in the picked folder catches up
                else -> {}
            }
        }
        owner.lifecycle.addObserver(obs); onDispose { owner.lifecycle.removeObserver(obs); vault.lock.shut(); Thread { sync.close() }.start() }
    }
    var open by remember(vault) { mutableStateOf<NoteFile?>(null) }
    var editingCover by remember(vault) { mutableStateOf<NoteFile?>(null) } // the note whose cover is being drawn
    var settling by remember(vault) { mutableStateOf<NoteFile?>(null) } // the note whose conflicts are being settled
    val covers = remember(vault) { CoverControls(vault.loadCovers(), vault) { if (vault.lock.use(it)) editingCover = it else syncing(context, it) } }
    // Save about a second after anything changes, and always when the app is left. While a note is open only that note is saved; the rest waits for leaving it.
    androidx.compose.runtime.LaunchedEffect(library) {
        var told = emptyList<String>()
        var lastSettings = settings.snapshot()
        var lastShelf = shelf.version
        var lastCovers = covers.shelf.version
        while (true) {
            kotlinx.coroutines.delay(1000)
            if (vault.lock.waiting) sync.changes.trySend(Unit) // for what could not be followed yet (a note moved to a folder just made)
            settings.snapshot().let { if (it != lastSettings) { vault.writeSettings(it); lastSettings = it } }
            if (shelf.version != lastShelf) { vault.saveClips(shelf); lastShelf = shelf.version }
            if (covers.shelf.version != lastCovers) { vault.saveCovers(covers.shelf); lastCovers = covers.shelf.version }
            vault.autosave(library, open)?.let { now ->
                if (now.isNotEmpty() && now != told) android.widget.Toast.makeText(context, "Not saved: " + now.first(), android.widget.Toast.LENGTH_LONG).show()
                told = now
                if (now.isEmpty()) sync.rescan() // something was written: have the core look at the folder
            }
        }
    }
    var stopped by remember(vault) { mutableStateOf(false) }
    androidx.compose.runtime.DisposableEffect(owner, library) {
        val obs = androidx.lifecycle.LifecycleEventObserver { _, e -> if (e == androidx.lifecycle.Lifecycle.Event.ON_STOP) { vault.save(library); vault.writeSettings(settings.snapshot()); vault.saveClips(shelf); vault.saveCovers(covers.shelf); stopped = true; vault.baseline = null; Thread { vault.mark() }.apply { isDaemon = true }.start() } }
        owner.lifecycle.addObserver(obs); onDispose { owner.lifecycle.removeObserver(obs) }
    }
    // "Import files" (the plus button): the folder the person was in; each picked file goes to the reader its type needs.
    var importInto by remember { mutableStateOf<Folder?>(null) }
    // The atrium's PDF presets, waiting for the person to choose one before the PDFs are added (see the dialog below).
    var pdfChoice by remember { mutableStateOf<Triple<Folder, List<android.net.Uri>, List<SyncCore.PdfPreset>>?>(null) }
    // "This PDF has handwriting": the number of strokes found, and where the answer goes (true editable, false as it is, null cancel).
    var inkAsk by remember { mutableStateOf<Pair<Int, kotlinx.coroutines.CompletableDeferred<Boolean?>>?>(null) }
    val askInk: suspend (Int) -> Boolean? = { n -> kotlinx.coroutines.CompletableDeferred<Boolean?>().also { inkAsk = n to it }.await().also { inkAsk = null } }
    // "Export as PDF": the person picks where it goes, then the pages are made one at a time with a progress box they can cancel (see PdfExport).
    var exportFile by remember { mutableStateOf<NoteFile?>(null) }
    var exportPages by remember { mutableStateOf<List<PageModel>?>(null) } // only these pages of exportFile, when the person chose some
    var chooseOnOpen by remember { mutableStateOf<NoteFile?>(null) } // "Export chosen pages as PDF" in the Tabularium: the note opens with its pages to choose from
    var openPage by remember { mutableStateOf<Pair<NoteFile, Int>?>(null) } // 1-based page from a search hit, to jump to on open
    var exportProgress by remember { mutableStateOf<ExportStatus?>(null) }
    var exportItems by remember { mutableStateOf<List<Any>?>(null) } // notes and folders chosen in select mode, waiting for a place to put their PDFs
    var exportJob by remember { mutableStateOf<kotlinx.coroutines.Job?>(null) }
    val pdfScope = androidx.compose.runtime.rememberCoroutineScope()
    val createPdf = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/pdf")) { uri ->
        val f = exportFile; exportFile = null
        val only = exportPages; exportPages = null
        if (uri != null && f != null && exportJob == null) exportJob = pdfScope.launch {
            try { exportNote(context, f, uri, only) { exportProgress = it } } finally { exportProgress = null; exportJob = null }
        }
    }
    val pickExportDir = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocumentTree()) { tree ->
        val items = exportItems; exportItems = null
        if (tree != null && items != null && exportJob == null) exportJob = pdfScope.launch {
            try { exportMany(context, items, tree) { exportProgress = it } } finally { exportProgress = null; exportJob = null }
        }
    }
    // [only]: just these pages (chosen in the note's overview); null for every page.
    fun requestExport(f: NoteFile, only: List<PageModel>? = null) {
        if (exportJob != null) Toast.makeText(context, "Another export is still running", Toast.LENGTH_SHORT).show()
        else if (f.notebook == null) Toast.makeText(context, "That note is still being opened. Try again in a moment", Toast.LENGTH_SHORT).show()
        else if (only != null && only.isEmpty()) Toast.makeText(context, "Choose at least one page to export", Toast.LENGTH_SHORT).show()
        else { exportFile = f; exportPages = only; createPdf.launch("${f.name}.pdf") }
    }
    exportProgress?.let { st ->
        AlertDialog(
            onDismissRequest = {}, title = { Text("Exporting as PDF") },
            text = { Column { if (st.title.isNotEmpty()) Text(st.title); Text("Page ${minOf(st.done + 1, st.total)} of ${st.total}"); androidx.compose.material3.LinearProgressIndicator(progress = { st.done.toFloat() / st.total }, modifier = Modifier.padding(top = StySize.space3)) } },
            confirmButton = {}, dismissButton = { TextButton({ exportJob?.cancel() }) { Text("Cancel") } },
        )
    }
    val pickFiles = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        val folder = importInto
        if (uris.isNotEmpty() && folder != null && library.contains(folder)) pdfScope.launch {
            val io = kotlinx.coroutines.Dispatchers.IO
            val byKind = kotlinx.coroutines.withContext(io) { uris.groupBy { importKind(displayName(context, it)) } }
            byKind[ImportKind.MARKDOWN]?.forEach { importMarkdown(context, vault, library, ui, folder, it) }
            // Notes from other apps go where the person is; from the top of the Tabularium, into Imported as from Settings.
            byKind[ImportKind.NOTES]?.let { importNotes(context, vault, library, ui, it, folder.takeIf { f -> f !== library.root }) }
            val pdfs = byKind[ImportKind.PDF] ?: return@launch
            val ps = kotlinx.coroutines.withContext(io) { SyncCore.current?.pdfPresets().orEmpty() }
            if (ps.isEmpty()) pdfs.forEach { importPdf(context, vault, library, ui, folder, it, ask = askInk) } else pdfChoice = Triple(folder, pdfs, ps)
        }
    }
    // The atrium has PDF presets: the person chooses one (which kind, and where the notebook goes) before the PDF is added.
    pdfChoice?.let { (dest, uris, presets) ->
        val sty = LocalSty.current
        var chosen by remember(pdfChoice) { mutableStateOf(0) }
        AlertDialog(
            onDismissRequest = { pdfChoice = null },
            title = { Text("Add the PDF as") },
            text = {
                Column {
                    presets.forEachIndexed { i, p ->
                        Row(Modifier.fillMaxWidth().clickable { chosen = i }.padding(vertical = StySize.space2), verticalAlignment = Alignment.CenterVertically) {
                            RadioButton(selected = chosen == i, onClick = { chosen = i })
                            Column(Modifier.padding(start = StySize.space2)) {
                                Text(p.name)
                                val about = buildString {
                                    append(when (p.kind) { "slides" -> "Slides"; "textbook" -> "Textbook"; else -> "Don't convert" })
                                    if (p.folder.isNotBlank()) append(" · in ").append(p.folder)
                                    if (p.manual) append(" · only when you ask")
                                }
                                Text(about, style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                Button({
                    val p = presets[chosen]
                    val target = try { if (p.folder.isBlank()) dest else library.folderAtPath(p.folder) } catch (e: Exception) {
                        android.widget.Toast.makeText(context, "The folder ${p.folder} could not be made: ${e.message}", android.widget.Toast.LENGTH_LONG).show(); dest
                    }
                    ui.changed(); pdfChoice = null
                    pdfScope.launch { uris.forEach { importPdf(context, vault, library, ui, target, it, p.id, ask = askInk) } }
                }) { Text("Add PDF") }
            },
            dismissButton = { TextButton({ pdfChoice = null }) { Text("Cancel") } },
        )
    }
    inkAsk?.let { (n, answer) ->
        AlertDialog(
            onDismissRequest = { answer.complete(null) },
            title = { Text("This PDF has handwriting") },
            text = { Text("Make it editable, so you can move, change and erase it? The PDF itself is kept as it is. (${if (n == 1) "1 stroke" else "$n strokes"} found.)") },
            confirmButton = { Button({ answer.complete(true) }) { Text("Make it editable") } },
            dismissButton = { TextButton({ answer.complete(false) }) { Text("Keep it as it is") } },
        )
    }
    // "Import notes": files from Notability or Samsung Notes become notebooks in the Imported folder (see importNotes).
    val pickNotes = rememberLauncherForActivityResult(ActivityResultContracts.OpenMultipleDocuments()) { uris ->
        if (uris.isNotEmpty()) pdfScope.launch { importNotes(context, vault, library, ui, uris) }
    }
    fun chooseNotes() = pickNotes.launch(arrayOf("*/*")) // .note and .sdocx have no MIME type of their own; the core says what it can't read
    // The first start (or the first since importing came in): offer it once, once the notes folder is chosen.
    var offerImport by remember { mutableStateOf(!Storage.importOffered(context) && !Shots.on) }
    // A first start has the tour, whose list offers it.
    LaunchedEffect(TourState.active) { if (TourState.active && !TourState.trial) { Storage.markImportOffered(context); offerImport = false } }
    val empty = library.root.files.isEmpty() && library.root.folders.isEmpty()
    if (offerImport && !TourState.active && (TourState.isDone(context) || !empty)) {
        AlertDialog(
            onDismissRequest = { Storage.markImportOffered(context); offerImport = false },
            title = { Text("Bring notes over from another app?") },
            text = { Text("Styli can import notes from Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes), Evernote (.enex), Notion (its zipped export) and PDFs, or a .zip of them. They go in the ${NoteImport.FOLDER} folder. You can do this later in Settings, under Import notes.") },
            confirmButton = { Button({ Storage.markImportOffered(context); offerImport = false; chooseNotes() }) { Text("Choose files") } },
            dismissButton = { TextButton({ Storage.markImportOffered(context); offerImport = false }) { Text("Not now") } },
        )
    }
    // Coming back to the app: look at the folder again, in case another app or a computer changed it (see Vault.rescan).
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    // A sync pulled, moved or removed notes while the app is open: follow the Markdown files and folders (not the ink, which the app is writing).
    LaunchedEffect(sync, library) {
        for (signal in sync.changes) {
            var tries = 0
            while (true) { // a file the sync just wrote is too fresh to read at once: look again once it has settled
                val r = ui.disk.withLock { vault.rescan(library, kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { vault.look() }, open, foreground = true) }
                if (r.changed) ui.changed()
                if (!r.pending || ++tries > 3) break
                kotlinx.coroutines.delay(2500)
            }
            ui.disk.withLock {
                if (vault.afterCore(library)) ui.changed() // the ink the core changed
                val entries = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { sync.list() }.getOrNull() } // a delete may have come from the atrium
                if (entries != null && vault.applyCoreTrash(library, entries)) ui.changed()
            }
        }
    }
    androidx.compose.runtime.DisposableEffect(owner, library) {
        val obs = androidx.lifecycle.LifecycleEventObserver { _, e ->
            if (e == androidx.lifecycle.Lifecycle.Event.ON_RESUME && stopped) scope.launch {
                var tries = 0
                while (true) {
                    val r = ui.disk.withLock { if (vault.afterCore(library)) ui.changed(); vault.rescan(library, kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { vault.look() }, open) }
                    if (r.changed) ui.changed()
                    r.copies.forEach { (was, copy) -> Toast.makeText(context, "\"$was\" was changed outside the app. Your newest ink is kept in \"$copy\".", Toast.LENGTH_LONG).show() }
                    r.conflicts.forEach { Toast.makeText(context, "\"${it.name}\" was changed outside the app. Its newest ink is not saved, so it is left as the disk has it.", Toast.LENGTH_LONG).show() }
                    if (!r.pending || ++tries > 3) break
                    kotlinx.coroutines.delay(2500) // a file was being written: look again once it has settled
                }
            }
        }
        owner.lifecycle.addObserver(obs); onDispose { owner.lifecycle.removeObserver(obs) }
    }
    // Each note's pages are read on a background thread once the library shows, most recently opened first; a note being
    // opened goes to the front. Reading makes only new objects; they are handed over here, on the UI thread.
    var wanted by remember(vault) { mutableStateOf<NoteFile?>(null) }
    androidx.compose.runtime.LaunchedEffect(library) {
        fun waiting(f: NoteFile) = f.hasPages && !f.missing && f.notebook == null && f.loadError == null && f.disk != null
        androidx.compose.runtime.snapshotFlow { ui.version to wanted }.conflate().collect { // a change to the library (a restore, say) may bring back a note to read
            var rest = emptyList<NoteFile>().iterator() // sorted once for all the notes to read, not again for each
            fun following(): NoteFile? { while (rest.hasNext()) rest.next().let { if (waiting(it)) return it }; return null }
            while (true) {
                val next = wanted?.takeIf(::waiting) ?: following()
                    ?: run { rest = (library.recent(Int.MAX_VALUE).map { it.second } + library.trash.map { it.file }).iterator(); following() }
                    ?: break
                val dir = next.disk!!; val stamp = next.stamp
                val got = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { vault.readPages(dir) } }
                got.onSuccess { vault.attachPages(next, dir, it, stamp) }.onFailure { vault.pagesFailed(next, dir, it.message) } // moved meanwhile: read again
            }
        }
    }
    // Settings, Storage: the folder for the copy of the notes, and notes brought in from a folder.
    val pickCopy = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) { Storage.saveCopyTree(context, uri); copyNow(context, vault, library, settings, shelf, root) }
    }
    val pickBringIn = androidx.activity.compose.rememberLauncherForActivityResult(androidx.activity.result.contract.ActivityResultContracts.OpenDocumentTree()) { uri ->
        if (uri != null) { vault.save(library); vault.writeSettings(settings.snapshot()); vault.saveClips(shelf); bringIn(uri) { reload++ } }
    }
    // The first start's question, once the tour is over and nothing else is open.
    var askCopy by remember { mutableStateOf(Storage.askCopy(context)) }
    if (askCopy && !TourState.active && TourState.isDone(context) && !GettingStarted.showing && open == null && editingMarkdown == null) {
        fun answered() { Storage.setAskCopy(context, false); askCopy = false }
        AlertDialog(
            onDismissRequest = ::answered,
            title = { Text("Where should a copy of your notes go?") },
            text = { Text("Styli keeps your notes in its own folder on this device. Choose a folder, like Documents, and Styli keeps a copy of your notes there as ordinary files, so other apps can open them and they stay if Styli is removed. Notes already in it are brought in.") },
            confirmButton = { Button({ answered(); pickBringIn.launch(null) }) { Text("Choose a folder") } },
            dismissButton = { TextButton(::answered) { Text("Not now") } },
        )
    }
    // The Tabularium stays built under an open note, only hidden (neither drawn nor touched), so going back shows it at once instead
    // of building every card again in the middle of the closing animation. Its grid is lazy, so this holds only the cards on screen.
    val noteShift = androidx.compose.animation.core.updateTransition(open, "open or close a note")
    val libraryShown = noteShift.currentState == null || noteShift.targetState == null
    androidx.compose.runtime.LaunchedEffect(open == null) { if (open == null) ui.changed() } // what was done in the note shows on its card
    androidx.compose.runtime.LaunchedEffect(open == null, root) { kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { WidgetSync.refreshDaily(context, root) } }
    val ease = androidx.compose.animation.core.FastOutSlowInEasing
    val libraryScale by noteShift.animateFloat({ androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow) }, "Tabularium") { if (it == null) 1f else 1.05f }
    Box(Modifier.fillMaxSize()) {
        Box(Modifier.shownOnlyIf(libraryShown).graphicsLayer { scaleX = libraryScale; scaleY = libraryScale }) {
        LibraryScreen(
            library, ui, settings,
            StorageControls("Styli's own folder", true, { pickCopy.launch(null) }, { pickBringIn.launch(null) }, ::chooseNotes, root.path,
                { p -> pdfScope.launch { importFolder(context, vault, library, ui, p) } }, { copyNow(context, vault, library, settings, shelf, root) }),
            { folder -> importInto = folder; pickFiles.launch(arrayOf("*/*")) }, // the type of each file picks its reader (see importKind)
            { f -> requestExport(f) },
            { f -> if (vault.lock.use(f)) { wanted = f; chooseOnOpen = f; open = f } else syncing(context, f) },
            { items -> exportItems = items; pickExportDir.launch(null) },
            covers,
            sync,
            { settling = it },
            root = root,
            copyInk = { t, f, n -> vault.copyInk(library, t, f, n) },
            coreOpen = coreOpen,
        ) { f, page -> if (f.kind == FileKind.MARKDOWN) f.disk?.let { editingMarkdown = f; context.startActivity(MarkdownActivity.intent(context, it)) } else if (vault.lock.use(f)) { wanted = f; openPage = if (page > 0) f to page else null; open = f } else syncing(context, f) }
        }
        var renamed by remember { mutableStateOf(0) } // counts renames of the open note
        var renaming by remember { mutableStateOf<NoteFile?>(null) } // a tap on the open note's name
        var noteFolders by remember { mutableStateOf(false) } // the folder panel over an open note (a phone)
        var arrowAt by remember { mutableStateOf(androidx.compose.ui.geometry.Offset.Zero) } // where the note's folders arrow stands
        // Opening a note grows it in from slightly smaller over the Tabularium; closing it shrinks it away.
        noteShift.AnimatedContent(
            transitionSpec = {
                (androidx.compose.animation.fadeIn(androidx.compose.animation.core.tween(280, 60, ease)) + androidx.compose.animation.scaleIn(androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow), initialScale = 0.92f)) togetherWith
                    (androidx.compose.animation.fadeOut(androidx.compose.animation.core.tween(220, 0, ease)) + androidx.compose.animation.scaleOut(androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow), targetScale = 0.92f))
            },
        ) { file -> if (file != null) {
            androidx.activity.compose.BackHandler { open = null }
            // The core may have it once it is off the screen (the closing animation included) and saved.
            androidx.compose.runtime.DisposableEffect(file) { onDispose { if (open !== file && editingCover !== file) vault.lock.leave(file) } }
            val why = file.loadError
            when {
                file.missing -> MissingNote(file, library, vault, ui, { open = null })
                // A new canvas view for each file, so it starts on that file's own pages.
                // After a rename too: its PDFs are read from the folder it now has.
                file.notebook != null -> androidx.compose.runtime.key(file, renamed) { InkScreen(file, settings, shelf, vault, { only -> requestExport(file, only) },
                    onRename = { renaming = file },
                    folderArrow = { if (isPhone()) FolderArrow(false, Modifier.padding(StySize.space3).alpha(if (noteFolders) 0f else 1f).onGloballyPositioned { arrowAt = it.positionInRoot() }) { noteFolders = true } },
                    convertSave = { vault.save(library) },
                    chooseAtStart = chooseOnOpen === file, onChooseStarted = { chooseOnOpen = null },
                    initialPage = openPage?.takeIf { it.first === file }?.second ?: 0, onInitialPageUsed = { openPage = null },
                    relatedFiles = { library.root.allFiles().map { it.second } }, libraryVersion = { ui.version },
                    openNote = { f -> if (f.kind == FileKind.MARKDOWN) f.disk?.let { editingMarkdown = f; context.startActivity(MarkdownActivity.intent(context, it)) } else if (vault.lock.use(f)) { wanted = f; open = f } else syncing(context, f) }) { open = null } }
                why != null -> NoteMessage("This note could not be read, so it is left exactly as it is: $why")
                else -> { androidx.compose.runtime.LaunchedEffect(file) { wanted = file }; NoteMessage("Opening…") }
            }
        } }
        androidx.compose.runtime.LaunchedEffect(open) { noteFolders = false }
        if (open != null && isPhone()) NoteFolders(library, ui, noteFolders, arrowAt, { noteFolders = false }, onFolder = { open = null },
            onOpen = { f -> if (f.kind == FileKind.MARKDOWN) f.disk?.let { editingMarkdown = f; context.startActivity(MarkdownActivity.intent(context, it)) } else if (vault.lock.use(f)) { wanted = f; open = f } else syncing(context, f) })
        renaming?.let { f ->
            NameDialog("Rename note", f.name, { renaming = null }) { n ->
                renaming = null
                library.root.allFolders().firstOrNull { x -> x.files.any { it === f } }?.let { folder ->
                    if (n.trim() != f.name) try { library.renameFile(folder, f, n); renamed++ }
                    catch (e: java.io.IOException) { Toast.makeText(context, "Could not rename it: ${e.message}", Toast.LENGTH_LONG).show() }
                    ui.changed()
                }
            }
        }
        // Recording while inside a note: shrinks to just the floating glass recording pill, which still grows full screen.
        var noteRecordingBar by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
        // The ink note on screen, by its id here, so a recording made anywhere can be attached to it.
        var openNoteId by remember { mutableStateOf<String?>(null) }
        androidx.compose.runtime.LaunchedEffect(open) {
            val rel = open?.disk?.let { ConvertState.relPath(vault.root, it) }
            openNoteId = rel?.let { r ->
                kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { runCatching { SyncCore.current?.idHere(r) }.getOrNull() }
            }
        }
        if (open != null && AudireLive.note != null) {
            RecordingBar(
                Modifier.align(Alignment.BottomCenter).navigationBarsPadding().padding(bottom = StySize.space2),
                onGlass = { noteRecordingBar = it },
                currentNoteId = openNoteId,
                onAttach = {
                    openNoteId?.let {
                        AudireService.attach(context, it)
                        Toast.makeText(context, "Recording attached to this note", Toast.LENGTH_SHORT).show()
                    }
                },
            )
            RecordingFullView(noteRecordingBar)
        }
    }
    settling?.let { note ->
        androidx.activity.compose.BackHandler { settling = null }
        androidx.compose.runtime.key(note) { ClashScreen(note, root, library, ui, sync) { settling = null } }
    }
    // The ink editor's mini tour, on a practice page (MiniTour.kt): in no library, so nothing of it is saved.
    MiniTour.page?.let { note -> androidx.compose.runtime.key(note) { InkScreen(note, settings, shelf, vault, {}) { MiniTour.end() } } }
    // The cover editor takes over the whole screen (the page editor on the note's cover); what is drawn is saved as it goes.
    editingCover?.let { note ->
        androidx.activity.compose.BackHandler { editingCover = null }
        androidx.compose.runtime.DisposableEffect(note) { onDispose { if (open !== note) vault.lock.leave(note) } }
        androidx.compose.runtime.key(note) { CoverEditor(note, settings, shelf, vault, covers) { editingCover = null } }
    }
}

/** What the export box shows: a line saying which note (empty for one note), and the pages done of the total in that note. */
private class ExportStatus(val title: String, val done: Int, val total: Int)

/**
 * Writes the chosen notes (and the notes in the chosen folders, as subfolders) into the folder [tree] the person picked, each as
 * "<note name>.pdf" (the system adds " (1)" and so on if a name is taken). A note that fails is left out and named at the end; cancelling
 * stops after removing the one being written, and keeps the ones already done. Notes whose pages are not read yet are skipped and named.
 */
private suspend fun exportMany(context: android.content.Context, items: List<Any>, tree: android.net.Uri, progress: (ExportStatus?) -> Unit) {
    val resolver = context.contentResolver
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    val jobs = ArrayList<Pair<List<String>, NoteFile>>() // the folders above a note (outermost first), and the note
    fun collect(x: Any, path: List<String>) {
        when (x) { is NoteFile -> if (x.hasPages) jobs.add(path to x); is Folder -> { x.files.forEach { collect(it, path + x.name) }; x.folders.forEach { collect(it, path + x.name) } } }
    }
    items.forEach { collect(it, emptyList()) }
    if (jobs.isEmpty()) { say("Nothing to export"); return }
    val root = android.provider.DocumentsContract.buildDocumentUriUsingTree(tree, android.provider.DocumentsContract.getTreeDocumentId(tree))
    val dirs = HashMap<List<String>, android.net.Uri>().apply { put(emptyList(), root) }
    fun dirFor(path: List<String>): android.net.Uri? = dirs[path] ?: dirFor(path.dropLast(1))?.let { parent ->
        android.provider.DocumentsContract.createDocument(resolver, parent, android.provider.DocumentsContract.Document.MIME_TYPE_DIR, Vault.safe(path.last()))
    }?.also { dirs[path] = it }
    var done = 0; val failed = ArrayList<String>()
    for ((i, job) in jobs.withIndex()) {
        val (path, file) = job
        if (file.notebook == null) { failed.add("${file.name} (still being opened)"); continue }
        var doc: android.net.Uri? = null
        try {
            val dir = dirFor(path) ?: throw java.io.IOException("could not make the folder")
            doc = android.provider.DocumentsContract.createDocument(resolver, dir, "application/pdf", Vault.safe(file.name)) ?: throw java.io.IOException("could not make the file")
            val out = resolver.openOutputStream(doc) ?: throw java.io.IOException("could not open the file")
            out.buffered().use { PdfExport.write(context, file, it) { d, t -> progress(ExportStatus("Note ${i + 1} of ${jobs.size}: ${file.name}", d, t)) } }
            done++
        } catch (e: kotlinx.coroutines.CancellationException) {
            doc?.let { runCatching { android.provider.DocumentsContract.deleteDocument(resolver, it) } }
            say("Export cancelled after $done of ${jobs.size}"); throw e
        } catch (e: Exception) {
            doc?.let { runCatching { android.provider.DocumentsContract.deleteDocument(resolver, it) } }
            failed.add("${file.name} (${e.message})")
        }
    }
    say(if (failed.isEmpty()) "Exported $done notes" else "Exported $done of ${jobs.size}. Left out: ${failed.joinToString("; ")}")
}

/** Writes [file] as a PDF to [uri] (a document the person just made in the picker), only the pages in [only] when given; a failed or cancelled export removes what it made. */
private suspend fun exportNote(context: android.content.Context, file: NoteFile, uri: android.net.Uri, only: List<PageModel>?, progress: (ExportStatus?) -> Unit) {
    val resolver = context.contentResolver
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    fun remove() { runCatching { android.provider.DocumentsContract.deleteDocument(resolver, uri) } }
    try {
        val out = resolver.openOutputStream(uri) ?: throw java.io.IOException("could not open the file")
        var count = 0
        out.buffered().use { PdfExport.write(context, file, it, only) { done, total -> count = total; progress(ExportStatus("", done, total)) } }
        say("Exported \"${file.name}\" (${if (count == 1) "1 page" else "$count pages"})")
    } catch (e: kotlinx.coroutines.CancellationException) { remove(); say("Export cancelled"); throw e
    } catch (e: Exception) { remove(); say("Could not export: ${e.message}") }
}

/** Adds the pages of the PDF at [uri] to the open note: the file is kept beside the note's others (never changed), then its pages go in below the working page's run. */
private suspend fun addPdfPages(context: android.content.Context, vault: Vault, file: NoteFile, canvas: InkCanvasView?, uri: android.net.Uri) {
    val io = kotlinx.coroutines.Dispatchers.IO
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    val resolver = context.contentResolver
    say("Adding the PDF…")
    val sizes = kotlinx.coroutines.withContext(io) { resolver.openFileDescriptor(uri, "r")?.use { PdfPages.sizes(it) } }
    if (sizes.isNullOrEmpty()) { say("That file could not be read as a PDF (it may be damaged or protected by a password)"); return }
    val source = vault.nextPdfSource(file)
    try {
        kotlinx.coroutines.withContext(io) { (resolver.openInputStream(uri) ?: throw java.io.IOException("could not open it")).use { vault.storePdf(file, it, source) } }
    } catch (e: Exception) { vault.dropPdf(file, source); say("Could not copy the PDF: ${e.message}"); return }
    if (canvas?.importPdf(sizes, source) != true) { vault.dropPdf(file, source); say("The pages could not be added"); return }
    say("Added ${sizes.size} pages")
}

/**
 * "Make handwriting editable" (docs/goodnotes-and-editable-pdf-plan.md, E3): for each PDF of the open note that pages are drawn
 * on, the core finds the handwriting in it and writes a copy without it. That copy is kept as a new PDF of the note (the old one
 * is never changed) and the pages that had handwriting move onto it with their strokes, one undo step per page. With [quiet]
 * (the check on first open) nothing is said when there is none. Returns how many pages changed.
 */
internal suspend fun makePdfInkEditable(context: android.content.Context, vault: Vault, file: NoteFile, canvas: InkCanvasView, quiet: Boolean = false): Int {
    val io = kotlinx.coroutines.Dispatchers.IO
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    val dir = file.disk ?: return 0
    if (!quiet) say("Looking for handwriting…")
    var pages = 0
    for (source in canvas.pdfSources().sorted()) {
        val src = java.io.File(dir, PdfSources.name(source))
        if (!src.isFile) continue
        val tmp = kotlinx.coroutines.withContext(io) { java.io.File.createTempFile("clean", ".pdf", context.cacheDir) }
        try {
            val found = kotlinx.coroutines.withContext(io) {
                runCatching { liftedPages(app.styli.core.mobile.Mobile.liftPdf(src.path, tmp.path)) }.getOrNull()
            } ?: continue
            if (found.none { it.second.isNotEmpty() } || tmp.length() == 0L) continue
            val clean = vault.nextPdfSource(file)
            try {
                kotlinx.coroutines.withContext(io) { tmp.inputStream().use { vault.storePdf(file, it, clean) } }
            } catch (e: Exception) { vault.dropPdf(file, clean); say("Could not keep the PDF without its handwriting: ${e.message}"); continue }
            val n = canvas.liftPdfInk(source, clean, found)
            if (n == 0) vault.dropPdf(file, clean) else pages += n
        } finally { kotlinx.coroutines.withContext(kotlinx.coroutines.NonCancellable + io) { tmp.delete() } }
    }
    if (pages > 0) say("The handwriting on ${if (pages == 1) "1 page" else "$pages pages"} can now be changed. Undo on a page puts it back as it was.")
    else if (!quiet) say("No handwriting Styli can make editable was found in this note's PDF.")
    return pages
}

/**
 * How many strokes of handwriting the pages of the open note are drawn over (in its PDFs, on the pages it shows), for the
 * offer on first open. Reads every PDF of the note, so it is done once per note (see [PdfInkAsked]).
 */
internal suspend fun pdfInkShown(file: NoteFile, canvas: InkCanvasView): Int {
    val dir = file.disk ?: return 0
    var n = 0
    for (source in canvas.pdfSources()) {
        val shown = canvas.pdfPagesOf(source)
        val src = java.io.File(dir, PdfSources.name(source))
        if (!src.isFile) continue
        val found = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            runCatching { liftedPages(app.styli.core.mobile.Mobile.liftPdf(src.path, "")) }.getOrNull()
        } ?: continue
        found.forEachIndexed { i, p -> if (i + 1 in shown) n += p.second.size }
    }
    return n
}

/** The notes whose PDF handwriting was offered on first open (asked once per note on this device), by when the note was made. */
internal object PdfInkAsked {
    // shortcut: kept per device by the note's creation time; move it into note.json if notes ever share one.
    private fun prefs(c: android.content.Context) = c.getSharedPreferences("pdf-ink-asked", android.content.Context.MODE_PRIVATE)
    fun asked(c: android.content.Context, f: NoteFile) = prefs(c).getBoolean(f.created.toString(), false)
    fun mark(c: android.content.Context, f: NoteFile) = prefs(c).edit().putBoolean(f.created.toString(), true).apply()
}

/** The core's LiftPdf answer: for each PDF page, its size and the strokes found on it. */
private fun liftedPages(json: String): List<Pair<Pair<Int, Int>, List<LiftedStroke>>> {
    val pages = org.json.JSONObject(json).getJSONArray("pages")
    return (0 until pages.length()).map { i ->
        val p = pages.getJSONObject(i)
        val a = p.getJSONArray("strokes")
        val strokes = (0 until a.length()).map { k ->
            val s = a.getJSONObject(k)
            val xs = s.getJSONArray("x"); val ys = s.getJSONArray("y")
            val tool = if (s.optString("tool") == "highlighter") app.styli.ink.proto.Tool.TOOL_HIGHLIGHTER else app.styli.ink.proto.Tool.TOOL_PEN
            LiftedStroke(tool, s.getInt("color"), s.getInt("width"), (0 until minOf(xs.length(), ys.length())).map { j -> Pt(xs.getInt(j).toFloat(), ys.getInt(j).toFloat(), 0L, 1f) })
        }
        (p.optInt("w") to p.optInt("h")) to strokes
    }
}

/** Makes a note from the PDF at [uri]: the pages first (a size for each), then the file copied in, off the UI thread. Anything that goes wrong leaves nothing behind. */
private suspend fun importPdf(context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, folder: Folder, uri: android.net.Uri, preset: String? = null, ask: (suspend (Int) -> Boolean?)? = null) {
    val io = kotlinx.coroutines.Dispatchers.IO
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    val resolver = context.contentResolver
    Toast.makeText(context, "Adding the PDF…", Toast.LENGTH_SHORT).show() // reading a big one takes a moment
    val name = kotlinx.coroutines.withContext(io) {
        resolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null }
    }?.removeSuffix(".pdf")?.removeSuffix(".PDF")?.trim()?.ifEmpty { null } ?: "PDF"
    val sizes = kotlinx.coroutines.withContext(io) { resolver.openFileDescriptor(uri, "r")?.use { PdfPages.sizes(it) } }
    if (sizes.isNullOrEmpty()) { say("That file could not be read as a PDF (it may be damaged or protected by a password)"); return }
    if (ask != null && addPdfEditable(context, vault, lib, ui, folder, uri, name, ask, preset)) return
    val file = try { lib.newPdf(folder, name, sizes, preset) } catch (e: java.io.IOException) { say("Could not add it: ${e.message}"); ui.changed(); return }
    file.loadError = "it is still being copied" // nothing is written for it, and it cannot be opened, until the PDF is in
    ui.changed()
    try {
        kotlinx.coroutines.withContext(io) { (resolver.openInputStream(uri) ?: throw java.io.IOException("could not open it")).use { vault.storePdf(file, it) } }
    } catch (e: Exception) { vault.discardNew(lib, file); ui.changed(); say("Could not copy the PDF: ${e.message}"); return }
    file.loadError = null
    if (ask != null) PdfInkAsked.mark(context, file) // its handwriting, if any, was asked about as it came in
    ui.changed()
    say("Added \"${file.name}\" (${sizes.size} pages)")
}

/** Which reader a picked file goes to, by its name: everything that is not a PDF or a Markdown file is the core's to read. */
internal enum class ImportKind { PDF, MARKDOWN, NOTES }

internal fun importKind(name: String?): ImportKind = when (name?.substringAfterLast('.', "")?.lowercase()) {
    "pdf" -> ImportKind.PDF
    "md", "markdown", "txt" -> ImportKind.MARKDOWN
    else -> ImportKind.NOTES
}

internal fun displayName(context: android.content.Context, uri: android.net.Uri): String? = runCatching {
    context.contentResolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null }
}.getOrNull()

/** "Add a Markdown file": copies the text file at [uri] into [folder] as a new Markdown file. A file that is not valid text is refused. */
private suspend fun importMarkdown(context: android.content.Context, vault: Vault, lib: Library, ui: LibUi, folder: Folder, uri: android.net.Uri) {
    val io = kotlinx.coroutines.Dispatchers.IO
    fun say(text: String) = Toast.makeText(context, text, Toast.LENGTH_LONG).show()
    val resolver = context.contentResolver
    val name = kotlinx.coroutines.withContext(io) {
        resolver.query(uri, arrayOf(android.provider.OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c -> if (c.moveToFirst()) c.getString(0) else null }
    }?.replace(Regex("\\.(md|markdown|txt)$", RegexOption.IGNORE_CASE), "")?.trim()?.ifEmpty { null } ?: "Markdown"
    val text = try {
        kotlinx.coroutines.withContext(io) { (resolver.openInputStream(uri) ?: throw java.io.IOException("could not open it")).use { MarkdownDoc.decode(MarkdownDoc.readLimited(it)) } }
    } catch (e: Exception) { say(e.message ?: "That file could not be read."); return }
    val file = try { lib.addFile(folder, name, FileKind.MARKDOWN) } catch (e: java.io.IOException) { say("Could not add it: ${e.message}"); ui.changed(); return }
    try {
        kotlinx.coroutines.withContext(io) { MarkdownDoc(file.disk!!).also { it.load() }.save(text) }
    } catch (e: Exception) { vault.discardNew(lib, file); ui.changed(); say("Could not copy the file: ${e.message}"); return }
    ui.changed()
    say("Added \"${file.name}\"")
}

private fun syncing(context: android.content.Context, f: NoteFile) =
    Toast.makeText(context, "\"${f.name}\" is being synced. Try again in a moment.", Toast.LENGTH_SHORT).show()

/** A note whose folder was taken away outside the app: it can be written back from what the app still holds, or forgotten. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun MissingNote(file: NoteFile, lib: Library, vault: Vault, ui: LibUi, close: () -> Unit) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    val folder = lib.root.allFiles().firstOrNull { it.second === file }?.first
    // One card alone on the screen: centered, at the focal level, with its heading, text and buttons centered (design system).
    Box(Modifier.fillMaxSize().background(sty.bg).padding(StySize.space6), contentAlignment = Alignment.Center) {
    Column(
        Modifier.widthIn(max = 560.dp).styDepth(Depth.Focal, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface)
            .border(1.dp, sty.edge, StyShapes.Lg).padding(StySize.space6),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text("\"${file.name}\" is missing", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall, textAlign = androidx.compose.ui.text.style.TextAlign.Center)
        Text(
            "Its files are no longer in the Tabularium folder: something outside Styli moved or deleted them. Nothing was deleted by the app. " +
                if (file.notebook != null) "Styli still holds the note, so you can write it back." else "Styli had not read it yet, so it cannot be written back.",
            Modifier.padding(vertical = StySize.space4), color = sty.inkMuted, textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        // The buttons wrap, centred, where they do not fit on one line (a phone).
        androidx.compose.foundation.layout.FlowRow(horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(StySize.space3, Alignment.CenterHorizontally), verticalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(StySize.space2)) {
            if (file.notebook != null && folder != null) Button({ vault.putBack(lib, folder, file)?.let { Toast.makeText(context, "Could not put it back: $it", Toast.LENGTH_LONG).show() }; ui.changed() }) { Text("Put it back") }
            OutlinedButton({ if (folder != null) lib.forget(folder, file); ui.changed(); close() }) { Text("Forget it on this device") }
            OutlinedButton(close) { Text("Close") }
        }
    }
    }
}

/** Shown in place of a note while its pages are read, or if they cannot be. */
@Composable
private fun NoteMessage(text: String) {
    val sty = LocalSty.current
    Box(Modifier.fillMaxSize().background(sty.surface).padding(StySize.space6), contentAlignment = Alignment.Center) { Text(text, color = sty.inkMuted) }
}

/** Moves to [dest]: everything is saved first, the notes are copied if asked (the old folder stays as it was), then the app opens the new folder. */
/** Saves, then brings the copy of the notes in the picked folder up to date, in the background; says so if part failed. */
internal fun copyNow(context: android.content.Context, vault: Vault, library: Library, settings: AppSettings, shelf: ClipShelf, root: File, quiet: Boolean = false) {
    vault.save(library); vault.writeSettings(settings.snapshot()); vault.saveClips(shelf)
    val tree = Storage.copyTree(context) ?: return
    val app = context.applicationContext
    Thread({
        val r = runCatching { FolderCopy.copyOut(app, root, tree) }
        val main = android.os.Handler(android.os.Looper.getMainLooper())
        r.onSuccess { got ->
            if (got.failed.isNotEmpty()) main.post { Toast.makeText(app, "${got.failed.size} files couldn't be copied to ${Storage.treeName(tree)}, like ${got.failed.first()}.", Toast.LENGTH_LONG).show() }
            else if (!quiet) main.post { Toast.makeText(app, "Your notes are copied to ${Storage.treeName(tree)}.", Toast.LENGTH_SHORT).show() }
        }.onFailure { e -> main.post { Toast.makeText(app, "The copy in ${Storage.treeName(tree)} couldn't be brought up to date: ${e.message}", Toast.LENGTH_LONG).show() } }
    }, "styli-folder-copy").apply { isDaemon = true }.start()
}

/**
 * The first start after an update moved the notes into Styli's own folder: the notes are brought over from a folder the
 * person picks (Documents/Tabularium, where an older Styli kept them), and a copy of them is kept there.
 */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun StartScreen(bringing: Boolean, onDefault: () -> Unit, onChoose: () -> Unit) {
    val sty = LocalSty.current
    androidx.compose.foundation.layout.Column(Modifier.fillMaxSize().background(sty.bg).padding(StySize.space6), verticalArrangement = androidx.compose.foundation.layout.Arrangement.Center) {
        Text("Bring your notes over", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
        Text(
            "Styli now keeps your notes in its own folder on this device. Choose your Tabularium folder (in Documents) and Styli copies your notes in, then keeps a copy of them there as you write. Nothing in that folder is deleted.",
            Modifier.padding(vertical = StySize.space4), color = sty.inkMuted,
        )
        if (bringing) Text("Bringing your notes over…", color = sty.honeyText)
        else androidx.compose.foundation.layout.FlowRow(horizontalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(StySize.space3), verticalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(StySize.space2)) {
            Button(onChoose) { Text("Choose your Tabularium folder") }
            OutlinedButton(onDefault) { Text("Start without them") }
        }
    }
}

// Phase 0a prototype only: not styled with the Styli design system on purpose.
@Composable
private fun InkScreen(file: NoteFile, settings: AppSettings, shelf: ClipShelf, vault: Vault, onExport: (List<PageModel>?) -> Unit, cover: CoverEdit? = null, onRename: (() -> Unit)? = null, folderArrow: @Composable () -> Unit = {}, chooseAtStart: Boolean = false, onChooseStarted: () -> Unit = {}, initialPage: Int = 0, onInitialPageUsed: () -> Unit = {}, convertSave: () -> List<String> = { emptyList() }, relatedFiles: () -> List<NoteFile> = { emptyList() }, libraryVersion: () -> Int = { 0 }, openNote: (NoteFile) -> Unit = {}, onLibrary: () -> Unit) {
    val notebook = file.notebook!!
    val pdfPages = remember(file) { file.disk?.let { PdfSources(it) } } // the PDFs behind this note's pages, opened as they are needed
    androidx.compose.runtime.DisposableEffect(pdfPages) { onDispose { pdfPages?.close() } }
    var canvas by remember { mutableStateOf<InkCanvasView?>(null) }
    var infinite by remember { mutableStateOf(false) }
    var template by remember { mutableStateOf(Template.TEMPLATE_LINED) }
    var paper by remember { mutableStateOf<PageSizes.Paper?>(PageSizes.Paper.A4) } // null: a size that is not one of the papers (a PDF page)
    var pageSettings by remember { mutableStateOf(false) }
    var pageColor by remember { mutableStateOf(0) } // the paper colour, opaque ARGB; 0 is the default (white, or the dark page)
    var coverName by remember { mutableStateOf<String?>(null) } // naming a cover design to save (cover editor only)
    var landscape by remember { mutableStateOf(false) }
    var tool by remember { mutableStateOf(NoteView.tool(file.view) ?: InkCanvasView.Tool.PEN) } // the tool this note was left on
    var units by remember { mutableStateOf(RulerUnits.METRIC) }
    var erasing by remember { mutableStateOf(emptySet<EraseOnly>()) }
    var shade by remember { mutableStateOf(0) }
    var thick by remember { mutableStateOf(0) }
    // Penmanship, each 0 off, 1 low, 2 medium, 3 high (hold time: 0.3, 0.5, 0.8, 1.2 s)
    var pLines by settings::pLines
    var pShapes by settings::pShapes
    var pLevel by settings::pLevel
    var pHold by settings::pHold
    var solid by settings::solid
    var gridScroll by settings::gridScroll
    var tableDialog by remember { mutableStateOf(false) }
    var tRows by remember { mutableStateOf(3) }
    var tCols by remember { mutableStateOf(3) }
    var tColor by remember { mutableStateOf(0) }
    var tFill by remember { mutableStateOf(0) }
    var tLine by remember { mutableStateOf(1) }
    var sColor by remember { mutableStateOf(0) }
    var sFill by remember { mutableStateOf(0) }
    var sLine by remember { mutableStateOf(1) }
    var sDashed by remember { mutableStateOf(false) }
    var bColor by remember { mutableStateOf(0x99FFEB3B.toInt()) }
    var barDrag by remember { mutableStateOf(androidx.compose.ui.geometry.Offset.Zero) } // where the selection bar was dragged to
    var popDrag by remember { mutableStateOf(androidx.compose.ui.geometry.Offset.Zero) } // and the rail's popout
    var viewLocked by remember { mutableStateOf(false) } // fingers do not scroll or zoom while on
    var open by remember { mutableStateOf<String?>(null) } // the rail's popout menu that is showing
    var sheet by remember { mutableStateOf(SheetHeight.CLOSED) } // the converted text under the page
    val sheetOpen = sheet != SheetHeight.CLOSED
    var full by remember { mutableStateOf(false) } // full screen: only the page, and a button to come back
    val inkCtx = LocalContext.current
    val prefs = remember { inkCtx.getSharedPreferences("styli-ink", android.content.Context.MODE_PRIVATE) }
    var tucked by remember { mutableStateOf(prefs.getBoolean("inkBottomTucked", false)) } // the page bar and converted text tucked to one arrow, in every ink note
    var ink by remember { mutableStateOf(settings.penColor) }
    var hlInk by remember { mutableStateOf(settings.highlighterColor) }
    var penW by remember { mutableStateOf(settings.penWidth) }
    var hlW by remember { mutableStateOf(settings.highlighterWidth) }
    var snapText by remember { mutableStateOf(settings.snapToPdfText) }
    var selPanel by remember { mutableStateOf<String?>(null) } // which settings panel is open under the selection
    var sel by remember { mutableStateOf<InkCanvasView.SelectionInfo?>(null) } // what the lasso holds, for the bar under it
    val hereState = remember { mutableStateOf<PageModel?>(null) } // the page in the middle of the screen (read only by the page bar, so scrolling does not redo this whole screen)
    val highlightsState = remember { mutableStateOf(emptyList<HighlightRow>()) } // the note's text highlights, for the converted text sheet
    val pagesState = remember { mutableStateOf(emptyList<PageModel>()) } // the pages in reading order
    val zoomState = remember { androidx.compose.runtime.mutableIntStateOf(100) } // read only by the zoom pill, so a zoom does not redo this whole screen
    var angleOn by remember { mutableStateOf(false) }
    var route by remember { mutableStateOf(Route.STRAIGHT) }
    var auto by remember { mutableStateOf(false) }
    var startHead by remember { mutableStateOf(Arrowhead.NONE) }
    var endHead by remember { mutableStateOf(Arrowhead.FILLED) }
    var preset by remember { mutableStateOf(ShapePreset.RECTANGLE) }
    var scroll by settings::scroll
    var cell by remember { mutableStateOf(0 to 0) } // the page's (column, row)
    var picking by remember { mutableStateOf(0) } // 0 none, 1 text colour, 2 highlight
    var textColor by remember { mutableStateOf(0) }
    var textHighlight by remember { mutableStateOf(0) }
    var clips by remember { mutableStateOf(shelf.clips) }
    var placing by remember { mutableStateOf<Clip?>(null) } // the clip waiting for a tap
    var chosenCount by remember { mutableStateOf<Int?>(null) } // while pages are being chosen for a PDF, how many are ticked; null otherwise
    var naming by remember { mutableStateOf<Clip?>(null) } // the clip being named
    var nameText by remember { mutableStateOf("") }

    val context = LocalContext.current
    var tableEdit by remember { mutableStateOf<Table?>(null) } // the table whose cells are being typed
    var chartEdit by remember { mutableStateOf<Pair<Chart, Boolean>?>(null) } // the chart whose data is being typed, and whether it is new
    var chartLive by remember { mutableStateOf<Chart?>(null) } // that chart as it is on the page now (it can change while its window is open)
    // The system photo picker: no storage permission is needed.
    val pickPicture = rememberLauncherForActivityResult(ActivityResultContracts.PickVisualMedia()) { uri ->
        if (uri != null) {
            val data = context.contentResolver.openInputStream(uri)?.use { it.readNBytes(PictureStore.MAX_BYTES + 1) }
            val ok = data != null && data.size <= PictureStore.MAX_BYTES &&
                canvas?.insertPicture(data, PictureDecoder.extension(context.contentResolver.getType(uri))) == true
            if (!ok) Toast.makeText(context, if (data != null && data.size > PictureStore.MAX_BYTES) "That picture is over 25 MB, so it was not added" else "That file could not be read as a picture", Toast.LENGTH_LONG).show()
        }
    }

    // "PDF" in the plus menu: the pages of the picked PDF are added to this note (see addPdfPages).
    val pdfScope = androidx.compose.runtime.rememberCoroutineScope()
    val pickPdfInto = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri != null) pdfScope.launch { addPdfPages(context, vault, file, canvas, uri) }
    }

    // "Convert now": the reader's progress, polled while this note is open and the app is in front. It never writes into the note's folder.
    val convert = remember(file) { ConvertController(pdfScope, vault.root, { file.disk }, convertSave) { Toast.makeText(context, it, Toast.LENGTH_LONG).show() } }
    val lifeOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    if (cover == null) LaunchedEffect(convert, lifeOwner) {
        lifeOwner.lifecycle.repeatOnLifecycle(androidx.lifecycle.Lifecycle.State.STARTED) { convert.poll { SyncCore.current?.let { it.status.paired || it.convertsHere() } == true } }
    }
    // "Related notes": what the atrium's AI found to be about the same thing, asked once when the note opens, again after a sync
    // changed things (the library version moves), and again when the sheet is opened. Never on a loop; nothing is kept on disk.
    val related = remember(file) { RelatedController(pdfScope, vault.root, { file.disk }, relatedFiles, openNote) }
    val aiFlags = remember(file) { AiFlagsController(pdfScope, vault.root, { file.disk }) }
    val versions = remember(file) { VersionsController(pdfScope, vault.root, { file.disk }) }
    val noteCards = remember(file) { FolderCards { file.disk } } // the note's sticky notes and to-dos, in its own folder (the core leaves a notebook open here alone)
    if (cover == null) LaunchedEffect(related, lifeOwner) {
        lifeOwner.lifecycle.repeatOnLifecycle(androidx.lifecycle.Lifecycle.State.STARTED) {
            related.load()
            versions.load()
            aiFlags.load() // also learns whether the atrium has the switches, so the "AI" button shows only where they work
            launch { androidx.compose.runtime.snapshotFlow { libraryVersion() }.drop(1).collect { related.load() } }
            launch { androidx.compose.runtime.snapshotFlow { sheet != SheetHeight.CLOSED }.drop(1).collect { if (it) related.load(asked = true) } }
        }
    }
    // The text the reader wrote, read when the sheet is open and again when the file changes (looked at every 2 s: only a stat).
    val convertedText by androidx.compose.runtime.produceState<String?>(null, file, sheetOpen) {
        if (!sheetOpen) return@produceState
        var seen: ConvertState.Stamp? = null; var first = true
        while (true) {
            val (stamp, text) = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { val d = file.disk; val st = ConvertState.stampOf(ConvertState.markdownOf(d)); st to (if (first || st != seen) ConvertState.readText(d) else value) }
            value = text; first = false; seen = stamp
            kotlinx.coroutines.delay(2000)
        }
    }

    // What a screen reader says for the canvas: the page on show and the text the reader made of it. pageMoves counts page changes.
    var pageMoves by remember { androidx.compose.runtime.mutableIntStateOf(0) }
    LaunchedEffect(file, pageMoves, canvas) {
        val c = canvas ?: return@LaunchedEffect
        val md = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
            ConvertState.markdownOf(file.disk)?.takeIf { it.isFile }?.let { runCatching { MarkdownDoc.read(it) }.getOrNull() }
        }.orEmpty()
        val grid = c.notebook.pages.sortedWith(compareBy({ it.page.row }, { it.page.col })) // the reader numbers pages in grid order
        c.contentDescription = app.styli.core.mobile.Mobile.pageDescription(md, (grid.indexOf(c.notebook.current) + 1).toLong(), grid.size.toLong())
    }

    // The camera: the phone's own camera app takes the photo into a file made for it, which is read and then deleted.
    var photoUri by remember { mutableStateOf<android.net.Uri?>(null) }
    val takePhoto = rememberLauncherForActivityResult(ActivityResultContracts.TakePicture()) { taken ->
        val uri = photoUri
        photoUri = null
        if (uri != null) {
            if (taken) {
                val data = context.contentResolver.openInputStream(uri)?.use { it.readNBytes(PictureStore.MAX_BYTES + 1) }
                if (data == null || data.size > PictureStore.MAX_BYTES || canvas?.insertPicture(data, "jpg") != true)
                    Toast.makeText(context, "That photo could not be added", Toast.LENGTH_LONG).show()
            }
            context.contentResolver.delete(uri, null, null)
        }
    }
    fun openCamera() {
        val values = android.content.ContentValues().apply {
            put(android.provider.MediaStore.Images.Media.DISPLAY_NAME, "styli-photo-${System.currentTimeMillis()}.jpg")
            put(android.provider.MediaStore.Images.Media.MIME_TYPE, "image/jpeg")
        }
        val uri = context.contentResolver.insert(android.provider.MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values)
        if (uri == null) Toast.makeText(context, "The camera could not be opened", Toast.LENGTH_LONG).show()
        else { photoUri = uri; takePhoto.launch(uri) }
    }

    fun apply(all: Boolean = false) {
        val c = canvas ?: return
        val (w, h) = paper?.let { PageSizes.of(it, landscape) } ?: (c.page.width to c.page.height) // a page of another size keeps it
        val ps = PageSet.newBuilder().setWidth(w).setHeight(h).setTemplate(template).setInfinite(infinite).setColor(pageColor).build()
        if (all) c.setAllPages(ps) else c.setPage(ps)
    }

    Box(Modifier.fillMaxSize()) {
        val darkPage = androidx.compose.foundation.isSystemInDarkTheme() // the page goes dark with the system (black ink is drawn white), the cover editor too; the cover in the Tabularium is drawn on the light page
        val canvasView: @Composable (Modifier) -> Unit = { mod -> AndroidView(
            modifier = mod,
            factory = { context ->
                InkCanvasView(context, notebook).also {
                    it.pdf = pdfPages
                    it.shelf = shelf
                    it.darkPage = darkPage
                    if (cover != null) it.allowPictures = false // a cover is one file on its own: no pictures
                    settings.applyTo(it, file)
                    it.onZoom = { percent -> zoomState.intValue = percent }
                    it.onPlacing = { c -> placing = c }
                    it.onChosenChanged = { chosenCount = if (it.choosingPages) it.chosenPages().size else null }
                    it.onToolChanged = { t -> tool = t }
                    it.onChartEdit = { c, isNew -> chartEdit = c to isNew; chartLive = null }
                    it.onModelChanged = { chartEdit?.let { (c, isNew) -> if (!isNew) chartLive = canvas?.chartNow(c.id) } }
                    it.onTableEdit = { t -> tableEdit = t }
                    it.onPageChanged = {
                        pageMoves++
                        // The page buttons show the page that is now current.
                        val p = it.page
                        infinite = p.infinite; template = p.template; paper = PageSizes.paperOf(p); pageColor = p.color; landscape = PageSizes.isLandscape(p)
                        cell = p.col to p.row
                    }
                    canvas = it
                    if (chooseAtStart) { // opened from the Tabularium to export chosen pages
                        onChooseStarted()
                        if (!it.startChoosingPages()) Toast.makeText(context, "Pages can be chosen only in a note of two or more pages, and not on a canvas", Toast.LENGTH_LONG).show()
                    }
                    if (initialPage > 0) { // opened from a search hit: jump to the page the words were found on
                        onInitialPageUsed()
                        it.post { it.readingOrder().getOrNull(initialPage - 1)?.let { target -> it.showPage(target) } }
                    }
                    // Show the opened file's own first page in the page buttons (the file already has its look).
                    val p = it.page
                    infinite = p.infinite; template = p.template; paper = PageSizes.paperOf(p); pageColor = p.color; landscape = PageSizes.isLandscape(p)
                    cell = p.col to p.row
                }
            },
            update = { it.darkPage = darkPage },
        ) }
        val gap = Modifier.padding(start = 8.dp)
        @Composable fun ColumnScope.toolOptions() {
            if (tool == InkCanvasView.Tool.ERASER_STROKE || tool == InkCanvasView.Tool.ERASER_PART) {
                Menu("Erase only") { _ ->
                    CheckRow("Everything", erasing.isEmpty()) { erasing = emptySet(); canvas?.eraseOnly = erasing }
                    for (e in EraseOnly.entries.drop(1)) CheckRow(eraseLabel(e), e in erasing) {
                        erasing = if (e in erasing) erasing - e else erasing + e
                        canvas?.eraseOnly = erasing
                    }
                }
            }
            if (tool == InkCanvasView.Tool.SHAPE) {
                PopHeading("Shape")
                for (row in ShapePreset.entries.chunked(4)) Row(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                    for (p in row) ShapeTile(p, p == preset) { preset = p; canvas?.shapePreset = p; open = null }
                }
            }
            if (tool == InkCanvasView.Tool.TABLE) {
                Item("Table: $tRows rows, $tCols columns") { tableDialog = true }
            }
            if (tool == InkCanvasView.Tool.CONNECTOR) {
                Menu("Route: " + routeLabel(route)) { close ->
                    for (r in Route.entries) Choice(routeLabel(r), r == route) { route = r; canvas?.connectorRoute = r; close() }
                }
                Menu("Attach: " + if (auto) "aim at other end" else "exact spot") { close ->
                    Choice("exact spot (snaps to side middles)", !auto) { auto = false; canvas?.connectAuto = false; close() }
                    Choice("aim at the other end", auto) { auto = true; canvas?.connectAuto = true; close() }
                }
                Menu("Start: " + startHead.name.lowercase()) { close ->
                    for (h in Arrowhead.entries) Choice(h.name.lowercase(), h == startHead) { startHead = h; canvas?.connectorFromHead = h; close() }
                }
                Menu("End: " + endHead.name.lowercase()) { close ->
                    for (h in Arrowhead.entries) Choice(h.name.lowercase(), h == endHead) { endHead = h; canvas?.connectorToHead = h; close() }
                }
            }
            if (tool == InkCanvasView.Tool.BUCKET) {
                Item("Fill colour") { picking = 7 }
            }
            if (tool == InkCanvasView.Tool.TEXT) {
                Item("Text colour") { picking = 1 }
                Item("Highlight") { picking = 2 }
                Item("Done") { canvas?.finishText() }
            }


        }
        // What the lasso holds: each of these shows in a panel under the selection, only when it applies.
        @Composable fun ColumnScope.layersMenu() {
            // Two by two: forward and to front above, backward and to back below.
            val close = LocalClose.current
            Row(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                OptionChip("To front", Icons24.TO_FRONT, false) { canvas?.arrange(Arrange.FRONT) }
                OptionChip("Forward", Icons24.FORWARD, false) { canvas?.arrange(Arrange.FORWARD) }
            }
            Row(Modifier.padding(horizontal = 8.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                OptionChip("Backward", Icons24.BACKWARD, false) { canvas?.arrange(Arrange.BACKWARD) }
                OptionChip("To back", Icons24.TO_BACK, false) { canvas?.arrange(Arrange.BACK) }
            }
            close.hashCode()
        }
        @Composable fun ColumnScope.textMenu() {
            Menu("Text") { _ ->
                Item("Text colour") { picking = 1 }
                Item("Highlight") { picking = 2 }
            }
        }
        @Composable fun ColumnScope.shapeMenu() {
            val weights = listOf("Thin", "Normal", "Thick", "Bold")
            CycleRow("Line weight", listOf(0, 1, 2, 3), sLine, { weights[it] }, { null }) { sLine = it; canvas?.setShapeStyle(null, null, listOf(20f, 40f, 80f, 160f)[it], null) }
            CycleRow("Line style", listOf(false, true), sDashed, { if (it) "Dashed" else "Solid" }, { null }) { sDashed = it; canvas?.setShapeStyle(null, null, null, it) }
            Item("Outline colour") { picking = 5 } // the fill is the paint bucket's job
        }
        @Composable fun ColumnScope.connectorMenu() {
            val info = sel
            CycleRow("Line route", Route.entries, info?.route ?: Route.STRAIGHT, { routeLabel(it).replaceFirstChar { c -> c.uppercase() } }, { routeIcon(it) }) { canvas?.routeSelected(it) }
            CycleRow("Start of the line", Arrowhead.entries, info?.fromHead ?: Arrowhead.NONE, { it.name.lowercase().replaceFirstChar { c -> c.uppercase() } }, { headIcon(it) }) { canvas?.setConnectorHeads(it, null) }
            CycleRow("End of the line", Arrowhead.entries, info?.toHead ?: Arrowhead.FILLED, { it.name.lowercase().replaceFirstChar { c -> c.uppercase() } }, { headIcon(it) }) { canvas?.setConnectorHeads(null, it) }
            if (info?.route != null) { // one connector on its own: its bend points
                PopHeading("Bend points")
                Item("Add a bend point (then tap the line)") { canvas?.addBendPoint() }
                if (info.hasVia) Item("Remove the last bend point") { canvas?.removeBendPoint() }
            }
        }
        @Composable fun ColumnScope.tableMenu() {
            val weights = listOf("Thin", "Normal", "Thick", "Bold")
            PopHeading("Rows and columns (tap a cell first)")
            PairRow("Row above / below", "Row above", Icons24.UP, { canvas?.insertRow(false) }, "Row below", Icons24.DOWN, { canvas?.insertRow(true) })
            PairRow("Column left / right", "Column left", Icons24.BACK, { canvas?.insertColumn(false) }, "Column right", Icons24.NEXT, { canvas?.insertColumn(true) })
            PairRow("Delete row / column", "Delete row", Icons24.DELETE, { canvas?.deleteRow() }, "Delete column", Icons24.DELETE, { canvas?.deleteColumn() }, enabled = sel?.cell == true)
            if (sel?.cell != true) Text("Tap a cell with the pen to choose which row and column to delete.", Modifier.padding(horizontal = 16.dp), color = LocalSty.current.inkMuted, fontSize = 12.sp)
            CycleRow("Line weight", listOf(0, 1, 2, 3), tLine, { weights[it] }, { null }) { tLine = it; canvas?.setTableStyle(null, null, listOf(20f, 40f, 80f, 160f)[it]) }
            Item("Lines colour") { picking = 3 }
            Item("Fill colour (whole table)") { picking = 4 }
        }
        @Composable fun ColumnScope.clipMenu() {
            // Saved groups of things: save what the lasso has selected, then put a copy on any page.
            val close = LocalClose.current
            var actionFor by remember { mutableStateOf<Clip?>(null) }
            PopHeading("Clipboard")
            Item("Save the selection as a clip") {
                canvas?.saveSelection()?.let { clips = canvas!!.shelf.clips; naming = it; nameText = it.name }
                close()
            }
            PopHeading(if (clips.isEmpty()) "Nothing saved yet. Lasso something, then save it." else "Tap a clip, then tap the page with the pen. Hold one to rename or delete it.")
            for (row in clips.chunked(3)) Row(Modifier.padding(horizontal = 12.dp)) {
                for (c in row) ClipTile(c, { sha -> canvas?.pictureThumb(sha) }, chosen = actionFor === c, onTap = { canvas?.placeClip(c); close() }, onHold = { actionFor = c })
            }
            actionFor?.let { c ->
                PopHeading(c.name)
                Item("Rename") { naming = c; nameText = c.name; close() }
                Item("Delete this clip") { canvas?.shelf?.remove(c); clips = canvas!!.shelf.clips; actionFor = null }
            }
        }
        @Composable fun ColumnScope.rulerMenu() {
            Menu("Ruler") { close ->
                Choice(if (canvas?.ruler != null) "Hide ruler" else "Show ruler", false) { canvas?.toggleRuler(); close() }
                Choice("Angle shown on lines", angleOn) { angleOn = !angleOn; canvas?.lineAngle = angleOn; close() }
                Heading("Units")
                for (u in RulerUnits.entries) Choice(u.name.lowercase(), u == units) { units = u; canvas?.rulerUnits = u; close() }
            }

        }
        @Composable fun ColumnScope.assistMenu() {
            // Hold the pen still at the end of a stroke and a line or shape is drawn clean. These stay open to change several.
            Menu("Pen assist") { _ ->
                val strengths = listOf(0f, 0.25f, 1f, 2.5f)
                val names = listOf("off", "low", "medium", "high")
                fun penmanship() {
                    canvas?.penmanship = ShapeGeometry.Settings(
                        strengths[pLines], strengths[pShapes], strengths[pLevel], listOf(300L, 500L, 800L, 1200L)[pHold],
                    )
                }
                Item("Lines: ${names[pLines]}") { pLines = (pLines + 1) % 4; penmanship() }
                Item("Shapes: ${names[pShapes]}") { pShapes = (pShapes + 1) % 4; penmanship() }
                Item("Level and upright: ${names[pLevel]}") { pLevel = (pLevel + 1) % 4; penmanship() }
                Item("Hold: ${listOf("0.3", "0.5", "0.8", "1.2")[pHold]} s") { pHold = (pHold + 1) % 4; penmanship() }
            }

        }
        @Composable fun ColumnScope.pageMenu() {
            Item("Insert a blank page after this one") { canvas?.insertPageAfter() }
            Item("Page settings...") { open = null; pageSettings = true }
            Submenu("Scrolling") {
                Item("Scrolling: " + if (gridScroll) "grid" else "seamless") {
                    gridScroll = !gridScroll; canvas?.scrollMode = if (gridScroll) ScrollMode.GRID else ScrollMode.SEAMLESS
                }
                Item("Scroll glide: " + listOf("off", "low", "medium", "high")[scroll]) {
                    scroll = (scroll + 1) % 4; canvas?.scrollIntensity = listOf(0.0, 0.5, 1.0, 2.0)[scroll]
                }
                Item("Selection outline: " + if (solid) "solid" else "dashed") { solid = !solid; canvas?.solidOutline = solid }
            }
        }
        val sty = LocalSty.current
        val phone = isPhone()
        PhoneRail.load(context)
        // A phone keeps its own bar, top or bottom (bottom at first, under the thumb); a tablet follows Settings, Toolbar.
        val side = if (phone) PhoneRail.side else RailSide.entries[settings.rail]
        var railDragAt by remember { mutableStateOf<androidx.compose.ui.geometry.Offset?>(null) } // the finger while the bar is held and dragged
        var railBox by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) } // the area the bar moves round, in the root
        val railView = androidx.compose.ui.platform.LocalView.current
        val btnRects = remember { HashMap<String, androidx.compose.ui.geometry.Rect>() } // where each rail button is on screen, so a popout can come out of its own button
        var boxRect by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
        val groups = mapOf(
            "pen" to listOf(Tool.PEN, Tool.DOTTED), "highlighter" to listOf(Tool.HIGHLIGHTER, Tool.LINE_HIGHLIGHTER),
            "eraser" to listOf(Tool.ERASER_PART, Tool.ERASER_STROKE), "line" to listOf(Tool.LINE, Tool.LINE_DOTTED),
            "lasso" to listOf(Tool.LASSO), "text" to listOf(Tool.TEXT), "shape" to listOf(Tool.SHAPE), "table" to listOf(Tool.TABLE),
            "connector" to listOf(Tool.CONNECTOR), "bucket" to listOf(Tool.BUCKET), "chart" to listOf(Tool.CHART), "laser" to listOf(Tool.LASER),
        )
        val noPopout = setOf("chart", "laser")
        fun choose(t: InkCanvasView.Tool) {
            tool = t; canvas?.tool = t
            if (t == Tool.TABLE) tableDialog = true // ask for the rows and columns first
        }
        // The pen's side button: a click does one thing, holding it makes the pen another tool until it is let go.
        val penClickAction = PenAction.entries[settings.penClick]
        val penHoldAction = PenAction.entries[settings.penHold]
        val doubleTapAction = PenAction.entries[settings.doubleTap]
        fun runAction(action: PenAction, px: Float? = null, py: Float? = null, toggleTool: Boolean = false) {
            when (action) {
                PenAction.NONE -> {}
                PenAction.PREVIOUS -> canvas?.previousTool?.let { choose(it) }
                PenAction.UNDO -> canvas?.undo()
                PenAction.REDO -> canvas?.redo()
                PenAction.PASTE -> canvas?.pasteClipboard(px, py)
                else -> action.tool?.let { target ->
                    if (toggleTool && tool == target) canvas?.previousTool?.let { choose(it) } ?: choose(target)
                    else choose(target)
                }
            }
        }
        val buttonState = remember { longArrayOf(0L, -1L) } // when it went down; the tool to give back (ordinal), or -1
        androidx.compose.runtime.SideEffect {
            canvas?.scribbleErase = settings.scribbleErase
            canvas?.let { it.fingerDraws = settings.fingerDraws(it.context) }
            canvas?.onDoubleTap = { px, py -> runAction(doubleTapAction, px, py, toggleTool = true) }
            PenButton.listener = { down ->
                val now = android.os.SystemClock.uptimeMillis()
                if (down) {
                    buttonState[0] = now
                    penHoldAction.tool?.let { buttonState[1] = tool.ordinal.toLong(); choose(it) }
                } else {
                    if (buttonState[1] >= 0) { choose(InkCanvasView.Tool.entries[buttonState[1].toInt()]); buttonState[1] = -1 }
                    if (now - buttonState[0] < 450) runAction(penClickAction)
                }
            }
        }
        androidx.compose.runtime.DisposableEffect(Unit) { onDispose { PenButton.listener = null } }
        fun setInk(highlight: Boolean, argb: Int) {
            shade = -1
            if (highlight) { hlInk = (argb and 0xFFFFFF) or 0x99000000.toInt(); canvas?.highlighterColor = hlInk } // see-through, so the writing shows
            else { ink = argb; canvas?.penColor = argb }
        }
        // A tool button: another tool is chosen; the one already chosen opens (or closes) its popout.
        fun toolButton(key: String, d: SidebarItems.Def): RailEntry {
            val group = groups.getValue(key)
            return RailEntry.Btn(d.label, d.icon, tool in group, key) {
                if (tool in group && key !in noPopout) open = if (open == key) null else key
                else { if (tool !in group) choose(group[0]); open = if (key == "shape") key else null } // the shape tool asks which shape at once
            }
        }
        fun menuButton(label: String, icon: String, key: String, chosen: Boolean = false) = RailEntry.Btn(label, icon, chosen || open == key, key) { open = if (open == key) null else key }
        val entries = settings.sidebar.mapNotNull { key ->
            val d = SidebarItems.def(key) ?: return@mapNotNull null
            when {
                key == "sep" -> RailEntry.Sep
                key == "gap" -> RailEntry.Gap
                key in groups -> toolButton(key, d)
                key.startsWith("ink") -> settings.inkSlots[key.removePrefix("ink").toInt()].let { c ->
                    // Tap one to use it; tap the one in use to change what colour it is.
                    RailEntry.Ink(c, ink == c, key) {
                        if (ink == c) open = if (open == key) null else key
                        else { setInk(false, c); if (tool == Tool.HIGHLIGHTER) setInk(true, c); open = null }
                    }
                }
                key == "undo" -> RailEntry.Btn(d.label, d.icon, false) { canvas?.undo() }
                key == "redo" -> RailEntry.Btn(d.label, d.icon, false) { canvas?.redo() }
                key == "lock" -> RailEntry.Btn(d.label, d.icon, viewLocked) { viewLocked = !viewLocked; canvas?.viewLocked = viewLocked }
                key == "image" -> RailEntry.Btn(d.label, d.icon, false) { pickPicture.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }
                key == "more" -> menuButton(d.label, d.icon, "more", tool in listOf(Tool.TABLE, Tool.SHAPE, Tool.BUCKET, Tool.CONNECTOR, Tool.CHART, Tool.LASER))
                else -> menuButton(d.label, d.icon, key)
            }
        }
        // The popout, coming out of the button that opened it.
        // Small menus are only as wide as they need; the big ones have room.
        fun popWidth(which: String): Modifier = when (which) {
            "eraser" -> Modifier.width(200.dp)
            "text" -> Modifier.width(190.dp)
            "shape" -> Modifier.width(312.dp)
            "table", "connector", "bucket", "lasso" -> Modifier.width(240.dp)
            else -> Modifier.widthIn(min = 240.dp, max = 340.dp)
        }
        val popout: @Composable (String) -> Unit = { which ->
            androidx.compose.ui.layout.Layout(
                content = {
                    Surface(
                        Modifier.offset { androidx.compose.ui.unit.IntOffset(popDrag.x.toInt(), popDrag.y.toInt()) }.pointerInput(Unit) { detectTapGestures { } }.then(popWidth(which)).heightIn(max = 760.dp).styDepth(Depth.Card, StyShapes.Lg),
                        shape = StyShapes.Lg, color = sty.surface,
                        border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge),
                    ) {
                        Box {
                            androidx.compose.runtime.CompositionLocalProvider(LocalClose provides { open = null }) {
                            Column(Modifier.verticalScroll(rememberScrollState()).padding(top = 20.dp, bottom = 8.dp)) {
                                when (which) {
                                    "pen" -> InkPopout(
                                        listOf(Tool.PEN, Tool.DOTTED), tool, { choose(it) },
                                        ink, { setInk(false, it) }, settings.penSaved, { canvas?.startEyedropper { c -> setInk(false, c) } },
                                        penW, listOf(15, 25, 40, 80, 160), 400, { penW = it; canvas?.penWidth = it },
                                    )
                                    "line" -> InkPopout(
                                        listOf(Tool.LINE, Tool.LINE_DOTTED), tool, { choose(it) },
                                        ink, { setInk(false, it) }, settings.penSaved, { canvas?.startEyedropper { c -> setInk(false, c) } },
                                        penW, listOf(15, 25, 40, 80, 160), 400, { penW = it; canvas?.penWidth = it },
                                        extra = { CheckRow("Show the angle (no snapping)", angleOn) { angleOn = !angleOn; canvas?.lineAngle = angleOn } },
                                    )
                                    "highlighter" -> InkPopout(
                                        listOf(Tool.HIGHLIGHTER, Tool.LINE_HIGHLIGHTER), tool, { choose(it) },
                                        hlInk, { setInk(true, it) }, settings.highSaved, { canvas?.startEyedropper { c -> setInk(true, c) } },
                                        hlW, listOf(300, 400, 600, 1000), 1200, { hlW = it; canvas?.highlighterWidth = it },
                                        extra = {
                                            if (tool == Tool.LINE_HIGHLIGHTER) CheckRow("Show the angle (no snapping)", angleOn) { angleOn = !angleOn; canvas?.lineAngle = angleOn }
                                            if (tool == Tool.HIGHLIGHTER && PdfPages.textSupported) CheckRow("Snap to PDF text", snapText) { snapText = !snapText; settings.snapToPdfText = snapText; canvas?.snapToText = snapText }
                                        },
                                    )
                                    "ink0", "ink1", "ink2" -> {
                                        val i = which.removePrefix("ink").toInt()
                                        Column(Modifier.width(312.dp).padding(vertical = 8.dp)) {
                                            PopHeading("Colour of this swatch")
                                            ColorPicker(settings.inkSlots[i], { settings.inkSlots[i] = it; setInk(false, it) }, { canvas?.startEyedropper { c -> settings.inkSlots[i] = c; setInk(false, c) } })
                                            PopHeading("Saved colours")
                                            SavedColours(settings.penSaved, settings.inkSlots[i]) { settings.inkSlots[i] = it; setInk(false, it) }
                                        }
                                    }
                                    "eraser" -> {
                                        PopHeading("Eraser")
                                        Row(Modifier.padding(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                            for (t in listOf(Tool.ERASER_PART, Tool.ERASER_STROKE)) OptionChip(toolLabel(t), toolIcon(t), t == tool) { choose(t) }
                                        }
                                        toolOptions()
                                    }
                                    "lasso" -> {
                                        Menu("Selection outline") { _ ->
                                            Choice("Dashed", !solid) { solid = false; canvas?.solidOutline = false }
                                            Choice("Solid", solid) { solid = true; canvas?.solidOutline = true }
                                        }
                                        toolOptions()
                                        Text("Settings for what you select show in a bar under it.", Modifier.padding(horizontal = 16.dp, vertical = 8.dp), color = sty.inkMuted, fontSize = 12.sp)
                                    }
                                    "more" -> {
                                        // Only the tools that are not already on the sidebar.
                                        val onRail = settings.sidebar.flatMap { groups[it] ?: emptyList() }.toSet()
                                        val rest = InkCanvasView.Tool.entries.filter { it !in onRail }
                                        PopHeading("Other tools")
                                        if (rest.isEmpty()) Text("Every tool is on the sidebar.", Modifier.padding(horizontal = 16.dp, vertical = 8.dp), color = sty.inkMuted, fontSize = 13.sp)
                                        for (row in rest.chunked(4)) Row(Modifier.padding(horizontal = 12.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                            for (t in row) OptionChip(toolLabel(t), toolIcon(t), t == tool) { choose(t); open = if (t == Tool.SHAPE) "shape" else null }
                                        }
                                        if (tool !in onRail) toolOptions() // the options of a tool picked here
                                    }
                                    "clip" -> clipMenu()
                                    "ruler" -> rulerMenu()
                                    "assist" -> assistMenu()
                                    else -> toolOptions() // text, shape, table, connector, bucket
                                }
                            }
                        }
                            DragHandle(Modifier.align(Alignment.TopCenter)) { popDrag += it }
                        }
                    }
                },
                modifier = Modifier.fillMaxSize(),
            ) { ms, c ->
                val pad = 8.dp.roundToPx()
                val inset = if (phone) 2 * pad else 0 // on a phone a popout is kept inside the screen, above the tool bar
                val p = ms[0].measure(c.copy(minWidth = 0, minHeight = 0, maxWidth = maxOf(0, c.maxWidth - inset), maxHeight = maxOf(0, c.maxHeight - inset)))
                val br = btnRects[which] ?: androidx.compose.ui.geometry.Rect.Zero
                layout(c.maxWidth, c.maxHeight) {
                    val x = when (side) {
                        RailSide.LEFT -> pad
                        RailSide.RIGHT -> c.maxWidth - p.width - pad
                        else -> (br.left - boxRect.left).toInt().coerceIn(pad, maxOf(pad, c.maxWidth - p.width - pad))
                    }
                    val y = when (side) {
                        RailSide.TOP -> pad
                        RailSide.BOTTOM -> c.maxHeight - p.height - pad
                        else -> (br.top - boxRect.top).toInt().coerceIn(pad, maxOf(pad, c.maxHeight - p.height - pad))
                    }
                    p.place(x, y)
                }
            }
        }
        val bottomBars: @Composable () -> Unit = {
            if (!full && cover == null && tucked) { // tucked away in every ink note: only the arrow that brings it back
                Box(Modifier.fillMaxWidth().padding(end = 12.dp, bottom = 16.dp), contentAlignment = Alignment.CenterEnd) {
                    Box(Modifier.size(44.dp).stySoft(StyShapes.Md)
                        .clickable { tucked = false; prefs.edit().putBoolean("inkBottomTucked", false).apply() }
                        .semantics { contentDescription = "Show the page bar and converted text" }, contentAlignment = Alignment.Center) {
                        SvgIcon(Icons24.UP, sty.ink)
                    }
                }
            } else if (!full && cover == null) {
                Box(Modifier.tourTarget("ink.pages")) { PageBarHost(pagesState, hereState, infinite, canvas) }
                ConvertedSheet(sheet, { sheet = it }, highlightsState.value, text = convertedText, ended = convert.ended, related = related.ui, onOpenRelated = { related.open(it) },
                    onDismissRelated = { related.dismiss(it) { msg -> Toast.makeText(context, msg, Toast.LENGTH_SHORT).show() } }, ai = aiFlags,
                    versions = versions, cards = noteCards, cardsKey = file, onNotice = { msg -> Toast.makeText(context, msg, Toast.LENGTH_LONG).show() },
                    onTuck = { tucked = true; prefs.edit().putBoolean("inkBottomTucked", true).apply() }) { canvas?.showPage(it.page) }
            }
        }
        val canvasBox: @Composable (Modifier) -> Unit = { mod ->
            Box(mod.onGloballyPositioned { boxRect = it.boundsInWindow() }) {
                canvasView(Modifier.fillMaxSize())
                // Over the page's bottom, as one piece: the zoom pill (a phone's folders arrow beside it), then the page bar and the
                // converted-text sheet. The page keeps its size under them, so pulling the sheet up does not lay it out again.
                Column(Modifier.align(Alignment.BottomCenter).fillMaxWidth()) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom) {
                        if (!full && cover == null) folderArrow()
                        Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
                            ZoomPill(zoomState, { canvas?.fitToScreen() }, { canvas?.overview() }, if (full) null else ({ open = null; full = true }))
                        }
                    }
                    bottomBars()
                }
                val which = open
                if (which != null && which != "page") { // the toolbar stays in full screen, and so do its pop-outs
                    Box(Modifier.fillMaxSize().clickable(interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, indication = null) { open = null })
                    popout(which)
                }
                val info = sel
                if (info != null && open == null) androidx.compose.ui.layout.Layout(
                    content = {
                        val chipX = remember { androidx.compose.runtime.mutableStateMapOf<String, Int>() } // where each panel's button is along the bar
                        var barW by remember { mutableStateOf(0) }
                        val density = androidx.compose.ui.platform.LocalDensity.current
                        @Composable fun PanelChip(key: String, label: String, icon: String) {
                            Box(Modifier.onGloballyPositioned { chipX[key] = it.positionInParent().x.toInt() }) {
                                OptionChip(label, icon, selPanel == key) { selPanel = if (selPanel == key) null else key }
                            }
                        }
                        Column(Modifier.offset { androidx.compose.ui.unit.IntOffset(barDrag.x.toInt(), barDrag.y.toInt()) }, horizontalAlignment = Alignment.Start, verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Surface(
                                Modifier.pointerInput(Unit) { detectTapGestures { } }.onSizeChanged { barW = it.width }.styDepth(Depth.Card, StyShapes.Lg), shape = StyShapes.Lg, color = sty.surface,
                                border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge),
                            ) {
                                Column(Modifier.width(androidx.compose.foundation.layout.IntrinsicSize.Max)) { // as wide as its buttons, not the whole screen
                                    DragHandle { barDrag += it }
                                    Row(Modifier.horizontalScroll(rememberScrollState()).padding(6.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) {
                                    OptionChip("Delete", Icons24.DELETE, false) { canvas?.deleteSelection() }
                                    if (!info.onlyHighlights) OptionChip("Duplicate", Icons24.CLIPBOARD, false) { canvas?.duplicateSelection() }
                                    if (!info.onlyHighlights) OptionChip("Copy", Icons24.CLIPBOARD, false) { canvas?.copySelection() }
                                    if (!info.onlyHighlights) OptionChip("Cut", Icons24.DELETE, false) { canvas?.cutSelection() }
                                    if (!info.onlyHighlights) OptionChip("Save clip", Icons24.CLIPBOARD, false) { canvas?.saveSelection()?.let { clips = canvas!!.shelf.clips; naming = it; nameText = it.name } }
                                    if (info.highlight) OptionChip("Colour", Icons24.HIGHLIGHTER, false) { picking = 10 }
                                    if (!info.onlyHighlights) PanelChip("layers", "Layers", Icons24.LAYERS)
                                    if (info.text) PanelChip("text", "Text", Icons24.TEXT)
                                    if (info.shape) PanelChip("shape", "Shape", Icons24.SHAPE)
                                    if (info.connector) PanelChip("connector", "Connector", Icons24.CONNECTOR)
                                    if (info.table) PanelChip("table", "Table", Icons24.TABLE)
                                    if (info.table) OptionChip("Table data", Icons24.TABLE, false) { canvas?.editTableData() }
                                    if (info.chart) OptionChip("Edit chart", Icons24.CHART, false) { canvas?.editChart() }
                                    if (info.picture) OptionChip("Crop", Icons24.CROP, false) { canvas?.toggleCrop() }
                                    if (info.cropped) OptionChip("Reset crop", Icons24.RESET, false) { canvas?.resetCrop() }
                                }
                                }
                            }
                            val panel = selPanel
                            if (panel != null) {
                                val panelW = if (panel == "layers") 148.dp else 250.dp
                                // The panel opens under its own button (kept inside the bar's width).
                                val x = (chipX[panel] ?: 0).coerceAtMost(maxOf(0, barW - with(density) { panelW.roundToPx() }))
                                Surface(
                                    Modifier.offset { androidx.compose.ui.unit.IntOffset(x, 0) }.pointerInput(Unit) { detectTapGestures { } }.width(panelW).heightIn(max = 380.dp),
                                    shape = StyShapes.Lg, color = sty.surface, shadowElevation = 8.dp, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge),
                                ) {
                                    // The grab strip sits over the panel, out of its scroll: inside it the scroll would eat the drag, and it would scroll away with the content.
                                    Box {
                                        Column(Modifier.verticalScroll(rememberScrollState()).padding(top = 20.dp, bottom = 6.dp)) {
                                            when (panel) { "layers" -> layersMenu(); "text" -> textMenu(); "shape" -> shapeMenu(); "connector" -> connectorMenu(); "table" -> tableMenu() }
                                        }
                                        DragHandle(Modifier.align(Alignment.TopCenter)) { barDrag += it }
                                    }
                                }
                            }
                        }
                    },
                    modifier = Modifier.fillMaxSize(),
                ) { ms, c ->
                    val pad = 8.dp.roundToPx(); val gapPx = 14.dp.roundToPx()
                    val p = ms[0].measure(c.copy(minWidth = 0, minHeight = 0, maxWidth = c.maxWidth - 2 * pad))
                    layout(c.maxWidth, c.maxHeight) {
                        val x = (info.rect.centerX() - p.width / 2f).toInt().coerceIn(pad, maxOf(pad, c.maxWidth - p.width - pad))
                        var y = info.rect.bottom.toInt() + gapPx
                        if (y + p.height > c.maxHeight - pad) y = info.rect.top.toInt() - gapPx - p.height // no room below: above it
                        p.place(x, y.coerceIn(pad, maxOf(pad, c.maxHeight - p.height - pad)))
                    }
                }
            }
        }
        Column(Modifier.fillMaxSize().background(if (full) sty.bg else sty.surface).statusBarsPadding().background(sty.bg).navigationBarsPadding()) { // the header's own paper runs up behind the status bar
            if (!full) NoteHeader(if (cover != null) "Cover of ${cover.note.name}" else file.name, if (cover != null) "Everything you draw is saved as you go" else "", onLibrary, { full = true }, { open = if (open == "page") null else "page" }, { open = if (open == "add") null else "add" },
                if (cover == null) null else ({ CoverHeaderActions({ coverName = "" }, { full = true }, onLibrary) }),
                status = ConvertState.headerStatus(convert.conv),
                convertWhyNot = ConvertState.whyNot(SyncCore.current?.let { it.status.paired || it.convertsHere() } == true, convert.conv, file.kind == FileKind.PDF, convert.busy),
                onConvert = convert::convertNow, onConvertBlocked = { Toast.makeText(context, it, Toast.LENGTH_SHORT).show() }, onRename = onRename)
            Box(Modifier.weight(1f).fillMaxWidth().onGloballyPositioned { railBox = it.boundsInRoot() }) {
                val rail: @Composable (Modifier) -> Unit = { m ->
                    ToolRail(side, entries, m.tourTarget("ink.rail").alpha(if (railDragAt == null) 1f else 0.35f).railDrag(
                        onStart = { railDragAt = it; railView.performHapticFeedback(android.view.HapticFeedbackConstants.LONG_PRESS) },
                        onMove = { railDragAt = it },
                        onEnd = { at ->
                            railDragAt = null
                            if (at != null) {
                                val edge = nearestRailEdge(at, railBox, phone)
                                if (phone) PhoneRail.set(context, edge) else settings.rail = edge.ordinal
                            }
                        },
                    )) { k, r -> btnRects[k] = r }
                }
                when (side) { // full screen hides the header, the page bar and the sheet; the toolbar stays
                    RailSide.LEFT -> Row(Modifier.fillMaxSize()) { rail(Modifier.fillMaxHeight()); canvasBox(Modifier.weight(1f).fillMaxHeight()) }
                    RailSide.RIGHT -> Row(Modifier.fillMaxSize()) { canvasBox(Modifier.weight(1f).fillMaxHeight()); rail(Modifier.fillMaxHeight()) }
                    RailSide.TOP -> Column(Modifier.fillMaxSize()) { rail(Modifier.fillMaxWidth()); canvasBox(Modifier.weight(1f).fillMaxWidth()) }
                    RailSide.BOTTOM -> Column(Modifier.fillMaxSize()) { canvasBox(Modifier.weight(1f).fillMaxWidth()); rail(Modifier.fillMaxWidth()) }
                }
                railDragAt?.let { RailDropHints(it, railBox, phone) }
            }
        }
        // Adding things (a picture, a photo), from the plus button in the header.
        if (open == "add" && !full) {
            Box(Modifier.fillMaxSize().clickable(interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, indication = null) { open = null })
            Surface(
                Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(top = 64.dp, end = 8.dp).pointerInput(Unit) { detectTapGestures { } }.width(250.dp),
                shape = StyShapes.Lg, color = sty.surface, shadowElevation = 8.dp, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge),
            ) {
                Column(Modifier.padding(vertical = 8.dp)) {
                    PopHeading("Add to this page")
                    PopIconRow("Image", Icons24.IMAGE) { open = null; pickPicture.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }
                    PopIconRow("Camera", Icons24.CAMERA) { open = null; openCamera() }
                    PopIconRow("PDF", Icons24.PAGE) { open = null; pickPdfInto.launch(arrayOf("application/pdf")) }
                }
            }
        }
        coverName?.let { n ->
            AlertDialog(
                onDismissRequest = { coverName = null }, title = { Text("Save as a cover design") },
                text = { OutlinedTextField(n, { coverName = it }, label = { Text("Name") }, singleLine = true) },
                confirmButton = { TextButton({ cover?.controls?.shelf?.add(n, notebook.current); coverName = null }) { Text("Save") } },
                dismissButton = { TextButton({ coverName = null }) { Text("Cancel") } },
            )
        }
        if (cover == null) MiniTourOverlay { it == StartBranch.INK }
        if (pageSettings) PageSettingsDialog(
            template, paper, landscape, infinite, pageColor, darkPage, cover != null, settings.penSaved,
            onChange = { t, pp, land, inf, col, all -> template = t; paper = pp; landscape = land; infinite = inf; pageColor = col; apply(all) },
            onUseForNew = { settings.newTemplate = template.number; settings.newPaper = (paper ?: PageSizes.Paper.A4).ordinal; settings.newLandscape = landscape; settings.newColor = pageColor },
            onEyedropper = { pageSettings = false; canvas?.startEyedropper { c -> pageColor = c; apply(false); pageSettings = true } },
            onDismiss = { pageSettings = false },
        )
        // The page settings, from the hamburger button in the header.
        if (open == "page" && !full) {
            Box(Modifier.fillMaxSize().clickable(interactionSource = remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, indication = null) { open = null })
            Surface(
                Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(top = 64.dp, end = 8.dp).pointerInput(Unit) { detectTapGestures { } }
                    .widthIn(min = 200.dp, max = 260.dp).heightIn(max = 720.dp),
                shape = StyShapes.Lg, color = sty.surface, shadowElevation = 8.dp, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge),
            ) {
                androidx.compose.runtime.CompositionLocalProvider(LocalClose provides { open = null }) {
                    Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = 8.dp)) {
                        if (phone) Item("Full screen") { open = null; full = true } // the header has no room for its button on a phone
                        if (cover != null) Item("Page settings...") { open = null; pageSettings = true } else {
                        pageMenu()
                        val fingerOn = settings.fingerDraws(context)
                        Item("Draw with your finger: " + if (fingerOn) "on" else "off") { settings.fingerDraw = if (fingerOn) 2 else 1 }
                        Item("Export as PDF") { open = null; onExport(null) }
                        if (canvas?.pdfSources()?.isNotEmpty() == true) Item("Make handwriting editable") { open = null; canvas?.let { c -> pdfScope.launch { makePdfInkEditable(context, vault, file, c) } } }
                        if (canvas?.canChoosePages() == true) Item("Export chosen pages as PDF") { open = null; canvas?.startChoosingPages() }
                        if (!phone) CycleRow("Toolbar position", RailSide.entries, RailSide.entries[settings.rail], { it.label }, { null }) { settings.rail = it.ordinal }
                        if (context.applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0) {
                            PopHeading("For testing")
                            Item("Add chart samples to this note") { canvas?.addChartSamples(); open = null }
                        }
                        }
                    }
                }
            }
        }
        // The zoom, as a percentage of a page fitted to the screen, with a button to fit it. It shows while the zoom
        // changes and a moment after, and stays while it is not 100.
        // The pens are changed from the tool menus, so look at them now and then (and on the way out) to keep them.
        // The note's own tool, zoom and scroll are kept the same way.
        fun keep(c: InkCanvasView) { settings.captureFrom(c); file.view = NoteView.capture(c) }
        LaunchedEffect(sel == null) { if (sel == null) { selPanel = null; barDrag = androidx.compose.ui.geometry.Offset.Zero } }
        LaunchedEffect(open) { popDrag = androidx.compose.ui.geometry.Offset.Zero }
        LaunchedEffect(canvas) { while (true) { kotlinx.coroutines.delay(1000); canvas?.let { keep(it); ink = it.penColor; hlInk = it.highlighterColor; penW = it.penWidth; hlW = it.highlighterWidth } } }
        // A PDF note whose pages still show handwriting printed in the PDF: offered once per note, on first open (E3).
        var inkOffer by remember(file) { mutableStateOf(0) }
        LaunchedEffect(canvas) {
            val c = canvas ?: return@LaunchedEffect
            if (cover != null || PdfInkAsked.asked(context, file) || c.pdfSources().isEmpty()) return@LaunchedEffect
            val n = pdfInkShown(file, c)
            PdfInkAsked.mark(context, file)
            if (n > 0) inkOffer = n
        }
        if (inkOffer > 0) AlertDialog(
            onDismissRequest = { inkOffer = 0 },
            title = { Text("This PDF has handwriting") },
            text = { Text("Make it editable, so you can move, change and erase it? The PDF itself is kept as it is, and undo on a page puts it back.") },
            confirmButton = { Button({ inkOffer = 0; canvas?.let { c -> pdfScope.launch { makePdfInkEditable(context, vault, file, c) } } }) { Text("Make it editable") } },
            dismissButton = { TextButton({ inkOffer = 0 }) { Text("Not now") } },
        )
        LaunchedEffect(Unit) { // a few test clips, once
            if (!settings.clipSamples && shelf.clips.isEmpty()) { sampleClips().forEach { shelf.add(it) }; clips = shelf.clips }
            settings.clipSamples = true
        }
        LaunchedEffect(canvas) {
            var seen = -1
            while (true) {
                canvas?.takeIf { it.drawCount != seen }?.let { c -> seen = c.drawCount; val o = c.readingOrder(); if (o != pagesState.value) pagesState.value = o; val h = c.centrePage() ?: c.workPage; if (h !== hereState.value) hereState.value = h; val si = c.selectionInfo(); if (si != sel) sel = si; val hl = c.highlightList(); if (hl != highlightsState.value) highlightsState.value = hl }
                kotlinx.coroutines.delay(200)
            }
        }
        androidx.compose.runtime.DisposableEffect(canvas) { onDispose { canvas?.let(::keep) } }
        if (full) Surface(
            Modifier.align(Alignment.TopEnd).statusBarsPadding().padding(16.dp), shape = StyShapes.Md,
            color = LocalSty.current.surface, shadowElevation = 4.dp, border = androidx.compose.foundation.BorderStroke(1.dp, LocalSty.current.border),
        ) { IconBtn("Exit full screen", Icons24.EXIT_FULL, onClick = { full = false }) }
        // Over the page, under the header, so the page does not move while someone draws; only its own box takes touches.
        convert.conv?.takeIf { it.converting && !full && cover == null }?.let { c ->
            ConvertBar(c, !convert.busy, convert::cancel, Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(top = 61.dp + StySize.space2, start = StySize.space2, end = StySize.space2))
        }
        // Choosing pages for a PDF: the pages are seen from afar, a tap ticks or unticks one, and Export makes a PDF of the ticked ones.
        chosenCount?.let { n ->
            androidx.activity.compose.BackHandler { canvas?.stopChoosingPages() }
            Surface(Modifier.align(Alignment.TopCenter).statusBarsPadding().padding(16.dp).styDepth(Depth.Card, StyShapes.Xl), shape = StyShapes.Xl, color = sty.surface, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge)) {
                Row(Modifier.padding(start = 20.dp, end = 6.dp, top = 4.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(when (n) { 0 -> "Tap the pages to export"; 1 -> "1 page chosen"; else -> "$n pages chosen" })
                    TextButton(onClick = { canvas?.stopChoosingPages() }, Modifier.padding(start = 8.dp)) { Text("Cancel") }
                    Button(
                        onClick = { canvas?.let { c -> val pages = c.chosenPages(); c.stopChoosingPages(); onExport(pages) } },
                        enabled = n > 0, modifier = Modifier.padding(start = 4.dp),
                    ) { Text("Export") }
                }
            }
        }
        placing?.let { c ->
            Surface(Modifier.align(Alignment.TopCenter).padding(16.dp).styDepth(Depth.Card, StyShapes.Xl), shape = StyShapes.Xl, color = sty.surface, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge)) {
                Row(Modifier.padding(start = 20.dp, end = 6.dp, top = 4.dp, bottom = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("Tap where \"${c.name}\" goes")
                    TextButton(onClick = { canvas?.placeClip(null) }, Modifier.padding(start = 8.dp)) { Text("Cancel") }
                }
            }
        }
        if (tableDialog) {
            androidx.compose.ui.window.Dialog(onDismissRequest = { tableDialog = false }) {
                Surface(shape = StyShapes.Lg, color = sty.surface, border = androidx.compose.foundation.BorderStroke(1.dp, sty.edge)) {
                    Column(Modifier.padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                        DialogTitle("Table")
                        Text("Pick how many, then drag on the page to draw it.", color = sty.inkMuted, fontSize = 13.sp)
                        Row(Modifier.padding(vertical = 12.dp), horizontalArrangement = Arrangement.spacedBy(24.dp)) {
                            NumberWheel("Rows", tRows, 1..Table.MAX_LINES) { tRows = it; canvas?.tableRows = it }
                            NumberWheel("Columns", tCols, 1..Table.MAX_LINES) { tCols = it; canvas?.tableCols = it }
                        }
                        Button(onClick = { tableDialog = false }) { Text("Done") }
                    }
                }
            }
        }
        naming?.let { clip ->
            val done = { naming = null }
            AlertDialog(
                onDismissRequest = done,
                confirmButton = { TextButton(onClick = { canvas?.shelf?.rename(clip, nameText); clips = canvas!!.shelf.clips; done() }) { Text("Save") } },
                dismissButton = { TextButton(onClick = done) { Text("Cancel") } },
                title = { Text("Clip name") },
                text = { OutlinedTextField(nameText, { nameText = it }, singleLine = true) },
            )
        }
        tableEdit?.let { t ->
            TableDialog(
                t,
                onDone = { grid, header, align -> canvas?.commitTableData(t.id, grid, header, align); tableEdit = null },
                onChart = { grid, header, align, row, col, rows, cols, inRows ->
                    canvas?.commitTableData(t.id, grid, header, align)
                    canvas?.chartFromTable(t.id, row, col, rows, cols, inRows)?.let { chartEdit = it to true }
                    tableEdit = null
                },
                onCancel = { tableEdit = null },
            )
        }
        chartEdit?.let { (c, isNew) ->
            ChartDialog(c, onDone = { done -> canvas?.commitChart(done, isNew); chartEdit = null; chartLive = null }, onCancel = { chartEdit = null; chartLive = null }, live = chartLive)
        }
        if (picking != 0) {
            val text = picking == 1 || picking == 3 || picking == 5 // the palette that starts with the default ink colour, not "none"
            val palette = when (picking) { 1, 3, 5 -> TEXT_COLOURS; 2 -> HIGHLIGHTS; 8 -> TEXT_COLOURS.drop(1); 9, 10 -> HIGHLIGHTS.drop(1); else -> FILLS }
            // Gives the colour [argb] to whatever the picker was opened for (the same for a swatch and for the eyedropper).
            fun applyColour(code: Int, argb: Int) {
                when (code) {
                    1 -> { textColor = argb; canvas?.setTextStyle(textColor, textHighlight) }
                    2 -> { textHighlight = argb; canvas?.setTextStyle(textColor, textHighlight) }
                    3 -> { tColor = argb; canvas?.setTableStyle(argb, null, null) }
                    5 -> { sColor = argb; canvas?.setShapeStyle(argb, null, null, null) }
                    6 -> { sFill = argb; canvas?.setShapeStyle(null, argb, null, null) }
                    7 -> { bColor = argb; canvas?.bucketColor = argb }
                    8 -> { shade = -1; canvas?.penColor = argb }
                    9 -> { shade = -1; canvas?.highlighterColor = (argb and 0xFFFFFF) or 0x99000000.toInt() } // see-through, so the writing shows
                    10 -> canvas?.recolorSelectedHighlights((argb and 0xFFFFFF) or 0x99000000.toInt()) // the words of a PDF page that were highlighted
                    else -> { tFill = argb; canvas?.setTableStyle(null, argb, null) }
                }
            }
            AlertDialog(
                onDismissRequest = { picking = 0 },
                confirmButton = { TextButton(onClick = { picking = 0 }) { Text("Close") } },
                dismissButton = { TextButton(onClick = { val code = picking; picking = 0; canvas?.startEyedropper { applyColour(code, it) } }) { Text("Eyedropper") } },
                title = { Text(when (picking) { 1 -> "Text colour"; 2 -> "Highlight"; 3 -> "Table lines colour"; 5 -> "Shape outline"; 6 -> "Shape fill"; 7 -> "Fill colour"; 8 -> "Pen colour"; 9 -> "Highlighter colour"; 10 -> "Highlight colour"; else -> "Table fill" }) },
                text = {
                    Column {
                        palette.chunked(5).forEach { row ->
                            Row(Modifier.padding(bottom = 8.dp)) {
                                row.forEach { argb ->
                                    val chosen = argb == when (picking) { 1 -> textColor; 2 -> textHighlight; 3 -> tColor; 5 -> sColor; 6 -> sFill; 7 -> bColor; 8 -> canvas?.penColor; 9 -> canvas?.highlighterColor; 10 -> canvas?.selectedHighlightColor(); else -> tFill }
                                    Box(
                                        Modifier.padding(end = 8.dp).size(44.dp).clip(CircleShape)
                                            .background(if (argb ushr 24 == 0) Color.White else Color(argb))
                                            .border(if (chosen) 3.dp else 1.dp, if (chosen) Color.Black else Color.Gray, CircleShape)
                                            .clickable {
                                                applyColour(picking, argb)
                                                picking = 0
                                            },
                                        contentAlignment = Alignment.Center,
                                    ) { if (argb ushr 24 == 0) Text(if (text) "A" else "none", softWrap = false) }
                                }
                            }
                        }
                    }
                },
            )
        }
    }
}

// Throwaway swatches for the text tool; the real picker comes with the tool rail. Zero alpha = the default.
private val TEXT_COLOURS = listOf(
    0, 0xFF000000, 0xFF616161, 0xFFC62828, 0xFFEF6C00, 0xFFF9A825, 0xFF2E7D32, 0xFF00838F, 0xFF1565C0, 0xFF4527A0, 0xFF7B1FA2, 0xFFAD1457,
).map { it.toInt() }

private val HIGHLIGHTS = listOf(
    0, 0x99FFEB3B, 0x9966BB6A, 0x99F06292, 0x994FC3F7, 0x99FFB74D, 0x99BA68C8, 0x994DB6AC, 0x99EF5350, 0x99BDBDBD,
).map { it.toInt() }

// Colours for fills: none, the see-through highlights, then some solid soft ones.
private val FILLS = listOf(
    0, 0x99FFEB3B, 0x9966BB6A, 0x99F06292, 0x994FC3F7, 0x99FFB74D,
    0xFFFFF59D, 0xFFA5D6A7, 0xFFF8BBD0, 0xFF81D4FA, 0xFFFFCC80, 0xFFE1BEE7, 0xFFFFFFFF, 0xFFBDBDBD, 0xFF616161,
).map { it.toInt() }

private typealias Tool = InkCanvasView.Tool

/** Closes the popout the menu items are in. */
private val LocalClose = androidx.compose.runtime.staticCompositionLocalOf<() -> Unit> { {} }

/** A titled group of items inside a popout. [content] gets a function that closes the popout (some items leave it open). */
@Composable
private fun Menu(label: String, content: @Composable ColumnScope.(close: () -> Unit) -> Unit) {
    Column { Heading(label); content(LocalClose.current) }
}

/** A group that opens and closes when its title is tapped (closed to begin with), so the menu stays short. */
@Composable
private fun Submenu(label: String, content: @Composable ColumnScope.() -> Unit) {
    val sty = LocalSty.current
    var open by remember { mutableStateOf(false) }
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).heightIn(min = 44.dp).clip(StyShapes.Md).clickable { open = !open }.padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(label, Modifier.weight(1f), color = sty.ink, fontSize = 14.sp)
        Box(Modifier.rotate(if (open) 0f else 180f)) { SvgIcon(Icons24.UP, sty.inkMuted) }
    }
    if (open) Column(Modifier.padding(start = 12.dp), content = content)
}

@Composable
private fun Item(text: String, onClick: () -> Unit) = PopRow(text, false, onClick)

/** A menu item that says if it is the one in use. */
@Composable
private fun Choice(text: String, chosen: Boolean, onClick: () -> Unit) = PopRow(text, chosen, onClick)

@Composable
private fun PopRow(text: String, chosen: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    Text(
        text, Modifier.fillMaxWidth().padding(horizontal = 8.dp).heightIn(min = 44.dp).clip(StyShapes.Md)
            .background(if (chosen) sty.honeyTint else androidx.compose.ui.graphics.Color.Transparent).clickable(onClick = onClick)
            .padding(horizontal = 12.dp, vertical = 12.dp),
        color = sty.ink, fontSize = 14.sp,
    )
}

@Composable
private fun Heading(text: String) = PopHeading(text)

private fun routeIcon(r: Route) = when (r) { Route.STRAIGHT -> Icons24.ROUTE_STRAIGHT; Route.ELBOW -> Icons24.ROUTE_ELBOW; Route.CURVE -> Icons24.ROUTE_CURVE }

private fun headIcon(h: Arrowhead) = when (h) { Arrowhead.NONE -> Icons24.HEAD_NONE; Arrowhead.OPEN -> Icons24.HEAD_OPEN; Arrowhead.FILLED -> Icons24.HEAD_FILLED; Arrowhead.DOT -> Icons24.HEAD_DOT }

private fun routeLabel(r: Route) = when (r) { Route.STRAIGHT -> "straight"; Route.ELBOW -> "right angles"; Route.CURVE -> "rounded" }

private fun eraseLabel(e: EraseOnly) = when (e) {
    EraseOnly.ALL -> "Everything"
    EraseOnly.INK -> "Ink"
    EraseOnly.HIGHLIGHTS -> "Highlights"
    EraseOnly.LINES -> "Straight lines"
    EraseOnly.TEXT_BOXES -> "Text boxes"
    EraseOnly.SHAPES -> "Shapes"
    EraseOnly.CONNECTORS -> "Connectors"
    EraseOnly.TABLES -> "Tables"
    EraseOnly.FILLS -> "Fills"
}

/**
 * A small picture of a clip: a rough one (strokes as lines, boxes, tables and shapes as outlines), not the real
 * drawing, which is tied to the page view. Enough to tell clips apart.
 */
@Composable
private fun ClipPreview(c: Clip, dim: androidx.compose.ui.unit.Dp = 48.dp, thumb: (String) -> android.graphics.Bitmap?) {
    val ink = LocalSty.current.ink
    Canvas(Modifier.size(dim)) {
        val k = minOf(size.width / maxOf(c.width, 1f), size.height / maxOf(c.height, 1f))
        fun p(x: Float, y: Float) = Offset(x * k, y * k)
        fun poly(pts: List<Pair<Float, Float>>, closed: Boolean) {
            for (i in 0 until pts.size - (if (closed) 0 else 1)) {
                val (ax, ay) = pts[i]; val (bx, by) = pts[(i + 1) % pts.size]
                drawLine(ink, p(ax, ay), p(bx, by), 2f)
            }
        }
        for (pic in c.pictures) { // the picture itself, cropped and turned as it is
            val bmp = thumb(pic.sha)
            if (bmp == null) poly(pic.corners(), true)
            else drawIntoCanvas { cv ->
                val n = cv.nativeCanvas
                n.save()
                n.translate(pic.x * k, pic.y * k)
                n.rotate(Math.toDegrees(pic.angle.toDouble()).toFloat())
                val src = android.graphics.Rect(
                    Math.round(pic.cropX * bmp.width), Math.round(pic.cropY * bmp.height),
                    Math.round((pic.cropX + pic.cropW) * bmp.width), Math.round((pic.cropY + pic.cropH) * bmp.height),
                )
                n.drawBitmap(bmp, src, android.graphics.RectF(0f, 0f, pic.width * k, pic.height * k), null)
                n.restore()
            }
        }
        for (i in c.items) poly(i.pts.map { it.x to it.y }, false)
        for (t in c.tables) poly(listOf(t.x to t.y, t.x + t.width to t.y, t.x + t.width to t.y + t.height, t.x to t.y + t.height), true)
        for (s in c.shapes) poly(s.corners(), true)
        for (p in c.pictures) poly(p.corners(), true)
        for (ch in c.charts) poly(ch.corners(), true)
        for (t in c.texts) poly(t.corners(t.fontSize * 1.3f), true)
        for (f in c.fills) for (r in f.rings) poly(r, true)
        for (n in c.connectors) poly(n.path { id -> c.shapes.firstOrNull { it.id == id } }, false)
    }
}

/** One clip in the clipboard grid: a picture of it and its name. */
@Composable
private fun ClipTile(c: Clip, thumb: (String) -> android.graphics.Bitmap?, chosen: Boolean, onTap: () -> Unit, onHold: () -> Unit) {
    val sty = LocalSty.current
    Column(
        Modifier.width(96.dp).padding(2.dp).clip(StyShapes.Md).background(if (chosen) sty.honeyTint else androidx.compose.ui.graphics.Color.Transparent)
            .pointerInput(c) { detectTapGestures(onTap = { onTap() }, onLongPress = { onHold() }) }.padding(6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.size(76.dp).clip(StyShapes.Md).background(sty.bg).border(1.dp, sty.edge, StyShapes.Md), contentAlignment = Alignment.Center) {
            ClipPreview(c, 60.dp, thumb)
        }
        Text(c.name, color = sty.ink, fontSize = 11.sp, maxLines = 1, modifier = Modifier.padding(top = 4.dp))
    }
}

/**
 * The zoom, as a percentage of a page fitted to the screen, with buttons to fit it or see everything. It shows while the zoom
 * changes and a moment after, and stays while it is not 100. Its own composable, so the zoom changing every frame redoes only this.
 */
@Composable
private fun ZoomPill(zoomState: androidx.compose.runtime.MutableIntState, onFit: () -> Unit, onOverview: () -> Unit, onFull: (() -> Unit)?) {
    val zoom = zoomState.intValue
    var shown by remember { mutableStateOf(false) }
    var first by remember { mutableStateOf(true) }
    LaunchedEffect(zoom) {
        if (first) { first = false; return@LaunchedEffect }
        shown = true
        delay(2500)
        shown = false
    }
    if (!shown && zoom == 100) return
    val sty = LocalSty.current
    val short = isPhone() // the labels shorten on a narrow page
    // Rounded-square corners with buttons rounded to match (ZoomPill in PageBar.swift).
    Row(
        Modifier.padding(16.dp).styGlass(StyShapes.Crumb).pointerInput(Unit) {}.padding(start = 16.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Text("$zoom%", Modifier.padding(end = 4.dp), color = sty.ink, maxLines = 1, style = MaterialTheme.typography.labelLarge.copy(fontFeatureSettings = "tnum"))
        ZoomPillButton("Fit to screen", onFit) { Text(if (short) "Fit" else "Fit to screen", color = sty.ink, maxLines = 1, style = MaterialTheme.typography.labelLarge) }
        ZoomPillButton("Overview", onOverview) { Text(if (short) "All" else "Overview", color = sty.ink, maxLines = 1, style = MaterialTheme.typography.labelLarge) }
        if (onFull != null) ZoomPillButton("Full screen", onFull, 8.dp) { SvgIcon(Icons24.FULL, sty.ink) }
    }
}

/** A button in the zoom pill, rounded like the pill (14 less the 4 around it) so the corners run in step. */
@Composable
private fun ZoomPillButton(label: String, onClick: () -> Unit, pad: androidx.compose.ui.unit.Dp = 12.dp, content: @Composable () -> Unit) {
    Box(
        Modifier.heightIn(min = 36.dp).clip(ZoomButtonShape).background(LocalSty.current.surface.copy(alpha = 0.55f))
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick).semantics(mergeDescendants = true) { contentDescription = label }.padding(horizontal = pad),
        contentAlignment = Alignment.Center,
    ) { content() }
}

private val ZoomButtonShape = SquircleShape(10.dp)

/** The page bar. It reads the pages and the page in view itself, so those changing redoes only this. */
@Composable
private fun PageBarHost(pagesState: androidx.compose.runtime.State<List<PageModel>>, hereState: androidx.compose.runtime.State<PageModel?>, infinite: Boolean, canvas: InkCanvasView?) {
    val pages = pagesState.value
    val cells = (if (infinite) listOfNotNull(canvas?.workPage) else pages).map { MapCell(it.page.col, it.page.row, PageSizes.isLandscape(it.page)) }
    if (cells.size <= 1) return
    val index = pages.indexOf(hereState.value).coerceAtLeast(0)
    PageBar(
        cells, index,
        onPick = { i -> pages.getOrNull(i)?.let { canvas?.showPage(it) } },
        onPrev = { pages.getOrNull(index - 1)?.let { canvas?.showPage(it) } },
        onNext = { pages.getOrNull(index + 1)?.let { canvas?.showPage(it) } },
        onAll = { canvas?.overview() },
    )
}

/** A row in a popout with an icon in front, for choices that are not a setting. */
@Composable
private fun PopIconRow(text: String, icon: String, enabled: Boolean = true, onClick: () -> Unit) {
    val sty = LocalSty.current
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).heightIn(min = 48.dp).clip(StyShapes.Md).clickable(enabled = enabled, onClick = onClick).padding(horizontal = 12.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(Modifier.alpha(if (enabled) 1f else 0.4f)) { SvgIcon(icon, sty.ink, 22.dp) }
        Text(text, color = if (enabled) sty.ink else sty.inkMuted, fontSize = 14.sp)
    }
}


/** The page editor on [note]'s cover (a page of its own, 3:4), saved to the note about once a second while it changes and on the way out. */
@Composable
private fun CoverEditor(note: NoteFile, settings: AppSettings, shelf: ClipShelf, vault: Vault, covers: CoverControls, onClose: () -> Unit) {
    val page = remember(note) { note.cover ?: CoverPage.blank() }
    val stand = remember(note) { NoteFile("Cover", FileKind.INK, Notebook(page), 0, 0) } // the editor shows a note: this one holds just the cover page
    fun save() { try { vault.writeCover(note, page) } catch (e: Exception) { android.util.Log.e("Cover", "not saved", e) } }
    androidx.compose.runtime.LaunchedEffect(page) {
        var seen = page.revision
        while (true) { kotlinx.coroutines.delay(1000); if (page.revision != seen) { seen = page.revision; save() } }
    }
    androidx.compose.runtime.DisposableEffect(page) { onDispose { save() } }
    Surface(Modifier.fillMaxSize(), color = LocalSty.current.surface) {
        InkScreen(stand, settings, shelf, vault, {}, cover = CoverEdit(note, covers), onLibrary = onClose)
    }
}

/** Keeps the content composed but, while [shown] is false, leaves it unplaced: it is then neither drawn nor reached by touches. */
internal fun Modifier.shownOnlyIf(shown: Boolean): Modifier = layout { m, c ->
    val p = m.measure(c)
    layout(p.width, p.height) { if (shown) p.place(0, 0) }
}

/** Hides the navigation bar (and a tablet's taskbar) for a full-screen app; a swipe from the edge shows it briefly. */
fun android.app.Activity.hideSystemNav() {
    androidx.core.view.WindowCompat.getInsetsController(window, window.decorView).apply {
        systemBarsBehavior = androidx.core.view.WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        hide(androidx.core.view.WindowInsetsCompat.Type.navigationBars())
    }
}
