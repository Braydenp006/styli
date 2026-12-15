package app.styli.ink

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import app.styli.ink.proto.PageSet
import app.styli.ink.proto.Template

/** What a file is. Only ink files can be made so far; Markdown and PDF are in the model for the filter and later screens. */
enum class FileKind { INK, MARKDOWN, PDF }

/** One file: a name, a kind, and for ink its pages ([notebook]). [opened] is when it was last opened. */
class NoteFile(
    name: String,
    val kind: FileKind,
    notebook: Notebook?, // null unless kind is INK (and until its pages are read, see below)
    val created: Long,
    var opened: Long,
    var pinned: Boolean = false,
) {
    // Snapshot state, so its card redraws when it is renamed, here or by a sync.
    var name by androidx.compose.runtime.mutableStateOf(name)

    /** For a PDF just added, the id of the atrium's PDF preset it was added with: written once into its new note.json as "preset". */
    var preset: String? = null

    /**
     * For ink, its pages. A note read from disk starts without them: the library shows first, then [Vault] reads every
     * note's pages in the background and hands them over here. Until then nothing writes this note's pages.
     */
    // Snapshot state, so whatever shows this note (its cover, its screen) redraws when its pages arrive.
    private val pages = androidx.compose.runtime.mutableStateOf(notebook)
    var notebook: Notebook?
        get() = pages.value
        internal set(v) { pages.value = v }

    /** Why this note's pages could not be read, if they could not. Such a note is never written: its files stay as they are. */
    private val failed = androidx.compose.runtime.mutableStateOf<String?>(null)
    var loadError: String?
        get() = failed.value
        internal set(v) { failed.value = v }
    /** True when this note's folder is gone from the disk (found by [Vault.rescan]): it is kept here, never written, until the person puts it back or forgets it. */
    private val gone = androidx.compose.runtime.mutableStateOf(false)
    var missing: Boolean
        get() = gone.value
        internal set(v) { gone.value = v }
    /** True while a page of this note is kept in two versions that a person must choose between (a sync could not merge them). */
    private val twice = androidx.compose.runtime.mutableStateOf(false)
    var contested: Boolean
        get() = twice.value
        internal set(v) { twice.value = v }
    /** Counts how often [Vault.rescan] threw the pages away to read them again, so a read that began before is not handed over. */
    internal var stamp = 0
    /** Where this file is on disk now (set and moved by [Vault]); null until it is first saved. */
    internal var disk: java.io.File? = null
    /** One of the PDFs kept in this note's folder (0 is the first), never changed, drawn behind the ink of the pages that name it. */
    fun pdfFile(source: Int = 0): java.io.File? = disk?.let { java.io.File(it, PdfSources.name(source)) }
    /** True if this file has ink pages to open: an ink note, or a PDF that was imported (a PDF placeholder has none). */
    val hasPages: Boolean get() = kind == FileKind.INK || (kind == FileKind.PDF && (notebook != null || disk != null))
    /** When a Markdown file was last changed on disk (set by [Vault]); snapshot state, so its cover is read again when it changes. */
    private val changed = androidx.compose.runtime.mutableLongStateOf(0L)
    var modified: Long
        get() = changed.longValue
        internal set(v) { changed.longValue = v }
    /** The note's own cover page (see [CoverPage]), or null to show its first page. Snapshot state, so the Tabularium redraws when it changes. */
    private val coverPage = androidx.compose.runtime.mutableStateOf<PageModel?>(null)
    var cover: PageModel?
        get() = coverPage.value
        internal set(v) { coverPage.value = v }
    /** Goes up each time the cover is written, so a card showing it draws again (the page itself is not snapshot state). */
    internal val coverStamp = androidx.compose.runtime.mutableIntStateOf(0)
    /** What is kept for this note beside its pages (see [NoteView]); null if nothing yet. */
    var view: Map<String, Any?>? = null

    /** The page file name of each page of [notebook] (set by [Vault]). */
    /** False if nothing on disk says when this note was made, so [created] is only a guess. */
    internal var dated = true
    /** The blank page shown because the note has none left (see [Vault.readPages]). */
    internal var blank: PageModel? = null
    internal val pageNames = java.util.IdentityHashMap<PageModel, String>()
}

/** A folder. Folders nest to any depth; [parent] is null only for the root. */
class Folder(var name: String, var color: Int? = null) { // color is ARGB, or null for the default
    var parent: Folder? = null
        internal set
    val folders = mutableListOf<Folder>()
    val files = mutableListOf<NoteFile>()
    var pinned = false

