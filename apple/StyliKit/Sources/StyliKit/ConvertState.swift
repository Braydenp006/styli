import Foundation
import Observation

/// The decisions of "Convert now" on the tablet, as plain functions so they can be tested without a device.
public enum ConvertState {
    public static let FAST_MS = 2_000 // while the reader is converting
    public static let SLOW_MS = 15_000 // otherwise
    public static let CANCELLED = "The reader will come back once you leave this notebook alone"
    public static let CLOSE_TO_BRING_IN = "Close the notebook to bring in the new text"
    public static let NO_TEXT = "Nothing converted yet. When the AI reading is set up, your handwriting turns into plain Markdown here."
    private static let CLASH_MARK = "<<<<<<< this device"

    public static func pollDelayMs(_ c: Conversion?) -> Int { c?.converting == true ? FAST_MS : SLOW_MS }

    /// Poll only when paired and the atrium has not shown that it is too old for it. (The note being open and the app in front are the caller's scope.)
    public static func shouldPoll(paired: Bool, supported: Bool) -> Bool { paired && supported }

    /// A failed poll stops for good only when the atrium is too old for it (see ErrOldAtrium in the core). Anything else passes: no network, a note not synced yet, a page still being written.
    public static func pollErrorStops(_ message: String?) -> Bool { (message ?? "").contains("too old") }

    /// Why the button cannot be used, or null if it can. [c] is null until the first answer, which does not forbid it.
    public static func whyNot(paired: Bool, c: Conversion?, pdf: Bool, busy: Bool) -> String? {
        if pdf { return "PDF notes are not converted by the reader yet" }
        if !paired { return "Pair this tablet with an atrium to convert, or turn on reading handwriting in Settings, On-device AI" }
        if let c, !c.reader { return "The atrium has no reader set up" }
        if c?.converting == true { return "The reader is already converting this notebook" }
        if busy { return "Working on it" }
        return nil
    }

    /// What the header says next to the button in place of "Not synced yet": the state, or nothing.
    public static func headerStatus(_ c: Conversion?) -> String? {
        guard let c, c.reader else { return nil }
        if c.converting { return "Converting" }
        if c.retrying { return "The reader gave no answer; it is tried again" }
        if c.waiting { return "Waiting for you to leave this notebook" }
        if c.failed > 0 { return c.failed == 1 ? "1 page could not be read" : "\(c.failed) pages could not be read" }
        return nil
    }

    public static func barTitle() -> String { "The reader is converting this notebook" }
    public static func barCount(_ c: Conversion) -> String { "\(c.done) of \(c.total) pages" }
    public static func barFraction(_ c: Conversion) -> Float { c.total <= 0 ? 0 : (Float(c.done) / Float(c.total)).coerceIn(0, 1) }

    /// A conversion that was running and now is not, while the note is open: its text comes in once the notebook is closed.
    public static func nextEnded(_ wasEnded: Bool, _ prev: Conversion?, _ next: Conversion) -> Bool {
        next.converting ? false : wasEnded || (prev?.converting == true && !next.waiting && !next.retrying)
    }

    public static func saveFailed(_ why: String?) -> String {
        "This note could not be saved, so the reader was not asked" + ((why ?? "").allSatisfy { $0.isWhitespace } ? "" : ": \(why!)")
    }

    /// The note's folder as a path inside the notes folder, with slashes; null if it is not inside.
    public static func relPath(_ root: URL, _ dir: URL) -> String? {
        // Kotlin's File.startsWith compares whole path parts, without resolving "." or "..".
        let r = root.pathComponents, d = dir.pathComponents
        guard d.count > r.count, Array(d.prefix(r.count)) == r else { return nil }
        return d.dropFirst(r.count).joined(separator: "/")
    }

    /// The Markdown the reader makes, in the notebook's folder: `Algebra.ink/Algebra.md` (see notemd.go in the core).
    public static func markdownOf(_ dir: URL?) -> URL? {
        guard let dir else { return nil }
        let name = dir.lastPathComponent
        return dir.appendingPathComponent((name.lowercased().hasSuffix(".ink") ? String(name.dropLast(4)) : name) + ".md")
    }

