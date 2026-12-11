import Foundation

// Not ported from one Kotlin file: the Kotlin app reaches the Go core through SyncCore.kt, which is not ported. The state
// classes take a CoreAPI instead, the Go core's own methods as gomobile hands them to Swift (strings in and out, errors
// thrown), so the app can make the core conform (`extension MobileCore: CoreAPI {}`) and the tests can fake it. The few
// data classes of SyncCore.kt that the ported files use are here too, under the same names.

/// The Go core's methods that the ported state classes call (core/mobile), with gomobile's Swift signatures.
public protocol CoreAPI: AnyObject {
    func paired() -> Bool
    func syncNow() throws
    func idForPath(_ rel: String?) throws -> String
    func noteIDsJSON() throws -> String
    func history(_ id: String?) throws -> String
    func setHistory(_ id: String?, to: String?) throws -> String
    func version(_ id: String?, vid: String?) throws -> String
    func restore(_ id: String?, vid: String?) throws -> String
    func aiFlags(_ id: String?) throws -> String
    func setAiFlag(_ id: String?, to: String?) throws -> String
    func related(_ id: String?) throws -> String
    func dismissRelated(_ id: String?, other: String?) throws
    func convertNow(_ id: String?) throws -> String
    func conversion(_ id: String?) throws -> String
    func convertLater(_ id: String?) throws -> String
    func itinEndingJSON(_ idsJSON: String?) throws -> String
    func itinQuizJSON(_ idsJSON: String?, focus: String?) throws -> String
    func itinOverviewJSON(_ idsJSON: String?) throws -> String
    func itinerariaJSON() throws -> String
    func itinerariumJSON(_ id: String?) throws -> String
    func saveItinerarium(_ id: String?, js: String?) throws -> String
    func newItinerarium(_ title: String?) throws -> String
    func suggestedJSON() throws -> String
    func dismissSuggested(_ key: String?) throws
    func acceptSuggested(_ key: String?) throws -> String
    func noteHeadingsJSON(_ id: String?) throws -> String
    func noteSectionJSON(_ id: String?, heading: String?) throws -> String
    func nexus() throws -> String
    func notHereJSON() throws -> String
    func download(_ id: String?, ret0_: UnsafeMutablePointer<ObjCBool>?) throws
    func searchAtrium(_ q: String?) throws -> String
}

extension CoreAPI {
    /// SyncCore.idFor: the note's id at [rel] (a path inside the notes folder), or nil when unpaired or the core does not know it.
    func idFor(_ rel: String) throws -> String? {
        if !paired() { return nil }
        let id = try idForPath(rel)
        return id.isEmpty ? nil : id
    }

    /// SyncCore.idsByPath: the ID of every note on this tablet, by its path in the notes folder. Empty when not paired.
    public func idsByPath() throws -> [String: String] {
        if !paired() { return [:] }
        let o = try CoreJson.object(try noteIDsJSON())
        var out: [String: String] = [:]
        for (k, v) in o { out[k] = CoreJson.string(v) }
        return out
    }

    /// SyncCore.ending: the atrium's reader's ending of a path whose stops are [ids], in order. Slow: it may take minutes.
    public func ending(_ ids: [String]) throws -> PathEnding {
        let o = try CoreJson.object(try itinEndingJSON(CoreJson.jsonArray(ids)))
        return PathEnding(CoreJson.string(o["text"]), CoreJson.string(o["made"]), try CoreJson.strings(o["skip"]))
    }

    /// SyncCore.quiz: a quiz the atrium's reader writes on [ids], in order; [focus] is the stop you are at ("" for the whole path).
    public func quiz(_ ids: [String], _ focus: String) throws -> ([QuizQuestion], [String]) {
        try ItinQuiz.parse(try itinQuizJSON(CoreJson.jsonArray(ids), focus: focus))
    }

    // dismissSuggested, acceptSuggested and nexus are the core's own methods, under the Kotlin's names already.

