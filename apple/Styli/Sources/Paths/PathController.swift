// Untested: written on Linux from PathPanel.kt (PathController); not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

/// The path picked in the Nexus (DESIGN.md, Nexus paths): what the Paths panel shows and edits and what the map draws.
/// Every change saves the whole path against the version it was opened at, one save at a time; a path changed on two devices
/// is only read here until it is settled in the editor. Where this device is on a path ("You are here") is kept in its
/// settings, never in the file. The rules (links, the route, numerals) are StyliKit's PathRules.
@MainActor
final class PathController: ObservableObject {
    /// The picked path, or nil while the panel lists them all.
    @Published private(set) var id: String?
    @Published private(set) var ready = false
    @Published private(set) var failed = ""
    @Published private(set) var path = "" // the path's own file, which its links are relative to
    @Published var title = ""
    @Published var description = ""
    @Published private(set) var conflict = false
    @Published private(set) var overview: PathOverview?
    /// Taps on the map add notes to the path, in the order tapped.
    @Published var adding = false
    /// Asks the Paths panel to start a new path (set by a shortcut outside it).
    @Published var creatingPath = false
    /// The note this device is at on the picked path, or "".
    @Published private(set) var here = ""
    /// Counts each time a path is opened afresh, so the map fits itself to it once and not on every save.
    @Published private(set) var opened = 0
    /// Counts each time the list of paths may have changed.
    @Published private(set) var listed = 0
    @Published var entries: [SyncCore.PathEntry] = []
    /// The notes on this device, by their path from the notes folder.
    @Published private(set) var local: [String: LocalNote] = [:]
    @Published var notice: String?

    weak var core: CoreBridge?
    var root: URL?
    private var version = ""
    private var saveGen = 0 // guards against stale reopen() clobbering newer rapid edits/adds
    private var saving: Task<Void, Never>?
    private var loading: Task<Void, Never>?
    private let prefs = UserDefaults(suiteName: PathHere.PREFS) ?? .standard

    private func api() throws -> CoreAPI {
        guard let api = core?.api else { throw IOException("The sync core is still starting.") }
        return api
    }

    /// Picks path `next` (nil goes back to the list). `fit`: the map fits itself to it once it is open.
    func open(_ next: String?, fit: Bool = true) {
        loading?.cancel()
        adding = false
        id = next; ready = false; failed = ""
        guard let next else { entries = []; overview = nil; listed += 1; return }
        here = PathHere.at(prefs.string(forKey: PathHere.KEY), next)
        loading = Task { @MainActor in
            do {
                let api = try api()
                let doc = try await offMain { try api.openPath(next) }
                if Task.isCancelled || id != next { return }
                take(doc)
                if local.isEmpty, let root { local = (try? await offMain { LocalNotes.scan(root) }) ?? [:] }
                if Task.isCancelled || id != next { return }
                ready = true
                if fit { opened += 1 }
            } catch {
                if !Task.isCancelled && id == next { failed = whyText(error, "This path could not be opened.") }
            }
        }
    }

    private func take(_ doc: SyncCore.PathDoc) {
        path = doc.path; title = doc.title; description = doc.description; version = doc.version; conflict = doc.conflict
        overview = doc.overview.flatMap { $0.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : $0 }
        entries = doc.entries
    }

    /// Opens the picked path again where it is, without moving the map: after a save failed, or another device changed it.
    func reload() { if let id { open(id, fit: false) } }

    /// Saves the whole path. `newOverview` replaces the overview (one with no text removes it); nil leaves it. `reopen`: read
    /// it back afterwards, so a new stop gets its note's ID and state and the overview knows whether the stops changed.
    func save(_ newOverview: PathOverview? = nil, reopen: Bool = false) {
        guard let pid = id, !conflict, ready else { return }
        let t = title, d = description, list = entries
        if let newOverview { overview = newOverview.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : newOverview }
        saveGen += 1
        let gen = saveGen
        let before = saving
        saving = Task { @MainActor in
            await before?.value
            if id != pid { return }
            // A newer save is already queued with the latest entries: skip this superseded write to avoid flicker/lag.
            if gen != saveGen && newOverview == nil { return }
            do {
                let api = try api()
                let base = version
                let next = try await offMain { try api.savePath(pid, t, d, list, base, newOverview) }
                if id != pid { return }
                version = next
                listed += 1
                if reopen && gen == saveGen {
                    let doc = try await offMain { try api.openPath(pid) }
                    if id == pid && gen == saveGen { take(doc) }
                }
            } catch {
                notice = whyText(error, "This path could not be saved.")
                reload() // opened again, so nothing is overwritten
            }
        }
    }

