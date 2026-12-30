package app.styli.ink

import java.io.File
import java.io.FileOutputStream
import java.io.IOException

/**
 * The Tabularium on disk: plain folders and files that any app or computer can read and copy.
 *
 *   <root>/<Folder>/.folder.json                  name, colour, pinned
 *   <root>/<Folder>/<File>.ink/note.json          what belongs to the note, and syncs: title, kind, made
 *   <root>/<Folder>/<File>.ink/file.json          what is this device's: opened, pinned (and name, kind, created, for an older app)
 *   <root>/<Folder>/<Name>.md                     a Markdown file: a plain file, exactly the text; its pin and opened time are in
 *                                                 the folder's .folder.json ("files"), and the root's own .folder.json
 *   <root>/.trash/<time>-<Name>.mdnote/           a trashed Markdown file: the .md and a trash.json
 *   <root>/<Folder>/<File>.ink/page-001-<random>.stylog  one ink log per page (see InkLog.kt)
 *   <root>/<Folder>/<File>.ink/pictures/          the picked file of each picture, named <sha256>.<ext>
 *   <root>/<Folder>/<File>.ink/.deleted/          page logs of deleted pages (never erased)
 *   <root>/.trash/<time>-<File>.ink/              a deleted file, with trash.json (where it came from, when)
 *   <root>/.styli/seq                             the next event number for this device
 *
 * Folders and notes are made, renamed, moved, trashed and restored on disk the moment the [Library] asks (see [Store]);
 * [autosave] writes the rest as it changes: new ink, and the small info files. Nothing is ever deleted except what the
 * user chose "delete for good" on. No Android in here, so it is tested on the JVM.
 */
class Vault(val root: File, private val device: String = newWriter(), private val clock: () -> Long = System::currentTimeMillis) {
    /** Shared with the sync core, which changes the notebooks' folders too. */
    val lock = NotebookLock(root)
    /** Called when a note the core may be waiting for was let go of. */
    var onLetGo: () -> Unit = {}
    private var skipped = false // the last [autosave] left something for the core's sake
    private val meta = File(root, ".styli")
    private val trashDir = File(root, ".trash")
    private val written = HashMap<File, String>() // the last text written to each small file, so unchanged ones are not rewritten
    private var seq = readSeq()
    // Ink is appended to the logs by one background thread, so the fsync never stops the screen. [sending] (UI thread only) holds,
    // per page, the events handed to it but not yet confirmed; they stay in the page's log until the write succeeds, and a failed
    // write simply sends them again. Anything else that touches the files (a full [save], clips, copying) calls [flush] first.
    private val writer = java.util.concurrent.Executors.newSingleThreadExecutor { r -> Thread(r, "vault-writer").apply { isDaemon = true } }
    private val done = java.util.concurrent.ConcurrentLinkedQueue<() -> Unit>() // run on the UI thread by [drain]
    private val failures = java.util.concurrent.ConcurrentLinkedQueue<String>()
    private val sending = java.util.IdentityHashMap<PageModel, MutableSet<Ev>>()
    private val creating = HashSet<File>() // logs handed over to be created, so a second batch appends instead of creating again
    private val aside = java.util.Collections.newSetFromMap(java.util.IdentityHashMap<PageModel, Boolean>()) // pages whose log was moved to .deleted
    internal var beforeWrite: (() -> Unit)? = null // for tests: runs on the writer thread before each write

    /** Waits for the background writes to finish, then settles them. Returns what went wrong, in plain words. */
    fun flush(waitMs: Long = Long.MAX_VALUE): List<String> {
        try { writer.submit {}.get(waitMs, java.util.concurrent.TimeUnit.MILLISECONDS) } catch (_: java.util.concurrent.TimeoutException) { } // they go on, and their events stay in the log until then
        return drain()
    }

    /** Waits for the writes handed over so far, and settles nothing: for any thread. */
    fun awaitWrites() { writer.submit {}.get() }

    private fun drain(): List<String> {
        while (true) done.poll()?.invoke() ?: break
        return generateSequence { failures.poll() }.toList().also { if (it.isNotEmpty()) retryAll = true } // a failed write: look at every note again
    }

    // [autosave] saves only what changed: each folder (its list of children) and each note has its own fingerprint, remembered here.
    private val savedFolder = java.util.IdentityHashMap<Folder, Int>()
    private val savedNote = java.util.IdentityHashMap<NoteFile, Int>()
    private var savedClips: Pair<ClipShelf, Int>? = null
    private var savedCovers: Pair<CoverShelf, Int>? = null
    private var retryAll = false // after a failed write: look at every note again

    /** Things that went wrong on the last [load] or [save], in plain words. */
    var problems: List<String> = emptyList()
        private set

    // ---- Loading ----

    /**
     * Reads the vault into a library. With [pages] every note's ink is read too, and a note whose ink cannot be read is
     * left out (alone on disk) and reported in [problems]. Without, only the folders and the small info files are read,
     * which is quick; the app then reads each note's pages in the background ([readPages], [attachPages]).
     */
    fun load(pages: Boolean = true): Library {
        val lib = Library(clock)
        val found = ArrayList<String>()
        loadFolder(lib.root, root, found, pages, readInfo(File(root, ".folder.json")))
        trashDir.listFiles()?.filter { it.isDirectory }?.sortedBy { it.name }?.forEach { d ->
            val m = readMeta(File(d, "trash.json")) ?: return@forEach
            if (d.name.endsWith(MDNOTE)) {
                val inner = d.listFiles()?.firstOrNull(::isMd) ?: return@forEach
                val file = NoteFile(m["name"] as? String ?: inner.name.dropLast(3), FileKind.MARKDOWN, null, (m["created"] as? Long) ?: inner.lastModified(), (m["opened"] as? Long) ?: inner.lastModified(), m["pinned"] == true)
                file.disk = d; file.modified = inner.lastModified()
                lib.trash.add(Trashed(file, (m["from"] as? List<*>)?.filterIsInstance<String>() ?: emptyList(), (m["at"] as? Long) ?: 0L))
                return@forEach
            }
            loadFile(d, found, pages)?.let { f -> lib.trash.add(Trashed(f, (m["from"] as? List<*>)?.filterIsInstance<String>() ?: emptyList(), (m["at"] as? Long) ?: 0L)) }
        }
        problems = found
        attach(lib)
        return lib
    }

    private fun loadFolder(f: Folder, dir: File, found: MutableList<String>, pages: Boolean, info: Map<String, Any?>?) {
        loadMarkdown(f, dir, info)
        for (d in dir.listFiles()?.sortedBy { it.name.lowercase() } ?: emptyList()) {
            if (!d.isDirectory || d.name.startsWith(".")) continue
            if (d.name.endsWith(".ink")) { loadFile(d, found, pages)?.let { f.files.add(it) }; continue }
            // Remember what the info file says, so a save after launch does not rewrite it when nothing changed.
            val m = readInfo(File(d, ".folder.json"))
            val child = Folder(nameOf(d, "", m), (m?.get("color") as? Long)?.toInt())
            child.pinned = m?.get("pinned") == true
            child.parent = f; child.disk = d
            f.folders.add(child)
            loadFolder(child, d, found, pages, m)
        }
    }

    /** The plain `.md` files in [dir], with their pin, created and opened times from the folder's info file ([info]). */
    private fun loadMarkdown(f: Folder, dir: File, info: Map<String, Any?>?) {
        val details = info?.get("files") as? Map<*, *>
        for (x in dir.listFiles()?.filter(::isMd)?.sortedBy { it.name.lowercase() } ?: emptyList()) {
            val e = details?.get(x.name) as? Map<*, *>
            val file = NoteFile(x.name.dropLast(3), FileKind.MARKDOWN, null, (e?.get("created") as? Long) ?: x.lastModified(), (e?.get("opened") as? Long) ?: x.lastModified(), e?.get("pinned") == true)
            file.disk = x; file.modified = x.lastModified()
            f.files.add(file)
        }
    }

    private fun loadFile(d: File, found: MutableList<String>, pages: Boolean): NoteFile? {
        if (!isNote(d)) return null
        val read = if (pages) try { readPages(d) } catch (e: IOException) { found.add(e.message ?: d.name); return null } else null
        val m = noteInfo(d)
        val file = NoteFile(
            nameOf(d, ".ink", m), if (m?.get("kind") == "pdf") FileKind.PDF else FileKind.INK, null,
            (m?.get("created") as? Long) ?: clock(), (m?.get("opened") as? Long) ?: (m?.get("created") as? Long) ?: clock(), m?.get("pinned") == true,
        )
        file.dated = m?.get("created") is Long
        file.disk = d
        file.contested = contested(d)
        file.view = readInfo(File(d, "view.json"))
        read?.let { hand(file, it) }
        return file
    }

    /** A note's pages as read from disk, not yet handed to its [NoteFile]. */
    class Pages internal constructor(internal val notebook: Notebook, internal val names: List<Pair<String, PageModel>>, internal val cover: PageModel? = null, internal val blank: PageModel? = null)

