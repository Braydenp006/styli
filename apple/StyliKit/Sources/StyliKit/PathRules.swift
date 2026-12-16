import Foundation

// ---- Paths through notes, shown in the Nexus (DESIGN.md, Nexus paths): the rules with no screen. Pure: no UIKit. ----
// From PathRules.kt: only the rules. The paths panel and a stop's card are screens and stay with the app.

private func pathFolder(_ pathFile: String) -> [String] {
    Array(pathFile.split(separator: "/", omittingEmptySubsequences: false).dropLast().map(String.init).filter { !$0.isEmpty })
}

private func pathSegments(_ path: String) -> [String] {
    path.split(separator: "/", omittingEmptySubsequences: false).map(String.init).filter { !$0.isEmpty && $0 != "." }
}

/// The note [link], written in [pathFile], points at: a path from the notes folder. Null if it climbs above it.
public func pathTarget(_ pathFile: String, _ link: String) -> String? {
    var out = pathFolder(pathFile)
    for seg in link.split(separator: "/", omittingEmptySubsequences: false) {
        switch seg {
        case "", ".": break
        case "..": if out.isEmpty { return nil } else { out.removeLast() }
        default: out.append(String(seg))
        }
    }
    return out.joined(separator: "/")
}

/// The link to write in [pathFile] for [target], relative to the path's own folder.
public func pathLink(_ pathFile: String, _ target: String) -> String {
    let from = pathFolder(pathFile)
    let to = pathSegments(target)
    var same = 0
    while same < from.count && same < to.count && from[same] == to[same] { same += 1 }
    let link = Array(repeating: "..", count: from.count - same) + to.dropFirst(same)
    return link.isEmpty ? "." : link.joined(separator: "/")
}

/// Where the stop at [from] lands after being dragged by [offset] pixels, with rows [rowHeight] tall among [size] stops:
/// rounded to the nearest row and kept within the list. Without a known height the stop stays where it was.
public func dragTarget(_ from: Int, _ offset: Float, _ rowHeight: Float, _ size: Int) -> Int {
    if rowHeight <= 0 || size <= 0 { return from }
    return (from + (offset / rowHeight).roundToInt()).coerceIn(0, size - 1)
}

/// A copy of [list] with the item at [from] moved to [to].
public func moved<T>(_ list: [T], _ from: Int, _ to: Int) -> [T] {
    if !list.indices.contains(from) || !list.indices.contains(to) || from == to { return list }
    var out = list
    out.insert(out.remove(at: from), at: to)
    return out
}

/// What can be added to the path whose own file is [pathFile], for the query [q]: first the notes on this device whose name
/// matches, then the atrium's hits that are not here. [local] maps a rel path to the name shown on its card. A blank query
/// offers nothing. Entries found here carry no id: the core finds them by their link when the path is opened again.
public func addChoices(_ q: String, _ local: [String: String], _ atrium: [SyncCore.AtriumHit]?, _ pathFile: String) -> [SyncCore.PathEntry] {
    let query = q.trimmingCharacters(in: .whitespacesAndNewlines)
    if query.isEmpty { return [] }
    var out: [SyncCore.PathEntry] = []
    // Kotlin sorts in the map's own order for equal names; a Swift Dictionary has none, so equal names go by path.
    let found = local.filter { $0.key != pathFile && $0.value.range(of: query, options: .caseInsensitive) != nil }
        .sorted { a, b in
            let x = a.value.lowercased(), y = b.value.lowercased()
            if x != y { return x.utf16.lexicographicallyPrecedes(y.utf16) } // Kotlin compares strings by UTF-16 unit
            return a.key.utf16.lexicographicallyPrecedes(b.key.utf16)
        }
        .prefix(30)
    for e in found { out.append(SyncCore.PathEntry(title: e.value, path: pathLink(pathFile, e.key), id: "", comment: "")) }
    for hit in atrium ?? [] {
        if out.count >= 30 { break }
        if hit.path == pathFile || local[hit.path] != nil { continue }
        out.append(SyncCore.PathEntry(title: hit.title, path: pathLink(pathFile, hit.path), id: hit.id, comment: ""))
    }
    return out
}

