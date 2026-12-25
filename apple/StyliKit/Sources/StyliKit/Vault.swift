import Foundation
#if canImport(Glibc)
import Glibc
#elseif canImport(Darwin)
import Darwin
#endif

// From Vault.kt. Left out, being Android only: hasAccess (the "all files" permission, MANAGE_EXTERNAL_STORAGE), rootDir
// (Android's Documents folder) and openAccessSettings (the system screen that grants it). The app gives the root folder.

/// The Tabularium on disk: plain folders and files that any app or computer can read and copy.
///
///   <root>/<Folder>/.folder.json                  name, colour, pinned
///   <root>/<Folder>/<File>.ink/note.json          what belongs to the note, and syncs: title, kind, made
///   <root>/<Folder>/<File>.ink/file.json          what is this device's: opened, pinned (and name, kind, created, for an older app)
///   <root>/<Folder>/<Name>.md                     a Markdown file: a plain file, exactly the text; its pin and opened time are in
///                                                 the folder's .folder.json ("files"), and the root's own .folder.json
///   <root>/.trash/<time>-<Name>.mdnote/           a trashed Markdown file: the .md and a trash.json
///   <root>/<Folder>/<File>.ink/page-001-<random>.stylog  one ink log per page (see InkLog.kt)
///   <root>/<Folder>/<File>.ink/pictures/          the picked file of each picture, named <sha256>.<ext>
///   <root>/<Folder>/<File>.ink/.deleted/          page logs of deleted pages (never erased)
///   <root>/.trash/<time>-<File>.ink/              a deleted file, with trash.json (where it came from, when)
///   <root>/.styli/seq                             the next event number for this device
///
/// Folders and notes are made, renamed, moved, trashed and restored on disk the moment the [Library] asks (see [Store]);
/// [autosave] writes the rest as it changes: new ink, and the small info files. Nothing is ever deleted except what the
/// user chose "delete for good" on.
public final class Vault {
    public let root: URL
    private let device: String
    private let clock: () -> Int

    /// Shared with the sync core, which changes the notebooks' folders too.
    public let lock: NotebookLock
    /// Called when a note the core may be waiting for was let go of.
    public var onLetGo: () -> Void = {}
    private var skipped = false // the last [autosave] left something for the core's sake
    private let meta: URL
    private let trashDir: URL
    private var written: [URL: String] = [:] // the last text written to each small file, so unchanged ones are not rewritten
    private var seq: Int = 0
    // Ink is appended to the logs by one background thread, so the fsync never stops the screen. [sending] (UI thread only) holds,
    // per page, the events handed to it but not yet confirmed; they stay in the page's log until the write succeeds, and a failed
    // write simply sends them again. Anything else that touches the files (a full [save], clips, copying) calls [flush] first.
    private let writer = DispatchQueue(label: "vault-writer")
    private let queues = NSLock() // guards [done], [failures] and [beforeWriteHook], which the writer thread touches too
    private var done: [() -> Void] = [] // run on the UI thread by [drain]
    private var failures: [String] = []
    private var sending = IdMap<PageModel, Set<Int>>()
    private var creating = Set<URL>() // logs handed over to be created, so a second batch appends instead of creating again
    private var aside = IdMap<PageModel, Bool>() // pages whose log was moved to .deleted
    private var beforeWriteHook: (() throws -> Void)?
    /// For tests: runs on the writer thread before each write.
    var beforeWrite: (() throws -> Void)? {
        get { queues.lock(); defer { queues.unlock() }; return beforeWriteHook }
        set { queues.lock(); beforeWriteHook = newValue; queues.unlock() }
    }

    // Kotlin's events are objects, and [sending] holds them by identity; Swift's are values. So each event in a page's log is
    // given a number here when first seen, kept beside the log in the same order. Only the page appends to its log (and empties
    // it on [PageModel.load], which only a fresh page from the reader gets), and only the vault takes events out of it.
    private var tags = IdMap<PageModel, [Int]>()
    private var nextTag = 0

    public init(_ root: URL, device: String = Vault.newWriter(), clock: @escaping () -> Int = { Int(Date().timeIntervalSince1970 * 1000) }) {
        self.root = URL(fileURLWithPath: root.path, isDirectory: false) // one form for every path, so paths compare as Java's Files do
        self.device = device; self.clock = clock
        lock = NotebookLock(self.root)
        meta = self.root.child(".styli")
        trashDir = self.root.child(".trash")
        seq = readSeq()
    }

    /// Waits for the background writes to finish, then settles them. Returns what went wrong, in plain words.
    @discardableResult
    public func flush() -> [String] {
        writer.sync {}
        return drain()
    }

    private func drain() -> [String] {
        while true {
            queues.lock(); let next = done.isEmpty ? nil : done.removeFirst(); queues.unlock()
            guard let f = next else { break }
            f()
        }
        queues.lock(); let out = failures; failures.removeAll(); queues.unlock()
        if !out.isEmpty { retryAll = true } // a failed write: look at every note again
        return out
    }

    // [autosave] saves only what changed: each folder (its list of children) and each note has its own fingerprint, remembered here.
    private var savedFolder = IdMap<Folder, Int>()
    private var savedNote = IdMap<NoteFile, Int>()
    private var retryAll = false // after a failed write: look at every note again

    /// Things that went wrong on the last [load] or [save], in plain words.
    public private(set) var problems: [String] = []

    // ---- The page logs' event numbers (see [tags]) ----

    /// The numbers of [p]'s log, one for each event, in order; new events get new numbers.
    private func tagsOf(_ p: PageModel) -> [Int] {
        var t = tags[p] ?? []
        if t.count > p.log.count { t = [] } // emptied by the page itself (see above): start again
        while t.count < p.log.count { t.append(nextTag); nextTag += 1 }
        tags[p] = t
        return t
    }

    /// Takes the events numbered [gone] out of [p]'s log.
    private func removeTagged(_ p: PageModel, _ gone: Set<Int>) {
        let t = tagsOf(p)
        let keep = t.indices.filter { !gone.contains(t[$0]) }
        p.log = keep.map { p.log[$0] }
        tags[p] = keep.map { t[$0] }
    }

    // ---- Loading ----

    /// Reads the vault into a library. With [pages] every note's ink is read too, and a note whose ink cannot be read is
    /// left out (alone on disk) and reported in [problems]. Without, only the folders and the small info files are read,
    /// which is quick; the app then reads each note's pages in the background ([readPages], [attachPages]).
    public func load(pages: Bool = true) -> Library {
        let lib = Library(clock)
        var found: [String] = []
        loadFolder(lib.root, root, &found, pages, readInfo(root.child(".folder.json")))
        for d in (trashDir.listFiles() ?? []).filter({ $0.isDir }).sorted(by: { utf16Less($0.lastPathComponent, $1.lastPathComponent) }) {
            guard let m = readMeta(d.child("trash.json")) else { continue }
            let from = ((m["from"] as? [Any?]) ?? []).compactMap { $0 as? String }
            if d.lastPathComponent.hasSuffix(Vault.MDNOTE) {
                guard let inner = (d.listFiles() ?? []).first(where: Vault.isMd) else { continue }
                let file = NoteFile(m["name"] as? String ?? String(inner.lastPathComponent.dropLast(3)), .markdown, nil, (m["created"] as? Int) ?? inner.lastModified, (m["opened"] as? Int) ?? inner.lastModified, pinned: m["pinned"] as? Bool == true)
                file.disk = d; file.modified = inner.lastModified
                lib.trash.append(Trashed(file, from, (m["at"] as? Int) ?? 0))
                continue
            }
            if let f = loadFile(d, &found, pages) { lib.trash.append(Trashed(f, from, (m["at"] as? Int) ?? 0)) }
        }
        problems = found
        attach(lib)
        return lib
    }

    private func loadFolder(_ f: Folder, _ dir: URL, _ found: inout [String], _ pages: Bool, _ info: JsonMap?) {
        loadMarkdown(f, dir, info)
        for d in (dir.listFiles() ?? []).sorted(by: { utf16Less($0.lastPathComponent.lowercased(), $1.lastPathComponent.lowercased()) }) {
            if !d.isDir || d.lastPathComponent.hasPrefix(".") { continue }
            if d.lastPathComponent.hasSuffix(".ink") { if let x = loadFile(d, &found, pages) { f.files.append(x) }; continue }
            // Remember what the info file says, so a save after launch does not rewrite it when nothing changed.
            let m = readInfo(d.child(".folder.json"))
            let child = Folder(nameOf(d, "", m), color(m?["color"]))
            child.pinned = m?["pinned"] as? Bool == true
            child.parent = f; child.disk = d
            f.folders.append(child)
            loadFolder(child, d, &found, pages, m)
        }
    }

    /// A colour as the info files keep it (Kotlin's Int, written as a signed number), or null.
    private func color(_ v: Any?) -> UInt32? { (v as? Int).map { UInt32(truncatingIfNeeded: $0) } }

    /// The plain `.md` files in [dir], with their pin, created and opened times from the folder's info file ([info]).
    private func loadMarkdown(_ f: Folder, _ dir: URL, _ info: JsonMap?) {
        let details = info?["files"] as? JsonMap
        for x in (dir.listFiles() ?? []).filter(Vault.isMd).sorted(by: { utf16Less($0.lastPathComponent.lowercased(), $1.lastPathComponent.lowercased()) }) {
            let e = details?[x.lastPathComponent] as? JsonMap
            let file = NoteFile(String(x.lastPathComponent.dropLast(3)), .markdown, nil, (e?["created"] as? Int) ?? x.lastModified, (e?["opened"] as? Int) ?? x.lastModified, pinned: e?["pinned"] as? Bool == true)
            file.disk = x; file.modified = x.lastModified
            f.files.append(file)
        }
    }

    private func loadFile(_ d: URL, _ found: inout [String], _ pages: Bool) -> NoteFile? {
        if !isNote(d) { return nil }
        var read: Pages? = nil
        if pages {
            do { read = try readPages(d) } catch { found.append(Vault.message(error)); return nil }
        }
        let m = noteInfo(d)
        let created = m?["created"] as? Int
        let file = NoteFile(
            nameOf(d, ".ink", m), m?["kind"] as? String == "pdf" ? .pdf : .ink, nil,
            created ?? clock(), (m?["opened"] as? Int) ?? created ?? clock(), pinned: m?["pinned"] as? Bool == true
        )
        file.dated = created != nil
        file.disk = d
        file.contested = contested(d)
        file.view = readInfo(d.child("view.json"))
        if let r = read { hand(file, r) }
        return file
    }

    /// A note's pages as read from disk, not yet handed to its [NoteFile].
    public final class Pages {
        let notebook: Notebook
        let names: [(String, PageModel)]
        let cover: PageModel?
        let blank: PageModel?
        init(_ notebook: Notebook, _ names: [(String, PageModel)], _ cover: PageModel? = nil, _ blank: PageModel? = nil) {
            self.notebook = notebook; self.names = names; self.cover = cover; self.blank = blank
        }
    }