    /// SyncCore.overview: the atrium's reader's overview of the notes [ids], and the tag of their text it was written from. Slow: it may take minutes.
    public func overview(_ ids: [String]) throws -> (String, String) {
        let o = try CoreJson.object(try itinOverviewJSON(CoreJson.jsonArray(ids)))
        return (CoreJson.string(o["text"]), CoreJson.string(o["made"]))
    }

    /// SyncCore.itineraria: the paths on this tablet, by title.
    public func itineraria() throws -> [SyncCore.PathListed] {
        try CoreJson.objects(try CoreJson.list(try itinerariaJSON())).map {
            SyncCore.PathListed(id: try CoreJson.requireString($0, "id"), title: CoreJson.string($0["title"]), path: CoreJson.string($0["path"]), modified: CoreJson.millis($0["modified"]))
        }
    }

    /// SyncCore.openPath: opens a path; links to notes moved or renamed since are fixed and saved.
    public func openPath(_ id: String) throws -> SyncCore.PathDoc {
        let json = try itinerariumJSON(id)
        let o = try CoreJson.object(json)
        let entries = try CoreJson.objects(o["entries"]).map {
            SyncCore.PathEntry(title: CoreJson.string($0["title"]), path: CoreJson.string($0["path"]), id: CoreJson.string($0["id"]), comment: CoreJson.string($0["comment"]), state: CoreJson.string($0["state"]))
        }
        // The board is read as the Kotlin reads it, through MiniJson, so its numbers are what ItinBoard expects.
        let board = CoreJson.array(o["board"]) == nil ? nil : ItinBoard.fromJson(try MiniJson.parse(json)["board"] as? [Any?])
        var ending: PathEnding?
        if let e = o["ending"] as? [String: Any] {
            ending = PathEnding(CoreJson.string(e["text"]), CoreJson.string(e["made"]), try CoreJson.strings(e["skip"]), CoreJson.string(e["extra"]), CoreJson.bool(e["stale"]))
        }
        return SyncCore.PathDoc(id: try CoreJson.requireString(o, "id"), path: CoreJson.string(o["path"]), version: try CoreJson.requireString(o, "version"),
                                conflict: CoreJson.bool(o["conflict"]), title: CoreJson.string(o["title"]), description: CoreJson.string(o["description"]),
                                entries: entries, board: board, ending: ending)
    }

    /// SyncCore.savePath: saves the whole path against [base] (the version it was opened at) and returns the new version. If the file changed since, nothing is written: open it again.
    /// [board] nil leaves the file's board as it is, and [ending] nil its ending; an ending with no text removes it.
    public func savePath(_ id: String, _ title: String, _ description: String, _ entries: [SyncCore.PathEntry], _ base: String, _ board: [BoardCard]? = nil, _ ending: PathEnding? = nil) throws -> String {
        var o: JsonMap = ["title": title, "description": description]
        o.put("entries", entries.map { e -> Any? in ["title": e.title, "path": e.path, "id": e.id, "comment": e.comment] as JsonMap })
        o.put("base", base)
        if let board { o.put("board", board.map { ItinBoard.toJson($0) as Any? }) }
        if let ending { o.put("ending", ["text": ending.text, "made": ending.made, "skip": ending.skip.map { $0 as Any? }, "extra": ending.extra] as JsonMap) }
        return try saveItinerarium(id, js: MiniJson.write(o))
    }

    /// SyncCore.noteId: the core's ID of the note at [rel] (with slashes, from the top of the notes folder), or "" when it has none yet. Works unpaired.
    public func noteId(_ rel: String) throws -> String { try idForPath(rel) }

    /// SyncCore.noteHeadings: the headings of the typed note [id] in order, (level, text), for a piece card to pick from.
    public func noteHeadings(_ id: String) throws -> [(Int, String)] {
        try CoreJson.objects(try CoreJson.object(try noteHeadingsJSON(id))["headings"]).map { (CoreJson.int($0["level"]), CoreJson.string($0["text"])) }
    }