    /**
     * Reads the pages (and pictures) of the note in [dir]. It makes only new objects and touches nothing shared, so it may
     * run on a background thread. Throws, in plain words, if a page cannot be read.
     */
    fun readPages(dir: File): Pages {
        val names = dir.listFiles { x -> x.isFile && PAGE.matches(x.name) }?.map { it.name }?.sorted().orEmpty()
        if (names.isEmpty()) { // every page was deleted: a blank one to write on, not saved until the note is opened (see [waits])
            if (!isNote(dir)) throw IOException("${dir.name} is not there any more")
            val blank = PageModel()
            return Pages(Notebook(blank), emptyList(), readCover(dir), blank)
        }
        val pages = names.map { n ->
            try { n to InkLogReader.read(File(dir, n).readBytes()).page }
            catch (e: Exception) { throw IOException("${dir.name}/$n could not be read (${e.message}); it is left as it is") }
        }
        val nb = Notebook(pages[0].second)
        // A page alone in its cell keeps it; one whose cell is taken is placed after, so it cannot push another out of its own.
        val cells = HashSet<Pair<Int, Int>>()
        val (own, clash) = pages.partition { cells.add(it.second.page.col to it.second.page.row) }
        (own.drop(1) + clash).forEach { nb.adopt(it.second) }
        File(dir, PICTURES.trimEnd('/')).listFiles()?.filter { it.isFile && !it.name.startsWith(".") }?.forEach { nb.pictureFiles.put(it.readBytes()) }
        return Pages(nb, pages, readCover(dir))
    }

    /**
     * Hands pages read by [readPages] from [dir] to [file] (on the UI thread). False if they no longer fit, because the
     * note moved while they were read or already has pages: read it again.
     */
    fun attachPages(file: NoteFile, dir: File, pages: Pages, stamp: Int = file.stamp): Boolean {
        if (file.disk != dir || file.notebook != null || file.stamp != stamp) return false
        // A note that was saved stays saved: its pages arriving is not a change to write.
        val clean = savedNote[file]?.let { it == noteFingerprint(file, view = true) || it == noteFingerprint(file, view = false) } == true
        val withView = savedNote[file] == noteFingerprint(file, view = true)
        hand(file, pages)
        if (clean) savedNote[file] = noteFingerprint(file, view = withView)
        return true
    }

    /** The pages of [file], read from [dir], could not be read: it is marked so it is never written. Ignored if it moved meanwhile. */
    fun pagesFailed(file: NoteFile, dir: File, why: String?) {
        if (file.disk == dir && file.notebook == null) file.loadError = why ?: "its pages could not be read"
    }

    private fun hand(file: NoteFile, pages: Pages) {
        file.notebook = pages.notebook
        pages.names.forEach { (n, p) -> file.pageNames[p] = n }
        file.blank = pages.blank
        if (file.cover == null) file.cover = pages.cover
    }

    /** Reads a small info file, remembering its text so a save that would write the same text leaves it alone. */
    private fun readInfo(f: File): Map<String, Any?>? {
        val text = try { if (f.isFile) f.readText() else null } catch (_: Exception) { null } ?: return null
        written[f] = text
        return try { MiniJson.parse(text) } catch (_: Exception) { null }
    }

    /** True for a notebook's folder: one with a page, or with none left but what says it is a note. */
    private fun isNote(d: File) = File(d, NOTE).isFile || File(d, "file.json").isFile || !d.listFiles { x -> x.isFile && PAGE.matches(x.name) }.isNullOrEmpty()

    /** True if the sync kept a log in the notebook [d] in two versions (see ConflictPrefix in the core), or its Markdown has a clash in it. */
    private fun contested(d: File) = d.list()?.any { it.startsWith("conflict-") && it.endsWith(".stylog") } == true || ConvertState.markdownContested(d)

    /** What [d]'s file.json says (null if it has none), with what its note.json says in its place: the note's own name, kind and time. */
    private fun noteInfo(d: File): Map<String, Any?>? {
        val own = readInfo(File(d, "file.json"))
        val note = readInfo(File(d, NOTE)) ?: return own
        return HashMap(own ?: emptyMap()).apply {
            (note["title"] as? String)?.takeIf { it.isNotBlank() }?.let { put("name", it) }
            (note["kind"] as? String)?.let { put("kind", it) }
            (note["made"] as? Long)?.let { put("created", it) }
        }
    }

    /**
     * Writes what belongs to [file] itself, only where it says something else: it syncs, so every write goes to every device.
     * The kind and time never change, a time that is not known is not made up, and fields this app does not know are kept. A
     * file that cannot be read is left alone. Unless the note is being [named], its title stays as long as it shows as it should.
     */
    private fun writeNote(file: NoteFile, dir: File, name: String, named: Boolean) {
        val f = File(dir, NOTE)
        if (!f.isFile) {
            val made = if (file.dated) mapOf("made" to file.created) else emptyMap()
            val preset = file.preset?.let { mapOf("preset" to it) } ?: emptyMap()
            writeMeta(f, mapOf("title" to name, "kind" to (if (file.kind == FileKind.PDF) "pdf" else "ink")) + made + preset)
            return
        }
        val m = readInfo(f) ?: return
        if (if (named) m["title"] == name else nameOf(dir, ".ink", noteInfo(dir)) == name) return
        writeMeta(f, m + ("title" to name))
    }

    /**
     * The name to show for the folder [dir]: what its info file says, unless the folder was renamed outside the app (its name
     * is not the one the app would have given it, with or without a " (2)"), in which case the new name on disk wins.
     */
    private fun nameOf(dir: File, suffix: String, info: Map<String, Any?>?): String {
        val onDisk = dir.name.removeSuffix(suffix)
        val saved = info?.get("name") as? String ?: return onDisk
        if (dir.parentFile == trashDir) return saved // trashed folders are named "<time>-<name>"
        val want = safe(saved)
        return if (onDisk == want || Regex(Regex.escape(want) + " \\(\\d+\\)").matches(onDisk)) saved else onDisk
    }

    private fun readMeta(f: File): Map<String, Any?>? =
        try { if (f.isFile) MiniJson.parse(f.readText()) else null } catch (_: Exception) { null }

    // ---- Saving ----

    /** True if something has changed that is not saved yet. Cheap: it only looks at memory. */
    fun dirty(lib: Library, open: NoteFile? = null): Boolean = retryAll || lib.root.allFolders().any { f ->
        savedFolder[f] != folderFingerprint(f) || f.files.any { !it.missing && savedNote[it] != noteFingerprint(it, view = it !== open) }
    }

    /**
     * The one-second autosave: writes only what changed since the last save. A folder whose list of children changed (a new,
     * renamed, moved or deleted note or folder, a folder's colour or pin) is synced on its own, a note whose own content changed
     * (ink, its name, pin, opened time) is saved on its own. (The trash changes on the spot, see [Store].) Where [open] is
     * scrolled to is left for when it is left. Nothing here walks the disk. Null if there was nothing to save, otherwise
     * what went wrong (empty if nothing did).
     */
    fun autosave(lib: Library, open: NoteFile?): List<String>? {
        val failed = drain()
        if (failed.isNotEmpty()) { problems = failed; return failed } // the events are still in the log: the next call sends them again
        working = lib
        skipped = false
        val dirtyFolders = ArrayList<Folder>()
        val dirtyNotes = java.util.Collections.newSetFromMap(java.util.IdentityHashMap<NoteFile, Boolean>())
        for (f in lib.root.allFolders()) { // a folder before the folders inside it
            if (retryAll || savedFolder[f] != folderFingerprint(f)) dirtyFolders.add(f)
            for (n in f.files) if (!n.missing && (retryAll || savedNote[n] != noteFingerprint(n, view = n !== open))) dirtyNotes.add(n)
        }
        if (dirtyFolders.isEmpty() && dirtyNotes.isEmpty()) { letGo(); return null }
        val found = ArrayList<String>()
        synchronized(lock) { try {
            if (dirtyFolders.isNotEmpty()) { root.mkdirs(); meta.mkdirs(); File(root, ".nomedia").let { if (!it.exists()) it.createNewFile() } }
            val done = java.util.Collections.newSetFromMap(java.util.IdentityHashMap<NoteFile, Boolean>())
            for (f in dirtyFolders) syncChildren(f, if (f === lib.root) root else f.disk ?: continue, dirtyNotes, done, found)
            for (n in dirtyNotes) if (n !in done) n.disk?.let { if (lock.held(it)) skipped = true else syncFile(n, it, found, later = true) }
        } catch (e: IOException) { found.add("could not save: ${e.message}") } }
        problems = found
        if (found.isEmpty() && !skipped) { remember(lib, open); retryAll = false }
        letGo()
        return found
    }

    /** Lets the core have the closed notes that are wholly on disk. An event leaves its page's log only once it is written. */
    private fun letGo() {
        fun written(n: NoteFile, d: File, nb: Notebook) = n.loadError == null && savedNote[n] == noteFingerprint(n) &&
            nb.pages.all { p -> waits(n, p) || p.log.isEmpty() && n.pageNames[p]?.let { File(d, it) }?.let { it !in creating && it.exists() } == true }
        if (lock.letGo { n -> val d = n.disk; val nb = n.notebook; d == null || nb == null || written(n, d, nb) }) onLetGo()
    }

