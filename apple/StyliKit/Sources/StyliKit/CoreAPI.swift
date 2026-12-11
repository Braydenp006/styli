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

    /// optJSONArray, each read with getString: [] when missing, and a value that is not a string throws.
    static func strings(_ v: Any?) throws -> [String] {
        try (array(v) ?? []).map { guard let s = $0 as? String else { throw Bad(message: "JSONArray value is not a string.") }; return s }
    }

    /// org.json's JSONArray(list).toString().
    static func jsonArray(_ list: [String]) -> String {
        String(decoding: (try? JSONSerialization.data(withJSONObject: list)) ?? Data("[]".utf8), as: UTF8.self)
    }
}
