import Foundation

// From LibraryScreen.kt: only its rules, not the screen. Cover and the rest that draw stay with the app.

/// "Edited just now", "Edited 5 min ago", "Edited 3 h ago", "Edited 2 days ago".
public func agoText(_ now: Int, _ then: Int) -> String {
    let min = max(now - then, 0) / 60_000
    let when: String
    if min < 1 { when = "just now" } else if min < 60 { when = "\(min) min ago" } else if min < 24 * 60 { when = "\(min / 60) h ago" } else { when = "\(min / (24 * 60)) days ago" }
    return "Edited " + when
}

public func kindLabel(_ k: FileKind) -> String { switch k { case .ink: return "Ink"; case .markdown: return "Markdown"; case .pdf: return "PDF" } }

/// Every folder of the library as a choice, indented by depth, leaving out [exclude] and what is inside it.
public func folderChoices(_ lib: Library, _ exclude: Folder? = nil) -> [(Folder, String)] {
    let skip = exclude?.allFolders() ?? []
    func walk(_ f: Folder, _ depth: Int) -> [(Folder, String)] {
        if skip.contains(where: { $0 === f }) { return [] }
        return [(f, String(repeating: "    ", count: depth) + (f === lib.root ? "Tabularium (top level)" : f.name))] + f.folders.flatMap { walk($0, depth + 1) }
    }
    return walk(lib.root, 0)
}

/// The first lines of [file] for its cover (marks like # and ** left in, as the desktop's covers have them). Empty if it cannot be read.
public func markdownCoverText(_ file: NoteFile) -> String {
    guard let d = file.disk else { return "" }
    guard let f = d.isDir ? d.listFiles()?.first(where: Vault.isMd) : d else { return "" }
    return markdownCoverText(at: f)
}

/// The first lines of the Markdown at [url], for its cover: the same words the shelf shows, for anything holding the
/// note's file rather than the note itself (the Messages picker reads the copy in the app group).
public func markdownCoverText(at url: URL) -> String {
    guard url.isFileOnDisk, let h = FileHandle(forReadingAtPath: url.path) else { return "" }
    defer { try? h.close() }
    guard let b = try? h.read(upToCount: 2048) else { return "" } // one read, as Kotlin's InputStream.read(b)
    var text = String(decoding: b, as: UTF8.self)
    text = NoteCards.split(text).0 // the note's sticky notes and to-dos are not part of its cover
    while let s = text.range(of: "<!--"), let e = text.range(of: "-->", range: s.upperBound..<text.endIndex) { text.removeSubrange(s.lowerBound..<e.upperBound) }
    var out: [String] = []
    for l in text.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n").split(separator: "\n", omittingEmptySubsequences: false).map(String.init) {
        var t = l; while let c = t.last, c.isWhitespace { t.removeLast() }
        if !t.isEmpty || (!out.isEmpty && !out.last!.isEmpty) { out.append(t) }
    }
    return out.prefix(14).joined(separator: "\n")
}

/// The look a new note starts with: the paper, template and colour chosen last in the new note dialog.
public func defaultLook(_ settings: AppSettings) -> NewFileLook {
    NewFileLook(paper: PageSizes.Paper.allCases[settings.newPaper], landscape: settings.newLandscape, infinite: false,
                template: Template.allCases.first { $0.rawValue == settings.newTemplate } ?? Paper.NEW_NOTE, // Template.forNumber: null for an unknown number
                color: UInt32(truncatingIfNeeded: settings.newColor))
}
