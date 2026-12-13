import Foundation

/// One Markdown file open in the editor. The file is plain text and stays exactly what the person typed. This class only
/// moves text between the editor and the file, and keeps one promise: it never overwrites text it has not seen. It
/// remembers what the file said when it last read or wrote it; if the file says something else at the next save (another
/// app, a computer, or a sync changed it), [save] refuses until the editor says to go ahead, and then it first keeps
/// the other version beside the file, so neither version is lost. No Android in here, so it is tested on the JVM.
///
/// A note's sticky notes and to-dos live in a block at its end (NoteCards.split). The editor never shows that block: it
/// gets the note's own text, and each save puts the block back as the file has it then. A change elsewhere to the block
/// alone (a to-do ticked in the Nexus or on another device) is taken in quietly, since the editor's text did not change.
public final class MarkdownDoc {
    public let file: URL
    private var seen: String? = nil // what the file said when we last read or wrote it, cards block and all

    public init(_ file: URL) { self.file = file }

    /// The note's own text, for the editor to show. Throws, in plain words, if the file is too big or is not text.
    public func load() throws -> String {
        let t = try MarkdownDoc.read(file)
        seen = t
        return NoteCards.split(t).0
    }

    private func onDisk() throws -> String? { MarkdownDoc.isFile(file) ? try MarkdownDoc.read(file) : nil }

    /// The note's own text as it is on disk now (null if it is gone), for showing "their version" next to the editor's.
    public func theirs() throws -> String? { try onDisk().map { NoteCards.split($0).0 } }

    /// Takes what is on disk now as the text the editor has shown, so the next save goes through. Returns its own text.
    @discardableResult
    public func useTheirs() throws -> String? {
        let t = try onDisk()
        seen = t
        return t.map { NoteCards.split($0).0 }
    }

    /// Writes [text], the note's own text, with the file's cards block after it. Returns [OK], or [CHANGED] if the file's own
    /// text is not what this last saw (changed or gone) and [force] is not set. With [force], the version on disk is kept first
    /// as "<name> (other version).md" beside it. Throws if it cannot write.
    @discardableResult
    public func save(_ text: String, force: Bool = false) throws -> String {
        let now = try onDisk()
        // Only the cards block moved since: take it in, and save on top of it.
        if let now, let last = seen, now != last, NoteCards.trimEnd(NoteCards.split(now).0) == NoteCards.trimEnd(NoteCards.split(last).0) { seen = now }
        if now != seen && !force { return MarkdownDoc.CHANGED }
        let full = NoteCards.join(text, NoteCards.split(now ?? "").1)
        if now == full { seen = full; return MarkdownDoc.OK } // already says this
        if let now, now != seen { try keepBeside(now) } // a forced save over someone else's change: that change is kept
        let parent = file.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: parent, withIntermediateDirectories: true)
        let tmp = parent.appendingPathComponent(".\(file.lastPathComponent).tmp")
        do {
            guard FileManager.default.createFile(atPath: tmp.path, contents: nil) else { throw IOException("could not write \(file.lastPathComponent)") }
            let h = try FileHandle(forWritingTo: tmp)
            do {
                try h.write(contentsOf: Data(full.utf8))
                try h.synchronize()
                try h.close()
            } catch { try? h.close(); throw error }
            if rename(tmp.path, file.path) != 0 { throw IOException("could not replace \(file.lastPathComponent)") }
        } catch { try? FileManager.default.removeItem(at: tmp); throw error }
        seen = full
        return MarkdownDoc.OK
    }

    private func keepBeside(_ text: String) throws {
        var base = file.lastPathComponent
        if base.hasSuffix(".md") { base.removeLast(3) }
        if base.hasSuffix(".MD") { base.removeLast(3) }
        let parent = file.deletingLastPathComponent()
        var n = 1
        var copy: URL
        repeat {
            copy = parent.appendingPathComponent("\(base) (other version\(n > 1 ? " \(n)" : "")).md"); n += 1
        } while FileManager.default.fileExists(atPath: copy.path)
        try text.write(to: copy, atomically: false, encoding: .utf8)
    }

    public static let OK = "ok"
    public static let CHANGED = "changed"
    /// Past this the editor would be too slow to be worth opening (the desktop app's limit too).
    public static let MAX_BYTES = 64 * 1024 * 1024

    /// Kotlin's File.isFile: there, and not a folder.
    static func isFile(_ f: URL) -> Bool {
        var dir: ObjCBool = false
        return FileManager.default.fileExists(atPath: f.path, isDirectory: &dir) && !dir.boolValue
    }

    /// Kotlin's File.length: the size in bytes, 0 when it is not there.
    static func length(_ f: URL) -> Int {
        ((try? FileManager.default.attributesOfItem(atPath: f.path))?[.size] as? NSNumber)?.intValue ?? 0
    }

    /// Reads [f] as UTF-8; a file that is not valid text is refused rather than opened, because saving it would damage it.
    public static func read(_ f: URL) throws -> String {
        if length(f) > MAX_BYTES { throw IOException("This file is too big to open here (over 64 MB).") }
        return try decode(try Data(contentsOf: f))
    }

    /// Reads at most the size limit plus one byte from [ins], so a huge file is refused by [decode] without being held in memory.
    public static func readLimited(_ ins: InputStream) throws -> Data {
        var out = Data()
        var buf = [UInt8](repeating: 0, count: 64 * 1024)
        if ins.streamStatus == .notOpen { ins.open() }
        while out.count <= MAX_BYTES {
            let n = ins.read(&buf, maxLength: buf.count)
            if n < 0 { throw ins.streamError ?? IOException("could not read") }
            if n == 0 { break }
            out.append(buf, count: n)
        }
        return out
    }

    public static func decode(_ bytes: Data) throws -> String {
        if bytes.count > MAX_BYTES { throw IOException("This file is too big to open here (over 64 MB).") }
        let s = String(decoding: bytes, as: UTF8.self)
        // Valid UTF-8 comes back byte for byte; anything malformed was replaced, which a strict decoder refuses.
        if !s.utf8.elementsEqual(bytes) { throw IOException("This file is not plain text, so it is not opened here.") }
        return s.unicodeScalars.first == "\u{FEFF}" ? String(s.unicodeScalars.dropFirst()) : s
    }
}