    /// The text without the `<!-- styli:... -->` lines, and without the blank lines that leaves at the top and the end.
    public static func stripMarkers(_ text: String) -> String {
        let kept = text.split(omittingEmptySubsequences: false) { $0 == "\n" || $0 == "\r\n" || $0 == "\r" }.map(String.init).filter { l in
            let t = l.trimmingCharacters(in: .whitespacesAndNewlines)
            return !(t.hasPrefix("<!-- styli:") && t.hasSuffix("-->"))
        }
        var s = Substring(kept.joined(separator: "\n"))
        while let c = s.unicodeScalars.first, c == "\n" || c == "\r" { s = Substring(s.unicodeScalars.dropFirst()) }
        while let c = s.unicodeScalars.last, c == "\n" || c == "\r" { s = Substring(s.unicodeScalars.dropLast()) }
        return String(s)
    }

    /// True if a line starts a clash the merge left in the text.
    public static func hasClash<S: Sequence>(_ lines: S) -> Bool where S.Element == String { lines.contains { $0.utf16.starts(with: CLASH_MARK.utf16) } } // by UTF-16 unit, as Kotlin's startsWith }

    /// True if the notebook's own Markdown has a clash in it (read a piece at a time, so a big file is not held in memory).
    public static func markdownContested(_ dir: URL) -> Bool {
        guard let f = markdownOf(dir) else { return false }
        if !MarkdownDoc.isFile(f) || MarkdownDoc.length(f) > MarkdownDoc.MAX_BYTES { return false }
        guard let h = try? FileHandle(forReadingFrom: f) else { return false }
        defer { try? h.close() }
        let mark = Array(CLASH_MARK.utf8) // plain ASCII, so a match on bytes is a match on the text
        var line: [UInt8] = [] // only as much of a line as the mark needs
        var lineStart = true
        while true {
            guard let chunk = try? h.read(upToCount: 64 * 1024), !chunk.isEmpty else { return false }
            for b in chunk {
                if b == 0x0A || b == 0x0D { line.removeAll(keepingCapacity: true); lineStart = true; continue } // \n, \r and \r\n all end a line
                if lineStart {
                    line.append(b)
                    if line.count == mark.count {
                        if line == mark { return true }
                        lineStart = false
                    } else if b != mark[line.count - 1] { lineStart = false }
                }
            }
        }
    }

    /// What a file looked like when it was last read, so it is read again only after a change.
    public struct Stamp: Equatable, Hashable {
        public var modified: Int
        public var size: Int
        public init(modified: Int, size: Int) { self.modified = modified; self.size = size }
    }

    public static func stampOf(_ f: URL?) -> Stamp? {
        guard let f, MarkdownDoc.isFile(f), let a = try? FileManager.default.attributesOfItem(atPath: f.path) else { return nil }
        let modified = (a[.modificationDate] as? Date).map { Int($0.timeIntervalSince1970 * 1000) } ?? 0
        return Stamp(modified: modified, size: (a[.size] as? NSNumber)?.intValue ?? 0)
    }

    /// Reads the note's converted text (cleaned), or null if there is none or it cannot be read. Not for the UI thread.
    public static func readText(_ dir: URL?) -> String? {
        guard let f = markdownOf(dir), MarkdownDoc.isFile(f), let text = try? MarkdownDoc.read(f) else { return nil }
        let s = stripMarkers(text)
        return s.allSatisfy { $0.isWhitespace } ? nil : s
    }
}

/// Counts the presses that make older answers out of date: an answer is used only if nothing was pressed since it was asked for.
public final class Stale {
    private var n = 0
    public init() {}
    public var now: Int { n }
    public func mark() { n += 1 }
    public func fresh(_ token: Int) -> Bool { token == n }
}