    func commitTitle(_ t: String) { if t != title { title = t; save() } }
    func commitDescription(_ d: String) { if d != description { description = d; save() } }

    func move(_ from: Int, _ to: Int) {
        guard entries.indices.contains(from), entries.indices.contains(to), from != to else { return }
        entries = moved(entries, from, to)
        save(reopen: overview != nil)
    }

    func remove(_ i: Int) {
        guard entries.indices.contains(i) else { return }
        entries.remove(at: i)
        save(reopen: overview != nil)
    }

    func setComment(_ i: Int, _ c: String) {
        guard entries.indices.contains(i), entries[i].comment != c else { return }
        entries[i].comment = c
        save()
    }

    func toggleParent(_ i: Int, _ parentId: String) {
        guard entries.indices.contains(i), !conflict else { return }
        entries[i].from = PathRules.toggleParent(entries, i, parentId)
        save()
    }

    /// Adds `e` at the end of the path, unless its note is on it already.
    func add(_ e: SyncCore.PathEntry) {
        guard !conflict, ready else { return }
        if (!e.id.isEmpty && entries.contains { $0.id == e.id }) || entries.contains(where: { $0.path == e.path }) {
            notice = "Already on this path"; return
        }
        entries.append(e)
        save(reopen: true)
    }

    /// Adds the map's note `noteId` (titled `title`, `file` when it is on this device) to the end of the path.
    func addNote(_ noteId: String, _ title: String, _ file: LocalNote?) {
        if entries.contains(where: { $0.id == noteId }) { notice = "Already on this path"; return }
        let p = path
        if let file {
            add(SyncCore.PathEntry(title: title, path: pathLink(p, file.rel), id: noteId, comment: ""))
            return
        }
        Task { @MainActor in
            do {
                let api = try api()
                let rel = try await offMain { try Self.noteRel(api, noteId, title, nil) }
                if path == p { add(SyncCore.PathEntry(title: title, path: pathLink(p, rel), id: noteId, comment: "")) }
            } catch {
                notice = whyText(error, "Couldn't add that note.")
            }
        }
    }

    /// The note's path from the notes folder: its file here, else the atrium's own path for it, else its title. Not on the main thread.
    nonisolated static func noteRel(_ api: CoreAPI, _ noteId: String, _ title: String, _ file: LocalNote?) throws -> String {
        if let file { return file.rel }
        return try api.notHere().first { $0.id == noteId }?.path ?? (title + ".md")
    }

    /// The file of stop `e` on this device, or nil.
    func fileOf(_ e: SyncCore.PathEntry) -> LocalNote? { e.state == "here" ? pathTarget(path, e.path).flatMap { local[$0] } : nil }

    /// This device is now at the stop whose note is `noteId` on the picked path.
    func visited(_ noteId: String) {
        guard let pid = id, !noteId.isEmpty, entries.contains(where: { $0.id == noteId }) else { return }
        prefs.set(PathHere.set(prefs.string(forKey: PathHere.KEY), pid, noteId), forKey: PathHere.KEY)
        here = noteId
    }

    func download(_ e: SyncCore.PathEntry) {
        Task { @MainActor in
            let api = core?.api
            let got = try? await offMain { try api?.download(e.id) }
            if got != true { notice = "It will arrive at the next sync." }
            core?.rescan(); local = [:]; reload()
        }
    }

    /// shortcut: the iOS Trash tab restores; this only points there, as the Kotlin does for a note it cannot find in its trash.
    func restore(_ e: SyncCore.PathEntry) { notice = "Restore it from the Trash tab." }
}
