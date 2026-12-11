import Foundation
import Observation

// From Versions.kt: the state and the controller. VersionsSection and VersionView are screens and stay with the app.

/// One saved version on the atrium: its id and when its editing window started (RFC 3339).
public struct VersionRow: Equatable, Hashable {
    public var id: String
    public var time: String
    public init(id: String, time: String) { self.id = id; self.time = time }
}

/// A note's saved versions, newest first, and whether new ones are kept.
public struct VersionsInfo: Equatable, Hashable {
    public var rows: [VersionRow]
    public var keep: Bool
    public init(rows: [VersionRow], keep: Bool) { self.rows = rows; self.keep = keep }
}

/// The decisions behind the versions in the sheet, as plain functions so they can be tested without a device. The words match the web's.
public enum VersionsState {
    public static let HEADING = "Version history"
    public static let KEEP = "Keep older versions"
    public static let NONE = "No saved versions yet"
    public static let RESTORE = "Restore this version"
    public static let SURE = "Restore this version?"
    public static let SURE_TEXT = "It becomes the note's converted text on the atrium and comes here with the next sync. The text it replaces is still in the history, and anything not synced yet is merged in, not lost."

    /// What the switch sends: keep older versions, or stop (the saved ones stay).
    public static func word(_ on: Bool) -> String { on ? "on" : "off" }

    /// When a version was saved, in this tablet's time zone: "2 Dec, 14:38" (the RFC 3339 text itself if it cannot be read).
    public static func date(_ row: VersionRow) -> String {
        guard let at = parseOffsetDateTime(row.time) else { return row.time }
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = TimeZone.current
        f.dateFormat = "d MMM, HH:mm"
        return f.string(from: at)
    }

    /// A row of the list: "2 Dec, 14:38 · 6 days ago", so versions saved close together can be told apart.
    public static func label(_ row: VersionRow) -> String { "\(date(row)) · \(relativeTimeText(row.time))" }

    public static func title(_ row: VersionRow) -> String { "The version from \(date(row))" }

    public static func restored(_ row: VersionRow) -> String { "Restored the version from \(date(row)). The text it replaced is still in the history." }

    nonisolated(unsafe) private static let rfc3339 = try! Regex(
        "([0-9]{4})-([0-9]{2})-([0-9]{2})[Tt]([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\\.([0-9]{1,9}))?)?([Zz]|[+-][0-9]{2}:[0-9]{2}(?::[0-9]{2})?)")

    /// java.time.OffsetDateTime.parse (ISO_OFFSET_DATE_TIME): seconds and their fraction may be left out; null if it is not one.
    static func parseOffsetDateTime(_ s: String) -> Date? {
        guard let m = s.wholeMatch(of: rfc3339) else { return nil }
        func n(_ i: Int) -> Int? { m.output[i].substring.flatMap { Int($0) } }
        var c = DateComponents()
        c.year = n(1); c.month = n(2); c.day = n(3); c.hour = n(4); c.minute = n(5); c.second = n(6) ?? 0
        if let frac = m.output[7].substring { c.nanosecond = Int(frac.padding(toLength: 9, withPad: "0", startingAt: 0)) }
        let zone = String(m.output[8].substring!)
        var offset = 0
        if zone != "Z" && zone != "z" {
            let parts = zone.dropFirst().split(separator: ":").map { Int($0)! }
            if parts[0] > 18 || parts[1] > 59 || (parts.count > 2 && parts[2] > 59) { return nil }
            offset = parts[0] * 3600 + parts[1] * 60 + (parts.count > 2 ? parts[2] : 0)
            if zone.hasPrefix("-") { offset = -offset }
        }
        var cal = Calendar(identifier: .gregorian)
        guard let tz = TimeZone(secondsFromGMT: offset) else { return nil }
        cal.timeZone = tz
        c.calendar = cal; c.timeZone = tz
        if c.hour! > 23 || c.minute! > 59 || c.second! > 59 || !c.isValidDate(in: cal) { return nil } // java.time refuses what does not exist
        return cal.date(from: c)
    }
}

/// The open notebook's versions on the atrium, asked when the note view is shown: never on a loop, nothing kept on this tablet. A restore is made on the
/// atrium and comes back through a sync, so what the tablet has not synced is merged, never overwritten; nothing is queued when the atrium cannot be reached.
/// Swift: each call runs to the end on the caller's thread (Kotlin launches it on the screen's scope), so the app calls it off the main thread.
@Observable
public final class VersionsController {
    @ObservationIgnored private let core: () -> CoreAPI?
    @ObservationIgnored private let note: AtriumNote
    public private(set) var info: VersionsInfo? = nil
    public private(set) var error: String? = nil
    public private(set) var busy = false
    public private(set) var supported = true
    public private(set) var reading: VersionRow? = nil // the version shown instead of the list
    public private(set) var readText: String? = nil

    /// [core] is the Go core while it is open (Kotlin's SyncCore.current), read each time.
    public init(core: @escaping () -> CoreAPI?, root: URL, folder: @escaping () -> URL?) {
        self.core = core
        note = AtriumNote(core: core, root: root, folder: folder)
    }

    private func run(_ work: () throws -> Void) {
        if busy || !supported { return }
        busy = true
        defer { busy = false }
        do { try work(); error = nil } catch let e {
            let m = IOException.messageOf(e)
            if AiFlagsState.errorHides(m) && info == nil { supported = false } else { error = m ?? "the versions could not be read" }
        }
    }

    private static func versions(_ json: String) throws -> VersionsInfo {
        let o = try CoreJson.object(json)
        let rows = try (CoreJson.array(o["versions"]) ?? []).map { x -> VersionRow in
            guard let x = x as? [String: Any] else { throw CoreJson.Bad(message: "not a JSONObject") }
            return VersionRow(id: try CoreJson.requireString(x, "id"), time: CoreJson.string(x["time"]))
        }
        return VersionsInfo(rows: rows, keep: CoreJson.bool(o["enabled"]))
    }

    public func load() {
        if core()?.paired() == true { run { info = try note.ask { s, id in try Self.versions(try s.history(id)) } } }
    }

    public func keep(_ on: Bool) { run { info = try note.ask { s, id in try Self.versions(try s.setHistory(id, to: VersionsState.word(on))) } } }

    public func read(_ row: VersionRow) {
        reading = row; readText = nil
        run { readText = try note.ask { s, id in CoreJson.string(try CoreJson.object(try s.version(id, vid: row.id))["text"]) } }
    }

    public func back() { reading = nil; readText = nil; error = nil }

    /// Restores the version being read, then syncs so it shows here; [notice] says how it went.
    public func restore(_ notice: (String) -> Void) {
        guard let row = reading else { return }
        run {
            _ = try note.ask { s, id in try s.restore(id, vid: row.id) }
            try? core()?.syncNow() // SyncCore.syncNow says what went wrong instead of throwing; the restore stands either way
            back()
            notice(VersionsState.restored(row))
            info = try note.ask { s, id in try Self.versions(try s.history(id)) }
        }
    }
}