    /// Reads the pages (and pictures) of the note in [dir]. It makes only new objects and touches nothing shared, so it may
    /// run on a background thread. Throws, in plain words, if a page cannot be read.
    public func readPages(_ dir: URL) throws -> Pages {
        let names = (dir.listFiles() ?? []).filter { $0.isFileOnDisk && Vault.pageNumber($0.lastPathComponent) != nil }.map { $0.lastPathComponent }.sorted(by: utf16Less)
        if names.isEmpty { // every page was deleted: a blank one to write on, not saved until the note is opened (see [waits])
            if !isNote(dir) { throw ModelError.io("\(dir.lastPathComponent) is not there any more") }
            let blank = PageModel()
            return Pages(Notebook(blank), [], readCover(dir), blank)
        }
        let pages: [(String, PageModel)] = try names.map { n in
            do { return (n, try InkLogReader.read(try dir.child(n).readBytes()).page) }
            catch { throw ModelError.io("\(dir.lastPathComponent)/\(n) could not be read (\(Vault.message(error))); it is left as it is") }
        }
        let nb = Notebook(pages[0].1)
        // A page alone in its cell keeps it; one whose cell is taken is placed after, so it cannot push another out of its own.
        var cells = Set<[Int32]>()
        var own: [(String, PageModel)] = [], clash: [(String, PageModel)] = []
        for x in pages { if cells.insert([x.1.page.col, x.1.page.row]).inserted { own.append(x) } else { clash.append(x) } }
        (Array(own.dropFirst()) + clash).forEach { nb.adopt($0.1) }
        for f in (dir.child(Vault.PICTURES_DIR).listFiles() ?? []) where f.isFileOnDisk && !f.lastPathComponent.hasPrefix(".") { _ = nb.pictureFiles.put(try f.readBytes()) }
        return Pages(nb, pages, readCover(dir))
    }

    /// Hands pages read by [readPages] from [dir] to [file] (on the UI thread). False if they no longer fit, because the
    /// note moved while they were read or already has pages: read it again.
    @discardableResult
    public func attachPages(_ file: NoteFile, _ dir: URL, _ pages: Pages, _ stamp: Int? = nil) -> Bool {
        if file.disk != dir || file.notebook != nil || file.stamp != (stamp ?? file.stamp) { return false }
        // A note that was saved stays saved: its pages arriving is not a change to write.
        let clean = savedNote[file].map { $0 == noteFingerprint(file, view: true) || $0 == noteFingerprint(file, view: false) } == true
        let withView = savedNote[file] == noteFingerprint(file, view: true)
        hand(file, pages)
        if clean { savedNote[file] = noteFingerprint(file, view: withView) }
        return true
    }

    /// The pages of [file], read from [dir], could not be read: it is marked so it is never written. Ignored if it moved meanwhile.
    public func pagesFailed(_ file: NoteFile, _ dir: URL, _ why: String?) {
        if file.disk == dir && file.notebook == nil { file.loadError = why ?? "its pages could not be read" }
    }

    private func hand(_ file: NoteFile, _ pages: Pages) {
        file.notebook = pages.notebook
        pages.names.forEach { (n, p) in file.pageNames[ObjectIdentifier(p)] = (p, n) }
        file.blank = pages.blank
        if file.cover == nil { file.cover = pages.cover }
    }

    /// Reads a small info file, remembering its text so a save that would write the same text leaves it alone.
    private func readInfo(_ f: URL) -> JsonMap? {
        guard f.isFileOnDisk, let text = try? f.readText() else { return nil }
        written[f] = text
        return try? MiniJson.parse(text)
    }

    /// True for a notebook's folder: one with a page, or with none left but what says it is a note.
    private func isNote(_ d: URL) -> Bool {
        d.child(Vault.NOTE).isFileOnDisk || d.child("file.json").isFileOnDisk || (d.listFiles() ?? []).contains { $0.isFileOnDisk && Vault.pageNumber($0.lastPathComponent) != nil }
    }

    /// True if the sync kept a log in the notebook [d] in two versions (see ConflictPrefix in the core), or its Markdown has a clash in it.
    private func contested(_ d: URL) -> Bool {
        (d.listNames() ?? []).contains { $0.hasPrefix("conflict-") && $0.hasSuffix(".stylog") } || ConvertState.markdownContested(d)
    }

    /// What [d]'s file.json says (null if it has none), with what its note.json says in its place: the note's own name, kind and time.
    private func noteInfo(_ d: URL) -> JsonMap? {
        let own = readInfo(d.child("file.json"))
        guard let note = readInfo(d.child(Vault.NOTE)) else { return own }
        var m = own ?? JsonMap()
        if let t = note["title"] as? String, !t.allSatisfy({ $0.isWhitespace }) { m.put("name", t) }
        if let k = note["kind"] as? String { m.put("kind", k) }
        if let c = note["made"] as? Int { m.put("created", c) }
        return m
    }

    /// Writes what belongs to [file] itself, only where it says something else: it syncs, so every write goes to every device.
    /// The kind and time never change, a time that is not known is not made up, and fields this app does not know are kept. A
    /// file that cannot be read is left alone. Unless the note is being [named], its title stays as long as it shows as it should.
    private func writeNote(_ file: NoteFile, _ dir: URL, _ name: String, named: Bool) throws {
        let f = dir.child(Vault.NOTE)
        if !f.isFileOnDisk {
            var m: JsonMap = ["title": name, "kind": file.kind == .pdf ? "pdf" : "ink"]
            if file.dated { m.put("made", file.created) }
            if let p = file.preset { m.put("preset", p) }
            try writeMeta(f, m)
            return
        }
        guard var m = readInfo(f) else { return }
        if named ? (m["title"] as? String == name) : (nameOf(dir, ".ink", noteInfo(dir)) == name) { return }
        m.put("title", name)
        try writeMeta(f, m)
    }

    /// The name to show for the folder [dir]: what its info file says, unless the folder was renamed outside the app (its name
    /// is not the one the app would have given it, with or without a " (2)"), in which case the new name on disk wins.
    private func nameOf(_ dir: URL, _ suffix: String, _ info: JsonMap?) -> String {
        let n = dir.lastPathComponent
        let onDisk = !suffix.isEmpty && n.hasSuffix(suffix) ? String(n.dropLast(suffix.count)) : n
        guard let saved = info?["name"] as? String else { return onDisk }
        if dir.parentDir == trashDir { return saved } // trashed folders are named "<time>-<name>"
        let want = Vault.safe(saved)
        if onDisk == want { return saved }
        // Kotlin's Regex(Regex.escape(want) + " \\(\\d+\\)"): the name, a space, and a number in brackets
        let head = want + " ("
        if onDisk.hasPrefix(head) && onDisk.hasSuffix(")") && onDisk.count > head.count + 1 {
            let digits = onDisk.dropFirst(head.count).dropLast()
            if digits.unicodeScalars.allSatisfy({ ("0"..."9").contains($0) }) { return saved }
        }
        return onDisk
    }

    private func readMeta(_ f: URL) -> JsonMap? {
        guard f.isFileOnDisk, let text = try? f.readText() else { return nil }
        return try? MiniJson.parse(text)
    }

    // ---- Saving ----

    /// True if something has changed that is not saved yet. Cheap: it only looks at memory.
    public func dirty(_ lib: Library, _ open: NoteFile? = nil) -> Bool {
        retryAll || lib.root.allFolders().contains { f in
            savedFolder[f] != folderFingerprint(f) || f.files.contains { !$0.missing && savedNote[$0] != noteFingerprint($0, view: $0 !== open) }
        }
    }

    /// The one-second autosave: writes only what changed since the last save. A folder whose list of children changed (a new,
    /// renamed, moved or deleted note or folder, a folder's colour or pin) is synced on its own, a note whose own content changed
    /// (ink, its name, pin, opened time) is saved on its own. (The trash changes on the spot, see [Store].) Where [open] is
    /// scrolled to is left for when it is left. Nothing here walks the disk. Null if there was nothing to save, otherwise
    /// what went wrong (empty if nothing did).
    @discardableResult
    public func autosave(_ lib: Library, _ open: NoteFile?) -> [String]? {
        let failed = drain()
        if !failed.isEmpty { problems = failed; return failed } // the events are still in the log: the next call sends them again
        working = lib
        skipped = false
        var dirtyFolders: [Folder] = []
        var dirtyNotes = IdMap<NoteFile, Bool>()
        var dirtyOrder: [NoteFile] = []
        for f in lib.root.allFolders() { // a folder before the folders inside it
            if retryAll || savedFolder[f] != folderFingerprint(f) { dirtyFolders.append(f) }
            for n in f.files where !n.missing && (retryAll || savedNote[n] != noteFingerprint(n, view: n !== open)) {
                if dirtyNotes[n] == nil { dirtyNotes[n] = true; dirtyOrder.append(n) }
            }
        }
        if dirtyFolders.isEmpty && dirtyOrder.isEmpty { letGo(); return nil }
        var found: [String] = []
        lock.synchronized {
            do {
                if !dirtyFolders.isEmpty { _ = root.mkdirs(); _ = meta.mkdirs(); let nm = root.child(".nomedia"); if !nm.exists { _ = FileManager.default.createFile(atPath: nm.path, contents: Data()) } }
                var doneNotes = IdMap<NoteFile, Bool>()
                for f in dirtyFolders {
                    guard let dir = f === lib.root ? root : f.disk else { continue }
                    try syncChildren(f, dir, dirtyNotes, &doneNotes, &found)
                }
                for n in dirtyOrder where doneNotes[n] == nil {
                    if let d = n.disk { if lock.held(d) { skipped = true } else { try syncFile(n, d, &found, later: true) } }
                }
            } catch { found.append("could not save: \(Vault.message(error))") }
        }
        problems = found
        if found.isEmpty && !skipped { remember(lib, open); retryAll = false }
        letGo()
        return found
    }

    /// Lets the core have the closed notes that are wholly on disk. An event leaves its page's log only once it is written.
    private func letGo() {
        func written(_ n: NoteFile, _ d: URL, _ nb: Notebook) -> Bool {
            n.loadError == nil && savedNote[n] == noteFingerprint(n) && nb.pages.allSatisfy { p in
                waits(n, p) || (p.log.isEmpty && n.pageNames[ObjectIdentifier(p)].map { d.child($0.name) }.map { !creating.contains($0) && $0.exists } == true)
            }
        }
        if lock.letGo({ n in guard let d = n.disk, let nb = n.notebook else { return true }; return written(n, d, nb) }) { onLetGo() }
    }