    /// SyncCore.noteSection: the Markdown under [heading] in the note [id] as it is now, or nil once the heading is gone.
    public func noteSection(_ id: String, _ heading: String) throws -> String? {
        let o = try CoreJson.object(try noteSectionJSON(id, heading: heading))
        return CoreJson.bool(o["found"]) ? CoreJson.string(o["text"]) : nil
    }

    /// SyncCore.newPath: makes a new, empty path called [title] in the Itineraria folder and returns its id.
    public func newPath(_ title: String) throws -> String { try newItinerarium(title) }

    /// SyncCore.suggestedPaths: the paths the atrium suggests; empty when it can't be asked (unpaired, offline, an older atrium) or suggests none.
    public func suggestedPaths() -> [SyncCore.SuggestedPath] {
        if !paired() { return [] }
        return (try? CoreJson.objects(try CoreJson.object(try suggestedJSON())["suggested"]).map { o in
            SyncCore.SuggestedPath(key: try CoreJson.requireString(o, "key"), title: CoreJson.string(o["title"]), about: CoreJson.string(o["about"]),
                                   steps: try CoreJson.objects(o["steps"]).map {
                                       SyncCore.SuggestedStep(id: try CoreJson.requireString($0, "id"), title: CoreJson.string($0["title"]), path: CoreJson.string($0["path"]), note: CoreJson.string($0["note"]))
                                   })
        }) ?? []
    }

    /// SyncCore.notHere: the notes not on this tablet (none while unpaired).
    public func notHere() throws -> [SyncCore.NotHere] {
        try CoreJson.objects(try CoreJson.list(try notHereJSON())).map {
            SyncCore.NotHere(id: try CoreJson.requireString($0, "id"), path: try CoreJson.requireString($0, "path"), kind: CoreJson.string($0["kind"]), downloading: CoreJson.bool($0["downloading"]))
        }
    }

    /// SyncCore.download: "Download to this device", kept here for good. False means it could not come now and comes at a later sync.
    public func download(_ id: String) throws -> Bool {
        var got = ObjCBool(false)
        try download(id, ret0_: &got)
        return got.boolValue
    }

    /// SyncCore.searchAtrium: searches the atrium, so notes not on this tablet are found too. Nil when it cannot be asked (offline, unpaired, an older atrium): search only what is here then.
    public func searchAtrium(_ q: String) -> [SyncCore.AtriumHit]? {
        if !paired() { return nil }
        return try? CoreJson.objects(try CoreJson.object(try searchAtrium(Optional(q)))["hits"]).map {
            SyncCore.AtriumHit(id: try CoreJson.requireString($0, "id"), title: CoreJson.string($0["title"]), path: CoreJson.string($0["path"]), snippet: CoreJson.string($0["snippet"]))
        }
    }
}

/// Kotlin's java.io.IOException: a failure that says why, in words for the person.
public struct IOException: Error, CustomStringConvertible {
    public let message: String?
    public init(_ message: String?) { self.message = message }
    public var description: String { message ?? "IOException" }

    /// Kotlin's `e.message` for any error: an error from the core (gomobile's NSError) carries the Go error's text.
    public static func messageOf(_ e: Error) -> String? {
        if let e = e as? IOException { return e.message }
        if let e = e as? MiniJson.BadJson { return e.message }
        if let e = e as? CoreJson.Bad { return e.message }
        return (e as NSError).localizedDescription
    }
}

/// How far the atrium's reading of a notebook is: [converting] while it is read or next, [waiting] while it is left for later; [done] of [total] pages.
public struct Conversion: Equatable {
    public var reader: Bool
    public var converting: Bool
    public var waiting: Bool
    public var done: Int
    public var total: Int
    public var failed: Int
    public var retrying: Bool