/// A suggested stop as the Suggested list shows it: its title, then its note when it has one.
public func suggestedStepText(_ s: SyncCore.SuggestedStep) -> String {
    s.title + (s.note.allSatisfy { $0.isWhitespace } ? "" : " — " + s.note.trimmingCharacters(in: .whitespacesAndNewlines))
}

/// A path's overview as opened. [made] tags the text it was written from; [skip] are the stops it left out (locked or not
/// read yet); [extra] are marker settings a newer version wrote, sent back as they came. [stale]: the stops changed since.
public struct PathOverview: Equatable, Hashable {
    public var text: String, made: String, skip: [String], extra: String, stale: Bool
    public init(_ text: String, _ made: String = "", _ skip: [String] = [], _ extra: String = "", _ stale: Bool = false) {
        self.text = text; self.made = made; self.skip = skip; self.extra = extra; self.stale = stale
    }
}

public enum PathRules {
    /// Keep in step with aiqueue.MaxPathNotes: the most stops an overview is written from.
    public static let MAX_PATH_NOTES = 60

    /// The folder new paths are made in (paths.Folder in the core).
    public static let FOLDER = "Paths"

    private static let romanMarks: [(Int, String)] = [
        (1000, "M"), (900, "CM"), (500, "D"), (400, "CD"), (100, "C"), (90, "XC"),
        (50, "L"), (40, "XL"), (10, "X"), (9, "IX"), (5, "V"), (4, "IV"), (1, "I"),
    ]

    /// A stop's number on the map, in Roman numerals: 4 is IV. Numbers outside 1 to 3999 stay as digits.
    public static func roman(_ n: Int) -> String {
        if !(1...3999).contains(n) { return String(n) }
        var left = n, out = ""
        for (value, mark) in romanMarks { while left >= value { out += mark; left -= value } }
        return out
    }

    /// "1 stop", "3 stops".
    public static func stopCount(_ n: Int) -> String { "\(n) \(n == 1 ? "stop" : "stops")" }

    /// The notes an overview is written from: the stops that can be read, in order.
    public static func overviewNotes(_ entries: [SyncCore.PathEntry]) -> [String] {
        entries.filter { !$0.id.isEmpty && $0.state != "missing" && $0.state != "trash" }.map(\.id)
    }

    /// The titles of the stops an overview left out, in path order.
    public static func skippedTitles(_ entries: [SyncCore.PathEntry], _ skip: [String]) -> [String] {
        let left = Set(skip)
        return entries.filter { left.contains($0.id) }.map(\.title)
    }

    /// What to say about a stop whose note is not simply here, or nil.
    public static func stateText(_ state: String) -> String? {
        switch state {
        case "not_here": return "Not on this device"
        case "trash": return "This note is in the trash"
        case "missing": return "Can't find this note"
        default: return nil
        }
    }

    /// Why a stop has no spot on the map, for the panel.
    public static func offMapText(_ state: String) -> String {
        switch state {
        case "not_here": return "Not on the map: this note isn't on this device."
        case "trash": return "Not on the map: this note is in the trash."
        case "missing": return "Not on the map: this note can't be found."
        default: return "Not on the map yet."
        }
    }

    /// One leg of a path drawn on the map: from note [a] to note [b] (map indices); [linked] when the map links them.
    public struct Leg: Equatable, Hashable {
        public var a: Int, b: Int, linked: Bool
        public init(_ a: Int, _ b: Int, _ linked: Bool) { self.a = a; self.b = b; self.linked = linked }
    }

    /// A path on the map: [at] is each stop's note index (-1 when it has no spot), [legs] the route through those that do.
    public struct Route: Equatable {
        public var at: [Int], legs: [Leg]
        public init(_ at: [Int], _ legs: [Leg]) { self.at = at; self.legs = legs }
    }

