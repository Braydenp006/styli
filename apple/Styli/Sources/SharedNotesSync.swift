// Untested: written on Linux, not compiled until it is built on a Mac.
import Foundation
import PDFKit
import StyliKit
import UIKit

/// Mirrors the library into the app group, where Messages can read it: a copy of each note in `shared-files`, an index of
/// them in `shared-notes.json`, a PDF of a handwritten note in `shared-pdfs`, and a cover preview of each PDF and
/// handwritten note in `shared-thumbs`. The copy goes one way, library to app group: nothing here writes into the vault,
/// and a note that cannot be copied is still listed.
enum SharedNotesSync {
    /// The largest note worth copying: an app group is meant for small files, and a big PDF stays in the library only.
    private static let maxMirrorBytes: Int64 = 25 * 1024 * 1024
    /// How many notes the index keeps, newest first: enough for the Messages list, small enough to write often.
    private static let maxNotes = 100
    /// The size a cover is drawn at: 3:4, the shape the extension shows a note in.
    private static let coverSize = CGSize(width: 240, height: 320)

    /// Copies the newest notes under `root` into the app group and writes the index the extension reads. Runs off the
    /// main thread, so a library of many notes does not hold up the screen; nothing happens without a library or a group.
    /// iOS is asked to keep the app awake until it is done, as leaving the app for Messages is one of the times it runs.
    @MainActor
    static func refresh(root: URL?, lib: Library?) {
        // CI's iMessage pictures keep the sample shelf writeSample() put there, rather than the empty test library.
        guard !UserDefaults.standard.bool(forKey: "styliMessagesSample") else { return }
        guard let root, let group = AppGroup.containerURL else { return }
        let shelved = lib.map { folders(of: $0) } ?? []
        var task = UIBackgroundTaskIdentifier.invalid
        task = UIApplication.shared.beginBackgroundTask { UIApplication.shared.endBackgroundTask(task) }
        let id = task
        Task.detached(priority: .utility) {
            let notes = notes(under: root)
            mirror(notes, from: root, into: group)
            mirrorThumbs(notes, from: root, into: group)
            prune(notes, in: group)
            let index = SharedNotesIndex(updatedAt: Date(), notes: notes, folders: shelved)
            try? AppGroupStore.save(index, filename: AppGroupStore.notesIndexFile, in: group)
            await MainActor.run { UIApplication.shared.endBackgroundTask(id) }
        }
    }

    /// A made-up shelf for CI's iMessage pictures: three folders and a few Markdown notes, written into the app group as
    /// the real mirror writes them. Never called outside the -styliMessagesSample launch.
    static func writeSample() {
        guard let group = AppGroup.containerURL else { return }
        let files = group.appendingPathComponent("shared-files", isDirectory: true)
        let now = Int64(Date().timeIntervalSince1970 * 1000)
        let samples: [(String, String, String)] = [
            ("Shopping list", "", "- Bread\n- Olive oil\n- Lemons\n- Coffee beans"),
            ("Trip to Lisbon", "", "Day one: Alfama at sunrise, tram 28, pastel de nata at Manteigaria."),
            ("Book club notes", "Reading", "The Name of the Rose: Adso as an unreliable narrator, the library as a maze."),
            ("Weekly plan", "Work", "Monday: draft the proposal. Wednesday: review with the team. Friday: send it."),
            ("Garden ideas", "Ideas", "Tomatoes along the south fence, basil between them, a bench by the fig tree."),
            ("Recipe: focaccia", "Ideas", "500 g flour, 400 g water, 10 g salt, 4 g yeast. Fold every 30 minutes."),
        ]
        var notes: [SharedNoteEntry] = []
        for (i, (title, folder, body)) in samples.enumerated() {
            let rel = folder.isEmpty ? "\(title).md" : "\(folder)/\(title).md"
            let url = place(rel, under: files)
            try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try? "# \(title)\n\n\(body)\n".write(to: url, atomically: true, encoding: .utf8)
            notes.append(SharedNoteEntry(id: rel, title: title, folder: folder, relPath: rel, kind: "markdown", snippet: body,
                                         updatedMs: now - Int64(i) * 3_600_000))
        }
        let folders = [("Ideas", 0xFF8A9A5B as UInt32), ("Reading", 0xFFB5651D), ("Work", 0xFF4A6FA5)].map { name, color in
            SharedFolderEntry(id: name, name: name, color: color, count: notes.filter { $0.folder == name }.count, pinned: false)
        }
        try? AppGroupStore.save(SharedNotesIndex(updatedAt: Date(), notes: notes, folders: folders),
                                filename: AppGroupStore.notesIndexFile, in: group)
    }

