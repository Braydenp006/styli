// Untested: written on Linux from MainActivity.kt (the library's loading, page reading, autosave and rescans) and LibUi.kt
// (attempt) and ImportNotes.kt (importNotes); not compiled until it is built on a Mac.
import Foundation
import StyliKit
import SwiftUI

/// The Tabularium's state for the whole app: StyliKit's Vault and Library on the notes folder NotesFolder chose, the shared
/// LibUi, the settings, the note that is open, and the one-second autosave. All on the main thread, as on Android; only
/// reading pages and looking at the folder run elsewhere.
@MainActor
final class LibraryModel: ObservableObject {
    /// LibUi's change counter, published so the screens draw again after a change (LibUi itself is a plain class).
    @Published private(set) var version = 0
    /// A short message for the person (Android's Toast), shown by the screen and cleared after a while.
    @Published var notice: String?
    /// The ink note that is open (its pages may still be on their way: then "Opening…" shows).
    @Published var open: NoteFile?
    /// The Markdown file that is open in the editor.
    @Published var markdown: NoteFile?
    /// The note whose conflicts are being settled.
    @Published var settling: NoteFile?
    /// True while the document picker for "Import notes" is up (the shell shows it; Settings and the first-start offer ask for it).
    @Published var pickingNotes = false
    /// The folder panel is up across the screen (the arrow in the bottom left corner, in the Tabularium or in a note).
    @Published var panelShown = false
    /// A dialog the folder panel asks the Tabularium for (the Tabularium holds the dialogs).
    @Published var request: LibAction?

    private(set) var vault: Vault?
    private(set) var lib: Library?
    private(set) var root: URL?
    let ui = LibUi()
    let settings = AppSettings()

    private var wanted: NoteFile? // read this note's pages before the others
    private var reading = false
    private var timer: Timer?
    private var told: [String] = []
    private var lastSettings = ""
    private var stopped = false
    var onWritten: () -> Void = {} // something was written: have the core look at the folder

    // MARK: Opening the folder