    /** One folder's own children: each in its place, with its info file; the folders inside are synced if they changed. */
    private fun syncChildren(f: Folder, dir: File, dirtyNotes: Set<NoteFile>, done: MutableSet<NoteFile>, found: MutableList<String>) {
        if (f !== working?.root && !dir.isDirectory) return // taken away outside the app: never made again behind the person's back (see [rescan])
        val used = HashSet<String>()
        for (c in f.folders) {
            val want = pick(dir, safe(c.name), "", c.disk, used)
            if (want != c.disk && c.disk?.let(lock::held) == true) { skipped = true; continue }
            c.disk = place(c.disk, want) { old, new -> shift(c, old, new) }
            writeMeta(File(want, ".folder.json"), folderMeta(c))
        }
        for (file in f.files) {
            if (file.missing) continue
            if (file.kind == FileKind.MARKDOWN) { file.disk = placeMarkdown(file, dir, safe(file.name), used); continue }
            val want = pick(dir, safe(file.name), ".ink", file.disk, used)
            if (lock.held(want) || file.disk?.let(lock::held) == true) { skipped = true; done.add(file); continue }
            if (file.disk == null) lock.made(file)
            file.disk = place(file.disk, want) { old, new -> shiftFile(file, old, new) }
            if (file in dirtyNotes) { syncFile(file, want, found, later = true); done.add(file) }
        }
        // The Markdown files' details live in their folder's own info file (the root's too).
        if (f === working?.root) writeRootMeta(f) else if (f.files.any { it.kind == FileKind.MARKDOWN }) writeMeta(File(dir, ".folder.json"), folderMeta(f))
    }

    /** What was saved, as of now: each folder's and note's fingerprint ([open]'s scroll position left out). */
    private fun remember(lib: Library, open: NoteFile?) {
        savedFolder.clear(); savedNote.clear()
        for (f in lib.root.allFolders()) {
            savedFolder[f] = folderFingerprint(f)
            for (n in f.files) savedNote[n] = noteFingerprint(n, view = n !== open)
        }
    }

    /**
     * Saves everything not saved yet, scroll positions included, and waits until it is on disk: for leaving the app, and
     * before anything that copies the files. Anything that fails is listed in [problems] and tried again next time. With [waitMs]
     * it waits at most that long, twice; what is left is written after it.
     */
    fun save(lib: Library, waitMs: Long = Long.MAX_VALUE): List<String> {
        flush(waitMs) // a write that failed earlier is sent again by the autosave below
        val found = ArrayList(autosave(lib, null) ?: emptyList())
        found.addAll(flush(waitMs))
        problems = found
        if (found.isEmpty()) { if (!skipped) remember(lib, null); letGo() } // a page whose write is confirmed has an empty log now
        return found
    }

    /** One file's folder: its small info file, its pages, and no trace of having been in the trash. */
    private fun syncFile(file: NoteFile, dir: File, found: MutableList<String>, later: Boolean = false) {
        if (file.kind == FileKind.MARKDOWN) return // plain text, written by the editor; only its details are kept here (see [folderMeta])
        if (file.notebook != null && file.loadError != null) return // changed outside the app while it had newer ink: left exactly as the disk has it
        if (dir.parentFile != trashDir) File(dir, "trash.json").delete() // in the trash it must stay: without it the file is not listed there
        writeMeta(File(dir, "file.json"), fileMeta(file, file.name))
        writeNote(file, dir, file.name, named = false)
        file.view?.let { writeMeta(File(dir, "view.json"), it) }
        val nb = file.notebook ?: return
        val live = nb.pages
        val gone = File(dir, ".deleted")
        for (p in live) {
            if (waits(file, p)) continue
            // In the background pass, a page with nothing to send is already on disk: skip its file checks (slow on shared storage).
            // A page whose log was moved aside (deleted, then brought back by an undo) is never skipped: its file has to come back.
            if (later && p in file.pageNames && p !in aside && p.log.all { it in (sending[p] ?: emptySet<Ev>()) }) continue
            val name = file.pageNames.getOrPut(p) { nextPageName(dir, file) }
            val inGone = File(gone, name)
            if (inGone.exists() && !File(dir, name).exists()) { // a deleted page was brought back
                if (!inGone.renameTo(File(dir, name))) throw IOException("could not bring back ${inGone.name}")
            }
            aside.remove(p)
            try { writePictures(nb, p, dir); if (later) writePageLater(file, p, File(dir, name)) else writePage(file, p, File(dir, name)) } catch (e: Exception) { found.add("${file.name}: ${e.message}") }
        }
        for ((p, name) in file.pageNames.entries.toList()) {
            if (live.any { it === p }) continue
            val from = File(dir, name)
            if (from.exists()) { flush(); gone.mkdirs(); if (!from.renameTo(File(gone, name))) throw IOException("could not move $name aside"); aside.add(p) }
            // a deleted page keeps its name, so undoing the delete finds its file again
        }
    }

    /** True for the blank page shown in a note with none, until the note is opened or it is written on: or each device would add one. */
    private fun waits(file: NoteFile, p: PageModel) = p === file.blank && p !in file.pageNames && p.log.isEmpty() && !lock.isOpen(file)

    /** Writes the files of the pictures on [p] (and any in its unsaved events) that are not on disk yet, before the log that names them. */
    private fun writePictures(nb: Notebook, p: PageModel, dir: File) {
        val live = p.pictures.map { it.id }.toSet()
        val pics = p.pictures + p.log.filterIsInstance<Ev.PictureSet>().map { it.picture }
        for (pic in pics) {
            val target = pictureFile(dir, pic.file) ?: throw IOException("the picture ${pic.file} has a name that is not allowed")
            if (target.exists()) continue
            val bytes = nb.pictureFiles.get(pic.sha)
            if (bytes == null) { if (pic.id in live) throw IOException("the picture ${pic.file} has lost its file"); continue }
            target.parentFile.mkdirs()
            atomicWrite(target, bytes)
        }
    }

    /** The file of the picture [name] in [dir]'s pictures folder, or null if the name would land anywhere else. */
    private fun pictureFile(dir: File, name: String): File? {
        val pics = File(dir, PICTURES.trimEnd('/'))
        val f = File(pics, name)
        return f.takeIf { name.isNotEmpty() && it.canonicalFile.parentFile == pics.canonicalFile }
    }

    private fun nextPageName(dir: File, file: NoteFile): String {
        val taken = HashSet<String>(file.pageNames.values)
        File(dir, ".deleted").list()?.let { taken.addAll(it) }
        dir.list()?.let { taken.addAll(it) }
        val numbers = taken.mapNotNull { PAGE.matchEntire(it)?.groupValues?.get(1)?.toIntOrNull() }.toSet()
        // The number keeps the order the pages were made in; the random part keeps two devices that each add one while offline apart.
        return "page-%03d-%s.stylog".format(generateSequence(1) { it + 1 }.first { it !in numbers }, newWriter())
    }

    /**
     * Adds whole records to the end of a log. A record that a crash cut short is taken off first: written after it, the new ones
     * could not be read, and neither could the note. A write that fails is taken back, so trying again cannot write them twice.
     */
    private fun append(log: File, bytes: ByteArray) = java.io.RandomAccessFile(log, "rw").use { f ->
        val whole = InkLogReader.wholeLength(f)
        try { f.setLength(whole); f.seek(whole); f.write(bytes); f.fd.sync() }
        catch (e: IOException) { try { f.setLength(whole) } catch (_: IOException) {}; throw e }
    }

    /** Appends the page's new events to its log (the whole log, with a header, if it is new). */
    private fun writePage(file: NoteFile, p: PageModel, target: File) {
        val events = p.log.toList()
        val exists = target.exists()
        if (exists && events.isEmpty()) return
        val w = InkLogWriter(device, seq, clock)
        val bytes = if (exists) w.encode(events) else w.header() + w.encode(listOf(Ev.PageChanged(p.page)) + events)
        // The numbers are reserved first: a crash can skip some but never use one twice.
        writeSeq(w.nextSeq); seq = w.nextSeq
        if (exists) append(target, bytes) else atomicWrite(target, bytes)
        p.log.removeAll(events.toSet())
    }

    /** Like [writePage], but the encoding is done here and the writing is left to the background thread (see [writer]). */
    private fun writePageLater(file: NoteFile, p: PageModel, target: File) {
        val mine = sending.getOrPut(p) { java.util.Collections.newSetFromMap(java.util.IdentityHashMap()) }
        val events = p.log.filter { it !in mine }
        val exists = target.exists() || target in creating
        if (exists && events.isEmpty()) return
        val w = InkLogWriter(device, seq, clock)
        val bytes = if (exists) w.encode(events) else w.header() + w.encode(listOf(Ev.PageChanged(p.page)) + events)
        val next = w.nextSeq
        seq = next // the numbers are reserved now; the file on disk catches up in the job, before the log
        mine.addAll(events)
        val sent = java.util.Collections.newSetFromMap(java.util.IdentityHashMap<Ev, Boolean>()).apply { addAll(events) }
        if (!exists) creating.add(target)
        val created = !exists
        writer.execute {
            try {
                beforeWrite?.invoke()
                if (exists && !target.exists()) throw IOException("${target.name} is missing") // its creation failed: the events go round again
                writeSeq(next)
                if (exists) append(target, bytes) else atomicWrite(target, bytes)
                done.add { mine.removeAll(sent); p.log.removeAll { it in sent }; if (created) creating.remove(target) }
            } catch (e: Exception) {
                failures.add("${file.name}: ${e.message}")
                done.add { mine.removeAll(sent); if (created) creating.remove(target) }
            }
        }
    }