    /// One folder's own children: each in its place, with its info file; the folders inside are synced if they changed.
    private func syncChildren(_ f: Folder, _ dir: URL, _ dirtyNotes: IdMap<NoteFile, Bool>, _ doneNotes: inout IdMap<NoteFile, Bool>, _ found: inout [String]) throws {
        if f !== working?.root && !dir.isDir { return } // taken away outside the app: never made again behind the person's back (see [rescan])
        var used = Set<String>()
        for c in f.folders {
            let want = pick(dir, Vault.safe(c.name), "", c.disk, &used)
            if want != c.disk, let d = c.disk, lock.held(d) { skipped = true; continue }
            c.disk = try place(c.disk, want) { old, new in shift(c, old, new) }
            try writeMeta(want.child(".folder.json"), folderMeta(c))
        }
        for file in f.files {
            if file.missing { continue }
            if file.kind == .markdown { file.disk = try placeMarkdown(file, dir, Vault.safe(file.name), &used); continue }
            let want = pick(dir, Vault.safe(file.name), ".ink", file.disk, &used)
            if lock.held(want) || file.disk.map(lock.held) == true { skipped = true; doneNotes[file] = true; continue }
            if file.disk == nil { lock.made(file) }
            file.disk = try place(file.disk, want) { old, new in shiftFile(file, old, new) }
            if dirtyNotes[file] != nil { try syncFile(file, want, &found, later: true); doneNotes[file] = true }
        }
        // The Markdown files' details live in their folder's own info file (the root's too).
        if f === working?.root { try writeRootMeta(f) } else if f.files.contains(where: { $0.kind == .markdown }) { try writeMeta(dir.child(".folder.json"), folderMeta(f)) }
    }

    /// What was saved, as of now: each folder's and note's fingerprint ([open]'s scroll position left out).
    private func remember(_ lib: Library, _ open: NoteFile?) {
        savedFolder.removeAll(); savedNote.removeAll()
        for f in lib.root.allFolders() {
            savedFolder[f] = folderFingerprint(f)
            for n in f.files { savedNote[n] = noteFingerprint(n, view: n !== open) }
        }
    }

    /// Saves everything not saved yet, scroll positions included, and waits until it is on disk: for leaving the app, and
    /// before anything that copies the files. Anything that fails is listed in [problems] and tried again next time.
    @discardableResult
    public func save(_ lib: Library) -> [String] {
        flush() // a write that failed earlier is sent again by the autosave below
        var found = autosave(lib, nil) ?? []
        found.append(contentsOf: flush())
        problems = found
        if found.isEmpty { if !skipped { remember(lib, nil) }; letGo() } // the writes are confirmed: their pages' logs are empty now
        return found
    }

    /// One file's folder: its small info file, its pages, and no trace of having been in the trash.
    private func syncFile(_ file: NoteFile, _ dir: URL, _ found: inout [String], later: Bool = false) throws {
        if file.kind == .markdown { return } // plain text, written by the editor; only its details are kept here (see [folderMeta])
        if file.notebook != nil && file.loadError != nil { return } // changed outside the app while it had newer ink: left exactly as the disk has it
        if dir.parentDir != trashDir { _ = dir.child("trash.json").delete() } // in the trash it must stay: without it the file is not listed there
        try writeMeta(dir.child("file.json"), fileMeta(file, file.name))
        try writeNote(file, dir, file.name, named: false)
        if let v = file.view { try writeMeta(dir.child("view.json"), v) }
        guard let nb = file.notebook else { return }
        let live = nb.pages
        let gone = dir.child(".deleted")
        for p in live {
            if waits(file, p) { continue }
            // In the background pass, a page with nothing to send is already on disk: skip its file checks (slow on shared storage).
            // A page whose log was moved aside (deleted, then brought back by an undo) is never skipped: its file has to come back.
            if later && file.pageNames[ObjectIdentifier(p)] != nil && aside[p] == nil && tagsOf(p).allSatisfy({ (sending[p] ?? []).contains($0) }) { continue }
            let name: String
            if let n = file.pageNames[ObjectIdentifier(p)]?.name { name = n } else { name = nextPageName(dir, file); file.pageNames[ObjectIdentifier(p)] = (p, name) }
            let inGone = gone.child(name)
            if inGone.exists && !dir.child(name).exists { // a deleted page was brought back
                if !inGone.renameTo(dir.child(name)) { throw ModelError.io("could not bring back \(inGone.lastPathComponent)") }
            }
            aside[p] = nil
            do { try writePictures(nb, p, dir); if later { try writePageLater(file, p, dir.child(name)) } else { try writePage(file, p, dir.child(name)) } }
            catch { found.append("\(file.name): \(Vault.message(error))") }
        }
        for (_, entry) in file.pageNames {
            let (p, name) = entry
            if live.contains(where: { $0 === p }) { continue }
            let from = dir.child(name)
            if from.exists { flush(); _ = gone.mkdirs(); if !from.renameTo(gone.child(name)) { throw ModelError.io("could not move \(name) aside") }; aside[p] = true }
            // a deleted page keeps its name, so undoing the delete finds its file again
        }
    }

    /// True for the blank page shown in a note with none, until the note is opened or it is written on: or each device would add one.
    private func waits(_ file: NoteFile, _ p: PageModel) -> Bool {
        p === file.blank && file.pageNames[ObjectIdentifier(p)] == nil && p.log.isEmpty && !lock.isOpen(file)
    }

    /// Writes the files of the pictures on [p] (and any in its unsaved events) that are not on disk yet, before the log that names them.
    private func writePictures(_ nb: Notebook, _ p: PageModel, _ dir: URL) throws {
        let live = Set(p.pictures.map { $0.id })
        let pics = p.pictures + p.log.compactMap { e -> Picture? in if case let .pictureSet(x) = e { return x }; return nil }
        for pic in pics {
            guard let target = pictureFile(dir, pic.file) else { throw ModelError.io("the picture \(pic.file) has a name that is not allowed") }
            if target.exists { continue }
            guard let bytes = nb.pictureFiles.get(pic.sha) else { if live.contains(pic.id) { throw ModelError.io("the picture \(pic.file) has lost its file") }; continue }
            _ = target.parentDir.mkdirs()
            try atomicWrite(target, bytes)
        }
    }

    /// The file of the picture [name] in [dir]'s pictures folder, or null if the name would land anywhere else.
    private func pictureFile(_ dir: URL, _ name: String) -> URL? {
        let pics = dir.child(Vault.PICTURES_DIR)
        let f = pics.child(name)
        // Java's canonicalFile, in two steps, because Apple's resolvingSymlinksInPath leaves a path that is not there as it
        // is: `.` and `..` taken out, then, for a file that is there, links followed.
        if name.isEmpty || f.standardizedFileURL.deletingLastPathComponent().path != pics.standardizedFileURL.path { return nil }
        if f.exists && f.resolvingSymlinksInPath().deletingLastPathComponent().path != pics.resolvingSymlinksInPath().path { return nil }
        return f
    }

    private func nextPageName(_ dir: URL, _ file: NoteFile) -> String {
        var taken = Set(file.pageNames.values.map { $0.name })
        dir.child(".deleted").listNames()?.forEach { taken.insert($0) }
        dir.listNames()?.forEach { taken.insert($0) }
        let numbers = Set(taken.compactMap { Vault.pageNumber($0) })
        // The number keeps the order the pages were made in; the random part keeps two devices that each add one while offline apart.
        var n = 1
        while numbers.contains(n) { n += 1 }
        return "page-" + String(format: "%03d", n) + "-" + Vault.newWriter() + ".stylog"
    }

    /// Adds whole records to the end of a log. A record that a crash cut short is taken off first: written after it, the new ones
    /// could not be read, and neither could the note. A write that fails is taken back, so trying again cannot write them twice.
    private func append(_ log: URL, _ bytes: Data) throws {
        guard let f = FileHandle(forUpdatingAtPath: log.path) else { throw ModelError.io("\(log.path) (could not be opened)") }
        defer { try? f.close() }
        let whole = try InkLogReader.wholeLength(f)
        do { try f.truncate(atOffset: UInt64(whole)); try f.seek(toOffset: UInt64(whole)); try f.write(contentsOf: bytes); try f.synchronize() }
        catch { try? f.truncate(atOffset: UInt64(whole)); throw ModelError.io(Vault.message(error)) }
    }

    /// Appends the page's new events to its log (the whole log, with a header, if it is new).
    private func writePage(_ file: NoteFile, _ p: PageModel, _ target: URL) throws {
        let events = p.log
        let t = tagsOf(p)
        let exists = target.exists
        if exists && events.isEmpty { return }
        let w = InkLogWriter(device, seq: seq, clock: clock)
        let bytes = exists ? w.encode(events) : w.header() + w.encode([.pageChanged(p.page)] + events)
        // The numbers are reserved first: a crash can skip some but never use one twice.
        try writeSeq(w.nextSeq); seq = w.nextSeq
        if exists { try append(target, bytes) } else { try atomicWrite(target, bytes) }
        removeTagged(p, Set(t))
    }

    /// Like [writePage], but the encoding is done here and the writing is left to the background thread (see [writer]).
    private func writePageLater(_ file: NoteFile, _ p: PageModel, _ target: URL) throws {
        let mine = sending[p] ?? []
        let t = tagsOf(p)
        let pick = t.indices.filter { !mine.contains(t[$0]) }
        let events = pick.map { p.log[$0] }
        let exists = target.exists || creating.contains(target)
        if exists && events.isEmpty { return }
        let w = InkLogWriter(device, seq: seq, clock: clock)
        let bytes = exists ? w.encode(events) : w.header() + w.encode([.pageChanged(p.page)] + events)
        let next = w.nextSeq
        seq = next // the numbers are reserved now; the file on disk catches up in the job, before the log
        let sent = Set(pick.map { t[$0] })
        sending[p] = mine.union(sent)
        if !exists { creating.insert(target) }
        let created = !exists
        let name = file.name
        writer.async { [self] in
            do {
                try beforeWrite?()
                if exists && !target.exists { throw ModelError.io("\(target.lastPathComponent) is missing") } // its creation failed: the events go round again
                try writeSeq(next)
                if exists { try append(target, bytes) } else { try atomicWrite(target, bytes) }
                later { [self] in sending[p] = (sending[p] ?? []).subtracting(sent); removeTagged(p, sent); if created { creating.remove(target) } }
            } catch {
                queues.lock(); failures.append("\(name): \(Vault.message(error))"); queues.unlock()
                later { [self] in sending[p] = (sending[p] ?? []).subtracting(sent); if created { creating.remove(target) } }
            }
        }
    }

    /// Queues [f] to run on the UI thread at the next [drain].
    private func later(_ f: @escaping () -> Void) { queues.lock(); done.append(f); queues.unlock() }

    /// Deletes a file the user chose to delete for good. Only ever inside the trash folder.
    private func removeFromTrash(_ f: NoteFile, _ found: inout [String]) -> Bool {
        guard let d = f.disk else { return true }
        if d.parentDir != trashDir { found.append("will not delete \(d.lastPathComponent): it is not in the trash"); return false }
        if !d.deleteRecursively() { found.append("could not delete \(d.lastPathComponent)"); return false }
        for k in written.keys where k.path.hasPrefix(d.path) { written[k] = nil }
        f.disk = nil
        return true
    }

    /// Removes the (empty) directory of a folder that was deleted; its files are in the trash by now.
    @discardableResult
    private func removeFolder(_ f: Folder) -> Bool {
        guard let d = f.disk else { return true }
        _ = d.child(".folder.json").delete(); written[d.child(".folder.json")] = nil
        return !d.exists || d.delete() || ((d.listNames() ?? []).isEmpty == false) // not empty: leave it, it holds something not ours
    }

