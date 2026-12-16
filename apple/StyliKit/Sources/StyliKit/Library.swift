import Foundation

// From Library.kt. Kotlin keeps a note's name, pages, load error and so on in Compose snapshot state so screens redraw;
// here they are plain properties (the app observes the library its own way).

/// What a file is. Only ink files can be made so far; Markdown and PDF are in the model for the filter and later screens.
public enum FileKind: CaseIterable, Hashable { case ink, markdown, pdf }

/// One file: a name, a kind, and for ink its pages ([notebook]). [opened] is when it was last opened.
/// A class: notes are found and compared by identity, as in Kotlin.
public final class NoteFile {
    public var name: String
    public let kind: FileKind
    public let created: Int
    public var opened: Int
    public var pinned: Bool

    /// For a PDF just added, the id of the atrium's PDF preset it was added with: written once into its new note.json as "preset".
    public var preset: String?

    /// For ink, its pages. A note read from disk starts without them: the library shows first, then [Vault] reads every
    /// note's pages in the background and hands them over here. Until then nothing writes this note's pages.
    public internal(set) var notebook: Notebook?

    /// Why this note's pages could not be read, if they could not. Such a note is never written: its files stay as they are.
    public internal(set) var loadError: String?
    /// True when this note's folder is gone from the disk (found by [Vault.rescan]): it is kept here, never written, until the person puts it back or forgets it.
    public internal(set) var missing = false
    /// True while a page of this note is kept in two versions that a person must choose between (a sync could not merge them).
    public internal(set) var contested = false
    /// Counts how often [Vault.rescan] threw the pages away to read them again, so a read that began before is not handed over.
    var stamp = 0
    /// Where this file is on disk now (set and moved by [Vault]); null until it is first saved.
    var disk: URL?
    /// [disk], for the app (adding a picked Markdown file writes into it).
    public var diskURL: URL? { disk }
    /// One of the PDFs kept in this note's folder (0 is the first), never changed, drawn behind the ink of the pages that name it.
    public func pdfFile(_ source: Int = 0) -> URL? { disk.map { $0.child(PdfSources.name(source)) } }
    /// True if this file has ink pages to open: an ink note, or a PDF that was imported (a PDF placeholder has none).
    public var hasPages: Bool { kind == .ink || (kind == .pdf && (notebook != nil || disk != nil)) }
    /// When a Markdown file was last changed on disk (set by [Vault]), so its cover is read again when it changes.
    public internal(set) var modified = 0
    /// The note's own cover page (see [CoverPage]), or null to show its first page.
    public internal(set) var cover: PageModel?
    /// Goes up each time the cover is written, so a card showing it draws again (the page itself is not snapshot state).
    var coverStamp = 0
    /// What is kept for this note beside its pages (see [NoteView]); null if nothing yet.
    public var view: JsonMap?

    /// False if nothing on disk says when this note was made, so [created] is only a guess.
    var dated = true
    /// The blank page shown because the note has none left (see [Vault.readPages]).
    var blank: PageModel?
    /// The page file name of each page of [notebook] (set by [Vault]). Kotlin's IdentityHashMap: keyed by the page's identity.
    var pageNames: [ObjectIdentifier: (page: PageModel, name: String)] = [:]

    public init(_ name: String, _ kind: FileKind, _ notebook: Notebook?, _ created: Int, _ opened: Int, pinned: Bool = false) {
        self.name = name; self.kind = kind; self.notebook = notebook; self.created = created; self.opened = opened; self.pinned = pinned
    }
}

/// A folder. Folders nest to any depth; [parent] is null only for the root. A class: folders are compared by identity.
public final class Folder {
    public var name: String
    public var color: UInt32? // color is ARGB, or null for the default
    public internal(set) var parent: Folder?
    public var folders: [Folder] = []
    public var files: [NoteFile] = []
    public var pinned = false

    /// Where this folder is on disk now (set and moved by [Vault]); null until it is first saved.
    var disk: URL?
    /// Where this folder is on disk now, for the core to write a note into (the app's editable PDF import); read only.
    public var diskURL: URL? { disk }