    /** Deletes a file the user chose to delete for good. Only ever inside the trash folder. */
    private fun removeFromTrash(f: NoteFile, found: MutableList<String>): Boolean {
        val d = f.disk ?: return true
        if (d.parentFile != trashDir) { found.add("will not delete ${d.name}: it is not in the trash"); return false }
        if (!d.deleteRecursively()) { found.add("could not delete ${d.name}"); return false }
        written.keys.removeAll { it.path.startsWith(d.path) }
        f.disk = null
        return true
    }

    /** Removes the (empty) directory of a folder that was deleted; its files are in the trash by now. */
    private fun removeFolder(f: Folder): Boolean {
        val d = f.disk ?: return true
        File(d, ".folder.json").delete(); written.remove(File(d, ".folder.json"))
        return !d.exists() || d.delete() || (d.list()?.isNotEmpty() == true) // not empty: leave it, it holds something not ours
    }

    private fun fileMeta(file: NoteFile, name: String) = mapOf("name" to name, "kind" to (if (file.kind == FileKind.PDF) "pdf" else "ink"), "created" to file.created, "opened" to file.opened, "pinned" to file.pinned)

    // ---- Changes made on the spot ----
    // Renaming, moving, making, deleting and restoring happen on disk the moment they are asked for (see [Store]); the
    // [Library] changes only once the disk has. Each step that can fail comes before the one that cannot be undone, so a
    // refusal leaves things as they were and a crash in between leaves something that still loads. [autosave] then only
    // writes the small info files and ink, and finds the folders already in place.

    /** Makes [lib]'s changes happen here on the spot. [load] does this; a library made in memory can be attached later. */
    fun attach(lib: Library) {
        working = lib; lib.store = store; remember(lib, null)
        // A note from before there was a note.json gets one, so its kind and time reach the other devices with it.
        for ((_, n) in lib.root.allFiles()) if (n.kind != FileKind.MARKDOWN && n.disk?.let { !File(it, NOTE).isFile } == true) savedNote.remove(n)
    }

    private val settleFolders = ArrayList<Folder>()
    private var settleOk = true

    private fun dirOf(f: Folder): File =
        if (f === working?.root) root else f.disk ?: throw IOException("the folder \"${f.name}\" is not saved yet")

    /** The sync core's trash, once the app has one (set by the screen). Synced notes are deleted through it. */
    @Volatile var coreTrash: CoreTrash? = null
    private val coreIds = java.util.Collections.synchronizedMap(java.util.IdentityHashMap<NoteFile, String>()) // trashed files that live in the core's trash
    private val restored = java.util.Collections.synchronizedMap(java.util.IdentityHashMap<NoteFile, String>()) // put back by the core, waiting for [Store.fileAt]
    private val purged = java.util.Collections.synchronizedSet(java.util.Collections.newSetFromMap(java.util.IdentityHashMap<NoteFile, Boolean>())) // deleted for good by the core, waiting for [Store.purge]
    private val cleared = java.util.Collections.synchronizedMap(java.util.IdentityHashMap<NoteFile, String>()) // files [Store.prepareDelete] moved to the core's trash, waiting for [Store.toTrash]

    private fun rel(f: File): String = f.relativeTo(root).invariantSeparatorsPath

    /** Makes [lib]'s trash agree with the core's: notes it holds that the list lacks are added (a delete that came from the atrium), notes it no longer holds are dropped. UI thread. Returns whether anything changed. */
    fun applyCoreTrash(lib: Library, entries: List<CoreTrashed>): Boolean {
        val ids = entries.map { it.id }.toSet()
        val had = lib.trash.mapNotNull { it.coreId }.toSet()
        val gone = lib.trash.filter { it.coreId != null && it.coreId !in ids }
        lib.trash.removeAll(gone.toSet()); gone.forEach { coreIds.remove(it.file) }
        for (e in entries.filter { it.id !in had }) {
            val file = if (e.dir == null) NoteFile(e.name.removeSuffix(".md"), FileKind.MARKDOWN, null, e.deletedAt, e.deletedAt)
                else loadFile(File(root, e.dir), ArrayList(), false) ?: NoteFile(e.name.removeSuffix(".ink"), FileKind.INK, null, e.deletedAt, e.deletedAt).also { it.dated = false }
            coreIds[file] = e.id
            lib.trash.add(Trashed(file, e.folder.split('/').filter { it.isNotEmpty() && it != "." }, e.deletedAt, e.id, e.stillOnAtrium))
        }
        return gone.isNotEmpty() || entries.any { it.id !in had }
    }

    /** Drops what is in memory of [n]'s pages, to be read again from the disk. */
    private fun unread(n: NoteFile) {
        n.notebook = null; n.pageNames.clear(); n.loadError = null; n.cover = null; n.coverStamp.intValue++; n.stamp++
    }

    private val store = object : Store {
        override fun saveAll() { working?.let { save(it) } }

        override fun prepareDelete(file: NoteFile, scope: DeleteScope) {
            val d = file.disk; val core = coreTrash
            val id = if (core != null && d != null && d.exists()) core.idFor(rel(d)) else null
            if (id == null) { if (scope == DeleteScope.EVERYWHERE) throw IOException("it does not sync, so it can only be deleted from this device"); return }
            if (scope == DeleteScope.EVERYWHERE) core!!.deleteEverywhere(id) else core!!.clearHere(id)
            cleared[file] = id
        }
        override fun prepareRestore(file: NoteFile) {
            val id = coreIds[file] ?: return
            restored[file] = (coreTrash ?: throw IOException("sync is not available, so \"${file.name}\" cannot be brought back yet")).restore(id)
        }
        override fun preparePurge(file: NoteFile) {
            val id = coreIds[file] ?: return
            (coreTrash ?: throw IOException("sync is not available, so \"${file.name}\" cannot be deleted for good yet")).forever(id)
            coreIds.remove(file); purged.add(file)
        }

        override fun begin(folders: List<Folder>, trash: Boolean) {
            settleFolders.clear(); settleOk = true
            // Only what was saved before the change can be marked saved after it: anything else still waits for [autosave].
            folders.filterTo(settleFolders) { savedFolder[it] == folderFingerprint(it) }
        }

        override fun settled() {
            if (settleOk) settleFolders.forEach { savedFolder[it] = folderFingerprint(it) }
            settleFolders.clear()
        }

        override fun folderAt(f: Folder, to: Folder, name: String): Unit = synchronized(lock) {
            lock.check(f.disk)
            val dir = dirOf(to)
            flush() // nothing may still be on its way into the old place
            val fresh = f.disk == null
            f.disk = place(f.disk, pick(dir, safe(name), "", f.disk, HashSet())) { old, new -> shift(f, old, new) }
            if (fresh) settleFolders.add(f) // new and empty: nothing in it to write
            try { writeMeta(File(f.disk, ".folder.json"), folderMeta(f).plus("name" to name)) }
            catch (_: IOException) { settleOk = false } // the move happened; [autosave] writes the info file again
        }

        override fun fileAt(file: NoteFile, to: Folder, name: String): Unit = synchronized(lock) {
            if (file.kind != FileKind.MARKDOWN && file in coreIds) {
                // The core put it back where it was (prepareRestore). Not touched here, since the core may have it again by now: a
                // different name or folder is seen to by [autosave], once the folder is free.
                val path = restored.remove(file) ?: throw IOException("it is in the sync core's trash")
                coreIds.remove(file)
                file.disk = File(root, path); file.missing = false
                unread(file)
                savedNote.remove(file); settleOk = false
                return@synchronized
            }
            lock.check(file.disk)
            val dir = dirOf(to)
            flush()
            if (file.kind == FileKind.MARKDOWN) {
                restored.remove(file)?.let { path -> // the core put it back (prepareRestore); a different name is made below
                    coreIds.remove(file); file.disk = File(root, path); file.modified = file.disk!!.lastModified()
                }
                if (file in coreIds) throw IOException("it is in the sync core's trash") // never made again empty
                file.disk = placeMarkdown(file, dir, safe(name), HashSet()); settleOk = false; return@synchronized } // its details follow in the folders' info files: not settled, so [autosave] writes them
            val was = file.disk
            val want = pick(dir, safe(name), ".ink", was, HashSet())
            lock.check(want) // the core may be about to make it
            if (was == null) lock.made(file)
            file.disk = place(was, want) { old, new -> shiftFile(file, old, new) }
            File(file.disk, "trash.json").delete() // out of the trash (if it was in it)
            try { writeMeta(File(file.disk, "file.json"), fileMeta(file, name)); writeNote(file, file.disk!!, name, named = true) } catch (_: IOException) { settleOk = false }
        }

        override fun toTrash(file: NoteFile, from: List<String>, at: Long, scope: DeleteScope): String? = synchronized(lock) {
            // A synced note goes through the core's trash, because the sync's delete markers come from it: the core has already taken it
            // (prepareDelete). Anything the core does not track keeps the app's own trash.
            cleared.remove(file)?.let { id -> coreIds[file] = id; file.disk = null; settleOk = false; return@synchronized id }
            lock.check(file.disk)
            flush()
            val d = file.disk ?: throw IOException("\"${file.name}\" is not saved yet; try again in a moment") // autosave makes it within a second
            if (file.kind == FileKind.MARKDOWN) {
                file.disk = trashMarkdown(file, d, from, at); settleOk = false; return@synchronized null
            }
            val found = ArrayList<String>()
            syncFile(file, d, found) // its ink so far goes with it
            if (found.isNotEmpty()) throw IOException(found.first())
            // The note in its folder with a trash.json still loads as a note; in the trash without one it would not be listed.
            val mark = File(d, "trash.json")
            writeMeta(mark, mapOf("from" to from, "at" to at))
            trashDir.mkdirs()
            try { file.disk = place(d, pick(trashDir, "$at-${safe(file.name)}", ".ink", d, HashSet())) { old, new -> shiftFile(file, old, new) } }
            catch (e: IOException) { mark.delete(); written.remove(mark); throw e }
            null
        }

        override fun removeFolder(f: Folder) { this@Vault.removeFolder(f) }

        override fun purge(file: NoteFile) {
            flush()
            if (purged.remove(file)) return // the core deleted it (preparePurge)
            if (file in coreIds) throw IOException("it is in the sync core's trash")
            val found = ArrayList<String>()
            if (!removeFromTrash(file, found)) throw IOException(found.firstOrNull() ?: "could not delete ${file.name}")
        }
    }