    private func fileMeta(_ file: NoteFile, _ name: String) -> JsonMap {
        ["name": name, "kind": file.kind == .pdf ? "pdf" : "ink", "created": file.created, "opened": file.opened, "pinned": file.pinned]
    }

    // ---- Changes made on the spot ----
    // Renaming, moving, making, deleting and restoring happen on disk the moment they are asked for (see [Store]); the
    // [Library] changes only once the disk has. Each step that can fail comes before the one that cannot be undone, so a
    // refusal leaves things as they were and a crash in between leaves something that still loads. [autosave] then only
    // writes the small info files and ink, and finds the folders already in place.

    /// Makes [lib]'s changes happen here on the spot. [load] does this; a library made in memory can be attached later.
    public func attach(_ lib: Library) {
        working = lib; lib.store = VaultStore(self); remember(lib, nil)
        // A note from before there was a note.json gets one, so its kind and time reach the other devices with it.
        for (_, n) in lib.root.allFiles() where n.kind != .markdown && n.disk.map({ !$0.child(Vault.NOTE).isFileOnDisk }) == true { savedNote[n] = nil }
    }

    private var settleFolders: [Folder] = []
    private var settleOk = true

    private func dirOf(_ f: Folder) throws -> URL {
        if f === working?.root { return root }
        guard let d = f.disk else { throw ModelError.io("the folder \"\(f.name)\" is not saved yet") }
        return d
    }

    /// The sync core's trash, once the app has one (set by the screen). Synced notes are deleted through it.
    public var coreTrash: CoreTrash? {
        get { coreLock.lock(); defer { coreLock.unlock() }; return core }
        set { coreLock.lock(); core = newValue; coreLock.unlock() }
    }
    private var core: CoreTrash?
    // Kotlin's synchronized maps: the core's part of a delete may run on another thread.
    private let coreLock = NSLock()
    private var coreIds = IdMap<NoteFile, String>() // trashed files that live in the core's trash
    private var restored = IdMap<NoteFile, String>() // put back by the core, waiting for [Store.fileAt]
    private var purged = IdMap<NoteFile, Bool>() // deleted for good by the core, waiting for [Store.purge]
    private var cleared = IdMap<NoteFile, String>() // files [Store.prepareDelete] moved to the core's trash, waiting for [Store.toTrash]
    private func synced<T>(_ body: () throws -> T) rethrows -> T { coreLock.lock(); defer { coreLock.unlock() }; return try body() }

    private func rel(_ f: URL) -> String { f.relative(to: root) }

    /// Makes [lib]'s trash agree with the core's: notes it holds that the list lacks are added (a delete that came from the atrium), notes it no longer holds are dropped. UI thread. Returns whether anything changed.
    @discardableResult
    public func applyCoreTrash(_ lib: Library, _ entries: [CoreTrashed]) -> Bool {
        let ids = Set(entries.map { $0.id })
        let had = Set(lib.trash.compactMap { $0.coreId })
        let gone = lib.trash.filter { $0.coreId != nil && !ids.contains($0.coreId!) }
        lib.trash.removeAll { t in gone.contains { $0 === t } }; synced { gone.forEach { coreIds[$0.file] = nil } }
        for e in entries where !had.contains(e.id) {
            let file: NoteFile
            if let dir = e.dir {
                var ignored: [String] = []
                if let f = loadFile(root.child(dir), &ignored, false) { file = f } else {
                    file = NoteFile(e.name.hasSuffix(".ink") ? String(e.name.dropLast(4)) : e.name, .ink, nil, e.deletedAt, e.deletedAt); file.dated = false
                }
            } else {
                file = NoteFile(e.name.hasSuffix(".md") ? String(e.name.dropLast(3)) : e.name, .markdown, nil, e.deletedAt, e.deletedAt)
            }
            synced { coreIds[file] = e.id }
            lib.trash.append(Trashed(file, e.folder.split(separator: "/", omittingEmptySubsequences: false).map(String.init).filter { !$0.isEmpty && $0 != "." }, e.deletedAt, e.id, e.stillOnAtrium))
        }
        return !gone.isEmpty || entries.contains { !had.contains($0.id) }
    }

    /// Drops what is in memory of [n]'s pages, to be read again from the disk.
    private func unread(_ n: NoteFile) {
        n.notebook = nil; n.pageNames.removeAll(); n.loadError = nil; n.cover = nil; n.coverStamp += 1; n.stamp += 1
    }

    /// Kotlin's anonymous `object : Store` inside Vault. It holds the vault, as the Kotlin object does through its outer `this`.
    private final class VaultStore: Store {
        let v: Vault
        init(_ v: Vault) { self.v = v }

        func saveAll() { if let w = v.working { v.save(w) } }

        func prepareDelete(_ file: NoteFile, _ scope: DeleteScope) throws {
            let d = file.disk; let core = v.coreTrash
            let id = core != nil && d != nil && d!.exists ? try core!.idFor(v.rel(d!)) : nil
            guard let id else { if scope == .everywhere { throw ModelError.io("it does not sync, so it can only be deleted from this device") }; return }
            if scope == .everywhere { try core!.deleteEverywhere(id) } else { try core!.clearHere(id) }
            v.synced { v.cleared[file] = id }
        }
        func prepareRestore(_ file: NoteFile) throws {
            guard let id = v.synced({ v.coreIds[file] }) else { return }
            guard let core = v.coreTrash else { throw ModelError.io("sync is not available, so \"\(file.name)\" cannot be brought back yet") }
            let path = try core.restore(id)
            v.synced { v.restored[file] = path }
        }
        func preparePurge(_ file: NoteFile) throws {
            guard let id = v.synced({ v.coreIds[file] }) else { return }
            guard let core = v.coreTrash else { throw ModelError.io("sync is not available, so \"\(file.name)\" cannot be deleted for good yet") }
            try core.forever(id)
            v.synced { v.coreIds[file] = nil; v.purged[file] = true }
        }

        func begin(_ folders: [Folder], _ trash: Bool) {
            v.settleFolders.removeAll(); v.settleOk = true
            // Only what was saved before the change can be marked saved after it: anything else still waits for [autosave].
            v.settleFolders.append(contentsOf: folders.filter { v.savedFolder[$0] == v.folderFingerprint($0) })
        }

        func settled() {
            if v.settleOk { v.settleFolders.forEach { v.savedFolder[$0] = v.folderFingerprint($0) } }
            v.settleFolders.removeAll()
        }

        func folderAt(_ f: Folder, _ to: Folder, _ name: String) throws {
            try v.lock.synchronized {
                try v.lock.check(f.disk)
                let dir = try v.dirOf(to)
                v.flush() // nothing may still be on its way into the old place
                let fresh = f.disk == nil
                var used = Set<String>()
                f.disk = try v.place(f.disk, v.pick(dir, Vault.safe(name), "", f.disk, &used)) { old, new in v.shift(f, old, new) }
                if fresh { v.settleFolders.append(f) } // new and empty: nothing in it to write
                var m = v.folderMeta(f); m.put("name", name)
                do { try v.writeMeta(f.disk!.child(".folder.json"), m) }
                catch { v.settleOk = false } // the move happened; [autosave] writes the info file again
            }
        }

        func fileAt(_ file: NoteFile, _ to: Folder, _ name: String) throws {
            try v.lock.synchronized {
                if file.kind != .markdown && v.synced({ v.coreIds[file] != nil }) {
                    // The core put it back where it was (prepareRestore). Not touched here, since the core may have it again by now: a
                    // different name or folder is seen to by [autosave], once the folder is free.
                    guard let path = v.synced({ v.restored.remove(file) }) else { throw ModelError.io("it is in the sync core's trash") }
                    v.synced { v.coreIds[file] = nil }
                    file.disk = v.root.child(path); file.missing = false
                    v.unread(file)
                    v.savedNote[file] = nil; v.settleOk = false
                    return
                }
                try v.lock.check(file.disk)
                let dir = try v.dirOf(to)
                v.flush()
                if file.kind == .markdown {
                    if let path = v.synced({ v.restored.remove(file) }) { // the core put it back (prepareRestore); a different name is made below
                        v.synced { v.coreIds[file] = nil }; file.disk = v.root.child(path); file.modified = file.disk!.lastModified
                    }
                    if v.synced({ v.coreIds[file] != nil }) { throw ModelError.io("it is in the sync core's trash") } // never made again empty
                    var used = Set<String>()
                    file.disk = try v.placeMarkdown(file, dir, Vault.safe(name), &used); v.settleOk = false; return // its details follow in the folders' info files: not settled, so [autosave] writes them
                }
                let was = file.disk
                var used = Set<String>()
                let want = v.pick(dir, Vault.safe(name), ".ink", was, &used)
                try v.lock.check(want) // the core may be about to make it
                if was == nil { v.lock.made(file) }
                file.disk = try v.place(was, want) { old, new in v.shiftFile(file, old, new) }
                _ = file.disk!.child("trash.json").delete() // out of the trash (if it was in it)
                do { try v.writeMeta(file.disk!.child("file.json"), v.fileMeta(file, name)); try v.writeNote(file, file.disk!, name, named: true) } catch { v.settleOk = false }
            }
        }

        func toTrash(_ file: NoteFile, _ from: [String], _ at: Int, _ scope: DeleteScope) throws -> String? {
            try v.lock.synchronized {
                // A synced note goes through the core's trash, because the sync's delete markers come from it: the core has already taken it
                // (prepareDelete). Anything the core does not track keeps the app's own trash.
                if let id = v.synced({ v.cleared.remove(file) }) { v.synced { v.coreIds[file] = id }; file.disk = nil; v.settleOk = false; return id }
                try v.lock.check(file.disk)
                v.flush()
                guard let d = file.disk else { throw ModelError.io("\"\(file.name)\" is not saved yet; try again in a moment") } // autosave makes it within a second
                if file.kind == .markdown {
                    file.disk = try v.trashMarkdown(file, d, from, at); v.settleOk = false; return nil
                }
                var found: [String] = []
                try v.syncFile(file, d, &found) // its ink so far goes with it
                if let first = found.first { throw ModelError.io(first) }
                // The note in its folder with a trash.json still loads as a note; in the trash without one it would not be listed.
                let mark = d.child("trash.json")
                try v.writeMeta(mark, ["from": from.map { $0 as Any? }, "at": at])
                _ = v.trashDir.mkdirs()
                do { var used = Set<String>(); file.disk = try v.place(d, v.pick(v.trashDir, "\(at)-\(Vault.safe(file.name))", ".ink", d, &used)) { old, new in v.shiftFile(file, old, new) } }
                catch { _ = mark.delete(); v.written[mark] = nil; throw error }
                return nil
            }
        }

        func removeFolder(_ f: Folder) { v.removeFolder(f) }

        func purge(_ file: NoteFile) throws {
            v.flush()
            if v.synced({ v.purged.remove(file) }) != nil { return } // the core deleted it (preparePurge)
            if v.synced({ v.coreIds[file] != nil }) { throw ModelError.io("it is in the sync core's trash") }
            var found: [String] = []
            if !v.removeFromTrash(file, &found) { throw ModelError.io(found.first ?? "could not delete \(file.name)") }
        }
    }