    /** Where this folder is on disk now (set and moved by [Vault]); null until it is first saved. */
    internal var disk: java.io.File? = null

    /** This folder and every folder below it, with every file below. */
    fun allFolders(): List<Folder> = listOf(this) + folders.flatMap { it.allFolders() }
    fun allFiles(): List<Pair<Folder, NoteFile>> = allFolders().flatMap { f -> f.files.map { f to it } }
}

/** A deleted file, kept until it is brought back, with the folder path it came from (outermost first). */
class Trashed(val file: NoteFile, val from: List<String>, val at: Long, val coreId: String? = null, val stillOnAtrium: Boolean = false)

/** Where a delete reaches. Only the atrium's sync can make it EVERYWHERE; without one, deleting is THIS_DEVICE. */
enum class DeleteScope { THIS_DEVICE, EVERYWHERE }

/** The starting look of a new ink file. Each page can change it later; this is only the first page. */
data class NewFileLook(
    val paper: PageSizes.Paper = PageSizes.Paper.A4,
    val landscape: Boolean = false,
    val infinite: Boolean = false,
    val template: Template = Paper.NEW_NOTE,
    val color: Int = 0,
) {
    fun pageSet(): PageSet {
        val (w, h) = PageSizes.of(paper, landscape)
        return PageSet.newBuilder().setWidth(w).setHeight(h).setTemplate(template).setInfinite(infinite).setColor(color).build()
    }
}

enum class Sort { NAME, EDITED, CREATED }

/**
 * Where the library is kept ([Vault] on the device). Each call makes its change on disk first and throws
 * [java.io.IOException] if it cannot; the [Library] changes itself only after the call returns, so a refused change leaves
 * memory and disk as they were. [begin] and [settled] wrap each change, so the store can note what is already on disk.
 */
interface Store {
    fun begin(folders: List<Folder>, trash: Boolean)
    fun settled()
    /** Makes [f]'s folder (a new one too) be called [name] inside [to]. */
    fun folderAt(f: Folder, to: Folder, name: String)
    /** Makes [file]'s folder (a new one, or one in the trash, too) be called [name] inside [to]. */
    fun fileAt(file: NoteFile, to: Folder, name: String)
    /**
     * Moves [file] into the trash, noting the folder path it came from and when. Returns the ID the sync core gave the trashed
     * note when it went through the core's trash (a synced note), otherwise null. See [prepareDelete].
     */
    fun toTrash(file: NoteFile, from: List<String>, at: Long, scope: DeleteScope): String?
    /**
     * Does the sync core's part of deleting [file] for [scope] (and of restoring or purging it, below), which can scan the folder
     * and use the network: call these off the UI thread, then make the change itself on it. Each throws [java.io.IOException]
     * with a sentence for the person, and does nothing for a file the core does not track. See [deleteItems].
     */
    fun prepareDelete(file: NoteFile, scope: DeleteScope) {}
    /** Puts on disk whatever is not yet. On the UI thread, before [prepareDelete]. */
    fun saveAll() {}
    fun prepareRestore(file: NoteFile) {}
    fun preparePurge(file: NoteFile) {}
    /** Removes [f]'s now empty folder (its files are in the trash by now). One that holds something else is left. */
    fun removeFolder(f: Folder)
    /** Deletes a trashed file for good. */
    fun purge(file: NoteFile)
}

/**
 * Every folder and file on this device, under one [root] (the Tabularium). In memory only for now (saving to disk
 * comes later), but nothing here touches Android, so it is tested on the JVM. Deletes go to [trash] first.
 */
/** The top-level folder quick notes are made in, on every device (aiqueue.QuickNotesFolder in the core). */
const val QUICK_NOTES_FOLDER = "Quick notes"

/** A quick note's name from the time [millis] in [zone]: "Dec 11 14.32" (a dot, since a colon is not allowed in a file name everywhere). */
/**
 * The name a Markdown note takes from its title (DESIGN.md, "New Markdown notes are named by their title"): its first line,
 * when that is a heading, if the note still has the name it was made with ("Untitled", "Untitled 2"..., or a quick note's
 * time name in Quick notes). Null when it keeps its name: a name chosen by hand is never changed.
 */
fun titleName(name: String, inQuickNotes: Boolean, text: String): String? {
    val made = Regex("""Untitled( \d+)?""").matches(name) || (inQuickNotes && Regex("""[A-Z][a-z]{2} \d{1,2} \d{2}\.\d{2}( \d+)?""").matches(name))
    val first = text.lineSequence().firstOrNull() ?: return null
    if (!made || !first.startsWith("#")) return null
    val title = first.trimStart('#').trim()
    return title.takeIf { it.isNotEmpty() && it != name }
}