    // ---- Changes made outside the app ----
    // Another app or a computer may change the folder while this one is in the background. On coming back, [rescan] compares
    // the disk with the library and changes only the library in memory: it never writes, moves or deletes a file. A note
    // whose folder is gone stays, marked missing and never written, until the person [putBack]s it or forgets it.

    /** What [look] found: a signature (names, sizes, times) of every folder's info file and every note, and the ones too fresh to trust. */
    class Seen(val sig: Map<File, String>, val fresh: Set<File>)

    /** The signatures from the last [mark] (null until then, or while it is running): what the disk looked like when the app was left. */
    @Volatile var baseline: Map<File, String>? = null

    /** A file modified more recently than this (ms) may be half written, so it is left for the next scan. */
    internal var settleMs = 2000L

    /** Walks the disk and reads nothing but names and times. Safe on any thread. */
    fun look(): Seen {
        val sig = HashMap<File, String>(); val fresh = HashSet<File>()
        val cutoff = System.currentTimeMillis() - settleMs
        fun stat(f: File, into: StringBuilder, d: File) { if (f.isFile) { into.append(f.name).append(':').append(f.length()).append(':').append(f.lastModified()).append(';'); if (f.lastModified() > cutoff) fresh.add(d) } }
        fun walk(dir: File) {
            val kids = dir.listFiles() ?: return
            val own = StringBuilder().also { stat(File(dir, ".folder.json"), it, dir) }
            sig[dir] = own.toString()
            for (d in kids) {
                if (isMd(d)) { sig[d] = "${d.length()}:${d.lastModified()}"; if (d.lastModified() > cutoff) fresh.add(d); continue }
                if (!d.isDirectory || d.name.startsWith(".")) continue
                if (!d.name.endsWith(".ink")) { walk(d); continue }
                val pages = d.listFiles { x -> x.isFile && PAGE.matches(x.name) }?.sortedBy { it.name } ?: continue
                if (!isNote(d)) continue
                val s = StringBuilder().also { stat(File(d, "file.json"), it, d); stat(File(d, NOTE), it, d) }
                pages.forEach { stat(it, s, d) }
                sig[d] = s.toString()
            }
        }
        walk(root)
        return Seen(sig, fresh)
    }

    /** Remembers what the disk looks like now (call on a background thread after [save], when the app is left). */
    fun mark() { baseline = look().let { s -> s.sig.filterKeys { it !in s.fresh } } }

    class Rescanned(
        var changed: Boolean = false, var pending: Boolean = false, val reloaded: MutableList<NoteFile> = ArrayList(),
        val conflicts: MutableList<NoteFile> = ArrayList(), // newer ink here that could not be saved as a copy: kept in memory, never written
        val copies: MutableList<Pair<String, String>> = ArrayList(), // a note changed outside while holding newer ink: its name, and the name of the copy that kept the ink
    )

    private fun unsaved(n: NoteFile, open: NoteFile?) = savedNote[n] != noteFingerprint(n, view = n !== open)

    /**
     * Brings [lib] in line with [seen] (from [look]), on the UI thread. New folders and notes appear; a note whose files
     * changed is read again (through the usual background reader) unless it holds ink not saved yet, in which case that ink is
     * saved as a new note beside it ([Rescanned.copies]; if that fails it stays in memory, never written, in [Rescanned.conflicts]); a note found in a new place (same created time as a
     * missing one) follows it; a note whose folder is gone is marked missing. Notes in the trash are not looked at. With
     * [foreground] (the app is open, and a sync may have pulled files) ink notes are left alone and only Markdown files and
     * folders are followed.
     */
    fun rescan(lib: Library, seen: Seen, open: NoteFile?, foreground: Boolean = false): Rescanned = synchronized(lock) {
        val out = Rescanned(pending = seen.fresh.isNotEmpty())
        if (!root.isDirectory) return@synchronized out // an unplugged card or a moved root: nothing to learn, and nothing is marked missing
        flush()
        val base = baseline
        fun changedOnDisk(d: File) = base != null && base[d] != seen.sig[d]
        val cleanFolders = lib.root.allFolders().filter { savedFolder[it] == folderFingerprint(it) }
        val cleanNotes = lib.root.allFiles().map { it.second }.filter { !unsaved(it, open) }
        val folders = HashMap<File, Folder>().apply { put(root, lib.root); lib.root.allFolders().forEach { f -> f.disk?.let { put(it, f) } } }
        val touchedFolders = ArrayList<Folder>(); val touchedNotes = ArrayList<NoteFile>()

        for (d in seen.sig.keys.filter { !it.name.endsWith(".ink") && it != root && it.isDirectory }.sortedBy { it.path.length }) {
            val parent = folders[d.parentFile] ?: continue
            val had = folders[d]
            if (d in seen.fresh) continue
            val m = readInfo(File(d, ".folder.json"))
            if (had == null) {
                val c = Folder(nameOf(d, "", m), (m?.get("color") as? Long)?.toInt())
                c.pinned = m?.get("pinned") == true; c.parent = parent; c.disk = d
                parent.folders.add(c); folders[d] = c; touchedFolders.add(parent); touchedFolders.add(c); out.changed = true
            } else if (m != null && changedOnDisk(d)) {
                had.name = nameOf(d, "", m); had.color = (m["color"] as? Long)?.toInt(); had.pinned = m["pinned"] == true
                touchedFolders.add(had); touchedFolders.add(parent); out.changed = true
            }
        }

        val known = HashMap<File, Pair<Folder, NoteFile>>()
        for ((f, n) in lib.root.allFiles()) n.disk?.let { known[it] = f to n }
        for ((d, fn) in known.toList()) {
            if (fn.second.kind == FileKind.MARKDOWN) continue // a Markdown file that is gone is dropped below; there is nothing in memory to keep
            if (lock.held(d)) { out.pending = true; continue } // the core is at it, or was: see [afterCore]
            val gone = !d.isDirectory // a folder with no pages yet (a note being made, a PDF being copied in) is not gone
            if (gone != fn.second.missing) { fn.second.missing = gone; out.changed = true }
        }
        fun reload(n: NoteFile) {
            val d = n.disk!!
            val mine = n.name
            val dirty = n.notebook != null && unsaved(n, open) // asked before the name below changes, which changes the fingerprint
            noteInfo(d)?.let { m -> n.name = nameOf(d, ".ink", m); n.pinned = m["pinned"] == true; (m["opened"] as? Long)?.let { n.opened = it } }
            out.changed = true; touchedNotes.add(n)
            if (dirty) { // newer ink here and a different file there: this device's version is saved as a copy, the outside one is loaded
                val folder = lib.root.allFiles().first { it.second === n }.first
                val copy = saveCopy(lib, folder, n, mine)
                if (copy == null) { // could not: keep ours in memory, write neither
                    n.loadError = "it was changed outside the app, and this device has newer ink in it that is not saved"
                    out.conflicts.add(n); return
                }
                out.copies.add(mine to copy.name); touchedNotes.add(copy); touchedFolders.add(folder)
            }
            n.notebook = null; n.pageNames.clear(); n.loadError = null; n.stamp++
            savedNote[n] = noteFingerprint(n, view = n !== open)
            out.reloaded.add(n)
        }
        // While the app is in front, its own saves change the ink files all the time: they must not look like outside changes
        // (a note's pages would be read again under the person's pen). Only Markdown files and folders are followed then.
        for (d in seen.sig.keys.filter { !foreground && it.name.endsWith(".ink") }.sorted()) {
            if (d in seen.fresh || lock.held(d) || !d.isDirectory) continue
            val parent = folders[d.parentFile] ?: continue
            val k = known[d]
            if (k != null) { if (changedOnDisk(d)) reload(k.second); continue }
            val m = noteInfo(d)
            val created = m?.get("created") as? Long
            val moved = created?.let { c -> lib.root.allFiles().firstOrNull { it.second.missing && it.second.created == c } }
            if (moved != null) { // the same note, found somewhere else
                moved.first.files.remove(moved.second); parent.files.add(moved.second)
                moved.second.disk = d; moved.second.missing = false; known[d] = parent to moved.second
                touchedFolders.add(parent); touchedFolders.add(moved.first); reload(moved.second)
            } else loadFile(d, ArrayList(), false)?.let { parent.files.add(it); known[d] = parent to it; touchedFolders.add(parent); touchedNotes.add(it); out.changed = true }
        }
        // Markdown files: a new one appears, a changed one is looked at again (its cover), one that is gone from a folder that is still there is dropped.
        for (x in seen.sig.keys.filter { !it.isDirectory && isMd(it) }.sorted()) {
            if (x in seen.fresh) continue
            val parent = folders[x.parentFile] ?: continue
            val k = known[x]
            if (k != null) { if (changedOnDisk(x)) { k.second.modified = x.lastModified(); out.changed = true }; continue }
            val e = (readInfo(File(x.parentFile, ".folder.json"))?.get("files") as? Map<*, *>)?.get(x.name) as? Map<*, *>
            val n = NoteFile(x.name.dropLast(3), FileKind.MARKDOWN, null, (e?.get("created") as? Long) ?: x.lastModified(), (e?.get("opened") as? Long) ?: x.lastModified(), e?.get("pinned") == true)
            n.disk = x; n.modified = x.lastModified()
            parent.files.add(n); known[x] = parent to n; touchedFolders.add(parent); touchedNotes.add(n); out.changed = true
        }
        for ((d, fn) in known.toList()) {
            if (fn.second.kind != FileKind.MARKDOWN || d.isFile || d in seen.sig || !(fn.first.disk ?: root).isDirectory) continue
            fn.first.files.remove(fn.second); touchedFolders.add(fn.first); out.changed = true
        }
        fun prune(f: Folder) { // a folder that is gone and holds nothing any more
            f.folders.toList().forEach(::prune)
            if (f.folders.removeAll { c -> c.disk != null && c.disk !in seen.sig && c.files.isEmpty() && c.folders.isEmpty() }) { touchedFolders.add(f); out.changed = true }
        }
        prune(lib.root)
        // What this pass changed is not something to write: mark it saved, but only where nothing else was waiting to be saved.
        val all = lib.root.allFolders()
        for (f in touchedFolders.distinct()) if (f in all && (f in cleanFolders || savedFolder[f] == null)) savedFolder[f] = folderFingerprint(f)
        for (n in touchedNotes.distinct()) if (n !in out.conflicts && (n in cleanNotes || savedNote[n] == null)) savedNote[n] = noteFingerprint(n, view = n !== open)
        baseline = seen.sig.filterKeys { it !in seen.fresh }.let { now -> base?.let { b -> now + seen.fresh.mapNotNull { f -> b[f]?.let { f to it } } } ?: now }
        out
    }