    // ---- Changes made outside the app ----
    // Another app or a computer may change the folder while this one is in the background. On coming back, [rescan] compares
    // the disk with the library and changes only the library in memory: it never writes, moves or deletes a file. A note
    // whose folder is gone stays, marked missing and never written, until the person [putBack]s it or forgets it.

    /// What [look] found: a signature (names, sizes, times) of every folder's info file and every note, and the ones too fresh to trust.
    public final class Seen {
        public let sig: [URL: String]
        public let fresh: Set<URL>
        public init(_ sig: [URL: String], _ fresh: Set<URL>) { self.sig = sig; self.fresh = fresh }
    }

    /// The signatures from the last [mark] (null until then, or while it is running): what the disk looked like when the app was left.
    public var baseline: [URL: String]? {
        get { coreLock.lock(); defer { coreLock.unlock() }; return base }
        set { coreLock.lock(); base = newValue; coreLock.unlock() }
    }
    private var base: [URL: String]? // Kotlin's @Volatile field behind [baseline]

    /// A file modified more recently than this (ms) may be half written, so it is left for the next scan.
    var settleMs = 2000

    /// Walks the disk and reads nothing but names and times. Safe on any thread.
    public func look() -> Seen {
        var sig: [URL: String] = [:]; var fresh = Set<URL>()
        let cutoff = Int(Date().timeIntervalSince1970 * 1000) - settleMs
        func stat(_ f: URL, _ into: inout String, _ d: URL) {
            if f.isFileOnDisk { into += "\(f.lastPathComponent):\(f.length):\(f.lastModified);"; if f.lastModified > cutoff { fresh.insert(d) } }
        }
        func walk(_ dir: URL) {
            guard let kids = dir.listFiles() else { return }
            var own = ""; stat(dir.child(".folder.json"), &own, dir)
            sig[dir] = own
            for d in kids {
                if Vault.isMd(d) { sig[d] = "\(d.length):\(d.lastModified)"; if d.lastModified > cutoff { fresh.insert(d) }; continue }
                if !d.isDir || d.lastPathComponent.hasPrefix(".") { continue }
                if !d.lastPathComponent.hasSuffix(".ink") { walk(d); continue }
                guard let all = d.listFiles() else { continue }
                let pages = all.filter { $0.isFileOnDisk && Vault.pageNumber($0.lastPathComponent) != nil }.sorted { utf16Less($0.lastPathComponent, $1.lastPathComponent) }
                if !isNote(d) { continue }
                var s = ""; stat(d.child("file.json"), &s, d); stat(d.child(Vault.NOTE), &s, d)
                pages.forEach { stat($0, &s, d) }
                sig[d] = s
            }
        }
        walk(root)
        return Seen(sig, fresh)
    }

    /// Remembers what the disk looks like now (call on a background thread after [save], when the app is left).
    public func mark() { let s = look(); baseline = s.sig.filter { !s.fresh.contains($0.key) } }

    public final class Rescanned {
        public var changed: Bool
        public var pending: Bool
        public var reloaded: [NoteFile] = []
        public var conflicts: [NoteFile] = [] // newer ink here that could not be saved as a copy: kept in memory, never written
        public var copies: [(String, String)] = [] // a note changed outside while holding newer ink: its name, and the name of the copy that kept the ink
        public init(changed: Bool = false, pending: Bool = false) { self.changed = changed; self.pending = pending }
    }

    private func unsaved(_ n: NoteFile, _ open: NoteFile?) -> Bool { savedNote[n] != noteFingerprint(n, view: n !== open) }

    /// Brings [lib] in line with [seen] (from [look]), on the UI thread. New folders and notes appear; a note whose files
    /// changed is read again (through the usual background reader) unless it holds ink not saved yet, in which case that ink is
    /// saved as a new note beside it ([Rescanned.copies]; if that fails it stays in memory, never written, in [Rescanned.conflicts]); a note found in a new place (same created time as a
    /// missing one) follows it; a note whose folder is gone is marked missing. Notes in the trash are not looked at. With
    /// [foreground] (the app is open, and a sync may have pulled files) ink notes are left alone and only Markdown files and
    /// folders are followed.
    @discardableResult
    public func rescan(_ lib: Library, _ seen: Seen, _ open: NoteFile?, foreground: Bool = false) -> Rescanned {
        lock.synchronized { rescanLocked(lib, seen, open, foreground) }
    }

    private func rescanLocked(_ lib: Library, _ seen: Seen, _ open: NoteFile?, _ foreground: Bool) -> Rescanned {
        let out = Rescanned(pending: !seen.fresh.isEmpty)
        if !root.isDir { return out } // an unplugged card or a moved root: nothing to learn, and nothing is marked missing
        flush()
        let base = baseline
        func changedOnDisk(_ d: URL) -> Bool { base != nil && base![d] != seen.sig[d] }
        let cleanFolders = lib.root.allFolders().filter { savedFolder[$0] == folderFingerprint($0) }
        let cleanNotes = lib.root.allFiles().map { $0.1 }.filter { !unsaved($0, open) }
        var folders: [URL: Folder] = [root: lib.root]
        lib.root.allFolders().forEach { f in if let d = f.disk { folders[d] = f } }
        var touchedFolders: [Folder] = []; var touchedNotes: [NoteFile] = []

        for d in seen.sig.keys.filter({ !$0.lastPathComponent.hasSuffix(".ink") && $0 != root && $0.isDir }).sorted(by: { $0.path.utf16.count < $1.path.utf16.count }) {
            guard let parent = folders[d.parentDir] else { continue }
            let had = folders[d]
            if seen.fresh.contains(d) { continue }
            let m = readInfo(d.child(".folder.json"))
            if had == nil {
                let c = Folder(nameOf(d, "", m), color(m?["color"]))
                c.pinned = m?["pinned"] as? Bool == true; c.parent = parent; c.disk = d
                parent.folders.append(c); folders[d] = c; touchedFolders.append(parent); touchedFolders.append(c); out.changed = true
            } else if let m, changedOnDisk(d) {
                had!.name = nameOf(d, "", m); had!.color = color(m["color"]); had!.pinned = m["pinned"] as? Bool == true
                touchedFolders.append(had!); touchedFolders.append(parent); out.changed = true
            }
        }

        var known: [URL: (Folder, NoteFile)] = [:]
        for (f, n) in lib.root.allFiles() { if let d = n.disk { known[d] = (f, n) } }
        for (d, fn) in known {
            if fn.1.kind == .markdown { continue } // a Markdown file that is gone is dropped below; there is nothing in memory to keep
            if lock.held(d) { out.pending = true; continue } // the core is at it, or was: see [afterCore]
            let gone = !d.isDir // a folder with no pages yet (a note being made, a PDF being copied in) is not gone
            if gone != fn.1.missing { fn.1.missing = gone; out.changed = true }
        }
        func reload(_ n: NoteFile) {
            let d = n.disk!
            let mine = n.name
            let dirty = n.notebook != nil && unsaved(n, open) // asked before the name below changes, which changes the fingerprint
            if let m = noteInfo(d) { n.name = nameOf(d, ".ink", m); n.pinned = m["pinned"] as? Bool == true; if let o = m["opened"] as? Int { n.opened = o } }
            out.changed = true; touchedNotes.append(n)
            if dirty { // newer ink here and a different file there: this device's version is saved as a copy, the outside one is loaded
                let folder = lib.root.allFiles().first { $0.1 === n }!.0
                guard let copy = saveCopy(lib, folder, n, mine) else { // could not: keep ours in memory, write neither
                    n.loadError = "it was changed outside the app, and this device has newer ink in it that is not saved"
                    out.conflicts.append(n); return
                }
                out.copies.append((mine, copy.name)); touchedNotes.append(copy); touchedFolders.append(folder)
            }
            n.notebook = nil; n.pageNames.removeAll(); n.loadError = nil; n.stamp += 1
            savedNote[n] = noteFingerprint(n, view: n !== open)
            out.reloaded.append(n)
        }
        // While the app is in front, its own saves change the ink files all the time: they must not look like outside changes
        // (a note's pages would be read again under the person's pen). Only Markdown files and folders are followed then.
        for d in seen.sig.keys.filter({ !foreground && $0.lastPathComponent.hasSuffix(".ink") }).sorted(by: { utf16Less($0.path, $1.path) }) {
            if seen.fresh.contains(d) || lock.held(d) || !d.isDir { continue }
            guard let parent = folders[d.parentDir] else { continue }
            if let k = known[d] { if changedOnDisk(d) { reload(k.1) }; continue }
            let m = noteInfo(d)
            let created = m?["created"] as? Int
            let moved = created.flatMap { c in lib.root.allFiles().first { $0.1.missing && $0.1.created == c } }
            if let moved { // the same note, found somewhere else
                moved.0.files.removeAll { $0 === moved.1 }; parent.files.append(moved.1)
                moved.1.disk = d; moved.1.missing = false; known[d] = (parent, moved.1)
                touchedFolders.append(parent); touchedFolders.append(moved.0); reload(moved.1)
            } else {
                var ignored: [String] = []
                if let it = loadFile(d, &ignored, false) { parent.files.append(it); known[d] = (parent, it); touchedFolders.append(parent); touchedNotes.append(it); out.changed = true }
            }
        }
        // Markdown files: a new one appears, a changed one is looked at again (its cover), one that is gone from a folder that is still there is dropped.
        for x in seen.sig.keys.filter({ !$0.isDir && Vault.isMd($0) }).sorted(by: { utf16Less($0.path, $1.path) }) {
            if seen.fresh.contains(x) { continue }
            guard let parent = folders[x.parentDir] else { continue }
            if let k = known[x] { if changedOnDisk(x) { k.1.modified = x.lastModified; out.changed = true }; continue }
            let e = (readInfo(x.parentDir.child(".folder.json"))?["files"] as? JsonMap)?[x.lastPathComponent] as? JsonMap
            let n = NoteFile(String(x.lastPathComponent.dropLast(3)), .markdown, nil, (e?["created"] as? Int) ?? x.lastModified, (e?["opened"] as? Int) ?? x.lastModified, pinned: e?["pinned"] as? Bool == true)
            n.disk = x; n.modified = x.lastModified
            parent.files.append(n); known[x] = (parent, n); touchedFolders.append(parent); touchedNotes.append(n); out.changed = true
        }
        for (d, fn) in known {
            if fn.1.kind != .markdown || d.isFileOnDisk || seen.sig[d] != nil || !(fn.0.disk ?? root).isDir { continue }
            fn.0.files.removeAll { $0 === fn.1 }; touchedFolders.append(fn.0); out.changed = true
        }
        func prune(_ f: Folder) { // a folder that is gone and holds nothing any more
            f.folders.forEach(prune)
            let before = f.folders.count
            f.folders.removeAll { c in c.disk != nil && seen.sig[c.disk!] == nil && c.files.isEmpty && c.folders.isEmpty }
            if f.folders.count != before { touchedFolders.append(f); out.changed = true }
        }
        prune(lib.root)
        // What this pass changed is not something to write: mark it saved, but only where nothing else was waiting to be saved.
        let all = lib.root.allFolders()
        for f in Vault.distinct(touchedFolders) where all.contains(where: { $0 === f }) && (cleanFolders.contains(where: { $0 === f }) || savedFolder[f] == nil) { savedFolder[f] = folderFingerprint(f) }
        for n in Vault.distinct(touchedNotes) where !out.conflicts.contains(where: { $0 === n }) && (cleanNotes.contains(where: { $0 === n }) || savedNote[n] == nil) { savedNote[n] = noteFingerprint(n, view: n !== open) }
        var now = seen.sig.filter { !seen.fresh.contains($0.key) }
        if let b = base { for f in seen.fresh { if let v = b[f] { now[f] = v } } }
        baseline = now
        return out
    }