    public init(_ name: String, _ color: UInt32? = nil) { self.name = name; self.color = color }

    /// This folder and every folder below it, with every file below.
    public func allFolders() -> [Folder] { [self] + folders.flatMap { $0.allFolders() } }
    public func allFiles() -> [(Folder, NoteFile)] { allFolders().flatMap { f in f.files.map { (f, $0) } } }
}

/// A deleted file, kept until it is brought back, with the folder path it came from (outermost first).
public final class Trashed {
    public let file: NoteFile
    public let from: [String]
    public let at: Int
    public let coreId: String?
    public let stillOnAtrium: Bool
    public init(_ file: NoteFile, _ from: [String], _ at: Int, _ coreId: String? = nil, _ stillOnAtrium: Bool = false) {
        self.file = file; self.from = from; self.at = at; self.coreId = coreId; self.stillOnAtrium = stillOnAtrium
    }
}

/// Where a delete reaches. Only the atrium's sync can make it EVERYWHERE; without one, deleting is THIS_DEVICE.
public enum DeleteScope: CaseIterable, Hashable { case thisDevice, everywhere }

/// The starting look of a new ink file. Each page can change it later; this is only the first page.
public struct NewFileLook: Equatable {
    public var paper: PageSizes.Paper
    public var landscape: Bool
    public var infinite: Bool
    public var template: Template
    public var color: UInt32

    public init(paper: PageSizes.Paper = .a4, landscape: Bool = false, infinite: Bool = false, template: Template = Paper.NEW_NOTE, color: UInt32 = 0) {
        self.paper = paper; self.landscape = landscape; self.infinite = infinite; self.template = template; self.color = color
    }

    public func pageSet() -> PageSet {
        let (w, h) = PageSizes.of(paper, landscape)
        var p = PageSet()
        p.width = UInt32(w); p.height = UInt32(h); p.template = template; p.infinite = infinite; p.color = color
        return p
    }
}

public enum Sort: CaseIterable, Hashable { case name, edited, created }

/// Where the library is kept ([Vault] on the device). Each call makes its change on disk first and throws
/// [ModelError.io] if it cannot; the [Library] changes itself only after the call returns, so a refused change leaves
/// memory and disk as they were. [begin] and [settled] wrap each change, so the store can note what is already on disk.
public protocol Store: AnyObject {
    func begin(_ folders: [Folder], _ trash: Bool)
    func settled()
    /// Makes [f]'s folder (a new one too) be called [name] inside [to].
    func folderAt(_ f: Folder, _ to: Folder, _ name: String) throws
    /// Makes [file]'s folder (a new one, or one in the trash, too) be called [name] inside [to].
    func fileAt(_ file: NoteFile, _ to: Folder, _ name: String) throws
    /// Moves [file] into the trash, noting the folder path it came from and when. Returns the ID the sync core gave the trashed
    /// note when it went through the core's trash (a synced note), otherwise null. See [prepareDelete].
    func toTrash(_ file: NoteFile, _ from: [String], _ at: Int, _ scope: DeleteScope) throws -> String?
    /// Does the sync core's part of deleting [file] for [scope] (and of restoring or purging it, below), which can scan the folder
    /// and use the network: call these off the UI thread, then make the change itself on it. Each throws [ModelError.io]
    /// with a sentence for the person, and does nothing for a file the core does not track. See [deleteItems].
    func prepareDelete(_ file: NoteFile, _ scope: DeleteScope) throws
    /// Puts on disk whatever is not yet. On the UI thread, before [prepareDelete].
    func saveAll()
    func prepareRestore(_ file: NoteFile) throws
    func preparePurge(_ file: NoteFile) throws
    /// Removes [f]'s now empty folder (its files are in the trash by now). One that holds something else is left.
    func removeFolder(_ f: Folder)
    /// Deletes a trashed file for good.
    func purge(_ file: NoteFile) throws
}

public extension Store {
    func prepareDelete(_ file: NoteFile, _ scope: DeleteScope) throws {}
    func saveAll() {}
    func prepareRestore(_ file: NoteFile) throws {}
    func preparePurge(_ file: NoteFile) throws {}
}