    /**
     * Follows what the sync core did in the notebooks' folders (a pull, a merge, a move, a delete): a note that changed is read
     * again, one that moved goes along, a new one appears and one that is gone leaves the list. None of them was open or
     * unsaved (the core was not let in otherwise), so nothing in memory is lost. UI thread. Returns whether anything changed.
     */
    fun afterCore(lib: Library): Boolean {
        var any = false
        if (!root.isDirectory) return false
        lock.catchUp { e ->
            val clean = lib.root.allFolders().filter { savedFolder[it] == folderFingerprint(it) }
            fun at(d: File?) = d?.let { x -> lib.root.allFiles().firstOrNull { it.second.disk == x } }
            fun home(d: File): Folder? = if (d.parentFile == root) lib.root else lib.root.allFolders().firstOrNull { it.disk == d.parentFile }
            val dirs = listOfNotNull(e.from, e.to)
            val now = dirs.filter { it.isDirectory }
            if (now.any { home(it) == null }) return@catchUp false // its folder is new too: [rescan] finds that first
            fun readAgain(n: NoteFile, d: File) {
                val mine = savedNote[n] != noteFingerprint(n) // a pin changed while the core had it, say: kept, and saved next
                n.disk = d; n.missing = false
                noteInfo(d)?.let { m -> n.name = nameOf(d, ".ink", m); if (!mine) { n.pinned = m["pinned"] == true; (m["opened"] as? Long)?.let { n.opened = it } } }
                    ?: run { n.name = d.name.removeSuffix(".ink") }
                unread(n)
                n.contested = contested(d)
                n.view = readInfo(File(d, "view.json"))
                if (mine) savedNote.remove(n) else savedNote[n] = noteFingerprint(n)
            }
            val was = at(e.from)
            if (was != null && e.from !in now) { // moved, or gone
                was.first.files.remove(was.second)
                val to = e.to?.takeIf { it in now && at(it) == null }
                if (to != null) { home(to)!!.files.add(was.second); was.second.disk = to }
                else { savedNote.remove(was.second); was.second.disk = null }
            }
            for (d in now) {
                val n = at(d)?.second
                if (n != null) readAgain(n, d)
                else loadFile(d, ArrayList(), false)?.let { home(d)!!.files.add(it); savedNote[it] = noteFingerprint(it) }
            }
            for (f in lib.root.allFolders()) if (f in clean) savedFolder[f] = folderFingerprint(f)
            baseline = baseline?.let { b -> b - dirs.toSet() }
            any = true
            true
        }
        return any
    }

    /** Writes every page of [nb] as a new log in [dir] (the whole state of each page, not just the unsaved events), pictures first. */
    private fun writeWhole(file: NoteFile, nb: Notebook, dir: File) {
        val w = InkLogWriter(device, seq, clock)
        for (p in nb.pages) {
            writePictures(nb, p, dir)
            val name = nextPageName(dir, file); file.pageNames[p] = name
            val events = CoverPage.wholeEvents(p)
            atomicWrite(File(dir, name), w.header() + w.encode(events))
            p.log.clear(); sending.remove(p)
        }
        writeSeq(w.nextSeq); seq = w.nextSeq
    }

    /**
     * A new ink note called [name] (or the next free name) in [folder] whose pages are a copy of [src]'s, for a template. The
     * pages are read again from disk, so the copy never shares a page in memory with [src]; its pictures are copied first.
     * This device's own details (opened, pinned), the cover and deleted pages are left behind. Nothing of [src] is changed.
     */
    fun copyInk(lib: Library, src: NoteFile, folder: Folder, name: String): NoteFile = synchronized(lock) {
        flush()
        val from = src.disk ?: throw IOException("it has no place on disk")
        val nb = readPages(from).notebook
        val copy = NoteFile(name, FileKind.INK, nb, clock(), clock())
        lib.adopt(folder, copy)
        try {
            File(from, "pictures").listFiles { f -> f.isFile }?.forEach { pic ->
                val to = File(copy.disk!!, "pictures/${pic.name}")
                if (!to.exists()) { to.parentFile.mkdirs(); atomicWrite(to, pic.readBytes()) }
            }
            writeWhole(copy, nb, copy.disk!!)
            savedNote[copy] = noteFingerprint(copy, view = false)
        } catch (e: IOException) { folder.files.remove(copy); copy.disk?.deleteRecursively(); throw e } // only the copy just made
        copy
    }

    /** Saves [n]'s pages as a new note "[name] (this device)" beside it, from memory. Null (and nothing left listed) if that fails. */
    private fun saveCopy(lib: Library, folder: Folder, n: NoteFile, name: String): NoteFile? {
        val nb = n.notebook ?: return null
        val copy = NoteFile("$name (this device)", FileKind.INK, nb, clock(), n.opened)
        copy.view = n.view
        try { lib.adopt(folder, copy) } catch (_: IOException) { return null }
        return try {
            writeWhole(copy, nb, copy.disk!!)
            copy.view?.let { writeMeta(File(copy.disk!!, "view.json"), it) }
            savedNote[copy] = noteFingerprint(copy, view = true)
            copy
        } catch (_: IOException) { folder.files.remove(copy); null }
    }

