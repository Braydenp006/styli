import Foundation
import Observation

// From RelatedState.kt. RelatedController is generic over the app's note type (Kotlin's NoteFile, which belongs to the
// Library port) and is given how to find a note's folder ([disk], Kotlin's NoteFile.disk).

/// A note the atrium's AI found to be about the same thing as another: [id] is the atrium's id for it.
public struct RelatedNote: Equatable, Hashable {
    public var id: String, title: String, folder: String, reason: String
    public init(id: String, title: String, folder: String, reason: String) { self.id = id; self.title = title; self.folder = folder; self.reason = reason }
}

/// One row of the related-notes section: the note, and whether it is on this tablet to open.
public struct RelatedRow: Equatable, Hashable {
    public var id: String, title: String, folder: String, reason: String, local: Bool
    public init(id: String, title: String, folder: String, reason: String, local: Bool) {
        self.id = id; self.title = title; self.folder = folder; self.reason = reason; self.local = local
    }
}

/// What the section shows: nothing, a look still in progress, the rows (and what is still being looked at), or what went wrong.
public enum RelatedUi: Equatable {
    case none
    case waiting(text: String)
    case rows(rows: [RelatedRow], waiting: String?)
    case failed(message: String)
}

/// The decisions behind the related-notes section, as plain functions so they can be tested without a device.
public enum RelatedState {
    public static let NOT_LOCAL = "Not on this tablet yet"

    /// Ask only while paired, the atrium is not too old for it, and the screen is in front (the caller's scope).
    public static func shouldLoad(paired: Bool, supported: Bool, onScreen: Bool) -> Bool { paired && supported && onScreen }

    /// An atrium too old for related notes hides the section quietly (the same words ConvertState recognises); anything else is said in words.
    public static func errorHides(_ message: String?) -> Bool { (message ?? "").contains("too old") }

    /// "Looking for related notes" with how many pairs the atrium still has to check, or null when it has none.
    public static func waitingText(_ n: Int) -> String? {
        if n <= 0 { return nil }
        if n == 1 { return "Looking for related notes: 1 pair still to check" }
        return "Looking for related notes: \(n) pairs still to check"
    }

    /// The notes become rows, muted when they are not on this tablet; the order the atrium gave (best first) is kept.
    public static func rows(_ notes: [RelatedNote], local: Set<String>) -> [RelatedRow] {
        notes.map { RelatedRow(id: $0.id, title: $0.title, folder: $0.folder, reason: $0.reason, local: local.contains($0.id)) }
    }

    /// What the section shows: what went wrong in words, a look still in progress, nothing at all, or the rows (with what is still being looked at).
    public static func section(_ rows: [RelatedRow], _ waiting: Int, _ error: String?) -> RelatedUi {
        if let error { return .failed(message: error) }
        if rows.isEmpty { return waitingText(waiting).map { .waiting(text: $0) } ?? RelatedUi.none }
        return .rows(rows: rows, waiting: waitingText(waiting))
    }

    /// The section with one note taken out, at once, before the atrium's next answer; the last row gone leaves nothing to show.
    /// Swift: takes the rows' two parts, as Kotlin's parameter is the Rows case itself.
    public static func without(_ rows: [RelatedRow], waiting: String?, _ id: String) -> RelatedUi {
        let left = rows.filter { $0.id != id }
        return left.isEmpty ? (waiting.map { .waiting(text: $0) } ?? RelatedUi.none) : .rows(rows: left, waiting: waiting)
    }

    /// The label of the section's button, or null when there is nothing to show (no rows, nothing waiting, nothing wrong).
    public static func buttonLabel(_ ui: RelatedUi?) -> String? {
        switch ui {
        case nil, .some(RelatedUi.none): return nil
        case let .rows(rows, _)?: return "Related (\(rows.count))"
        case .waiting?, .failed?: return "Related"
        }
    }

    /// SyncCore.relatedTo: the related notes of [id], best first, and how many pairs the atrium still has to look at.
    static func relatedTo(_ core: CoreAPI, _ id: String) throws -> ([RelatedNote], Int) {
        let o = try CoreJson.object(try core.related(id))
        let list = try (CoreJson.array(o["related"]) ?? []).map { x -> RelatedNote in
            guard let x = x as? [String: Any] else { throw CoreJson.Bad(message: "not a JSONObject") }
            return RelatedNote(id: try CoreJson.requireString(x, "id"), title: CoreJson.string(x["title"]), folder: CoreJson.string(x["folder"]), reason: CoreJson.string(x["reason"]))
        }
        return (list, CoreJson.int(o["waiting"]))
    }
}

