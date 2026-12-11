import Foundation
import Observation

// From AiFlags.kt: the state, the controller and AtriumNote. AiFlagsPanel and AiSwitchRow are screens and stay with the app.

/// The AI's two switches on a notebook, kept on the atrium (not in the note): [locked] keeps the AI out, [pinned] keeps it in its folder.
public struct AiFlags: Equatable, Hashable {
    public var locked: Bool
    public var pinned: Bool
    public init(locked: Bool, pinned: Bool) { self.locked = locked; self.pinned = pinned }
}

/// The decisions behind the AI switches, as plain functions so they can be tested without a device. The words match the web's.
public enum AiFlagsState {
    public static let LOCK = "Keep the AI out"
    public static let LOCK_HINT = "Nothing in it is read, written, filed or linked."
    public static let PIN = "Keep in this folder"
    public static let PIN_HINT = "The AI never moves a notebook that is kept here. Moving it yourself keeps it too."
    public static let NOT_RELATED = "Not related"

    /// What the core is told for a switch: lock or unlock the AI, pin or unpin the folder.
    public static func word(lock: Bool, on: Bool) -> String { lock ? (on ? "lock" : "unlock") : (on ? "pin" : "unpin") }

    /// An atrium too old for the switches, or with no AI at all, hides them quietly; anything else is said, and they wait.
    public static func errorHides(_ message: String?) -> Bool {
        let it = message ?? ""
        return it.contains("too old") || it.contains("no reader")
    }

    /// Why the switches cannot be flipped now, in words, or null when they can.
    public static func whyNot(_ flags: AiFlags?, _ error: String?) -> String? {
        if let error { return "Needs the atrium: \(error)" }
        if flags == nil { return "Asking the atrium…" }
        return nil
    }
}

/// The AI's switches on the open notebook, asked of the atrium when the note opens and when the panel is shown: never on a loop. A flip waits for the
/// atrium's answer and shows what it says; nothing is kept on this tablet, and nothing is queued for later when the atrium cannot be reached.
/// Swift: each call runs to the end on the caller's thread (Kotlin launches it on the screen's scope), so the app calls it off the main thread.
@Observable
public final class AiFlagsController {
    @ObservationIgnored private let core: () -> CoreAPI?
    @ObservationIgnored private let note: AtriumNote
    public private(set) var flags: AiFlags? = nil
    public private(set) var error: String? = nil
    public private(set) var busy = false
    public private(set) var supported = true

    /// [core] is the Go core while it is open (Kotlin's SyncCore.current), read each time.
    public init(core: @escaping () -> CoreAPI?, root: URL, folder: @escaping () -> URL?) {
        self.core = core
        note = AtriumNote(core: core, root: root, folder: folder)
    }

    private func run(_ work: () throws -> AiFlags) {
        if busy || !supported { return }
        busy = true
        defer { busy = false }
        do { flags = try work(); error = nil } catch let e {
            let m = IOException.messageOf(e)
            if AiFlagsState.errorHides(m) { supported = false } else { error = m ?? "the switches could not be read" }
        }
    }

    private static func flags(_ json: String) throws -> AiFlags {
        let o = try CoreJson.object(json)
        return AiFlags(locked: CoreJson.bool(o["locked"]), pinned: CoreJson.bool(o["pinned"]))
    }

    public func load() { if core()?.paired() == true { run { try note.ask { s, id in try Self.flags(try s.aiFlags(id)) } } } }

    public func set(lock: Bool, on: Bool) { run { try note.ask { s, id in try Self.flags(try s.setAiFlag(id, to: AiFlagsState.word(lock: lock, on: on))) } } }
}

/// The open note as the atrium knows it: asks the core about it, finding its id once.
public final class AtriumNote {
    private let core: () -> CoreAPI?
    private let root: URL
    private let folder: () -> URL? // the note's folder now (the core may have moved it), never kept
    private let lock = NSLock() // Kotlin's id is @Volatile
    private var id: String? = nil

    public init(core: @escaping () -> CoreAPI?, root: URL, folder: @escaping () -> URL?) {
        self.core = core; self.root = root; self.folder = folder
    }

    public func ask<T>(_ op: (CoreAPI, String) throws -> T) throws -> T {
        guard let core = core(), core.paired() else { throw IOException("this tablet is not paired with an atrium") }
        guard let dir = folder(), let rel = ConvertState.relPath(root, dir) else { throw IOException("this notebook could not be found") }
        let known = lock.withLock { id }
        let found: String
        if let known { found = known } else {
            guard let got = try core.idFor(rel) else { throw IOException("this notebook is not synced yet") }
            lock.withLock { id = got }
            found = got
        }
        return try op(core, found)
    }
}