    /**
     * Writes a missing note back to disk from what is in memory (its folder too, if that is gone). Null if it worked,
     * otherwise what went wrong. Needs the note's pages to have been read.
     */
    fun putBack(lib: Library, folder: Folder, file: NoteFile): String? {
        val nb = file.notebook ?: return "its pages were not read before it went missing, so there is nothing to put back"
        return try {
            flush()
            file.disk = null; file.pageNames.clear()
            store.fileAt(file, folder, file.name) // makes the folders and writes file.json
            val dir = file.disk!!
            generateSequence(folder) { it.parent }.takeWhile { it !== lib.root }.forEach { f -> f.disk?.let { writeMeta(File(it, ".folder.json"), folderMeta(f)) } }
            file.view?.let { writeMeta(File(dir, "view.json"), it) }
            writeWhole(file, nb, dir)
            file.missing = false
            savedNote[file] = noteFingerprint(file, view = true)
            null
        } catch (e: IOException) { e.message ?: "could not write it" }
    }

    // ---- PDFs ----

    /**
     * Copies a PDF from [input] into [file]'s folder as `source.pdf` (the file made by [Library.newPdf]), never changing it. Call off the
     * UI thread; the file is written whole or not at all. Throws if it cannot, and [discardNew] then takes the empty note back.
     */
    fun storePdf(file: NoteFile, input: java.io.InputStream, source: Int = 0) {
        val dir = file.disk ?: throw IOException("the note has no folder yet")
        val tmp = File(dir, ".source.pdf.tmp")
        val name = PdfSources.name(source)
        try {
            FileOutputStream(tmp).use { out -> input.copyTo(out); out.fd.sync() }
            if (File(dir, name).exists()) throw IOException("$name is already there")
            if (!tmp.renameTo(File(dir, name))) throw IOException("could not write $name")
        } catch (e: IOException) { tmp.delete(); throw e }
    }

    /** The number for the next PDF to keep in [file]'s folder: 0 if it has none yet, else the first free one. */
    fun nextPdfSource(file: NoteFile): Int {
        val dir = file.disk ?: return 0
        var n = 0
        while (File(dir, PdfSources.name(n)).exists()) n++
        return n
    }

    /** Removes PDF [source] from [file]'s folder: only for one just copied in that then could not be used. */
    fun dropPdf(file: NoteFile, source: Int) { file.disk?.let { File(it, PdfSources.name(source)).delete() } }

    /** Takes back a note that was just made and never got its content (see [storePdf]): only its own folder, which holds nothing of the person's. */
    fun discardNew(lib: Library, file: NoteFile) {
        lib.root.allFolders().firstOrNull { file in it.files }?.files?.remove(file)
        file.disk?.takeIf { it.parentFile != trashDir }?.deleteRecursively()
    }

    // ---- Covers ----

    /** The cover of the note in [dir], or null if it has none (or it will not read: then the first page shows, and the file is left alone). */
    fun readCover(dir: File): PageModel? =
        File(dir, COVER).takeIf { it.isFile }?.let { f -> try { CoverPage.decode(f.readBytes()) } catch (_: Exception) { null } }

    /** Writes [page] as the whole cover of [file] (replacing the file in one step), and keeps it as [NoteFile.cover]. */
    fun writeCover(file: NoteFile, page: PageModel) {
        val dir = file.disk ?: return
        synchronized(lock) {
        lock.check(dir)
        val w = InkLogWriter(device, seq, clock)
        atomicWrite(File(dir, COVER), CoverPage.encode(page, w))
        writeSeq(w.nextSeq); seq = w.nextSeq
        page.log.clear()
        file.cover = page
        file.coverStamp.intValue++
        }
    }

    /** Takes the cover off [file] (the first page shows again). The cover file is not deleted: it goes into the note's `.deleted` folder. */
    fun removeCover(file: NoteFile): Unit = synchronized(lock) {
        lock.check(file.disk)
        val dir = file.disk
        val f = dir?.let { File(it, COVER) }
        if (f != null && f.isFile) {
            val gone = File(dir, ".deleted").apply { mkdirs() }
            if (!f.renameTo(File(gone, "cover-${clock()}.stylog"))) throw IOException("could not take the cover off")
        }
        file.cover = null
        file.coverStamp.intValue++
    }

    private val coverDir get() = File(meta, "covers")

    /** The saved cover designs (a log and a small name file for each). One that cannot be read is skipped and left on disk. */
    fun loadCovers(): CoverShelf {
        val out = ArrayList<CoverTemplate>()
        for (log in coverDir.listFiles { f -> f.isFile && f.name.endsWith(".stylog") }?.sortedBy { it.name } ?: emptyList()) {
            val m = readMeta(File(coverDir, log.name.removeSuffix(".stylog") + ".json")) ?: continue
            try { out.add(CoverTemplate(m["name"] as? String ?: "Cover", CoverPage.decode(log.readBytes()))) } catch (_: Exception) { }
        }
        return CoverShelf(out).also { savedCovers = it to it.version }
    }

    /** Writes the designs, numbered in order; files left from deleted designs are removed. */
    fun saveCovers(shelf: CoverShelf) {
        val now = shelf to shelf.version
        if (now == savedCovers) return // nothing changed: this runs each time the app is left
        flush()
        coverDir.mkdirs()
        val w = InkLogWriter(device, seq, clock)
        shelf.templates.forEachIndexed { i, t ->
            val base = "cover-%03d".format(i + 1)
            atomicWrite(File(coverDir, "$base.stylog"), CoverPage.encode(t.page, w))
            writeMeta(File(coverDir, "$base.json"), mapOf("name" to t.name))
        }
        writeSeq(w.nextSeq); seq = w.nextSeq
        for (i in shelf.templates.size + 1..shelf.templates.size + 200) {
            val base = "cover-%03d".format(i)
            if (!File(coverDir, "$base.stylog").delete() && !File(coverDir, "$base.json").exists()) break
            File(coverDir, "$base.json").delete(); written.remove(File(coverDir, "$base.json"))
        }
        savedCovers = now
    }

    // ---- The clip shelf ----

    private val clipDir get() = File(meta, "clips")

    /** The saved clips (a name and size beside each clip's log, and their pictures' files). Ones that cannot be read are skipped. */
    fun loadClips(): ClipShelf {
        val out = ArrayList<Clip>()
        val pics = ClipShelf()
        File(clipDir, PICTURES.trimEnd('/')).listFiles()?.filter { it.isFile }?.forEach { pics.pictures.put(it.readBytes()) }
        for (log in clipDir.listFiles { f -> f.isFile && f.name.endsWith(".stylog") }?.sortedBy { it.name } ?: emptyList()) {
            val m = readMeta(File(clipDir, log.name.removeSuffix(".stylog") + ".json")) ?: continue
            try { out.add(ClipFile.decode(m["name"] as? String ?: "Clip", (m["width"] as? Long ?: 0L).toFloat(), (m["height"] as? Long ?: 0L).toFloat(), log.readBytes())) }
            catch (_: Exception) { /* a clip that will not read is left on disk and left out */ }
        }
        return ClipShelf(out).also { shelf -> pics.pictures.let { p -> out.flatMap { it.pictures }.forEach { pic -> p.get(pic.sha)?.let { shelf.pictures.put(it) } } }; savedClips = shelf to shelf.version }
    }

    /** Writes the shelf: one log and one small info file per clip, numbered in order; files left over from deleted clips are removed. */
    fun saveClips(shelf: ClipShelf) {
        val now = shelf to shelf.version
        if (now == savedClips) return
        flush()
        clipDir.mkdirs()
        val w = InkLogWriter(device, seq, clock)
        shelf.clips.forEachIndexed { i, clip ->
            val base = "clip-%03d".format(i + 1)
            atomicWrite(File(clipDir, "$base.stylog"), ClipFile.encode(clip, w))
            writeMeta(File(clipDir, "$base.json"), mapOf("name" to clip.name, "width" to clip.width.toLong(), "height" to clip.height.toLong()))
            for (pic in clip.pictures) {
                val f = pictureFile(clipDir, pic.file) ?: continue
                if (!f.exists()) shelf.pictures.get(pic.sha)?.let { f.parentFile.mkdirs(); atomicWrite(f, it) }
            }
        }
        writeSeq(w.nextSeq); seq = w.nextSeq
        for (i in shelf.clips.size + 1..shelf.clips.size + 200) { // anything numbered past the last clip is from a clip since deleted
            val base = "clip-%03d".format(i)
            if (!File(clipDir, "$base.stylog").delete() && !File(clipDir, "$base.json").exists()) break
            File(clipDir, "$base.json").delete(); written.remove(File(clipDir, "$base.json"))
        }
        savedClips = now
    }

    // ---- Moving to another folder ----

    /**
     * Copies the whole vault (notes, trash, clips, settings) into [dest], which must be empty or not exist yet. The old folder
     * is not touched: nothing is deleted. Null if it worked (every file the same size), otherwise what went wrong.
     */
    fun copyTo(dest: File): String? {
        flush()
        if (dest.exists() && (dest.list()?.isNotEmpty() == true)) return "That folder is not empty, so nothing was moved"
        return try {
            if (!root.copyRecursively(dest, overwrite = false)) return "Some files could not be copied"
            fun tally(d: File) = d.walkTopDown().filter { it.isFile }.let { fs -> fs.count() to fs.sumOf { it.length() } }
            if (tally(root) != tally(dest)) "The copy did not match the original, so nothing was moved" else null
        } catch (e: Exception) { "Could not copy the notes: ${e.message}" }
    }

