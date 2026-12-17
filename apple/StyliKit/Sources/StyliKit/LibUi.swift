import Foundation

// From LibUi.kt: what is not drawing. Left out: attempt (shows a Toast), DragState and the dropTarget and dragSource
// modifiers (screen geometry and gestures), and Dragged's preview (a composable).

public enum Size3: CaseIterable {
    case small, medium, large
    public var label: String { switch self { case .small: return "Small"; case .medium: return "Medium"; case .large: return "Large" } }
}

/// What the Tabularium screens share: view options, the kind filter, the folder being looked at, and a change counter.
public final class LibUi {
    public var noteSize = Size3.small // small by default (2026-12-13): more notes in view, closer together
    public var folderSize = Size3.small
    public var sort = Sort.edited
    public var filter: FileKind? = nil // null shows every kind
    public var openFolder: Folder? = nil // null is the top level
    public var expanded: [ObjectIdentifier: Bool] = [:] // folders unfolded in the folder panel
    public var panelOpen = false // is the folder panel on the left showing?
    public var pinnedOpen = true // the Pinned and Recent sections fold up like an accordion
    public var recentOpen = true
    public var selecting = false // select mode: taps pick notes and folders instead of opening them
    public var selected: [Any] = [] // NoteFile or Folder
    private var tick = 0

    public init() {}

    public func startSelect(_ first: Any? = nil) { selecting = true; selected.removeAll(); if let f = first { selected.append(f) } }
    public func toggle(_ x: Any) {
        if let i = selected.firstIndex(where: { ($0 as AnyObject) === (x as AnyObject) }) { selected.remove(at: i) } else { selected.append(x) }
    }
    public func stopSelect() { selecting = false; selected.removeAll() }

    /// Held while the disk and the library are being brought in line (a rescan, a delete), so two never interleave. (A coroutine Mutex in Kotlin.)
    public let disk = NSLock()
    /// A delete or restore is going on: the screen waits behind a box, so nothing else changes the same files.
    public var working = false
    /// Files being deleted in the background: held from view at once (the page believes the delete; the work catches up),
    /// until the library itself has them in the trash. A rescan cannot land mid-way: the delete holds the disk lock.
    public var hidden: [NoteFile] = []

    /// Call after changing the library, so lists redraw. Read [version] to depend on it.
    public func changed() { tick += 1 }
    public var version: Int { tick }
}

/// What is being dragged: a folder, or a file with the folder it is in.
public final class Dragged {
    public let folder: Folder?
    public let file: NoteFile?
    public let from: Folder?
    public let label: String
    public init(_ folder: Folder?, _ file: NoteFile?, _ from: Folder?, _ label: String) { self.folder = folder; self.file = file; self.from = from; self.label = label }
}

/// Moves what was dragged into [to]. False if that is not allowed (a folder into itself or below itself).
public func drop(_ lib: Library, _ d: Dragged, _ to: Folder) throws -> Bool {
    if let file = d.file { try lib.moveFile(d.from!, file, to); return true }
    if let folder = d.folder { return try lib.moveFolder(folder, to) }
    return false
}