/// The related notes of the open notebook, asked of the atrium once when the note opens, again after a sync changed things, and again
/// when the sheet is opened: never on a loop. Everything that waits runs off the main thread, only while paired, and nothing is kept on
/// disk. A note that is on this tablet is opened through [open], the way the Library opens it.
/// Swift: each call runs to the end on the caller's thread (Kotlin launches it on the screen's scope), so the app calls it off the main thread.
@Observable
public final class RelatedController<Note> {
    @ObservationIgnored private let core: () -> CoreAPI?
    @ObservationIgnored private let root: URL
    @ObservationIgnored private let folder: () -> URL? // the open note's folder now (the core may have moved it), never kept
    @ObservationIgnored private let files: () -> [Note] // the notes on this tablet, never kept
    @ObservationIgnored private let disk: (Note) -> URL?
    @ObservationIgnored private let openNote: (Note) -> Void
    public private(set) var ui: RelatedUi? = nil
    public private(set) var busy = false
    @ObservationIgnored private var supported = true // false once the atrium answers that it is too old for it: the section hides for good
    @ObservationIgnored private var local: [String: Note] = [:] // the atrium's ids of the notes on this tablet, from the last answer
    @ObservationIgnored private var id: String? = nil // the open note's own id never changes, and asking for it looks through all the notes

    public init(core: @escaping () -> CoreAPI?, root: URL, folder: @escaping () -> URL?, files: @escaping () -> [Note],
                disk: @escaping (Note) -> URL?, open: @escaping (Note) -> Void) {
        self.core = core; self.root = root; self.folder = folder; self.files = files; self.disk = disk; self.openNote = open
    }

    /// Asks the atrium again. A quiet no-op while unpaired, unsupported or busy (the answer that is out is the one that counts).
    /// Found on this device instead (Settings, On-device AI), it runs only when `asked`: the person opened the related notes.
    public func load(asked: Bool = false) {
        guard let core = core() else { return }
        let here = !core.paired() && core.relatedHere()
        if here && !asked { return }
        if busy || !RelatedState.shouldLoad(paired: core.paired() || here, supported: supported, onScreen: true) { return }
        busy = true
        defer { busy = false }
        do {
            guard let dir = folder(), let rel = ConvertState.relPath(root, dir) else { throw IOException("This notebook could not be found.") }
            let myId: String
            if let known = id { myId = known } else {
                guard let got = try (here ? core.idHere(rel) : core.idFor(rel)) else { throw IOException("This notebook is not synced yet.") }
                id = got; myId = got
            }
            let (notes, waiting) = try RelatedState.relatedTo(core, myId)
            let here = localIds(core)
            local = here
            ui = RelatedState.section(RelatedState.rows(notes, local: Set(here.keys)), waiting, nil)
        } catch let e {
            let m = IOException.messageOf(e)
            if RelatedState.errorHides(m) { supported = false; ui = nil } else { ui = .failed(message: m ?? "The related notes could not be read") }
        }
    }

    /// Tells the atrium the row's note is not related, then takes the row away and asks again. While the atrium cannot be reached the row stays
    /// and [notice] says why; nothing is kept to send later.
    public func dismiss(_ row: RelatedRow, _ notice: (String) -> Void) {
        guard let core = core() else { return }
        guard let myId = id else { return } // only rows of a list already asked for (which found the id) can be dismissed
        do {
            try core.dismissRelated(myId, other: row.id)
            if case let .rows(rows, waiting)? = ui { ui = RelatedState.without(rows, waiting: waiting, row.id) }
            load()
        } catch let e { notice("Not changed: \(IOException.messageOf(e) ?? "the atrium could not be reached")") }
    }

    /// Opens the note of a row that is on this tablet (the muted rows cannot be tapped).
    public func open(_ row: RelatedRow) { if let f = local[row.id] { openNote(f) } }

    /// The atrium's id of each note on this tablet, to tell which related notes can be opened here. Not for the UI thread.
    private func localIds(_ core: CoreAPI) -> [String: Note] {
        var out: [String: Note] = [:]
        let ids = (try? core.idsByPath()) ?? [:]
        for f in files() {
            guard let d = disk(f), let rel = ConvertState.relPath(root, d) else { continue }
            if let i = ids[rel] { out[i] = f }
        }
        return out
    }
}