    // ---- Settings ----

    /** The app's saved settings, or null if there are none (or the file cannot be read). */
    fun readSettings(): Map<String, Any?>? = readMeta(File(meta, "settings.json"))

    fun writeSettings(values: Map<String, Any?>) { meta.mkdirs(); writeMeta(File(meta, "settings.json"), values) }

    // ---- Helpers ----

    /** Where [current] should be: [name] in [dir], with " (2)" and so on if another thing there already has the name. */
    private fun pick(dir: File, name: String, suffix: String, current: File?, used: MutableSet<String>): File {
        var n = 1
        while (true) {
            val candidate = if (n == 1) name else "$name ($n)"
            val f = File(dir, candidate + suffix)
            if (used.add(f.name.lowercase().let { if (f.name.lowercase() in used) return@let "$it#" else it })) {
                if (!f.exists() || f == current) return f
            }
            n++
        }
    }

    /** Creates [want], or renames [current] to it. [moved] hears about a rename so what is inside can follow. */
    private fun place(current: File?, want: File, moved: (File, File) -> Unit): File {
        if (current == null) { if (!want.mkdirs() && !want.isDirectory) throw IOException("could not make ${want.name}"); return want }
        if (current == want) return want
        want.parentFile?.mkdirs()
        if (!current.renameTo(want)) throw IOException("could not move ${current.name} to ${want.parentFile?.name}/${want.name}")
        written.keys.filter { it.path.startsWith(current.path + File.separator) }.forEach { written.remove(it) }
        moved(current, want)
        return want
    }

    private fun relocate(f: File?, old: File, new: File) = f?.let { File(new, it.relativeTo(old).path) }
    private fun shift(folder: Folder, old: File, new: File) {
        folder.folders.forEach { it.disk = relocate(it.disk, old, new); shift(it, old, new) }
        folder.files.forEach { it.disk = relocate(it.disk, old, new) }
    }
    private var working: Library? = null // the attached library, so [dirOf] knows its root
    private fun shiftFile(file: NoteFile, old: File, new: File) { file.disk = new } // its pages are named relative to it

    /** What a folder's info file says: its name, colour and pin, and the details of the Markdown files in it (they have no folder of their own to hold them). */
    private fun folderMeta(f: Folder): Map<String, Any?> = mapOf("name" to f.name, "color" to f.color?.toLong(), "pinned" to f.pinned) + (mdDetails(f)?.let { mapOf("files" to it) } ?: emptyMap())

    private fun mdDetails(f: Folder): Map<String, Any?>? =
        f.files.filter { it.kind == FileKind.MARKDOWN && !it.missing && it.disk?.isFile == true }
            .associate { it.disk!!.name to mapOf("created" to it.created, "opened" to it.opened, "pinned" to it.pinned) }.takeIf { it.isNotEmpty() }

    /** The root has no folder info of its own, so its file is made only when it has Markdown files to remember (or already exists). */
    private fun writeRootMeta(r: Folder) {
        val d = mdDetails(r)
        val f = File(root, ".folder.json")
        if (d == null && !f.exists()) return
        writeMeta(f, if (d == null) emptyMap() else mapOf("files" to d))
    }

    /**
     * Puts the Markdown file in [dir] as [name].md (with " (2)" and so on if taken): makes it empty if it is new, otherwise moves it
     * there, and out of the trash if it was in it. Never writes into a name that is taken.
     */
    private fun placeMarkdown(file: NoteFile, dir: File, name: String, used: MutableSet<String>): File {
        val was = file.disk
        val inTrash = was != null && was.isDirectory // a trashed one is kept inside a folder of its own
        val source = if (inTrash) was!!.listFiles()?.firstOrNull(::isMd) ?: throw IOException("${file.name} is not in the trash any more") else was
        val want = pick(dir, name, ".md", source, used)
        if (source == null) { dir.mkdirs(); atomicWrite(want, ByteArray(0)); file.modified = want.lastModified(); return want }
        if (source != want) {
            want.parentFile?.mkdirs()
            if (!source.renameTo(want)) throw IOException("could not move ${source.name} to ${want.parentFile?.name}/${want.name}")
        }
        if (inTrash) { File(was, "trash.json").delete(); written.remove(File(was, "trash.json")); was.delete() } // the wrapper is empty now
        return want
    }

    /** Moves the Markdown file [d] into the trash, in a folder of its own with the details to bring it back. Returns that folder. */
    private fun trashMarkdown(file: NoteFile, d: File, from: List<String>, at: Long): File {
        if (!d.isFile) throw IOException("${file.name} is not there to move to the trash")
        trashDir.mkdirs()
        val wrap = File(trashDir, "$at-${safe(file.name)}$MDNOTE").let { w -> generateSequence(1) { it + 1 }.map { n -> if (n == 1) w else File(trashDir, "$at-${safe(file.name)} ($n)$MDNOTE") }.first { !it.exists() } }
        if (!wrap.mkdirs()) throw IOException("could not make ${wrap.name}")
        val mark = File(wrap, "trash.json")
        try {
            writeMeta(mark, mapOf("from" to from, "at" to at, "name" to file.name, "created" to file.created, "opened" to file.opened, "pinned" to file.pinned))
            if (!d.renameTo(File(wrap, d.name))) throw IOException("could not move ${d.name} to the trash")
        } catch (e: IOException) { mark.delete(); written.remove(mark); wrap.delete(); throw e }
        return wrap
    }

    private fun writeMeta(f: File, map: Map<String, Any?>) {
        val text = MiniJson.write(map)
        if (written[f] == text && f.exists()) return
        atomicWrite(f, text.toByteArray())
        written[f] = text
    }

    private fun atomicWrite(f: File, bytes: ByteArray) {
        val tmp = File(f.parentFile, ".${f.name}.tmp")
        FileOutputStream(tmp).use { it.write(bytes); it.fd.sync() }
        if (!tmp.renameTo(f)) throw IOException("could not write ${f.name}")
    }

    private fun readSeq(): Long = try { File(meta, "seq").readText().trim().toLong() } catch (_: Exception) { 0L }
    private fun writeSeq(n: Long) { meta.mkdirs(); atomicWrite(File(meta, "seq"), n.toString().toByteArray()) }

    /** A number that changes whenever what is saved for [file] alone would: its name, pin, opened time, pages and (with [view]) where it is scrolled to. */
    private fun noteFingerprint(file: NoteFile, view: Boolean = true): Int {
        var h = 17
        fun mix(x: Any?) { h = h * 31 + (x?.hashCode() ?: 0) }
        mix(file.name); mix(file.pinned); mix(file.opened); if (view) mix(file.view)
        if (file.notebook != null) mix(file.loadError) // its pages were held back (a PDF being copied in): they are written once it is gone
        // the last event too: a write finishing while a new stroke is added would otherwise leave the size the same
        file.notebook?.pages?.forEach { mix(System.identityHashCode(it)); mix(it.log.size); mix(it.log.lastOrNull()?.let(System::identityHashCode)) }
        return h
    }

    /** A number that changes whenever [f]'s list of children, or what is saved about its folders (name, colour, pin), would. */
    private fun folderFingerprint(f: Folder): Int {
        var h = 17
        fun mix(x: Any?) { h = h * 31 + (x?.hashCode() ?: 0) }
        for (c in f.folders) { mix(System.identityHashCode(c)); mix(c.name); mix(c.color); mix(c.pinned) }
        for (n in f.files) { mix(System.identityHashCode(n)); mix(n.name); if (n.kind == FileKind.MARKDOWN) { mix(n.pinned); mix(n.opened) } } // a Markdown file's pin and time are kept in the folder's file
        return h
    }

    companion object {
        /**
         * Who writes the ink events: random, and new each time the app opens the folder. The merge takes two events with the same
         * writer and number for one event, so a name kept on disk would be unsafe: a folder copied to another device, or put
         * back from a backup, would give a number out twice. (Logs from before 2026-11-29 say "george".)
         */
        private fun newWriter() = "%016x".format(java.security.SecureRandom().nextLong())

        private val PAGE = Regex("page-(\\d+)(?:-[0-9a-f]{16})?\\.stylog")
        private const val MDNOTE = ".mdnote"

        /** A Markdown file the app lists: a plain `.md` file that is not hidden. */
        fun isMd(f: File) = f.isFile && !f.name.startsWith(".") && f.name.endsWith(".md", ignoreCase = true)
        private const val NOTE = "note.json"
        const val COVER = "cover.stylog"

        /** A name safe to use as a file or folder name: no slashes or other characters some systems refuse, and not hidden. */
        fun safe(name: String): String {
            val s = name.map { if (it in "/\\:*?\"<>|" || it < ' ') '_' else it }.joinToString("").trim().trimEnd('.').take(80)
            return if (s.isEmpty() || s.startsWith('.')) "_$s" else s
        }
    }
}