/// The state of the open notebook's conversion on the screen. Everything that waits runs off the main thread; what comes back
/// is applied here only while [scope] lives (it ends when the note is left), so an answer for a note no longer open is dropped.
/// Swift: a press runs to the end on the caller's thread, and [poll] runs until its Task is cancelled.
@Observable
public final class ConvertController {
    @ObservationIgnored private let core: () -> CoreAPI?
    @ObservationIgnored private let root: URL
    @ObservationIgnored private let folder: () -> URL? // the note's folder now (the core may have renamed or moved it), never kept
    @ObservationIgnored private let save: () -> [String] // the app's own save, on the main thread: waits until it is on disk, returns what went wrong
    @ObservationIgnored private let notice: (String) -> Void
    public private(set) var conv: Conversion? = nil
    public private(set) var busy = false
    public private(set) var ended = false
    @ObservationIgnored private var supported = true // false once the atrium answers a poll with an error that says it is too old
    @ObservationIgnored private let stale = Stale()
    @ObservationIgnored private let lock = NSLock() // Kotlin's id is @Volatile
    @ObservationIgnored private var id: String? = nil // it never changes, and asking for it looks through all the notes

    public init(core: @escaping () -> CoreAPI?, root: URL, folder: @escaping () -> URL?, save: @escaping () -> [String], notice: @escaping (String) -> Void) {
        self.core = core; self.root = root; self.folder = folder; self.save = save; self.notice = notice
    }

    private static func conversion(_ json: String) throws -> Conversion {
        let o = try CoreJson.object(json)
        return Conversion(reader: CoreJson.bool(o["reader"]), converting: CoreJson.bool(o["converting"]), waiting: CoreJson.bool(o["waiting"]),
                          done: CoreJson.int(o["done"]), total: CoreJson.int(o["total"]), failed: CoreJson.int(o["failed"]), retrying: CoreJson.bool(o["retrying"]))
    }

    private func ask(_ op: (CoreAPI, String) throws -> String) throws -> Conversion {
        guard let core = core() else { throw IOException("Sync is not running yet. Try again in a moment.") }
        guard let dir = folder(), let rel = ConvertState.relPath(root, dir) else { throw IOException("This notebook could not be found.") }
        let known = lock.withLock { id }
        let found: String
        if let known { found = known } else {
            guard let got = try (core.paired() ? core.idFor(rel) : core.idHere(rel)) else { throw IOException("This notebook is not synced yet.") }
            lock.withLock { id = got }
            found = got
        }
        return try Self.conversion(try op(core, found))
    }

    private func apply(_ c: Conversion) { ended = ConvertState.nextEnded(ended, conv, c); conv = c }

    private func press(_ work: () throws -> Void) {
        if busy { return }
        busy = true; stale.mark() // an answer to a poll that was out is now old
        defer { busy = false }
        do { try work() } catch let e { notice(IOException.messageOf(e) ?? "Something went wrong") }
    }

    public func convertNow() {
        press {
            let problems = save() // the open note, through the existing save path, before the reader is asked
            if let first = problems.first { notice(ConvertState.saveFailed(first)); return }
            apply(try ask { s, id in try s.convertNow(id) })
        }
    }

    public func cancel() {
        press {
            conv = try ask { s, id in try s.convertLater(id) } // stopped on purpose: not "ended", nothing new to bring in
            notice(ConvertState.CANCELLED)
        }
    }

    /// Runs until the caller's Task is cancelled (the note is left or the app goes behind), which ends it with CancellationError.
    public func poll(_ paired: () -> Bool) async throws {
        while true {
            if ConvertState.shouldPoll(paired: paired(), supported: supported) {
                let token = stale.now
                do {
                    let c = try ask { s, id in try s.conversion(id) }
                    if stale.fresh(token) { apply(c) }
                } catch let e { if ConvertState.pollErrorStops(IOException.messageOf(e)) { supported = false } }
            }
            var waited = 0 // in steps, so that a conversion started meanwhile is followed at once
            while waited < ConvertState.pollDelayMs(conv) { try await Task.sleep(nanoseconds: 500_000_000); waited += 500 }
        }
    }
}
