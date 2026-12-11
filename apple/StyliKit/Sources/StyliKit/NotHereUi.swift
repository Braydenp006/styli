import Foundation

// From NotHereUi.kt: only the rules. NotHereCard is a screen, and fileAtPath reads the Library (another port), so both stay
// with the app.
// Notes on the atrium that are not on this tablet (see "Storage states in phase 5" in DESIGN.md). They are not in the
// Library: nothing of theirs is on the disk, so nothing here can ever write them. They are shown as rows, from the
// core's list, until they are downloaded and the library finds their files.

/// The folder names of a note's [path] (slashes), such as ["Maths"] for "Maths/Algebra.ink"; empty at the top.
func notHereFolder(_ path: String) -> [String] { path.split(separator: "/", omittingEmptySubsequences: false).dropLast().map(String.init) }

/// The name a note at [path] shows as: its last part without .ink, .md or .pdf.
func notHereName(_ path: String) -> String {
    let last = path.lastIndex(of: "/").map { String(path[path.index(after: $0)...]) } ?? path
    for ext in [".ink", ".md", ".pdf"] where last.lowercased().hasSuffix(ext) { return String(last.dropLast(ext.count)) }
    return last
}

/// The entries of [list] that are directly in the folder [folder] (names from the top down, as [Library.path]).
func notHereIn(_ list: [SyncCore.NotHere], _ folder: [String]) -> [SyncCore.NotHere] { list.filter { notHereFolder($0.path) == folder } }