    public init(reader: Bool, converting: Bool, waiting: Bool, done: Int, total: Int, failed: Int, retrying: Bool = false) {
        self.reader = reader; self.converting = converting; self.waiting = waiting
        self.done = done; self.total = total; self.failed = failed; self.retrying = retrying
    }
}

/// The data classes of SyncCore.kt that ported code uses, under the names the Kotlin code gives them.
public enum SyncCore {
    /// A note on the atrium that is not on this tablet: [path] is a notebook's folder (Folder/Name.ink) or the file's path, with slashes; [kind] is "markdown", "ink" or "pdf"; [downloading] says it was asked for and is not here yet.
    public struct NotHere: Equatable, Hashable {
        public var id: String, path: String, kind: String, downloading: Bool
        public init(id: String, path: String, kind: String, downloading: Bool) { self.id = id; self.path = path; self.kind = kind; self.downloading = downloading }
    }

    /// A match from the atrium's search: [snippet] marks each matched word between \u{1} and \u{2}.
    public struct AtriumHit: Equatable, Hashable {
        public var id: String, title: String, path: String, snippet: String
        public init(id: String, title: String, path: String, snippet: String) { self.id = id; self.title = title; self.path = path; self.snippet = snippet }
    }

    public struct PathEntry: Equatable, Hashable {
        public var title: String, path: String, id: String, comment: String, state: String
        public init(title: String, path: String, id: String, comment: String, state: String = "") {
            self.title = title; self.path = path; self.id = id; self.comment = comment; self.state = state
        }
    }

    /// A path in the list: [path] is its file, with slashes; [modified] in epoch milliseconds.
    public struct PathListed: Equatable, Hashable {
        public var id: String, title: String, path: String, modified: Int
        public init(id: String, title: String, path: String, modified: Int) { self.id = id; self.title = title; self.path = path; self.modified = modified }
    }

    /// An opened path; [path] is its own file, with slashes, which its links are relative to. Save it with [version] as the base. A path with [conflict] can't be saved here: it is settled in the Markdown editor.
    public struct PathDoc: Equatable {
        public var id: String, path: String, version: String, conflict: Bool, title: String, description: String
        public var entries: [PathEntry], board: [BoardCard]?, ending: PathEnding?
        public init(id: String, path: String, version: String, conflict: Bool, title: String, description: String, entries: [PathEntry], board: [BoardCard]? = nil, ending: PathEnding? = nil) {
            self.id = id; self.path = path; self.version = version; self.conflict = conflict; self.title = title; self.description = description
            self.entries = entries; self.board = board; self.ending = ending
        }
    }

    /// A path the atrium suggests: [steps] in order, each a note's id, title, path on the atrium (with slashes) and the AI's note about it.
    public struct SuggestedPath: Equatable, Hashable {
        public var key: String, title: String, about: String, steps: [SuggestedStep]
        public init(key: String, title: String, about: String, steps: [SuggestedStep]) { self.key = key; self.title = title; self.about = about; self.steps = steps }
    }

    public struct SuggestedStep: Equatable, Hashable {
        public var id: String, title: String, path: String, note: String
        public init(id: String, title: String, path: String, note: String) { self.id = id; self.title = title; self.path = path; self.note = note }
    }
}

/// org.json's lenient reads (optString, optInt, optBoolean...), for the core's JSON as the Kotlin code reads it with JSONObject.
enum CoreJson {
    struct Bad: Error { let message: String }

    static func parse(_ json: String) throws -> Any {
        do { return try JSONSerialization.jsonObject(with: Data(json.utf8), options: [.fragmentsAllowed]) } catch { throw Bad(message: "not JSON: \(error)") }
    }

    static func object(_ json: String) throws -> [String: Any] {
        guard let o = try parse(json) as? [String: Any] else { throw Bad(message: "A JSONObject text must begin with '{'") }
        return o
    }

