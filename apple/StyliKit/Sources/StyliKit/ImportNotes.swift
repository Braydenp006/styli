import Foundation

// From ImportNotes.kt. NoteImport is ported as it is. importNotes is ported as [NoteImport.bringIn] without its Android
// parts: the app picks the files (and holds their security scope), shows the messages, and after it has the core and the
// library look at the disk (SyncCore.rescan, then Vault.rescan every 2.5 seconds while files are settling). The core's
// Mobile.importNotes is a gomobile function, not a Core method (it needs no Core), so it is passed in as [core].

/// "Import notes": files from another note app (a Notability .note, a Samsung Notes .sdocx, or a .zip of them) become
/// handwritten notebooks in the Imported folder. The Go core does the reading and writing (see core/internal/importer);
/// this side copies each picked file to the cache, hands it over off the UI thread, then has the library look at the disk.
public enum NoteImport {
    /// The folder in the notes folder that imported notes go to (the core's ImportFolder).
    public static let FOLDER = "Imported"

    /// The largest file brought in, as the core checks too. Copying stops a little past it, so a huge file is not copied whole.
    public static let MAX_BYTES = 256 << 20

    /// What the person reads when [name] could not be brought in; [message] is the core's error text.
    public static func errorText(_ name: String, _ message: String?) -> String {
        let m = message ?? ""
        for code in ["goodnotes: ", "not_recognised: ", "too_large: "] {
            if m.hasPrefix(code) { return "\(name): \(m.dropFirst(code.count))" }
        }
        return m.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? "\(name) could not be read." : "\(name) could not be read: \(m)"
    }

    /// One short message for a finished import: how many notes came in, what was left out, and what failed.
    public static func summary(_ titles: [String], _ skipped: [String], _ failed: [String], where place: String = FOLDER) -> String {
        var s = ""
        switch titles.count {
        case 0: break
        case 1: s += "Brought in \"\(titles[0])\" to \(place)."
        default: s += "Brought in \(titles.count) notes to \(place)."
        }
        if !skipped.isEmpty {
            if !s.isEmpty { s += " " }
            s += "Left out: " + skipped.joined(separator: ", ") + "."
        }
        for f in failed { if !s.isEmpty { s += " " }; s += f }
        if s.isEmpty { s += "No notes were brought in." }
        return s
    }

    /// Adds up the "2 audio recordings" lines from several files, so the same kind is counted once.
    public static func mergeSkipped(_ lines: [String]) -> [String] {
        var keys: [String] = [], counts: [String: Int] = [:] // a LinkedHashMap in Kotlin: the order shows
        var plain: [String] = []
        for l in lines {
            let n = Int(before(l, " "))
            guard let n, n >= 1 else { if !plain.contains(l) { plain.append(l) }; continue }
            let rest = l.firstIndex(of: " ").map { String(l[l.index(after: $0)...]) } ?? l
            let one = n == 1 ? rest : singularOf(rest)
            if counts[one] == nil { keys.append(one) }
            counts[one, default: 0] += n
        }
        return keys.map { k in let n = counts[k]!; return n == 1 ? "1 \(k)" : "\(n) \(plural(k))" } + plain
    }

    /// The plural the core uses (see importer.SkippedLines): "es" after x, "s" otherwise, with a " that…" tail kept at the end.
    private static func plural(_ one: String) -> String {
        let head = before(one, " that "), tail = String(one.dropFirst(head.count))
        return head + (head.hasSuffix("x") ? "es" : "s") + tail
    }

    private static func singularOf(_ many: String) -> String {
        let head = before(many, " that "), tail = String(many.dropFirst(head.count))
        let one = head.hasSuffix("xes") ? String(head.dropLast(2)) : head.hasSuffix("s") ? String(head.dropLast(1)) : head
        return one + tail
    }

    /// Kotlin's substringBefore: all of [s] when [d] is not in it.
    private static func before(_ s: String, _ d: String) -> String { s.range(of: d).map { String(s[..<$0.lowerBound]) } ?? s }

    /// What came of bringing in some files: the titles of the new notes, the core's "left out" lines, and a sentence per failure.
    public struct Imported: Equatable {
        public var titles: [String] = [], skipped: [String] = [], failed: [String] = []
        /// The folder the notes went to, as the person reads it.
        public var into = NoteImport.FOLDER
        public init(titles: [String] = [], skipped: [String] = [], failed: [String] = []) { self.titles = titles; self.skipped = skipped; self.failed = failed }
        /// What the person reads at the end ([summary], with the left-out lines merged).
        public var summary: String { NoteImport.summary(titles, mergeSkipped(skipped), failed, where: into) }
    }

    /// importNotes without its Android parts: brings in [files] (each picked file and the name it shows), one at a time.
    /// Blocks: call it off the main thread. [core] is the core's Mobile.importNotes(path, name, notesDir), which answers
    /// JSON or throws the sentence to show. Afterwards, if any titles came in, the app has the core and the library look at
    /// the disk; [Vault.mark] is done here first, so that rescan takes only the imported notes as new and leaves the rest alone.
    public static func bringIn(_ files: [(url: URL, name: String)], vault: Vault, ui: LibUi, cacheDir: URL, core: (String, String, String) throws -> String) -> Imported {
        ui.disk.lock(); vault.mark(); ui.disk.unlock()
        var out = Imported()
        for (url, shown) in files {
            let trimmed = shown.trimmingCharacters(in: .whitespacesAndNewlines)
            let name = trimmed.isEmpty ? "The file" : trimmed
            let answer = Result<String, Error> {
                let tmp = URL(fileURLWithPath: cacheDir.path, isDirectory: false).appendingPathComponent("import\(UInt64.random(in: 0...UInt64.max)).tmp")
                guard FileManager.default.createFile(atPath: tmp.path, contents: nil) else { throw IOException("it could not be copied") }
                defer { try? FileManager.default.removeItem(at: tmp) }
                guard let input = try? FileHandle(forReadingFrom: url) else { throw IOException("it could not be opened") }
                defer { try? input.close() }
                let output = try FileHandle(forWritingTo: tmp)
                do {
                    defer { try? output.close() }
                    var total = 0
                    while let chunk = try input.read(upToCount: 1 << 16), !chunk.isEmpty {
                        try output.write(contentsOf: chunk); total += chunk.count
                        if total > MAX_BYTES { break } // the core refuses it as too large
                    }
                }
                ui.disk.lock(); defer { ui.disk.unlock() }
                return try core(tmp.path, name, vault.root.path)
            }
            switch answer {
            case .success(let json):
                // A reply that is not the JSON expected brings in nothing to list, as runCatching does in Kotlin.
                if let o = try? CoreJson.object(json) {
                    for n in CoreJson.array(o["notes"]) ?? [] { out.titles.append(CoreJson.string((n as? [String: Any])?["title"])) }
                    if let s = try? CoreJson.strings(o["skipped"]) { out.skipped += s }
                }
            case .failure(let e): out.failed.append(errorText(name, IOException.messageOf(e)))
            }
        }
        return out
    }
}