    /// Follows what the sync core did in the notebooks' folders (a pull, a merge, a move, a delete): a note that changed is read
    /// again, one that moved goes along, a new one appears and one that is gone leaves the list. None of them was open or
    /// unsaved (the core was not let in otherwise), so nothing in memory is lost. UI thread. Returns whether anything changed.
    @discardableResult
    public func afterCore(_ lib: Library) -> Bool {
        var any = false
        if !root.isDir { return false }
        lock.catchUp { e in
            let clean = lib.root.allFolders().filter { savedFolder[$0] == folderFingerprint($0) }
            func at(_ d: URL?) -> (Folder, NoteFile)? { d.flatMap { x in lib.root.allFiles().first { $0.1.disk?.path == x.path } } } // as text: see NotebookLock.free
            func home(_ d: URL) -> Folder? { d.parentDir == root ? lib.root : lib.root.allFolders().first { $0.disk?.path == d.parentDir.path } }
            let dirs = [e.from, e.to].compactMap { $0 }
            let now = dirs.filter { $0.isDir }
            if now.contains(where: { home($0) == nil }) { return false } // its folder is new too: [rescan] finds that first
            func readAgain(_ n: NoteFile, _ d: URL) {
                let mine = savedNote[n] != noteFingerprint(n) // a pin changed while the core had it, say: kept, and saved next
                n.disk = d; n.missing = false
                if let m = noteInfo(d) { n.name = nameOf(d, ".ink", m); if !mine { n.pinned = m["pinned"] as? Bool == true; if let o = m["opened"] as? Int { n.opened = o } } }
                else { let x = d.lastPathComponent; n.name = x.hasSuffix(".ink") ? String(x.dropLast(4)) : x }
                unread(n)
                n.contested = contested(d)
                n.view = readInfo(d.child("view.json"))
                if mine { savedNote[n] = nil } else { savedNote[n] = noteFingerprint(n) }
            }
            if let was = at(e.from), !now.contains(e.from!) { // moved, or gone
                was.0.files.removeAll { $0 === was.1 }
                if let to = e.to, now.contains(to), at(to) == nil { home(to)!.files.append(was.1); was.1.disk = to }
                else { savedNote[was.1] = nil; was.1.disk = nil }
            }
            for d in now {
                if let n = at(d)?.1 { readAgain(n, d) }
                else { var ignored: [String] = []; if let it = loadFile(d, &ignored, false) { home(d)!.files.append(it); savedNote[it] = noteFingerprint(it) } }
            }
            for f in lib.root.allFolders() where clean.contains(where: { $0 === f }) { savedFolder[f] = folderFingerprint(f) }
            baseline = baseline.map { b in b.filter { !dirs.contains($0.key) } }
            any = true
            return true
        }
        return any
    }

    /// Writes every page of [nb] as a new log in [dir] (the whole state of each page, not just the unsaved events), pictures first.
    private func writeWhole(_ file: NoteFile, _ nb: Notebook, _ dir: URL) throws {
        let w = InkLogWriter(device, seq: seq, clock: clock)
        for p in nb.pages {
            try writePictures(nb, p, dir)
            let name = nextPageName(dir, file); file.pageNames[ObjectIdentifier(p)] = (p, name)
            let events = CoverPage.wholeEvents(p)
            try atomicWrite(dir.child(name), w.header() + w.encode(events))
            p.log.removeAll(); tags[p] = []; sending[p] = nil
        }
        try writeSeq(w.nextSeq); seq = w.nextSeq
    }

    /// A new ink note called [name] in [folder] whose pages are a copy of [src]'s, for a template. The pages are read
    /// again from disk (pictures too), so the copy never shares a page in memory with [src]. This device's own details
    /// (opened, pinned), the cover and deleted pages are left behind. Nothing of [src] is changed.
    public func copyInk(_ lib: Library, _ src: NoteFile, _ folder: Folder, _ name: String) throws -> NoteFile {
        _ = flush()
        return try lock.synchronized {
            guard let from = src.disk else { throw ModelError.io("it has no place on disk") }
            let nb = try readPages(from).notebook
            let copy = NoteFile(name, .ink, nb, clock(), clock())
            try lib.adopt(folder, copy)
            do {
                try writeWhole(copy, nb, copy.disk!)
                savedNote[copy] = noteFingerprint(copy, view: false)
            } catch { // only the copy just made
                folder.files.removeAll { $0 === copy }
                if let d = copy.disk { try? FileManager.default.removeItem(at: d) }
                throw error
            }
            return copy
        }
    }

    /// Saves [n]'s pages as a new note "[name] (this device)" beside it, from memory. Null (and nothing left listed) if that fails.
    private func saveCopy(_ lib: Library, _ folder: Folder, _ n: NoteFile, _ name: String) -> NoteFile? {
        guard let nb = n.notebook else { return nil }
        let copy = NoteFile("\(name) (this device)", .ink, nb, clock(), n.opened)
        copy.view = n.view
        do { try lib.adopt(folder, copy) } catch { return nil }
        do {
            try writeWhole(copy, nb, copy.disk!)
            if let v = copy.view { try writeMeta(copy.disk!.child("view.json"), v) }
            savedNote[copy] = noteFingerprint(copy, view: true)
            return copy
        } catch { folder.files.removeAll { $0 === copy }; return nil }
    }

    /// Writes a missing note back to disk from what is in memory (its folder too, if that is gone). Null if it worked,
    /// otherwise what went wrong. Needs the note's pages to have been read.
    public func putBack(_ lib: Library, _ folder: Folder, _ file: NoteFile) -> String? {
        guard let nb = file.notebook else { return "its pages were not read before it went missing, so there is nothing to put back" }
        do {
            flush()
            file.disk = nil; file.pageNames.removeAll()
            try VaultStore(self).fileAt(file, folder, file.name) // makes the folders and writes file.json
            let dir = file.disk!
            var f: Folder? = folder
            while let x = f, x !== lib.root { if let d = x.disk { try writeMeta(d.child(".folder.json"), folderMeta(x)) }; f = x.parent }
            if let v = file.view { try writeMeta(dir.child("view.json"), v) }
            try writeWhole(file, nb, dir)
            file.missing = false
            savedNote[file] = noteFingerprint(file, view: true)
            return nil
        } catch { return Vault.message(error) }
    }

    // ---- PDFs ----

    /// Copies a PDF from [input] into [file]'s folder as `source.pdf` (the file made by [Library.newPdf]), never changing it. Call off the
    /// UI thread; the file is written whole or not at all. Throws if it cannot, and [discardNew] then takes the empty note back.
    /// Kotlin takes a java.io.InputStream; Foundation's InputStream is the nearest (opened here if it is not yet, never closed).
    public func storePdf(_ file: NoteFile, _ input: InputStream, _ source: Int = 0) throws {
        guard let dir = file.disk else { throw ModelError.io("the note has no folder yet") }
        let tmp = dir.child(".source.pdf.tmp")
        let name = PdfSources.name(source)
        do {
            guard FileManager.default.createFile(atPath: tmp.path, contents: nil), let out = FileHandle(forWritingAtPath: tmp.path) else { throw ModelError.io("\(tmp.path) (could not be written)") }
            do {
                if input.streamStatus == .notOpen { input.open() }
                var buf = [UInt8](repeating: 0, count: 8192)
                while true {
                    let n = input.read(&buf, maxLength: buf.count)
                    if n < 0 { throw ModelError.io(input.streamError.map { Vault.message($0) } ?? "could not read the PDF") }
                    if n == 0 { break }
                    try out.write(contentsOf: Data(buf[0..<n]))
                }
                try out.synchronize(); try out.close()
            } catch { try? out.close(); throw error }
            if dir.child(name).exists { throw ModelError.io("\(name) is already there") }
            if !tmp.renameTo(dir.child(name)) { throw ModelError.io("could not write \(name)") }
        } catch { _ = tmp.delete(); throw ModelError.io(Vault.message(error)) }
    }

    /// The number for the next PDF to keep in [file]'s folder: 0 if it has none yet, else the first free one.
    public func nextPdfSource(_ file: NoteFile) -> Int {
        guard let dir = file.disk else { return 0 }
        var n = 0
        while dir.child(PdfSources.name(n)).exists { n += 1 }
        return n
    }

    /// Removes PDF [source] from [file]'s folder: only for one just copied in that then could not be used.
    public func dropPdf(_ file: NoteFile, _ source: Int) { if let d = file.disk { _ = d.child(PdfSources.name(source)).delete() } }

    /// Takes back a note that was just made and never got its content (see [storePdf]): only its own folder, which holds nothing of the person's.
    public func discardNew(_ lib: Library, _ file: NoteFile) {
        lib.root.allFolders().first { f in f.files.contains { $0 === file } }?.files.removeAll { $0 === file }
        if let d = file.disk, d.parentDir != trashDir { _ = d.deleteRecursively() }
    }

    // ---- Covers ----

    /// The cover of the note in [dir], or null if it has none (or it will not read: then the first page shows, and the file is left alone).
    public func readCover(_ dir: URL) -> PageModel? {
        let f = dir.child(Vault.COVER)
        guard f.isFileOnDisk, let b = try? f.readBytes() else { return nil }
        return try? CoverPage.decode(b)
    }

    /// Writes [page] as the whole cover of [file] (replacing the file in one step), and keeps it as [NoteFile.cover].
    public func writeCover(_ file: NoteFile, _ page: PageModel) throws {
        guard let dir = file.disk else { return }
        try lock.synchronized {
            try lock.check(dir)
            let w = InkLogWriter(device, seq: seq, clock: clock)
            try atomicWrite(dir.child(Vault.COVER), CoverPage.encode(page, w))
            try writeSeq(w.nextSeq); seq = w.nextSeq
            page.log.removeAll(); tags[page] = []
            file.cover = page
            file.coverStamp += 1
        }
    }

    /// Takes the cover off [file] (the first page shows again). The cover file is not deleted: it goes into the note's `.deleted` folder.
    public func removeCover(_ file: NoteFile) throws {
        try lock.synchronized {
            try lock.check(file.disk)
            let dir = file.disk
            if let dir, dir.child(Vault.COVER).isFileOnDisk {
                let gone = dir.child(".deleted"); _ = gone.mkdirs()
                if !dir.child(Vault.COVER).renameTo(gone.child("cover-\(clock()).stylog")) { throw ModelError.io("could not take the cover off") }
            }
            file.cover = nil
            file.coverStamp += 1
        }
    }