    static func list(_ json: String) throws -> [Any] {
        guard let a = try parse(json) as? [Any] else { throw Bad(message: "A JSONArray text must start with '['") }
        return a
    }

    private static func present(_ v: Any?) -> Any? { (v == nil || v is NSNull) ? nil : v }

    /// optString: a string, a number or boolean as its text, "" for missing or null.
    static func string(_ v: Any?) -> String {
        guard let v = present(v) else { return "" }
        if let s = v as? String { return s }
        if let n = v as? NSNumber { return n.description }
        return "\(v)"
    }

    /// getString: as optString, but a missing or null value throws.
    static func requireString(_ o: [String: Any], _ k: String) throws -> String {
        guard present(o[k]) != nil else { throw Bad(message: "JSONObject[\"\(k)\"] not found.") }
        return string(o[k])
    }

    static func double(_ v: Any?, _ fallback: Double = .nan) -> Double {
        guard let v = present(v) else { return fallback }
        if let i = v as? Int { return Double(i) }
        if let d = v as? Double { return d }
        if let n = v as? NSNumber { return n.doubleValue }
        if let s = v as? String, let d = Double(s.trimmingCharacters(in: .whitespaces)) { return d }
        return fallback
    }

    static func requireDouble(_ o: [String: Any], _ k: String) throws -> Double {
        let d = double(o[k])
        if d.isNaN { throw Bad(message: "JSONObject[\"\(k)\"] is not a number.") }
        return d
    }

    /// optInt: a number cut to an Int, or [fallback].
    static func int(_ v: Any?, _ fallback: Int = 0) -> Int {
        let d = double(v)
        if d.isNaN { return fallback }
        return Int(Int32(truncatingIfNeeded: Int64(d.coerceIn(-9.2e18, 9.2e18)))) // Kotlin's Int is 32 bits
    }

    static func requireInt(_ o: [String: Any], _ k: String) throws -> Int {
        let d = double(o[k])
        if d.isNaN { throw Bad(message: "JSONObject[\"\(k)\"] is not a number.") }
        return int(d)
    }

    /// optBoolean: true or "true" (any case).
    static func bool(_ v: Any?) -> Bool {
        guard let v = present(v) else { return false }
        if let b = v as? Bool { return b }
        if let s = v as? String { return s.lowercased() == "true" }
        return false
    }

    static func array(_ v: Any?) -> [Any]? { present(v) as? [Any] }

    /// optJSONArray, each read with getJSONObject: [] when missing, and a value that is not an object throws.
    static func objects(_ v: Any?) throws -> [[String: Any]] {
        try (array(v) ?? []).map { guard let o = $0 as? [String: Any] else { throw Bad(message: "JSONArray value is not a JSONObject.") }; return o }
    }

    /// Instant.parse(...).toEpochMilli() on an RFC 3339 time, 0 when it is missing or not one (the Kotlin's getOrDefault(0L)).
    /// Unlike Java 8's Instant.parse, an offset other than Z is read too: Go writes the file's local time.
    static func millis(_ v: Any?) -> Int {
        let s = string(v), f = ISO8601DateFormatter()
        var d = f.date(from: s)
        if d == nil { f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]; d = f.date(from: s) }
        return d.map { Int(($0.timeIntervalSince1970 * 1000).rounded(.down)) } ?? 0
    }

    /// optJSONArray, each read with getString: [] when missing, and a value that is not a string throws.
    static func strings(_ v: Any?) throws -> [String] {
        try (array(v) ?? []).map { guard let s = $0 as? String else { throw Bad(message: "JSONArray value is not a string.") }; return s }
    }

    /// org.json's JSONArray(list).toString().
    static func jsonArray(_ list: [String]) -> String {
        String(decoding: (try? JSONSerialization.data(withJSONObject: list)) ?? Data("[]".utf8), as: UTF8.self)
    }
}
