import Foundation

// ---- Itineraria on the tablet: links between a path file and the notes it names (see itinerarium.go). Pure: no Android. ----
// From ItinPath.kt: only the rules. ItinPathView, ItinRow, ItinMessage and ItinAddDialog are screens and stay with the app.

private func itinFolder(_ pathFile: String) -> [String] {
    Array(pathFile.split(separator: "/", omittingEmptySubsequences: false).dropLast().map(String.init).filter { !$0.isEmpty })
}

private func itinSegments(_ path: String) -> [String] {
    path.split(separator: "/", omittingEmptySubsequences: false).map(String.init).filter { !$0.isEmpty && $0 != "." }
}

/// The note [link], written in [pathFile], points at: a path from the notes folder. Null if it climbs above it.
public func itinTarget(_ pathFile: String, _ link: String) -> String? {
    var out = itinFolder(pathFile)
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
public func itinLink(_ pathFile: String, _ target: String) -> String {
    let from = itinFolder(pathFile)
    let to = itinSegments(target)
    var same = 0
    while same < from.count && same < to.count && from[same] == to[same] { same += 1 }
    let link = Array(repeating: "..", count: from.count - same) + to.dropFirst(same)
    return link.isEmpty ? "." : link.joined(separator: "/")
}

/// Where the step at [from] lands after being dragged by [offset] pixels, with rows [rowHeight] tall among [size] steps:
/// rounded to the nearest row and kept within the list. Without a known height the step stays where it was.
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

/// What can be added to the path whose own file is [pathFile], for the query [q]: first the notes on this tablet whose name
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
    for e in found { out.append(SyncCore.PathEntry(title: e.value, path: itinLink(pathFile, e.key), id: "", comment: "")) }
    for hit in atrium ?? [] {
        if out.count >= 30 { break }
        if hit.path == pathFile || local[hit.path] != nil { continue }
        out.append(SyncCore.PathEntry(title: hit.title, path: itinLink(pathFile, hit.path), id: hit.id, comment: ""))
    }
    return out
}