    private var coverDir: URL { meta.child("covers") }

    /// The saved cover designs (a log and a small name file for each). One that cannot be read is skipped and left on disk.
    public func loadCovers() -> CoverShelf {
        var out: [CoverTemplate] = []
        for log in (coverDir.listFiles() ?? []).filter({ $0.isFileOnDisk && $0.lastPathComponent.hasSuffix(".stylog") }).sorted(by: { utf16Less($0.lastPathComponent, $1.lastPathComponent) }) {
            guard let m = readMeta(coverDir.child(String(log.lastPathComponent.dropLast(7)) + ".json")) else { continue }
            if let b = try? log.readBytes(), let p = try? CoverPage.decode(b) { out.append(CoverTemplate(m["name"] as? String ?? "Cover", p)) }
        }
        return CoverShelf(out)
    }

    /// Writes the designs, numbered in order; files left from deleted designs are removed.
    public func saveCovers(_ shelf: CoverShelf) throws {
        flush()
        _ = coverDir.mkdirs()
        let w = InkLogWriter(device, seq: seq, clock: clock)
        for (i, t) in shelf.templates.enumerated() {
            let base = "cover-" + String(format: "%03d", i + 1)
            try atomicWrite(coverDir.child("\(base).stylog"), CoverPage.encode(t.page, w))
            try writeMeta(coverDir.child("\(base).json"), ["name": t.name])
        }
        try writeSeq(w.nextSeq); seq = w.nextSeq
        for i in (shelf.templates.count + 1)...(shelf.templates.count + 200) {
            let base = "cover-" + String(format: "%03d", i)
            if !coverDir.child("\(base).stylog").delete() && !coverDir.child("\(base).json").exists { break }
            _ = coverDir.child("\(base).json").delete(); written[coverDir.child("\(base).json")] = nil
        }
    }

    // ---- The clip shelf ----

    private var clipDir: URL { meta.child("clips") }

    /// The saved clips (a name and size beside each clip's log, and their pictures' files). Ones that cannot be read are skipped.
    public func loadClips() -> ClipShelf {
        var out: [Clip] = []
        let pics = ClipShelf()
        for f in clipDir.child(Vault.PICTURES_DIR).listFiles() ?? [] where f.isFileOnDisk { if let b = try? f.readBytes() { _ = pics.pictures.put(b) } }
        for log in (clipDir.listFiles() ?? []).filter({ $0.isFileOnDisk && $0.lastPathComponent.hasSuffix(".stylog") }).sorted(by: { utf16Less($0.lastPathComponent, $1.lastPathComponent) }) {
            guard let m = readMeta(clipDir.child(String(log.lastPathComponent.dropLast(7)) + ".json")) else { continue }
            if let b = try? log.readBytes(), let c = try? ClipFile.decode(m["name"] as? String ?? "Clip", Float(m["width"] as? Int ?? 0), Float(m["height"] as? Int ?? 0), b) { out.append(c) }
            // a clip that will not read is left on disk and left out
        }
        let shelf = ClipShelf(out)
        for pic in out.flatMap({ $0.pictures }) { if let b = pics.pictures.get(pic.sha) { _ = shelf.pictures.put(b) } }
        return shelf
    }

    /// Writes the shelf: one log and one small info file per clip, numbered in order; files left over from deleted clips are removed.
    public func saveClips(_ shelf: ClipShelf) throws {
        flush()
        _ = clipDir.mkdirs()
        let w = InkLogWriter(device, seq: seq, clock: clock)
        for (i, clip) in shelf.clips.enumerated() {
            let base = "clip-" + String(format: "%03d", i + 1)
            try atomicWrite(clipDir.child("\(base).stylog"), ClipFile.encode(clip, w))
            try writeMeta(clipDir.child("\(base).json"), ["name": clip.name, "width": Vault.long(clip.width), "height": Vault.long(clip.height)])
            for pic in clip.pictures {
                guard let f = pictureFile(clipDir, pic.file) else { continue }
                if !f.exists, let b = shelf.pictures.get(pic.sha) { _ = f.parentDir.mkdirs(); try atomicWrite(f, b) }
            }
        }
        try writeSeq(w.nextSeq); seq = w.nextSeq
        for i in (shelf.clips.count + 1)...(shelf.clips.count + 200) { // anything numbered past the last clip is from a clip since deleted
            let base = "clip-" + String(format: "%03d", i)
            if !clipDir.child("\(base).stylog").delete() && !clipDir.child("\(base).json").exists { break }
            _ = clipDir.child("\(base).json").delete(); written[clipDir.child("\(base).json")] = nil
        }
    }

    /// Kotlin's Float.toLong(): towards zero, NaN as 0, clamped.
    private static func long(_ x: Float) -> Int { x.isNaN ? 0 : x >= 9.2e18 ? Int.max : x <= -9.2e18 ? Int.min : Int(x) }

    // ---- Moving to another folder ----

    /// Copies the whole vault (notes, trash, clips, settings) into [dest], which must be empty or not exist yet. The old folder
    /// is not touched: nothing is deleted. Null if it worked (every file the same size), otherwise what went wrong.
    public func copyTo(_ dest: URL) -> String? {
        flush()
        let dest = URL(fileURLWithPath: dest.path, isDirectory: false)
        if dest.exists && (dest.listNames()?.isEmpty == false) { return "That folder is not empty, so nothing was moved" }
        do {
            if !(try root.copyRecursively(dest)) { return "Some files could not be copied" }
            func tally(_ d: URL) -> (Int, Int) { let fs = d.walkTopDown().filter { $0.isFileOnDisk }; return (fs.count, fs.reduce(0) { $0 + $1.length }) }
            return tally(root) != tally(dest) ? "The copy did not match the original, so nothing was moved" : nil
        } catch { return "Could not copy the notes: \(Vault.message(error))" }
    }

    // ---- Settings ----

    /// The app's saved settings, or null if there are none (or the file cannot be read).
    public func readSettings() -> JsonMap? { readMeta(meta.child("settings.json")) }

    public func writeSettings(_ values: JsonMap) throws { _ = meta.mkdirs(); try writeMeta(meta.child("settings.json"), values) }

    // ---- Helpers ----

    /// Where [current] should be: [name] in [dir], with " (2)" and so on if another thing there already has the name.
    private func pick(_ dir: URL, _ name: String, _ suffix: String, _ current: URL?, _ used: inout Set<String>) -> URL {
        var n = 1
        while true {
            let candidate = n == 1 ? name : "\(name) (\(n))"
            let f = dir.child(candidate + suffix)
            let low = f.lastPathComponent.lowercased()
            if used.insert(used.contains(low) ? low + "#" : low).inserted {
                if !f.exists || f == current { return f }
            }
            n += 1
        }
    }

    /// Creates [want], or renames [current] to it. [moved] hears about a rename so what is inside can follow.
    private func place(_ current: URL?, _ want: URL, _ moved: (URL, URL) -> Void) throws -> URL {
        guard let current else { if !want.mkdirs() && !want.isDir { throw ModelError.io("could not make \(want.lastPathComponent)") }; return want }
        if current == want { return want }
        _ = want.parentDir.mkdirs()
        if !current.renameTo(want) { throw ModelError.io("could not move \(current.lastPathComponent) to \(want.parentDir.lastPathComponent)/\(want.lastPathComponent)") }
        for k in written.keys where k.path.hasPrefix(current.path + "/") { written[k] = nil }
        moved(current, want)
        return want
    }

    private func relocate(_ f: URL?, _ old: URL, _ new: URL) -> URL? { f.map { new.child($0.relative(to: old)) } }
    private func shift(_ folder: Folder, _ old: URL, _ new: URL) {
        folder.folders.forEach { $0.disk = relocate($0.disk, old, new); shift($0, old, new) }
        folder.files.forEach { $0.disk = relocate($0.disk, old, new) }
    }
    /// The attached library, so [dirOf] knows its root. Weak, where Kotlin's is not: the library holds the vault (as its store), and Swift would keep both forever.
    private weak var working: Library?
    private func shiftFile(_ file: NoteFile, _ old: URL, _ new: URL) { file.disk = new } // its pages are named relative to it

    /// What a folder's info file says: its name, colour and pin, and the details of the Markdown files in it (they have no folder of their own to hold them).
    private func folderMeta(_ f: Folder) -> JsonMap {
        var m: JsonMap = ["name": f.name, "color": f.color.map { Int(Int32(bitPattern: $0)) }, "pinned": f.pinned]
        if let d = mdDetails(f) { m.put("files", d) }
        return m
    }

    private func mdDetails(_ f: Folder) -> JsonMap? {
        var m = JsonMap()
        for x in f.files where x.kind == .markdown && !x.missing && x.disk?.isFileOnDisk == true {
            m.put(x.disk!.lastPathComponent, ["created": x.created, "opened": x.opened, "pinned": x.pinned] as JsonMap)
        }
        return m.isEmpty ? nil : m
    }

    /// The root has no folder info of its own, so its file is made only when it has Markdown files to remember (or already exists).
    private func writeRootMeta(_ r: Folder) throws {
        let d = mdDetails(r)
        let f = root.child(".folder.json")
        if d == nil && !f.exists { return }
        try writeMeta(f, d == nil ? JsonMap() : ["files": d])
    }

    /// Puts the Markdown file in [dir] as [name].md (with " (2)" and so on if taken): makes it empty if it is new, otherwise moves it
    /// there, and out of the trash if it was in it. Never writes into a name that is taken.
    private func placeMarkdown(_ file: NoteFile, _ dir: URL, _ name: String, _ used: inout Set<String>) throws -> URL {
        let was = file.disk
        let inTrash = was != nil && was!.isDir // a trashed one is kept inside a folder of its own
        let source: URL?
        if inTrash { guard let s = (was!.listFiles() ?? []).first(where: Vault.isMd) else { throw ModelError.io("\(file.name) is not in the trash any more") }; source = s } else { source = was }
        let want = pick(dir, name, ".md", source, &used)
        guard let source else { _ = dir.mkdirs(); try atomicWrite(want, Data()); file.modified = want.lastModified; return want }
        if source != want {
            _ = want.parentDir.mkdirs()
            if !source.renameTo(want) { throw ModelError.io("could not move \(source.lastPathComponent) to \(want.parentDir.lastPathComponent)/\(want.lastPathComponent)") }
        }
        if inTrash { _ = was!.child("trash.json").delete(); written[was!.child("trash.json")] = nil; _ = was!.delete() } // the wrapper is empty now
        return want
    }