fun quickNoteName(millis: Long, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String =
    java.time.format.DateTimeFormatter.ofPattern("MMM d HH.mm", java.util.Locale.ENGLISH).format(java.time.Instant.ofEpochMilli(millis).atZone(zone))

class Library(private val clock: () -> Long = System::currentTimeMillis) {
    val root = Folder("Tabularium")
    val trash = mutableListOf<Trashed>()

    /** Where changes are made on the spot ([Vault] attaches itself); null keeps the library in memory only, as the model tests do. */
    var store: Store? = null

    private inline fun <T> change(vararg folders: Folder?, trash: Boolean = false, block: () -> T): T {
        val s = store ?: return block()
        s.begin(folders.filterNotNull(), trash)
        try { return block() } finally { s.settled() }
    }

    /** The top-level folders. */
    val folders: MutableList<Folder> get() = root.folders

    private fun clean(name: String) = name.trim().also { require(it.isNotEmpty()) { "a name cannot be empty" } }

    /** [wanted], or "wanted 2", "wanted 3"... if [taken] already holds it. */
    private fun unique(wanted: String, taken: Collection<String>): String {
        if (wanted !in taken) return wanted
        var n = 2
        while ("$wanted $n" in taken) n++
        return "$wanted $n"
    }

    /** True if [f] is in this library's tree. */
    fun contains(f: Folder): Boolean {
        var q: Folder? = f
        while (q != null) { if (q === root) return true; q = q.parent }
        return false
    }

    /** The names from the top down, such as ["Physics", "Labs"]; empty for the root. */
    fun path(f: Folder): List<String> {
        val out = ArrayDeque<String>()
        var q: Folder? = f
        while (q != null && q !== root) { out.addFirst(q.name); q = q.parent }
        return out.toList()
    }

    /** The folder at [path] ("Courses/Biology"), making any that are missing; "" gives the root. */
    fun folderAtPath(path: String): Folder {
        var folder = root
        for (part in path.split('/').map { it.trim() }.filter { it.isNotEmpty() })
            folder = folder.folders.firstOrNull { it.name == part } ?: newFolder(part, parent = folder)
        return folder
    }

    fun newFolder(name: String, color: Int? = null, parent: Folder = root): Folder {
        require(contains(parent)) { "not a folder of this library" }
        val f = Folder(unique(clean(name), parent.folders.map { it.name }), color)
        return change(parent) {
            store?.folderAt(f, parent, f.name)
            f.parent = parent
            parent.folders.add(f)
            f
        }
    }

    fun renameFolder(f: Folder, name: String) {
        require(f !== root) { "the root cannot be renamed" }
        val n = unique(clean(name), f.parent!!.folders.filter { it !== f }.map { it.name })
        change(f.parent) { store?.folderAt(f, f.parent!!, n); f.name = n }
    }

    /**
     * A quick note (DESIGN.md, "Quick notes"): a new ink file named by the time it was made, in the top-level Quick notes
     * folder, which is made if it is missing. The atrium's AI files it once its Markdown is written and it is left alone.
     */
    fun quickNote(look: NewFileLook = NewFileLook()): NoteFile =
        newFile(folderAtPath(QUICK_NOTES_FOLDER), quickNoteName(clock()), look)

    /** A quick note on a phone, where typing is what it is for: a Markdown file in Quick notes, named the same way. */
    fun quickMarkdown(): NoteFile = addFile(folderAtPath(QUICK_NOTES_FOLDER), quickNoteName(clock()), FileKind.MARKDOWN)

    /** New ink file in [folder]. */
    fun newFile(folder: Folder, name: String, look: NewFileLook = NewFileLook()): NoteFile =
        add(folder, name, FileKind.INK, Notebook(PageModel(look.pageSet())))

    /**
     * A new PDF note in [folder]: one page for each of [sizes] (width and height in page units), each drawing its own page of the
     * PDF behind the ink, in a column. Its folder and info file are made now; [Vault.storePdf] then puts the PDF in it.
     */
    fun newPdf(folder: Folder, name: String, sizes: List<Pair<Int, Int>>, preset: String? = null): NoteFile {
        require(sizes.isNotEmpty()) { "a PDF needs at least one page" }
        fun page(i: Int) = PageModel(PageSet.newBuilder().setWidth(sizes[i].first).setHeight(sizes[i].second).setTemplate(Template.TEMPLATE_BLANK).setRow(i).setPdfPage(i + 1).build())
        val nb = Notebook(page(0))
        for (i in 1 until sizes.size) nb.adopt(page(i))
        return add(folder, name, FileKind.PDF, nb, preset)
    }

    /** A file of another kind (Markdown or PDF), for the filter and later screens. */
    fun addFile(folder: Folder, name: String, kind: FileKind): NoteFile {
        require(kind != FileKind.INK) { "use newFile for ink" }
        return add(folder, name, kind, null)
    }

    private fun add(folder: Folder, name: String, kind: FileKind, nb: Notebook?, preset: String? = null): NoteFile {
        require(contains(folder)) { "not a folder of this library" }
        val now = clock()
        val file = NoteFile(unique(clean(name), folder.files.map { it.name }), kind, nb, now, now).also { it.preset = preset }
        return change(folder) { store?.fileAt(file, folder, file.name); folder.files.add(file); file }
    }

    /** Puts a note made by [Vault] (a copy of a changed one) in [folder] under a free name; on disk first, like the rest. */
    internal fun adopt(folder: Folder, file: NoteFile) {
        require(contains(folder)) { "not a folder of this library" }
        file.name = unique(file.name, folder.files.map { it.name })
        change(folder) { store?.fileAt(file, folder, file.name); folder.files.add(file) }
    }

    /** Drops a missing note from the list; there is nothing on disk to move or delete. */
    fun forget(folder: Folder, file: NoteFile) {
        require(file.missing && file in folder.files) { "only a missing note can be forgotten" }
        folder.files.remove(file)
    }

    /** Renames a Markdown note after its title line, when [titleName] says it takes it. True if it was renamed. */
    fun nameFromTitle(file: NoteFile): Boolean {
        val folder = root.allFolders().firstOrNull { f -> f.files.any { it === file } } ?: return false
        val text = file.disk?.takeIf { it.isFile }?.readText() ?: return false
        val title = titleName(file.name, folder.name == QUICK_NOTES_FOLDER && root.folders.any { it === folder }, text) ?: return false
        renameFile(folder, file, title)
        return true
    }

    fun renameFile(folder: Folder, file: NoteFile, name: String) {
        val n = unique(clean(name), folder.files.filter { it !== file }.map { it.name })
        change(folder) { store?.fileAt(file, folder, n); file.name = n }
    }

    fun moveFile(from: Folder, file: NoteFile, to: Folder) {
        require(file in from.files && contains(to)) { "not in this library" }
        if (from === to) return
        val n = unique(file.name, to.files.map { it.name })
        change(from, to) {
            store?.fileAt(file, to, n)
            from.files.remove(file)
            file.name = n
            to.files.add(file)
        }
    }

    /** Moves [f] (with everything in it) into [to]. False, and nothing moves, if [to] is [f] or inside it. */
    fun moveFolder(f: Folder, to: Folder): Boolean {
        require(f !== root && contains(f) && contains(to)) { "not in this library" }
        if (to in f.allFolders()) return false
        if (f.parent === to) return true
        val n = unique(f.name, to.folders.map { it.name })
        change(f.parent, to) {
            store?.folderAt(f, to, n)
            f.parent!!.folders.remove(f)
            f.name = n
            f.parent = to
            to.folders.add(f)
        }
        return true
    }

    /**
     * Undo of a move or rename: puts [file] back in [was] as [wasName], if it is still in [now] as [nowName], as the
     * action left it. False, and nothing changes, if it has moved or been renamed since (by a sync, say).
     */
    fun putBack(file: NoteFile, was: Folder, wasName: String, now: Folder, nowName: String): Boolean {
        if (now.files.none { it === file } || file.name != nowName || !contains(was)) return false
        moveFile(now, file, was)
        if (file.name != wasName) renameFile(was, file, wasName)
        return true
    }

    /** The same for a folder. */
    fun putBack(f: Folder, was: Folder, wasName: String, now: Folder, nowName: String): Boolean {
        if (f.parent !== now || f.name != nowName || !contains(f) || !contains(was)) return false
        if (!moveFolder(f, was)) return false
        if (f.name != wasName) renameFolder(f, wasName)
        return true
    }

    companion object {
        /** True if [name] (trimmed) is one of [names], in any case: most disks fold case, so "work" clashes with "Work". */
        fun taken(name: String, names: Collection<String>): Boolean {
            val n = name.trim().lowercase()
            return names.any { it.lowercase() == n }
        }
    }

    /** Marks [file] as just opened (so it shows first in recents). */
    fun open(file: NoteFile) { file.opened = clock() }

    /** Sends a file to the trash. */
    fun delete(folder: Folder, file: NoteFile, scope: DeleteScope = DeleteScope.THIS_DEVICE) {
        require(file in folder.files) { "not in this folder" }
        val from = path(folder); val at = clock()
        change(folder, trash = true) {
            val id = store?.toTrash(file, from, at, scope)
            folder.files.remove(file)
            trash.add(Trashed(file, from, at, id, id != null && scope == DeleteScope.THIS_DEVICE))
        }
    }

    /** Sends every file below [folder] to the trash, then removes the folder and its subfolders. */
    fun deleteFolder(folder: Folder, scope: DeleteScope = DeleteScope.THIS_DEVICE) {
        require(folder !== root && contains(folder)) { "not in this library" }
        val at = clock()
        val parent = folder.parent!!
        change(parent, trash = true) {
            // One file at a time: if one cannot move, the ones before it are in the trash and the rest stay where they are.
            for ((f, file) in folder.allFiles()) {
                val from = path(f)
                val id = store?.toTrash(file, from, at, scope)
                f.files.remove(file)
                trash.add(Trashed(file, from, at, id, id != null && scope == DeleteScope.THIS_DEVICE))
            }
            val all = folder.allFolders().asReversed() // deepest first, so each is empty when its turn comes
            store?.let { s -> all.forEach(s::removeFolder) }
            parent.folders.remove(folder)
            folder.parent = null
        }
    }

    /** The folder [t] goes back to, made again where missing. */
    fun homeFor(t: Trashed): Folder {
        var folder = root
        for (n in t.from) folder = folder.folders.firstOrNull { it.name == n } ?: newFolder(n, parent = folder)
        return folder
    }

    /** Brings a trashed file back to the folder path it came from (made again where missing). */
    fun restore(t: Trashed): Folder {
        require(t in trash) { "not in the trash" }
        val folder = homeFor(t)
        val n = unique(t.file.name, folder.files.map { it.name })
        val into = folder
        change(into, trash = true) {
            store?.fileAt(t.file, into, n)
            t.file.name = n
            into.files.add(t.file)
            trash.remove(t)
        }
        return folder
    }

    /** Deletes one trashed file for good. The only way a file leaves the trash without coming back, so the screen asks first. */
    fun purge(t: Trashed) {
        require(t in trash) { "not in the trash" }
        change(trash = true) {
            store?.purge(t.file)
            trash.remove(t)
        }
    }

    /** Deletes everything in the trash for good. If one cannot be deleted, it and the ones after it stay in the trash. */
    fun emptyTrash() { trash.toList().forEach(::purge) }

    fun setPinned(f: Folder, pinned: Boolean) { f.pinned = pinned }
    fun setPinned(file: NoteFile, pinned: Boolean) { file.pinned = pinned }

    /** Every pinned folder, wherever it is in the tree. */
    fun pinnedFolders(): List<Folder> = root.allFolders().filter { it.pinned && it !== root }

    /** Every pinned file with its folder, wherever it is. */
    fun pinnedFiles(kind: FileKind? = null): List<Pair<Folder, NoteFile>> =
        root.allFiles().filter { it.second.pinned && (kind == null || it.second.kind == kind) }

    /** Every file with its folder, most recently opened first, at most [limit]. */
    fun recent(limit: Int = 10, kind: FileKind? = null): List<Pair<Folder, NoteFile>> =
        root.allFiles().filter { kind == null || it.second.kind == kind }.sortedByDescending { it.second.opened }.take(limit)

    /** Files whose name contains [query] (ignoring case), with their folders. */
    fun search(query: String, kind: FileKind? = null): List<Pair<Folder, NoteFile>> {
        val q = query.trim()
        if (q.isEmpty()) return emptyList()
        return root.allFiles().filter { it.second.name.contains(q, ignoreCase = true) && (kind == null || it.second.kind == kind) }
    }

    /** [files] in the order asked for: by name, most recently opened first, or newest created first. */
    fun sorted(files: List<NoteFile>, sort: Sort): List<NoteFile> = when (sort) {
        Sort.NAME -> files.sortedBy { it.name.lowercase() }
        Sort.EDITED -> files.sortedByDescending { it.opened }
        Sort.CREATED -> files.sortedByDescending { it.created }
    }
}