    /// Entry indices leading directly into stop [i]: explicit [from] parent IDs when set, else the previous stop.
    public static func parentsOf(_ entries: [SyncCore.PathEntry], _ i: Int) -> [Int] {
        guard entries.indices.contains(i) else { return [] }
        let e = entries[i]
        if !e.from.isEmpty {
            var out: [Int] = []
            for id in e.from {
                if let j = entries.firstIndex(where: { !$0.id.isEmpty && $0.id == id }), j != i, !out.contains(j) {
                    out.append(j)
                }
            }
            return out
        }
        return i > 0 ? [i - 1] : []
    }

    /// Entry indices that stop [i] leads directly into (2+ at a fork).
    public static func childrenOf(_ entries: [SyncCore.PathEntry], _ i: Int) -> [Int] {
        entries.indices.filter { j in j != i && parentsOf(entries, j).contains(i) }
    }

    /// Toggles [parentId] on stop [i], returning [] when back to the linear previous-stop default.
    public static func toggleParent(_ entries: [SyncCore.PathEntry], _ i: Int, _ parentId: String) -> [String] {
        let cur = parentsOf(entries, i).compactMap { entries[$0].id.isEmpty ? nil : entries[$0].id }
        let next = cur.contains(parentId) ? cur.filter { $0 != parentId } : cur + [parentId]
        let prevId = i > 0 ? entries[i - 1].id : ""
        return (next.isEmpty || (next.count == 1 && next[0] == prevId)) ? [] : next
    }

    /// Where each stop of [entries] is on the map ([indexOf] gives a note's index, or nil) and the route between them (following branches).
    public static func route(_ entries: [SyncCore.PathEntry], _ indexOf: (String) -> Int?, _ linked: (Int, Int) -> Bool) -> Route {
        let at = entries.map { e in (e.id.isEmpty || e.state == "missing" || e.state == "trash") ? -1 : (indexOf(e.id) ?? -1) }
        var legs: [Leg] = []
        var seenEdge = Set<Int64>()
        for j in entries.indices {
            if at[j] < 0 { continue }
            var visited = Set<Int>([j])
            var queue = parentsOf(entries, j)
            var head = 0
            while head < queue.count {
                let p = queue[head]; head += 1
                if !visited.insert(p).inserted { continue }
                if at[p] >= 0 {
                    let a = at[p], b = at[j]
                    let key = (Int64(a) << 32) | Int64(UInt32(bitPattern: Int32(b)))
                    if a != b && seenEdge.insert(key).inserted { legs.append(Leg(a, b, linked(a, b))) }
                } else {
                    for gp in parentsOf(entries, p) where !visited.contains(gp) { queue.append(gp) }
                }
            }
        }
        return Route(at, legs)
    }
}

/// "You are here" on a path: the stop whose note was opened last from the path, on this device only. It is kept in the
/// app's settings, never in the path's file, so two devices can be at different stops without a sync conflict. The
/// settings value is JSON, {"here":[{"path","note"}]}, newest first; the oldest of more than [KEEP] paths is dropped.
public enum PathHere {
    public static let PREFS = "styli.paths"
    public static let KEY = "here"
    private static let KEEP = 50

    private static func read(_ json: String?) -> [(String, String)] {
        guard let json, let o = try? MiniJson.parse(json) else { return [] }
        return ((o["here"] as? [Any?]) ?? []).compactMap { e in
            guard let m = e as? JsonMap, let p = m["path"] as? String, let n = m["note"] as? String else { return nil }
            return (p, n)
        }
    }

    /// The note ID of the stop this device is at on path [pathId], or "".
    public static func at(_ json: String?, _ pathId: String) -> String { read(json).first { $0.0 == pathId }?.1 ?? "" }

    /// [json] with this device at stop [noteId] of path [pathId].
    public static func set(_ json: String?, _ pathId: String, _ noteId: String) -> String {
        let list = ([(pathId, noteId)] + read(json).filter { $0.0 != pathId }).prefix(KEEP)
        return MiniJson.write(["here": list.map { (["path": $0.0, "note": $0.1] as JsonMap) as Any? } as [Any?]])
    }
}