    /// Opens the library at `root` (nil closes it). The folders and info files are read now, each note's pages in the background.
    func use(_ root: URL?) {
        if root == self.root { return }
        close()
        guard let root else { return }
        self.root = root
        let v = Vault(root)
        let l = v.load(pages: false) // the ink of each note is read in the background, below
        if let s = v.readSettings() { settings.restore(s) }
        lastSettings = MiniJson.write(settings.snapshot())
        vault = v; lib = l
        changed()
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in Task { @MainActor in self?.autosave() } }
    }

    /// Saves everything and lets the library go.
    func close() {
        timer?.invalidate(); timer = nil
        if let v = vault, let l = lib { v.save(l); try? v.writeSettings(settings.snapshot()); v.lock.shut() }
        vault = nil; lib = nil; root = nil; open = nil; markdown = nil; settling = nil; wanted = nil
    }

    /// Call after changing the library, so lists draw again and any note brought back gets its pages read.
    func changed() {
        ui.changed()
        version = ui.version
        readPages()
    }

    /// LibUi.attempt: runs `body`, and says so in plain words if the disk refused (nothing then changed).
    @discardableResult
    func attempt(_ what: String, _ body: () throws -> Void) -> Bool {
        defer { changed() }
        do { try body(); return true } catch {
            notice = "Could not \(what): \(Self.message(error))"
            return false
        }
    }

    /// Kotlin's `e.message` for a StyliKit error.
    static func message(_ e: Error) -> String {
        switch e {
        case ModelError.io(let m), ModelError.illegalArgument(let m): return m
        default: return (e as NSError).localizedDescription
        }
    }

    // MARK: Where a note is

    /// The note's place on disk (StyliKit keeps `NoteFile.disk` internal).
    /// shortcut: pdfFile(0) is `disk/<first PDF name>`, so its parent, made the way Vault makes URLs, is `disk`; use `disk` once StyliKit makes it public.
    static func disk(_ f: NoteFile) -> URL? {
        f.pdfFile(0).map { URL(fileURLWithPath: $0.deletingLastPathComponent().path, isDirectory: false) }
    }

    /// The folder `f` is in, or nil if it is not in the library (in the trash, say).
    func folder(of f: NoteFile) -> Folder? { lib?.root.allFiles().first { $0.1 === f }?.0 }

    // MARK: Opening a note

    /// Opens `f`: a Markdown file in the editor, an ink note on the canvas (once its pages are read). Says why when it cannot.
    func show(_ f: NoteFile) {
        guard let lib, let vault else { return }
        if !f.hasPages && f.kind != .markdown { notice = "\(kindLabel(f.kind)) files open here later"; return }
        lib.open(f)
        if f.kind == .markdown { markdown = f; changed(); return }
        if !vault.lock.use(f) { notice = "\"\(f.name)\" is being synced. Try again in a moment."; return }
        wanted = f
        open = f
        changed()
    }

    /// Leaves the open note: it is saved and handed back, so the core may sync it.
    func closeNote() {
        guard let f = open else { return }
        open = nil
        if let v = vault, let l = lib { v.autosave(l, nil) }
        vault?.lock.leave(f)
        changed()
    }

    // MARK: Reading pages (most recently opened first; a note being opened goes first)

    private func waiting(_ f: NoteFile) -> Bool { f.hasPages && !f.missing && f.notebook == nil && f.loadError == nil && Self.disk(f) != nil }

    private func readPages() {
        guard !reading, let lib, let vault else { return }
        let next = wanted.flatMap { waiting($0) ? $0 : nil }
            ?? (lib.recent(Int.max).map { $0.1 } + lib.trash.map { $0.file }).first(where: waiting)
        guard let file = next, let dir = Self.disk(file) else { return }
        reading = true
        DispatchQueue.global(qos: .userInitiated).async { // reading makes only new objects; they are handed over on the main thread
            let got = Result { try vault.readPages(dir) }
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.reading = false
                guard self.vault === vault else { return } // the folder changed meanwhile
                switch got {
                case .success(let pages): vault.attachPages(file, dir, pages) // moved meanwhile: it is read again
                case .failure(let e): vault.pagesFailed(file, dir, Self.message(e))
                }
                if self.wanted === file && file.notebook != nil { self.wanted = nil }
                self.changed() // draws the cover, and reads the next note
            }
        }
    }

    // MARK: Import notes (ImportNotes.kt's importNotes; the reading and writing are StyliKit's NoteImport.bringIn and the core's)

    /// Brings in the files picked with the document picker, then shows the new notes in the library and says what came of it.
    func importNotes(_ urls: [URL]) {
        guard !urls.isEmpty, let vault, let lib else { return }
        let ui = self.ui, wrote = onWritten
        notice = urls.count == 1 ? "Importing the file…" : "Importing \(urls.count) files…"
        let cache = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
        Task { @MainActor [weak self] in
            let got = await Task.detached { () -> NoteImport.Imported in
                // A picked file is readable only inside its security scope.
                let scoped = urls.map { $0.startAccessingSecurityScopedResource() }
                defer { for (u, s) in zip(urls, scoped) where s { u.stopAccessingSecurityScopedResource() } }
                return NoteImport.bringIn(urls.map { ($0, $0.lastPathComponent) }, vault: vault, ui: ui, cacheDir: cache, core: CoreBridge.importNotes)
            }.value
            if !got.titles.isEmpty {
                wrote() // the core looks at the folder too
                var tries = 0
                while true { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
                    try? await Task.sleep(for: .seconds(2.5))
                    guard let self, self.vault === vault else { return } // the folder changed meanwhile
                    let seen = await Task.detached { vault.look() }.value
                    ui.disk.lock()
                    let r = vault.rescan(lib, seen, nil)
                    ui.disk.unlock()
                    if r.changed { self.changed() }
                    tries += 1
                    if !r.pending || tries > 3 { break }
                }
            }
            self?.notice = got.summary
        }
    }

    // MARK: Saving (about a second after anything changes, and always when the app is left)

    private func autosave() {
        guard let vault, let lib else { return }
        let now = MiniJson.write(settings.snapshot())
        if now != lastSettings { try? vault.writeSettings(settings.snapshot()); lastSettings = now }
        guard let failed = vault.autosave(lib, open) else { return }
        if !failed.isEmpty && failed != told { notice = "Not saved: " + failed[0] }
        told = failed
        if failed.isEmpty { onWritten() }
    }

    /// The app went to the background: everything is saved, and the folder is noted so changes made elsewhere are found on return.
    func leave() {
        guard let vault, let lib else { return }
        vault.save(lib)
        try? vault.writeSettings(settings.snapshot())
        stopped = true
        vault.baseline = nil
        DispatchQueue.global(qos: .utility).async { vault.mark() }
    }

    /// Back in front: look at the folder again, in case another app or a computer changed it (Vault.rescan).
    func back() {
        guard stopped else { return }
        stopped = false
        rescan(foreground: false, tries: 0)
    }

    /// The sync core changed notes while the app is open: follow them.
    func coreChanged() { rescan(foreground: true, tries: 0) }

    private func rescan(foreground: Bool, tries: Int) {
        guard let vault, let lib else { return }
        DispatchQueue.global(qos: .userInitiated).async {
            let seen = vault.look()
            Task { @MainActor [weak self] in
                guard let self, self.vault === vault else { return }
                self.ui.disk.lock()
                if vault.afterCore(lib) { self.changed() } // the ink the core changed
                let r = vault.rescan(lib, seen, self.open, foreground: foreground)
                self.ui.disk.unlock()
                if r.changed { self.changed() }
                for (was, copy) in r.copies { self.notice = "\"\(was)\" was changed outside the app. Your newest ink is kept in \"\(copy)\"." }
                for f in r.conflicts { self.notice = "\"\(f.name)\" was changed outside the app. Its newest ink is not saved, so it is left as the disk has it." }
                if r.pending && tries < 3 { // a file was being written: look again once it has settled
                    Task { @MainActor [weak self] in try? await Task.sleep(for: .seconds(2.5)); self?.rescan(foreground: foreground, tries: tries + 1) }
                }
            }
        }
    }
}