    /// Moves the Markdown file [d] into the trash, in a folder of its own with the details to bring it back. Returns that folder.
    private func trashMarkdown(_ file: NoteFile, _ d: URL, _ from: [String], _ at: Int) throws -> URL {
        if !d.isFileOnDisk { throw ModelError.io("\(file.name) is not there to move to the trash") }
        _ = trashDir.mkdirs()
        var n = 1
        var wrap = trashDir.child("\(at)-\(Vault.safe(file.name))\(Vault.MDNOTE)")
        while wrap.exists { n += 1; wrap = trashDir.child("\(at)-\(Vault.safe(file.name)) (\(n))\(Vault.MDNOTE)") }
        if !wrap.mkdirs() { throw ModelError.io("could not make \(wrap.lastPathComponent)") }
        let mark = wrap.child("trash.json")
        do {
            try writeMeta(mark, ["from": from.map { $0 as Any? }, "at": at, "name": file.name, "created": file.created, "opened": file.opened, "pinned": file.pinned])
            if !d.renameTo(wrap.child(d.lastPathComponent)) { throw ModelError.io("could not move \(d.lastPathComponent) to the trash") }
        } catch { _ = mark.delete(); written[mark] = nil; _ = wrap.delete(); throw error }
        return wrap
    }

    private func writeMeta(_ f: URL, _ map: JsonMap) throws {
        let text = MiniJson.write(map)
        if written[f] == text && f.exists { return }
        try atomicWrite(f, Data(text.utf8))
        written[f] = text
    }

    private func atomicWrite(_ f: URL, _ bytes: Data) throws {
        let tmp = f.parentDir.child(".\(f.lastPathComponent).tmp")
        guard FileManager.default.createFile(atPath: tmp.path, contents: bytes) else { throw ModelError.io("\(tmp.path) (could not be written)") }
        let fd = open(tmp.path, O_RDONLY)
        if fd >= 0 { fsync(fd); close(fd) }
        if !tmp.renameTo(f) { throw ModelError.io("could not write \(f.lastPathComponent)") }
    }

    private func readSeq() -> Int { (try? meta.child("seq").readText()).flatMap { Int($0.trimmingCharacters(in: .whitespacesAndNewlines)) } ?? 0 }
    private func writeSeq(_ n: Int) throws { _ = meta.mkdirs(); try atomicWrite(meta.child("seq"), Data(String(n).utf8)) }

    /// A number that changes whenever what is saved for [file] alone would: its name, pin, opened time, pages and (with [view]) where it is scrolled to.
    /// Kotlin mixes hash codes by hand (h * 31 + x); Swift's Hasher does the same job.
    private func noteFingerprint(_ file: NoteFile, view: Bool = true) -> Int {
        var h = Hasher()
        h.combine(file.name); h.combine(file.pinned); h.combine(file.opened); if view { h.combine(file.view.map { MiniJson.write($0) }) }
        if file.notebook != nil { h.combine(file.loadError) } // its pages were held back (a PDF being copied in): they are written once it is gone
        // the last event too: a write finishing while a new stroke is added would otherwise leave the size the same
        file.notebook?.pages.forEach { h.combine(ObjectIdentifier($0)); h.combine($0.log.count); h.combine(tagsOf($0).last) }
        return h.finalize()
    }

    /// A number that changes whenever [f]'s list of children, or what is saved about its folders (name, colour, pin), would.
    private func folderFingerprint(_ f: Folder) -> Int {
        var h = Hasher()
        for c in f.folders { h.combine(ObjectIdentifier(c)); h.combine(c.name); h.combine(c.color); h.combine(c.pinned) }
        for n in f.files { h.combine(ObjectIdentifier(n)); h.combine(n.name); if n.kind == .markdown { h.combine(n.pinned); h.combine(n.opened) } } // a Markdown file's pin and time are kept in the folder's file
        return h.finalize()
    }

    private static func distinct<T: AnyObject>(_ xs: [T]) -> [T] {
        var seen = Set<ObjectIdentifier>()
        return xs.filter { seen.insert(ObjectIdentifier($0)).inserted }
    }

    /// Kotlin's `e.message`.
    static func message(_ e: Error) -> String {
        switch e {
        case ModelError.io(let m), ModelError.illegalArgument(let m): return m
        default: return (e as NSError).localizedDescription
        }
    }

    /// Who writes the ink events: random, and new each time the app opens the folder. The merge takes two events with the same
    /// writer and number for one event, so a name kept on disk would be unsafe: a folder copied to another device, or put
    /// back from a backup, would give a number out twice. (Logs from before 2026-11-29 say "george".)
    public static func newWriter() -> String { // public: the init's default needs it (private in Kotlin)
        var g = SystemRandomNumberGenerator()
        let x = String(g.next() as UInt64, radix: 16)
        return String(repeating: "0", count: 16 - x.count) + x
    }

    private static let PICTURES_DIR = "pictures" // [PICTURES] without its slash
    private static let MDNOTE = ".mdnote"

    /// The number of a page log's name ("page-001.stylog" or "page-001-<16 hex>.stylog"), or null if it is not one. Kotlin's
    /// PAGE regex, `page-(\d+)(?:-[0-9a-f]{16})?\.stylog`, written out (Java's \d is ASCII digits only).
    static func pageNumber(_ name: String) -> Int? {
        guard name.hasPrefix("page-"), name.hasSuffix(".stylog") else { return nil }
        let mid = Array(name.unicodeScalars.dropFirst(5).dropLast(7))
        var i = 0
        while i < mid.count, ("0"..."9").contains(mid[i]) { i += 1 }
        if i == 0 { return nil }
        let rest = mid[i...]
        if !rest.isEmpty && !(rest.count == 17 && rest.first == "-" && rest.dropFirst().allSatisfy { ("0"..."9").contains($0) || ("a"..."f").contains($0) }) { return nil }
        return Int32(String(String.UnicodeScalarView(mid[0..<i]))).map(Int.init) // toIntOrNull: too big for an Int is null
    }

    /// A Markdown file the app lists: a plain `.md` file that is not hidden.
    public static func isMd(_ f: URL) -> Bool {
        let n = f.lastPathComponent
        return f.isFileOnDisk && !n.hasPrefix(".") && n.lowercased().hasSuffix(".md")
    }
    private static let NOTE = "note.json"
    public static let COVER = "cover.stylog"

    /// A name safe to use as a file or folder name: no slashes or other characters some systems refuse, and not hidden.
    public static func safe(_ name: String) -> String {
        let bad = Set("/\\:*?\"<>|".utf16)
        var s = String(decoding: name.utf16.map { bad.contains($0) || $0 < 0x20 ? 0x5F : $0 }, as: UTF16.self).trimmingCharacters(in: .whitespacesAndNewlines)
        while s.hasSuffix(".") { s.removeLast() }
        s = String(decoding: s.utf16.prefix(80), as: UTF16.self) // Kotlin's take(80) counts UTF-16 units
        return s.isEmpty || s.hasPrefix(".") ? "_" + s : s
    }
}

/// Kotlin's IdentityHashMap: keys by identity. The key is kept with its value, so it lives as long as the entry, as in Kotlin
/// (an ObjectIdentifier alone could be handed to a new object once the old one is gone).
struct IdMap<K: AnyObject, V> {
    private var d: [ObjectIdentifier: (K, V)] = [:]
    subscript(_ k: K) -> V? {
        get { d[ObjectIdentifier(k)]?.1 }
        set { d[ObjectIdentifier(k)] = newValue.map { (k, $0) } }
    }
    @discardableResult mutating func remove(_ k: K) -> V? { d.removeValue(forKey: ObjectIdentifier(k))?.1 }
    mutating func removeAll() { d.removeAll() }
}

// java.io.File's ways, on file URLs. Every URL here is made without a trailing slash, so two URLs for one path are equal, as
// two Files with one path are.
extension URL {
    /// Java's File(this, name).
    func child(_ name: String) -> URL { URL(fileURLWithPath: path + (path.hasSuffix("/") ? "" : "/") + name, isDirectory: false) }
    /// Java's parentFile.
    var parentDir: URL { URL(fileURLWithPath: deletingLastPathComponent().path, isDirectory: false) }
    var exists: Bool { FileManager.default.fileExists(atPath: path) }
    var isDir: Bool { var d: ObjCBool = false; return FileManager.default.fileExists(atPath: path, isDirectory: &d) && d.boolValue }
    var isFileOnDisk: Bool { var d: ObjCBool = false; return FileManager.default.fileExists(atPath: path, isDirectory: &d) && !d.boolValue }
    /// Java's list(): the names in this folder, or null if it is not one.
    func listNames() -> [String]? { isDir ? try? FileManager.default.contentsOfDirectory(atPath: path) : nil }
    func listFiles() -> [URL]? { listNames()?.map { child($0) } }
    var length: Int { (try? FileManager.default.attributesOfItem(atPath: path)[.size] as? NSNumber)?.intValue ?? 0 }
    /// In milliseconds, 0 if it is not there.
    var lastModified: Int { ((try? FileManager.default.attributesOfItem(atPath: path)[.modificationDate]) as? Date).map { Int(($0.timeIntervalSince1970 * 1000).rounded(.down)) } ?? 0 }
    /// Java's delete(): a file, or an empty folder.
    func delete() -> Bool { remove(path) == 0 }
    /// Java's renameTo, which is rename(2): it replaces a file already at [to].
    func renameTo(_ to: URL) -> Bool { rename(path, to.path) == 0 }
    /// Java's mkdirs(): false if it was there already or could not be made.
    func mkdirs() -> Bool {
        if exists { return false }
        return (try? FileManager.default.createDirectory(atPath: path, withIntermediateDirectories: true)) != nil
    }
    /// Kotlin's deleteRecursively(): true if nothing is left.
    func deleteRecursively() -> Bool {
        if !exists && !isSymlink { return true }
        return (try? FileManager.default.removeItem(atPath: path)) != nil
    }
    private var isSymlink: Bool { (try? FileManager.default.destinationOfSymbolicLink(atPath: path)) != nil }
    func readBytes() throws -> Data {
        guard let d = FileManager.default.contents(atPath: path) else { throw ModelError.io("\(path) (could not be read)") }
        return d
    }
    func readText() throws -> String { String(decoding: try readBytes(), as: UTF8.self) }
    /// Kotlin's relativeTo(base).invariantSeparatorsPath.
    func relative(to base: URL) -> String {
        let a = standardizedFileURL.pathComponents, b = base.standardizedFileURL.pathComponents
        var i = 0
        while i < a.count && i < b.count && a[i] == b[i] { i += 1 }
        return (Array(repeating: "..", count: b.count - i) + a[i...]).joined(separator: "/")
    }
    /// Kotlin's walkTopDown(): this and everything below it.
    func walkTopDown() -> [URL] { [self] + (listFiles() ?? []).flatMap { $0.walkTopDown() } }
    /// Kotlin's copyRecursively(dest, overwrite = false) with its default onError, which throws whatever went wrong.
    func copyRecursively(_ dest: URL) throws -> Bool {
        if !exists { throw ModelError.io("\(path): the source file doesn't exist") }
        for src in walkTopDown() {
            let to = dest.child(src.relative(to: self))
            if to.exists && !(src.isDir && to.isDir) { throw ModelError.io("\(to.path): the file already exists") }
            if src.isDir { _ = to.mkdirs() } else {
                _ = to.parentDir.mkdirs()
                do { try FileManager.default.copyItem(atPath: src.path, toPath: to.path) } catch { throw ModelError.io(Vault.message(error)) }
            }
        }
        return true
    }
}
