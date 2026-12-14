// Untested: written on Linux from NoteCards.kt (FolderCards); not compiled until it is built on a Mac.
import Foundation
import Stylicore
import StyliKit

/// The open notebook's sticky notes and to-dos, in a file in its own folder (NoteCards.kt's FolderCards): the core leaves a
/// notebook that is open here alone, so the note sheet writes the file itself, with the core's own rules for its text.
/// Runs off the main thread (NoteCardsSection calls it there); `written` tells the core to look at the folder again.
final class FolderCards: CardStore {
    private let folder: () -> URL?
    private let written: () -> Void

    /// `folder` is asked each time, never kept: the core may have renamed or moved the note.
    init(folder: @escaping () -> URL?, written: @escaping () -> Void) { self.folder = folder; self.written = written }

    private func file() throws -> URL {
        var dir: ObjCBool = false
        guard let d = folder(), FileManager.default.fileExists(atPath: d.path, isDirectory: &dir), dir.boolValue else {
            throw IOException("this notebook could not be found")
        }
        return d.appendingPathComponent(MobileCardsFileName())
    }

    private func text(_ f: URL) -> String { (try? String(contentsOf: f, encoding: .utf8)) ?? "" }

    private func read(_ text: String) throws -> NoteCardsLoaded {
        var err: NSError?
        let json = MobileCardsTextJSON(text, &err)
        if let err { throw IOException(err.localizedDescription) }
        return try NoteCards.parse(json)
    }

    /// Writes the whole file at once (an empty text removes it), so a crash leaves the old file or the new one, never half.
    private func write(_ f: URL, _ text: String) throws -> NoteCardsLoaded {
        if text.isEmpty {
            if FileManager.default.fileExists(atPath: f.path) { try FileManager.default.removeItem(at: f) }
        } else {
            try Data(text.utf8).write(to: f, options: .atomic)
        }
        written()
        return try read(text)
    }

    private func edit(_ text: String, _ card: String, _ at: Int, _ remove: String) throws -> String {
        var err: NSError?
        let out = MobileEditCardsText(text, card, at, remove, &err)
        if let err { throw IOException(err.localizedDescription) }
        return out
    }

    func load() throws -> NoteCardsLoaded { try read(text(try file())) }

    func put(_ card: NoteCard, at: Int) throws -> NoteCardsLoaded {
        let f = try file()
        return try write(f, try edit(text(f), NoteCards.toJson(card), at, ""))
    }

    func remove(_ id: String) throws -> NoteCardsLoaded {
        let f = try file()
        return try write(f, try edit(text(f), "", -1, id))
    }
}
