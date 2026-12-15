import Foundation

// From CoreTrash.kt. Kotlin runs these as coroutines (the slow core calls on Dispatchers.IO, the rest on the UI thread, under a
// Mutex, not cancellable); here they are plain functions, run under an NSLock, and the app decides which thread calls them.

/// One note in the sync core's trash (see core/mobile/trash.go). [stillOnAtrium] is "this device only": the atrium has it. For a
/// notebook, [dir] is its folder there (inside the notes folder), to read it from; the app never writes in it.
public struct CoreTrashed {
    public let id: String
    public let name: String
    public let folder: String
    public let deletedAt: Int
    public let stillOnAtrium: Bool
    public let dir: String?
    public init(_ id: String, _ name: String, _ folder: String, _ deletedAt: Int, _ stillOnAtrium: Bool, _ dir: String? = nil) {
        self.id = id; self.name = name; self.folder = folder; self.deletedAt = deletedAt; self.stillOnAtrium = stillOnAtrium; self.dir = dir
    }
}

/// What [Vault] needs from the sync core to delete synced notes the way DESIGN.md says (Deletes and trash). Every call that
/// can fail throws [ModelError.io] with a sentence for the person. Nothing here is called until the device is paired:
/// [idFor] gives null for a note the core does not track, and then the app's own trash is used.
public protocol CoreTrash: AnyObject {
    /// The core's ID for the note (a Markdown file or a notebook's folder) at [rel] (a path inside the notes folder, with slashes), or null if it has none or there is no atrium.
    func idFor(_ rel: String) throws -> String?
    /// Moves the note to the core's trash; the delete reaches the atrium on the next sync.
    func deleteEverywhere(_ id: String) throws
    /// Removes the note from this device only, once the atrium confirms it holds exactly this version.
    func clearHere(_ id: String) throws
    func list() throws -> [CoreTrashed]
    /// Puts the note back where it was, and returns its path inside the notes folder.
    func restore(_ id: String) throws -> String
    func forever(_ id: String) throws
}

/// The core's TrashJSON (core/mobile/trash.go): [{"id","name","folder","deleted_at" (RFC 3339),"local_only","dir"}], as
/// SyncCore.kt reads it. A missing id or name throws; a missing or unreadable time is 0.
public func parseCoreTrash(_ json: String) throws -> [CoreTrashed] {
    let plain = ISO8601DateFormatter()
    // Go writes up to nine digits of a second, which ISO8601DateFormatter may refuse: they are read apart.
    func ms(_ at: String) -> Int {
        var s = at; var frac = 0.0
        if let dot = s.firstIndex(of: "."), let end = s[dot...].dropFirst().firstIndex(where: { !$0.isNumber }) {
            frac = Double("0" + s[dot..<end]) ?? 0; s.removeSubrange(dot..<end)
        }
        return plain.date(from: s).map { Int(($0.timeIntervalSince1970 + frac) * 1000) } ?? 0
    }
    return try CoreJson.list(json).map { x in
        guard let o = x as? [String: Any] else { throw ModelError.io("the core's trash list is not readable") }
        let when = ms(CoreJson.string(o["deleted_at"])); let dir = CoreJson.string(o["dir"])
        return CoreTrashed(try CoreJson.requireString(o, "id"), try CoreJson.requireString(o, "name"), CoreJson.string(o["folder"]), when, CoreJson.bool(o["local_only"]), dir.isEmpty ? nil : dir)
    }
}

/// A note whose files were all removed from the notes folder outside the app (SyncCore.kt's Missing): [paths] are where they were.
public struct MissingNote: Equatable {
    public let id: String
    public let paths: [String]
    public init(_ id: String, _ paths: [String]) { self.id = id; self.paths = paths }
}

/// The core's MissingJSON (core/mobile/missing.go): [{"id","paths":[...]}]. A missing id throws; missing paths are none.
public func parseMissing(_ json: String) throws -> [MissingNote] {
    try CoreJson.list(json).map { x in
        guard let o = x as? [String: Any] else { throw ModelError.io("the core's list of missing notes is not readable") }
        return MissingNote(try CoreJson.requireString(o, "id"), try CoreJson.strings(o["paths"]))
    }
}

/// Only what syncs can be deleted everywhere: Markdown files, and the rest if [notebooks] do.
public func canDeleteEverywhere(_ items: [Any], _ notebooks: Bool) -> Bool {
    let files = items.flatMap { x -> [NoteFile] in (x as? Folder).map { $0.allFiles().map { $0.1 } } ?? [x as! NoteFile] }
    return !files.isEmpty && files.allSatisfy { notebooks || $0.kind == .markdown }
}