/// The top-level folder quick notes are made in, on every device (aiqueue.QuickNotesFolder in the core).
public let QUICK_NOTES_FOLDER = "Quick notes"

/// A quick note's name from the time [millis] in [zone]: "Dec 11 14.32" (a dot, since a colon is not allowed in a file name everywhere).
/// The name a Markdown note takes from its title (DESIGN.md, "New Markdown notes are named by their title"): its first line,
/// when that is a heading, if the note still has the name it was made with ("Untitled", "Untitled 2"..., or a quick note's
/// time name in Quick notes). Nil when it keeps its name: a name chosen by hand is never changed.
public func titleName(_ name: String, inQuickNotes: Bool, _ text: String) -> String? {
    let made = name.range(of: #"^Untitled( \d+)?$"#, options: .regularExpression) != nil
        || (inQuickNotes && name.range(of: #"^[A-Z][a-z]{2} \d{1,2} \d{2}\.\d{2}( \d+)?$"#, options: .regularExpression) != nil)
    guard made, let first = text.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: false).first, first.hasPrefix("#") else { return nil }
    let title = first.drop { $0 == "#" }.trimmingCharacters(in: .whitespaces)
    return title.isEmpty || title == name ? nil : title
}

public func quickNoteName(_ millis: Int, _ zone: TimeZone = .current) -> String {
    let f = DateFormatter()
    f.locale = Locale(identifier: "en_US_POSIX") // Kotlin's Locale.ENGLISH: English month names whatever the device's language
    f.calendar = Calendar(identifier: .gregorian)
    f.timeZone = zone
    f.dateFormat = "MMM d HH.mm"
    return f.string(from: Date(timeIntervalSince1970: Double(millis) / 1000))
}

/// Every folder and file on this device, under one [root] (the Tabularium). Nothing here touches the disk itself: a
/// [store] does (see [Vault]), so it is tested without one. Deletes go to [trash] first.
public final class Library {
    private let clock: () -> Int
    public let root = Folder("Tabularium")
    public var trash: [Trashed] = []

    /// Where changes are made on the spot ([Vault] attaches itself); null keeps the library in memory only, as the model tests do.
    public var store: Store?

    public init(_ clock: @escaping () -> Int = { Int(Date().timeIntervalSince1970 * 1000) }) { self.clock = clock }

    private func change<T>(_ folders: [Folder?], trash: Bool = false, _ block: () throws -> T) rethrows -> T {
        guard let s = store else { return try block() }
        s.begin(folders.compactMap { $0 }, trash)
        defer { s.settled() }
        return try block()
    }

    /// The top-level folders.
    public var folders: [Folder] { root.folders }

    private func clean(_ name: String) throws -> String {
        let t = name.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty { throw ModelError.illegalArgument("a name cannot be empty") }
        return t
    }

    /// [wanted], or "wanted 2", "wanted 3"... if [taken] already holds it.
    private func unique(_ wanted: String, _ taken: [String]) -> String {
        if !taken.contains(wanted) { return wanted }
        var n = 2
        while taken.contains("\(wanted) \(n)") { n += 1 }
        return "\(wanted) \(n)"
    }

    private func require(_ ok: Bool, _ why: String) throws { if !ok { throw ModelError.illegalArgument(why) } }

    /// True if [f] is in this library's tree.
    public func contains(_ f: Folder) -> Bool {
        var q: Folder? = f
        while let x = q { if x === root { return true }; q = x.parent }
        return false
    }

    /// The names from the top down, such as ["Physics", "Labs"]; empty for the root.
    public func path(_ f: Folder) -> [String] {
        var out: [String] = []
        var q: Folder? = f
        while let x = q, x !== root { out.insert(x.name, at: 0); q = x.parent }
        return out
    }

    /// The folder at [path] ("Courses/Biology"), making any that are missing; "" gives the root.
    public func folderAtPath(_ path: String) throws -> Folder {
        var folder = root
        for part in path.split(separator: "/", omittingEmptySubsequences: false).map({ $0.trimmingCharacters(in: .whitespacesAndNewlines) }).filter({ !$0.isEmpty }) {
            folder = try folder.folders.first { $0.name == part } ?? newFolder(part, parent: folder)
        }
        return folder
    }

    @discardableResult
    public func newFolder(_ name: String, _ color: UInt32? = nil, parent: Folder? = nil) throws -> Folder {
        let parent = parent ?? root
        try require(contains(parent), "not a folder of this library")
        let f = Folder(unique(try clean(name), parent.folders.map { $0.name }), color)
        return try change([parent]) {
            try store?.folderAt(f, parent, f.name)
            f.parent = parent
            parent.folders.append(f)
            return f
        }
    }

    public func renameFolder(_ f: Folder, _ name: String) throws {
        try require(f !== root, "the root cannot be renamed")
        let n = unique(try clean(name), f.parent!.folders.filter { $0 !== f }.map { $0.name })
        try change([f.parent]) { try store?.folderAt(f, f.parent!, n); f.name = n }
    }

    /// A quick note (DESIGN.md, "Quick notes"): a new ink file named by the time it was made, in the top-level Quick notes
    /// folder, which is made if it is missing. The atrium's AI files it once its Markdown is written and it is left alone.
    @discardableResult
    public func quickNote(_ look: NewFileLook = NewFileLook()) throws -> NoteFile {
        try newFile(try folderAtPath(QUICK_NOTES_FOLDER), quickNoteName(clock()), look)
    }

    /// A quick note on a phone, where typing is what it is for: a Markdown file in Quick notes, named the same way.
    @discardableResult
    public func quickMarkdown() throws -> NoteFile {
        try addFile(try folderAtPath(QUICK_NOTES_FOLDER), quickNoteName(clock()), .markdown)
    }

    /// New ink file in [folder].
    @discardableResult
    public func newFile(_ folder: Folder, _ name: String, _ look: NewFileLook = NewFileLook()) throws -> NoteFile {
        try add(folder, name, .ink, Notebook(PageModel(look.pageSet())))
    }

    /// A new PDF note in [folder]: one page for each of [sizes] (width and height in page units), each drawing its own page of the
    /// PDF behind the ink, in a column. Its folder and info file are made now; [Vault.storePdf] then puts the PDF in it.
    @discardableResult
    public func newPdf(_ folder: Folder, _ name: String, _ sizes: [(Int, Int)], preset: String? = nil) throws -> NoteFile {
        try require(!sizes.isEmpty, "a PDF needs at least one page")
        func page(_ i: Int) -> PageModel {
            var p = PageSet()
            p.width = UInt32(truncatingIfNeeded: sizes[i].0); p.height = UInt32(truncatingIfNeeded: sizes[i].1); p.template = .blank; p.row = Int32(i); p.pdfPage = UInt32(i + 1)
            return PageModel(p)
        }
        let nb = Notebook(page(0))
        for i in stride(from: 1, to: sizes.count, by: 1) { nb.adopt(page(i)) }
        return try add(folder, name, .pdf, nb, preset)
    }

    /// A file of another kind (Markdown or PDF), for the filter and later screens.
    @discardableResult
    public func addFile(_ folder: Folder, _ name: String, _ kind: FileKind) throws -> NoteFile {
        try require(kind != .ink, "use newFile for ink")
        return try add(folder, name, kind, nil)
    }

    private func add(_ folder: Folder, _ name: String, _ kind: FileKind, _ nb: Notebook?, _ preset: String? = nil) throws -> NoteFile {
        try require(contains(folder), "not a folder of this library")
        let now = clock()
        let file = NoteFile(unique(try clean(name), folder.files.map { $0.name }), kind, nb, now, now)
        file.preset = preset
        return try change([folder]) { try store?.fileAt(file, folder, file.name); folder.files.append(file); return file }
    }

    /// Puts a note made by [Vault] (a copy of a changed one) in [folder] under a free name; on disk first, like the rest.
    func adopt(_ folder: Folder, _ file: NoteFile) throws {
        try require(contains(folder), "not a folder of this library")
        file.name = unique(file.name, folder.files.map { $0.name })
        try change([folder]) { try store?.fileAt(file, folder, file.name); folder.files.append(file) }
    }

    /// Drops a missing note from the list; there is nothing on disk to move or delete.
    public func forget(_ folder: Folder, _ file: NoteFile) throws {
        try require(file.missing && folder.files.contains { $0 === file }, "only a missing note can be forgotten")
        folder.files.removeAll { $0 === file }
    }

    public func renameFile(_ folder: Folder, _ file: NoteFile, _ name: String) throws {
        let n = unique(try clean(name), folder.files.filter { $0 !== file }.map { $0.name })
        try change([folder]) { try store?.fileAt(file, folder, n); file.name = n }
    }

    public func moveFile(_ from: Folder, _ file: NoteFile, _ to: Folder) throws {
        try require(from.files.contains { $0 === file } && contains(to), "not in this library")
        if from === to { return }
        let n = unique(file.name, to.files.map { $0.name })
        try change([from, to]) {
            try store?.fileAt(file, to, n)
            from.files.removeAll { $0 === file }
            file.name = n
            to.files.append(file)
        }
    }

    /// Moves [f] (with everything in it) into [to]. False, and nothing moves, if [to] is [f] or inside it.
    @discardableResult
    public func moveFolder(_ f: Folder, _ to: Folder) throws -> Bool {
        try require(f !== root && contains(f) && contains(to), "not in this library")
        if f.allFolders().contains(where: { $0 === to }) { return false }
        if f.parent === to { return true }
        let n = unique(f.name, to.folders.map { $0.name })
        try change([f.parent, to]) {
            try store?.folderAt(f, to, n)
            f.parent!.folders.removeAll { $0 === f }
            f.name = n
            f.parent = to
            to.folders.append(f)
        }
        return true
    }

    /// True if [name] (trimmed) is one of [names], in any case: most disks fold case, so "work" clashes with "Work".
    /// The dialogs ask for another name rather than quietly making "Work 2".
    public static func taken(_ name: String, _ names: [String]) -> Bool {
        let n = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return names.contains { $0.lowercased() == n }
    }

    /// Undo of a move or rename: puts [file] back in [was] as [wasName], if it is still in [now] as [nowName], as the move
    /// left it. False, and nothing changes, if it has moved or been renamed since (by a sync, say).
    @discardableResult
    public func putBack(_ file: NoteFile, was: Folder, _ wasName: String, now: Folder, _ nowName: String) throws -> Bool {
        guard now.files.contains(where: { $0 === file }), file.name == nowName, contains(was) else { return false }
        try moveFile(now, file, was)
        if file.name != wasName { try renameFile(was, file, wasName) }
        return true
    }

    /// The same for a folder.
    @discardableResult
    public func putBack(_ f: Folder, was: Folder, _ wasName: String, now: Folder, _ nowName: String) throws -> Bool {
        guard f.parent === now, f.name == nowName, contains(f), contains(was), try moveFolder(f, was) else { return false }
        if f.name != wasName { try renameFolder(f, wasName) }
        return true
    }

    /// Marks [file] as just opened (so it shows first in recents).
    public func open(_ file: NoteFile) { file.opened = clock() }

    /// Sends a file to the trash.
    public func delete(_ folder: Folder, _ file: NoteFile, _ scope: DeleteScope = .thisDevice) throws {
        try require(folder.files.contains { $0 === file }, "not in this folder")
        let from = path(folder); let at = clock()
        try change([folder], trash: true) {
            let id = try store?.toTrash(file, from, at, scope) ?? nil
            folder.files.removeAll { $0 === file }
            trash.append(Trashed(file, from, at, id, id != nil && scope == .thisDevice))
        }
    }

    /// Sends every file below [folder] to the trash, then removes the folder and its subfolders.
    public func deleteFolder(_ folder: Folder, _ scope: DeleteScope = .thisDevice) throws {
        try require(folder !== root && contains(folder), "not in this library")
        let at = clock()
        let parent = folder.parent!
        try change([parent], trash: true) {
            // One file at a time: if one cannot move, the ones before it are in the trash and the rest stay where they are.
            for (f, file) in folder.allFiles() {
                let from = path(f)
                let id = try store?.toTrash(file, from, at, scope) ?? nil
                f.files.removeAll { $0 === file }
                trash.append(Trashed(file, from, at, id, id != nil && scope == .thisDevice))
            }
            let all = folder.allFolders().reversed() // deepest first, so each is empty when its turn comes
            if let s = store { all.forEach(s.removeFolder) }
            parent.folders.removeAll { $0 === folder }
            folder.parent = nil
        }
    }

    /// The folder [t] goes back to, made again where missing.
    public func homeFor(_ t: Trashed) throws -> Folder {
        var folder = root
        for n in t.from { folder = try folder.folders.first { $0.name == n } ?? newFolder(n, parent: folder) }
        return folder
    }

    /// Brings a trashed file back to the folder path it came from (made again where missing).
    @discardableResult
    public func restore(_ t: Trashed) throws -> Folder {
        try require(trash.contains { $0 === t }, "not in the trash")
        let folder = try homeFor(t)
        let n = unique(t.file.name, folder.files.map { $0.name })
        let into = folder
        try change([into], trash: true) {
            try store?.fileAt(t.file, into, n)
            t.file.name = n
            into.files.append(t.file)
            trash.removeAll { $0 === t }
        }
        return folder
    }

    /// Deletes one trashed file for good. The only way a file leaves the trash without coming back, so the screen asks first.
    public func purge(_ t: Trashed) throws {
        try require(trash.contains { $0 === t }, "not in the trash")
        try change([], trash: true) {
            try store?.purge(t.file)
            trash.removeAll { $0 === t }
        }
    }

    /// Deletes everything in the trash for good. If one cannot be deleted, it and the ones after it stay in the trash.
    public func emptyTrash() throws { for t in trash { try purge(t) } }

    public func setPinned(_ f: Folder, _ pinned: Bool) { f.pinned = pinned }
    public func setPinned(_ file: NoteFile, _ pinned: Bool) { file.pinned = pinned }

    /// Every pinned folder, wherever it is in the tree.
    public func pinnedFolders() -> [Folder] { root.allFolders().filter { $0.pinned && $0 !== root } }

    /// Every pinned file with its folder, wherever it is.
    public func pinnedFiles(_ kind: FileKind? = nil) -> [(Folder, NoteFile)] {
        root.allFiles().filter { $0.1.pinned && (kind == nil || $0.1.kind == kind) }
    }

    /// Every file with its folder, most recently opened first, at most [limit].
    public func recent(_ limit: Int = 10, kind: FileKind? = nil) -> [(Folder, NoteFile)] {
        Array(stableSorted(root.allFiles().filter { kind == nil || $0.1.kind == kind }) { $0.1.opened > $1.1.opened }.prefix(limit))
    }

    /// Files whose name contains [query] (ignoring case), with their folders.
    public func search(_ query: String, _ kind: FileKind? = nil) -> [(Folder, NoteFile)] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if q.isEmpty { return [] }
        return root.allFiles().filter { $0.1.name.range(of: q, options: .caseInsensitive) != nil && (kind == nil || $0.1.kind == kind) }
    }

    /// [files] in the order asked for: by name, most recently opened first, or newest created first.
    public func sorted(_ files: [NoteFile], _ sort: Sort) -> [NoteFile] {
        switch sort {
        case .name: return stableSorted(files) { utf16Less($0.name.lowercased(), $1.name.lowercased()) }
        case .edited: return stableSorted(files) { $0.opened > $1.opened }
        case .created: return stableSorted(files) { $0.created > $1.created }
        }
    }

    /// Kotlin's sortedBy is stable; Swift's sorted is not promised to be, so ties keep their order here.
    private func stableSorted<T>(_ xs: [T], _ before: (T, T) -> Bool) -> [T] {
        xs.enumerated().sorted { before($0.element, $1.element) || (!before($1.element, $0.element) && $0.offset < $1.offset) }.map { $0.element }
    }
}

/// Kotlin compares strings by UTF-16 unit; Swift's `<` compares by Unicode scalar, which orders some names differently.
func utf16Less(_ a: String, _ b: String) -> Bool { a.utf16.lexicographicallyPrecedes(b.utf16) }