    /// The library's folders as the picker shelves them: each one's path from the root, its own colour, and every note it
    /// holds under it, counted the way its tile counts them.
    private static func folders(of lib: Library) -> [SharedFolderEntry] {
        lib.root.allFolders().compactMap { folder in
            guard folder !== lib.root else { return nil }
            let path = lib.path(folder).joined(separator: "/")
            guard !path.isEmpty else { return nil }
            return SharedFolderEntry(id: path, name: folder.name, color: folder.color,
                                     count: folder.allFiles().count, pinned: folder.pinned)
        }
    }

    /// Writes the note at `relPath` (its path from the library root) as one PDF in `shared-pdfs`, so Messages attaches a
    /// file it can show instead of the ink it cannot. An older PDF of the same note is replaced; the note is only read.
    @MainActor
    static func exportInkToSharedPdf(relPath: String, model: LibraryModel) {
        guard let file = note(at: relPath, in: model) else {
            model.notice = "There is no note at \(relPath) any more"
            return
        }
        guard let group = AppGroup.containerURL else {
            model.notice = "The shared folder is not available"
            return
        }
        let target = place(relPath, under: group.appendingPathComponent("shared-pdfs", isDirectory: true))
            .appendingPathExtension("pdf")
        do {
            let made = try PdfOut.write(file)
            let fm = FileManager.default
            try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
            if fm.fileExists(atPath: target.path) { try fm.removeItem(at: target) }
            try fm.copyItem(at: made, to: target)
            try? fm.removeItem(at: made)
            model.notice = "Exported PDF for Messages"
        } catch {
            model.notice = "Could not export the PDF: \(error.localizedDescription)"
        }
    }

    /// The note on disk at `relPath`, found by walking the library's folders: each file is compared by its path from
    /// `model.root`, which is what the index holds.
    @MainActor
    private static func note(at relPath: String, in model: LibraryModel) -> NoteFile? {
        guard let root = model.root, let lib = model.lib else { return nil }
        for (_, file) in lib.root.allFiles() {
            guard let disk = file.diskURL else { continue }
            if relative(disk, from: root) == relPath { return file }
        }
        return nil
    }