/// The message of an error as Kotlin's `e.message` gives it.
private func message(_ e: Error) -> String {
    if case let ModelError.io(m) = e { return m }
    if case let ModelError.illegalArgument(m) = e { return m }
    return "\(e)"
}

/// Runs [slow] for each file until one refuses. Returns the ones that worked, and why it stopped (null: it did not).
/// Kotlin catches only IOException here; ModelError.io is its stand-in.
private func prepare(_ files: [NoteFile], _ slow: (NoteFile) throws -> Void) throws -> ([NoteFile], String?) {
    var ok: [NoteFile] = []
    for f in files {
        do { try slow(f); ok.append(f) } catch let e as ModelError { if case .io = e { return (ok, "\"\(f.name)\": \(message(e))") }; throw e }
    }
    return (ok, nil)
}

/// Kotlin's `catch (e: IOException)`: [body]'s io error as its sentence, any other error thrown on.
private func ioFailure(_ body: () throws -> Void) throws -> String? {
    do { try body(); return nil } catch let e as ModelError { if case .io(let m) = e { return m }; throw e }
}

/// Runs the parts of [deleteItems], [restoreItems] and [purgeItems] that change the library. The default runs them where it is;
/// the app, calling those off the main thread so the core's slow answers do not hold the screen, runs them on the main thread
/// (Kotlin's withContext(io) the other way round). Whoever holds the lock may wait for the main thread, so the main thread
/// must never wait for the lock: it takes it with `try()` and comes back later.
public typealias OnUI = (() throws -> Void) throws -> Void

/// Deletes [items] (files and folders) for [scope]. The first file that is refused stops the rest, and folders then stay.
/// Returns why it stopped, or null. [lock] keeps rescans of the folder out until the library agrees with the disk again.
public func deleteItems(_ lib: Library, _ items: [Any], _ scope: DeleteScope, _ lock: NSLock, onUI: OnUI = { try $0() }) throws -> String? {
    lock.lock(); defer { lock.unlock() }
    var folders: [Folder] = []; var files: [NoteFile] = []
    try onUI {
        lib.store?.saveAll() // the core is not given a note that is not wholly on disk
        folders = items.compactMap { $0 as? Folder }
        for f in items.compactMap({ $0 as? NoteFile }) + folders.flatMap({ f in f.allFiles().map { $0.1 } }) where !files.contains(where: { $0 === f }) { files.append(f) }
    }
    let (ok, stopped) = try prepare(files) { try lib.store?.prepareDelete($0, scope) }
    var why = stopped
    try onUI {
        for f in ok {
            if let e = try ioFailure({ if let at = lib.root.allFiles().first(where: { $0.1 === f }) { try lib.delete(at.0, f, scope) } }), why == nil { why = "\"\(f.name)\": \(e)" }
        }
        if why == nil {
            for f in folders {
                if let e = try ioFailure({ if lib.contains(f) { try lib.deleteFolder(f, scope) } }) { why = "\"\(f.name)\": \(e)" }
            }
        }
    }
    return why
}

/// Brings [list] back from the trash, like [deleteItems]. Returns the folders they went to, and why it stopped (or null).
public func restoreItems(_ lib: Library, _ list: [Trashed], _ lock: NSLock, onUI: OnUI = { try $0() }) throws -> ([Folder], String?) {
    lock.lock(); defer { lock.unlock() }
    var went: [Folder] = []; var why: String? = nil
    for t in list {
        if let e = try ioFailure({
            var gone = false
            try onUI {
                gone = !lib.trash.contains(where: { $0 === t })
                if !gone { _ = try lib.homeFor(t) } // made before the core puts the file in it, or the app would make a second folder beside it
            }
            if gone { return }
            why = try prepare([t.file]) { try lib.store?.prepareRestore($0) }.1
            if why == nil { try onUI { went.append(try lib.restore(t)) } }
        }) { why = "\"\(t.file.name)\": \(e)" }
        if why != nil { break }
    }
    return (went, why)
}

/// Deletes [list] for good, like [deleteItems]. Returns why it stopped, or null.
public func purgeItems(_ lib: Library, _ list: [Trashed], _ lock: NSLock, onUI: OnUI = { try $0() }) throws -> String? {
    lock.lock(); defer { lock.unlock() }
    var mine: [Trashed] = []
    try onUI { mine = list.filter { t in lib.trash.contains { $0 === t } } }
    let (ok, stopped) = try prepare(mine.map { $0.file }) { try lib.store?.preparePurge($0) }
    var why = stopped
    try onUI {
        for t in mine where ok.contains(where: { $0 === t.file }) {
            if let e = try ioFailure({ try lib.purge(t) }), why == nil { why = "\"\(t.file.name)\": \(e)" }
        }
    }
    return why
}