    /// Every note under `root`, newest first, at most `maxNotes`: Markdown files, ink notes (a file or a folder, whose
    /// pages are its own), and PDFs. Hidden files and folders are skipped, and so is the top-level Trash: deletes are not
    /// shared.
    private static func notes(under root: URL) -> [SharedNoteEntry] {
        let fm = FileManager.default
        let keys: [URLResourceKey] = [.isDirectoryKey, .contentModificationDateKey]
        guard let walk = fm.enumerator(at: root, includingPropertiesForKeys: keys,
                                      options: [.skipsHiddenFiles, .skipsPackageDescendants])
        else { return [] }

        var found: [(rel: String, kind: String, url: URL, mod: Date)] = []
        for case let url as URL in walk {
            let rel = relative(url, from: root)
            if rel.isEmpty { continue }
            if rel == "Trash" {
                walk.skipDescendants() // deleted notes stay in the library alone
                continue
            }
            let isDir = (try? url.resourceValues(forKeys: [.isDirectoryKey]))?.isDirectory ?? false
            let ext = url.pathExtension.lowercased()
            let kind: String
            if isDir {
                guard ext == "ink" else { continue } // only an ink note is a folder; its pages are inside it
                kind = "ink"
                walk.skipDescendants()
            } else if ext == "md" {
                kind = "markdown"
            } else if ext == "ink" {
                kind = "ink"
            } else if ext == "pdf" {
                kind = "pdf"
            } else {
                continue
            }
            let mod = (try? url.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate ?? Date(timeIntervalSince1970: 0)
            found.append((rel, kind, url, mod))
        }
        return found.sorted { $0.mod > $1.mod }.prefix(maxNotes).map { n in // only the ones kept are opened for their first words
            SharedNoteEntry(
                id: n.rel,
                title: n.url.deletingPathExtension().lastPathComponent,
                folder: n.rel.split(separator: "/").dropLast().joined(separator: "/"),
                relPath: n.rel,
                kind: n.kind,
                snippet: snippet(kind: n.kind, url: n.url),
                updatedMs: Int64(n.mod.timeIntervalSince1970 * 1000))
        }
    }

    /// What the Messages list shows under a note's title: its first words of prose for Markdown, and a word for what the
    /// extension cannot read.
    private static func snippet(kind: String, url: URL) -> String {
        switch kind {
        case "ink": return "Handwritten note"
        case "pdf": return "PDF document"
        default:
            guard let text = try? String(contentsOf: url, encoding: .utf8) else { return "" }
            for raw in text.split(separator: "\n", omittingEmptySubsequences: false) {
                var line = raw.trimmingCharacters(in: .whitespaces)
                if line.isEmpty { continue }
                if line.hasPrefix("//") || line.hasPrefix("<!--") { continue } // a comment is not what the note says
                if line.hasPrefix("#") {
                    line = line.drop(while: { $0 == "#" }).trimmingCharacters(in: .whitespaces) // a heading reads as its text
                }
                if line.isEmpty { continue }
                return String(line.prefix(140))
            }
            return ""
        }
    }

    /// Copies each note into `shared-files`, keeping its place in the library, when the copy there is missing or older.
    /// A note larger than `maxMirrorBytes` is listed but not copied, and one that cannot be copied is only listed.
    private static func mirror(_ notes: [SharedNoteEntry], from root: URL, into group: URL) {
        let fm = FileManager.default
        let files = group.appendingPathComponent("shared-files", isDirectory: true)
        for note in notes {
            let source = place(note.relPath, under: root)
            let target = place(note.relPath, under: files)
            var isDir: ObjCBool = false
            guard fm.fileExists(atPath: source.path, isDirectory: &isDir) else { continue }
            if !isDir.boolValue {
                let size = Int64((try? source.resourceValues(forKeys: [.fileSizeKey]))?.fileSize ?? 0)
                if size > maxMirrorBytes { continue }
            }
            if fm.fileExists(atPath: target.path), newest(target) >= newest(source) { continue }
            do {
                try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
                if fm.fileExists(atPath: target.path) { try fm.removeItem(at: target) }
                try fm.copyItem(at: source, to: target)
            } catch {
                continue
            }
        }
    }

    /// Removes the copies, PDFs and covers of notes that are no longer in the index: a note deleted from the library, or
    /// moved, must not stay readable in the app group. Only the group's own copies are touched, never the library.
    private static func prune(_ notes: [SharedNoteEntry], in group: URL) {
        let fm = FileManager.default
        for (folder, suffix) in [("shared-files", ""), ("shared-pdfs", ".pdf"), ("shared-thumbs", ".png")] {
            let dir = group.appendingPathComponent(folder, isDirectory: true)
            let kept = Set(notes.map { $0.relPath + suffix })
            guard let walk = fm.enumerator(at: dir, includingPropertiesForKeys: nil) else { continue }
            for case let url as URL in walk {
                let rel = relative(url, from: dir)
                if rel.isEmpty { continue }
                if kept.contains(where: { $0.hasPrefix(rel + "/") }) { continue } // a folder on the way to a kept note
                if url.hasDirectoryPath { walk.skipDescendants() } // an ink note's folder is kept, or removed, whole
                if !kept.contains(rel) { try? fm.removeItem(at: url) }
            }
        }
    }

    /// Draws page 0 of each PDF and each handwritten note into `shared-thumbs` as a small PNG, so the extension can show
    /// the note itself instead of a blank card. A cover is drawn again only when the note is newer than the picture.
    private static func mirrorThumbs(_ notes: [SharedNoteEntry], from root: URL, into group: URL) {
        let fm = FileManager.default
        let thumbs = group.appendingPathComponent("shared-thumbs", isDirectory: true)
        for note in notes {
            let ext = (note.relPath as NSString).pathExtension.lowercased()
            guard ext == "pdf" || ext == "ink" || ext == "page" else { continue }
            let source = place(note.relPath, under: root)
            let target = place(note.relPath, under: thumbs).appendingPathExtension("png")
            guard fm.fileExists(atPath: source.path) else { continue }
            if fm.fileExists(atPath: target.path), newest(target) >= newest(source) { continue }
            guard let image = cover(of: note, ext: ext, at: source, in: group), let data = image.pngData() else { continue }
            do {
                try fm.createDirectory(at: target.deletingLastPathComponent(), withIntermediateDirectories: true)
                if fm.fileExists(atPath: target.path) { try fm.removeItem(at: target) }
                try data.write(to: target, options: .atomic)
            } catch {
                continue
            }
        }
    }

    /// Page 0 of the note at `source` as a picture: a PDF page as it is, or an already-exported shared PDF for a
    /// handwritten note (the Messages extension renders any uncached ink cover on demand with InkPdfRenderer).
    private static func cover(of note: SharedNoteEntry, ext: String, at source: URL, in group: URL) -> UIImage? {
        if ext == "pdf" {
            return PDFDocument(url: source)?.page(at: 0)?.thumbnail(of: coverSize, for: .mediaBox)
        }
        let pdf = place(note.relPath, under: group.appendingPathComponent("shared-pdfs", isDirectory: true))
            .appendingPathExtension("pdf")
        guard FileManager.default.fileExists(atPath: pdf.path) else { return nil }
        return PDFDocument(url: pdf)?.page(at: 0)?.thumbnail(of: coverSize, for: .mediaBox)
    }

    /// `rel` ("Courses/Biology/Today.md") appended to `dir` a part at a time, so a note keeps its folders in the group.
    private static func place(_ rel: String, under dir: URL) -> URL {
        rel.split(separator: "/").reduce(dir) { $0.appendingPathComponent(String($1)) }
    }

    /// `url`'s path from `root`, "Courses/Biology/Today.md"; empty when it is `root` itself or outside it.
    private static func relative(_ url: URL, from root: URL) -> String {
        let base = root.standardizedFileURL.pathComponents
        let parts = url.standardizedFileURL.pathComponents
        guard parts.starts(with: base) else { return "" }
        return parts.dropFirst(base.count).joined(separator: "/")
    }

    /// The newest change at `url`, or under it when it is a folder: writing a page dates the page and not always the
    /// folder, so a folder is dated by what it holds.
    private static func newest(_ url: URL) -> Date {
        guard let values = try? url.resourceValues(forKeys: [.contentModificationDateKey, .isDirectoryKey]) else { return .distantPast }
        var newest = values.contentModificationDate ?? .distantPast
        guard values.isDirectory == true,
              let walk = FileManager.default.enumerator(at: url, includingPropertiesForKeys: [.contentModificationDateKey])
        else { return newest }
        for case let child as URL in walk {
            if let d = try? child.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate, d > newest {
                newest = d
            }
        }
        return newest
    }
}
