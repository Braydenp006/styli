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
    @Published var notice: String? { didSet { undo = nil } }
    /// What the message's Undo button does; set with [say], cleared by any other message.
    @Published private(set) var undo: (() -> Void)?
    /// The ink note that is open (its pages may still be on their way: then "Opening…" shows).
    @Published var open: NoteFile?
    /// 1-based page from a search hit, to jump to when [open] appears.
    var openPage: (NoteFile, Int)?
    /// The Markdown file that is open in the editor.
    @Published var markdown: NoteFile?
    /// The note whose conflicts are being settled.
    @Published var settling: NoteFile?
    /// True while the document picker for "Import notes" is up (the shell shows it; Settings and the first-start offer ask for it).
    @Published var pickingNotes = false
    /// The folder panel is up across the screen (the arrow in the bottom left corner, in the Tabularium or in a note).
    @Published var panelShown = false
    /// How far a swipe has pulled the folders out, while the finger is down. It lives in DrawerPeek, which only the drawer
    /// watches: as a @Published value here every frame of the swipe redrew the whole Tabularium, which made it choppy.
    var panelPeek: CGFloat? {
        get { DrawerPeek.shared.x }
        set { DrawerPeek.shared.x = newValue }
    }
    /// Where the folder arrow sits on the screen, by its size (60 in the Tabularium, 44 in a note), for the open panel's arrow.
    var arrowFrames: [CGFloat: CGRect] = [:]
    /// A dialog the folder panel asks the Tabularium for (the Tabularium holds the dialogs).
    @Published var request: LibAction?

    private(set) var vault: Vault?
    private(set) var lib: Library?
    private(set) var root: URL?
    let ui = LibUi()
    let settings = AppSettings()

    /// The atrium's notes that are not on this device, as the Tabularium last had them: it is made anew each time it shows.
    var notHere: [SyncCore.NotHere] = []

    private var wanted: NoteFile? // read this note's pages before the others
    private var toRead: [NoteFile] = [] // the others, the next one last (made again whenever the library changes)
    private var reading = false
    private var drawingSoon = false
    private var timer: Timer?
    private var told: [String] = []
    private var lastSettings = ""
    /// The saved clips, one shelf for every note, so a clip made in one can be put down in another (written with the settings).
    private(set) var clips = ClipShelf()
    private var lastClips = 0
    /// The saved cover designs (written with the settings, as the clips are).
    private(set) var covers = CoverShelf()
    private var lastCovers = 0
    /// The note whose cover menu is up, and the note whose cover is being drawn (CoverUi.kt, MainActivity.kt's CoverEditor).
    @Published var coverFor: NoteFile?
    @Published var editingCover: NoteFile?
    private var stopped = false
    private var copying: [ObjectIdentifier: Bool] = [:] // PDF notes whose PDF is still being copied in: they do not open yet
    var onWritten: () -> Void = {} // something was written: have the core look at the folder
    var onLetGo: () -> Void = {} // a note was let go of: the core may have been waiting for it
    private var looking = false // a rescan is on its way
    /// The sync core's trash (CoreBridge's), given to every vault this opens, as MainActivity does.
    var coreTrash: CoreTrash? { didSet { vault?.coreTrash = coreTrash } }
    private var trashBusy = 0 // deletes, restores and purges under way
    private var trashEdits = 0 // bumped as each starts and ends, so a rescan that looked meanwhile looks again

    init() {
        // A phone starts with small folders and covers, so more fit on its narrow screen (View options still changes them).
        if UIDevice.current.userInterfaceIdiom == .phone { ui.noteSize = .small; ui.folderSize = .small }
    }

    // MARK: Opening the folder

    /// Opens the library at `root` (nil closes it). The folders and info files are read now, each note's pages in the background.
    func use(_ root: URL?) {
        if root == self.root { return }
        close()
        guard let root else { return }
        self.root = root
        let v = Vault(root)
        v.coreTrash = coreTrash
        v.onLetGo = { [weak self] in self?.onLetGo() }
        let l = v.load(pages: false) // the ink of each note is read in the background, below
        if let s = v.readSettings() { settings.restore(s) }
        lastSettings = MiniJson.write(settings.snapshot())
        clips = v.loadClips(); lastClips = clips.version
        covers = v.loadCovers(); lastCovers = covers.version
        vault = v; lib = l
        changed()
        timer = Timer.scheduledTimer(withTimeInterval: 1, repeats: true) { [weak self] _ in Task { @MainActor in self?.autosave() } }
    }

    /// The first-run tour's sample library (docs/TOUR.md): held in memory with no vault, so nothing of it is ever written.
    static func tourSample(_ folders: [(String, [(String, FileKind)])], _ trash: [(String, FileKind, String, Int)]) -> LibraryModel {
        let m = LibraryModel()
        let l = Library()
        var inkNotes = 0 // the first gets the tour's "Beyond one device" sketch, the rest a page of handwriting
        for (name, notes) in folders {
            guard let f: Folder = name.isEmpty ? l.root : (try? l.newFolder(name)) else { continue }
            for (n, k) in notes {
                guard k == .ink else { _ = try? l.addFile(f, n, k); continue }
                // Each ink note's page 1 is drawn in, so Tabularium's thumbnails have something in them.
                guard let made = try? l.newFile(f, n), let page = made.notebook?.current, page.items.isEmpty else { continue }
                inkNotes += 1
                if inkNotes == 1 { Self.seedBeyondOneDevice(on: page) } else { Self.seedSampleSketch(on: page, seed: inkNotes) }
            }
        }
        for (n, k, from, at) in trash {
            l.trash.append(Trashed(NoteFile(n, k, k == .ink ? Notebook() : nil, at, at), [from], at))
        }
        m.lib = l
        m.changed()
        return m
    }

    /// Saves everything and lets the library go.
    func close() {
        timer?.invalidate(); timer = nil; looking = false
        if let v = vault, let l = lib { v.save(l); try? v.writeSettings(settings.snapshot()); v.lock.shut() }
        vault = nil; lib = nil; root = nil; notHere = []; open = nil; openPage = nil; markdown = nil; settling = nil; wanted = nil
    }

    /// Call after changing the library, so lists draw again and any note brought back gets its pages read.
    func changed() {
        ui.changed()
        version = ui.version
        toRead = lib.map { l in ((l.recent(Int.max).map { $0.1 } + l.trash.map { $0.file }).filter(waiting)).reversed() } ?? []
        readPages()
    }

    /// The same, a moment from now: notes are read faster than the Tabularium can draw again for each one.
    private func changedSoon() {
        if drawingSoon { return }
        drawingSoon = true
        Task { @MainActor [weak self] in
            try? await Task.sleep(for: .milliseconds(100))
            self?.drawingSoon = false
            self?.changed()
        }
    }

    /// Shows [text] with an Undo button that runs [undo].
    func say(_ text: String, undo: @escaping () -> Void) { notice = text; self.undo = undo }

    /// Restores [list] from the trash; when [offerUndo] is true, offers Undo to send the restored files back to the trash
    /// (only if they are still in the folders restore put them in, under the same names).
    func restore(_ list: [Trashed], offerUndo: Bool = false) {
        guard let lib else { return }
        let scope: DeleteScope = list.contains { $0.coreId != nil && !$0.stillOnAtrium } ? .everywhere : .thisDevice
        Task { @MainActor in
            let got = await trashWork { lock, onUI in try restoreItems(lib, list, lock, onUI: onUI) }
            var folders: [Folder] = []
            var why: String?
            do { (folders, why) = try got.get() } catch { why = Self.message(error) }
            var places: [String] = []
            for f in folders { let p = lib.path(f).joined(separator: " / "); let w = p.isEmpty ? "Tabularium" : p; if !places.contains(w) { places.append(w) } }
            let done = folders.isEmpty ? "" : (folders.count == 1 ? "Restored" : "Restored \(folders.count) files") + " to " + places.joined(separator: ", ") + "."
            let msg = (done.isEmpty ? "" : done + (why == nil ? "" : " ")) + (why.map { "Could not bring back \($0)" } ?? "")
            changed()
            if offerUndo, why == nil, !folders.isEmpty {
                let pairs = zip(list.map(\.file), folders).map { ($0, $1, $0.name) }
                say(msg) { [weak self] in
                    guard let self, let lib = self.lib else { return }
                    let intact = pairs.allSatisfy { file, folder, name in
                        folder.files.contains(where: { $0 === file }) && file.name == name
                    }
                    guard intact else { self.notice = "It has changed since, so it was left as it is."; return }
                    let files = pairs.map(\.0)
                    Task { @MainActor in
                        let r = await self.trashWork { lock, onUI in try deleteItems(lib, files, scope, lock, onUI: onUI) }
                        var err: String?
                        do { err = try r.get() } catch { err = Self.message(error) }
                        self.changed()
                        if let err { self.notice = "Could not undo restore: \(err)" }
                    }
                }
            } else if !msg.isEmpty {
                notice = msg
            }
        }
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
    nonisolated static func message(_ e: Error) -> String {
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
    func show(_ f: NoteFile, page: Int = 0) {
        guard let lib, let vault else { return }
        if copying[ObjectIdentifier(f)] == true { notice = "\"\(f.name)\" is still being copied in. Try again in a moment."; return }
        if !f.hasPages && f.kind != .markdown { notice = "Styli can't open \(kindLabel(f.kind)) files yet."; return }
        if let nb = f.notebook, let d = Self.disk(f) { NotePdfs.remember(nb, d) } // the canvas draws a PDF note's pages from here
        lib.open(f)
        if f.kind == .markdown { markdown = f; changed(); return }
        if !vault.lock.use(f) { syncing(f); return }
        if let was = open, was !== f { vault.lock.leave(was) } // opened from inside another note
        wanted = f
        openPage = page > 0 ? (f, page) : nil
        open = f
        changed()
    }

    /// Opens the "Sample notebook", making it in the top folder if it is not there yet: for CI's screenshots of the iPad note screen only.
    func openSample() {
        guard let lib else { return }
        let file: NoteFile
        if let existing = lib.root.files.first(where: { $0.name == "Sample notebook" }) {
            file = existing
        } else {
            var made: NoteFile?
            guard attempt("make the sample", { made = try lib.newFile(lib.root, "Sample notebook", NewFileLook(template: .lined)) }), let created = made else { return }
            file = created
        }
        if let page = file.notebook?.current, page.items.isEmpty {
            Self.seedBeyondOneDevice(on: page)
        }
        show(file)
    }

    /// Seeds page 1 of the CI sample notebook with the "Beyond one device" ink sketch from the tour.
    private static func seedBeyondOneDevice(on page: PageModel) {
        let pw = page.page.width > 0 ? Float(page.page.width) : 21000
        let ph = page.page.height > 0 ? Float(page.page.height) : 29700
        let scale = min((pw * 0.78) / 342, (ph * 0.68) / 452)
        let ox = (pw - 342 * scale) / 2
        let oy = ph * 0.16

        _ = page.addText(pw * 0.10, ph * 0.06, pw * 0.80, 740, "Beyond one device", color: 0)
        for (rawPts, isHoney) in MeshChart.sampleStrokes {
            let pts = rawPts.enumerated().map { i, pt in
                Pt(ox + Float(pt.x) * scale, oy + Float(pt.y) * scale, i * 4, 0.75)
            }
            if pts.count >= 2 {
                _ = page.add(.pen, isHoney ? 0xFFF2A20F : 0xFF000000, isHoney ? 85 : 65, pts)
            }
        }
        for (text, lx, ly, size, _, isHoney) in MeshChart.labels {
            let fs = Float(size) * scale * 0.56
            let boxW = max(fs * Float(text.count) * 0.62, 2600)
            let bx = lx == 104 ? (ox + Float(lx) * scale - boxW) : (ox + Float(lx) * scale - boxW / 2)
            let by = oy + Float(ly) * scale - fs * 0.65
            _ = page.addText(max(800, bx), by, boxW, fs, text, color: isHoney ? 0xFFF2A20F : 0)
        }
    }

    /// Seeds an ink note of the tour with a page of its own: a few wavy lines of handwriting, then a box with an arrow
    /// through it, so no thumbnail is blank. [seed] varies the lines from note to note.
    private static func seedSampleSketch(on page: PageModel, seed: Int) {
        let pw = page.page.width > 0 ? Float(page.page.width) : 21000
        let ph = page.page.height > 0 ? Float(page.page.height) : 29700
        let left = pw * 0.12
        let top = ph * 0.11
        let lineH = ph * 0.085

        _ = page.addText(left, ph * 0.04, pw * 0.70, 700, seed % 2 == 0 ? "Notes" : "On hand", color: 0)
        let lines = 3 + seed % 3
        for row in 0..<lines { // handwriting from afar: a wave per line, the last of each paragraph short
            let y = top + Float(row) * lineH
            let len = pw * (row % 3 == 2 ? 0.40 : 0.66)
            let n = 36
            var pts: [Pt] = []
            for i in 0...n {
                let f = Float(i) / Float(n)
                let wave = Float(sin(Double(f) * Double.pi * Double(4 + (seed + row) % 3))) * lineH * 0.16
                pts.append(Pt(left + len * f, y + wave, i * 6, 0.7))
            }
            _ = page.add(.pen, 0xFF000000, 58, pts)
        }

        // A diagram below: a box, and a honey arrow running into it.
        let bx = left
        let by = top + Float(lines) * lineH + ph * 0.03
        let bw = pw * 0.34
        let bh = ph * 0.15
        var t = 0
        var box: [Pt] = []
        for (x, y) in [(bx, by), (bx + bw, by), (bx + bw, by + bh), (bx, by + bh), (bx, by)] {
            box.append(Pt(x, y, t, 0.65)); t += 40
        }
        _ = page.add(.pen, 0xFF000000, 62, box)
        let ay = by + bh / 2
        var shaft: [Pt] = []
        for i in 0...20 { shaft.append(Pt(bx + bw * 1.30 - bw * 0.62 * Float(i) / 20, ay, t + i * 6, 0.7)) }
        _ = page.add(.pen, 0xFFF2A20F, 58, shaft)
        let tipX = bx + bw * 1.30
        _ = page.add(.pen, 0xFFF2A20F, 58, [Pt(tipX - 520, ay - 380, t, 0.7), Pt(tipX, ay, t + 30, 0.7), Pt(tipX - 520, ay + 380, t + 60, 0.7)])
    }

    /// What the cover menu needs: the designs, the folder, and a way to open the cover editor on a note.
    func coverControls() -> CoverControls? {
        guard let vault else { return nil }
        return CoverControls(covers, vault) { [weak self] f in
            if vault.lock.use(f) { self?.editingCover = f } else { self?.syncing(f) }
        }
    }

    /// The cover editor has gone and saved: the core may have the note, unless it is open too.
    func coverDone(_ f: NoteFile) { if open !== f { vault?.lock.leave(f) } }

    private func syncing(_ f: NoteFile) { notice = "\"\(f.name)\" is being synced. Try again in a moment." }

    /// Saves the open note now (Convert now saves it before the reader is asked): what went wrong, empty when it is on disk.
    func saveOpen() -> [String] {
        guard let vault, let lib else { return ["the notes folder is not open"] }
        let failed = vault.autosave(lib, open) ?? []
        if failed.isEmpty { onWritten() }
        return failed
    }

    /// Adds the pages of the PDF at `url` to the open notebook `file` (MainActivity.kt's addPdfPages): the file is copied in
    /// first, as the notebook's next PDF, then the pages go after the working page. Anything that goes wrong leaves nothing behind.
    func addPdfPages(_ url: URL, to file: NoteFile, _ controller: CanvasController) {
        guard let vault else { return }
        notice = "Adding the PDF…"
        Task { @MainActor [weak self] in
            let scoped = url.startAccessingSecurityScopedResource()
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            let sizes = await Task.detached { NotePdfs.sizes(url) }.value
            guard let self, self.vault === vault else { return }
            guard let sizes, !sizes.isEmpty else { self.notice = "That file could not be read as a PDF (it may be damaged or protected by a password)"; return }
            let source = vault.nextPdfSource(file)
            let copied = await Task.detached { () -> Result<Void, Error> in
                guard let input = InputStream(url: url) else { return .failure(ModelError.io("could not open it")) }
                defer { input.close() }
                return Result { try vault.storePdf(file, input, source) }
            }.value
            if case .failure(let e) = copied { vault.dropPdf(file, source); self.notice = "Could not copy the PDF: \(Self.message(e))"; return }
            if let nb = file.notebook, let d = Self.disk(file) { NotePdfs.remember(nb, d) }
            if !controller.importPdf(sizes, source) { vault.dropPdf(file, source); self.notice = "The pages could not be added"; return }
            self.notice = "Added \(sizes.count) pages"
        }
    }

    /// MainActivity.kt's makePdfInkEditable (E3): for each PDF of the open note that pages are drawn on, the core finds the
    /// handwriting and writes a copy without it; that copy is kept as a new PDF of the note (the old one is never changed) and
    /// the pages that had handwriting move onto it with their strokes, one undo step per page.
    func makePdfInkEditable(_ file: NoteFile, _ controller: CanvasController) {
        guard let vault, let dir = Self.disk(file) else { return }
        notice = "Looking for handwriting…"
        Task { @MainActor [weak self] in
            var pages = 0
            for source in controller.pdfSources.sorted() {
                let src = dir.appendingPathComponent(PdfSources.name(source))
                let tmp = FileManager.default.temporaryDirectory.appendingPathComponent("clean-\(UUID().uuidString).pdf")
                defer { try? FileManager.default.removeItem(at: tmp) }
                let found = await Task.detached { () -> [(size: (Int, Int), strokes: [LiftedStroke])] in
                    guard FileManager.default.fileExists(atPath: src.path), let json = try? CoreBridge.liftPdf(src.path, tmp.path) else { return [] }
                    return LiftedStroke.pages(json)
                }.value
                guard let self, self.vault === vault else { return }
                if !found.contains(where: { !$0.strokes.isEmpty }) || !FileManager.default.fileExists(atPath: tmp.path) { continue }
                let clean = vault.nextPdfSource(file)
                let copied = await Task.detached { () -> Result<Void, Error> in
                    guard let input = InputStream(url: tmp) else { return .failure(ModelError.io("could not open it")) }
                    defer { input.close() }
                    return Result { try vault.storePdf(file, input, clean) }
                }.value
                if case .failure(let e) = copied { vault.dropPdf(file, clean); self.notice = "Could not keep the PDF without its handwriting: \(Self.message(e))"; continue }
                if let nb = file.notebook { NotePdfs.remember(nb, dir) }
                let n = controller.liftPdfInk(source, clean, found)
                if n == 0 { vault.dropPdf(file, clean) } else { pages += n }
            }
            self?.notice = pages > 0
                ? "The handwriting on \(pages == 1 ? "1 page" : "\(pages) pages") can now be changed. Undo on a page puts it back as it was."
                : "No handwriting Styli can make editable was found in this note's PDF."
        }
    }

    /// MainActivity.kt's pdfInkShown: how many strokes of handwriting the open note's pages are drawn over, for the offer on
    /// first open. Reads every PDF of the note, so it is done once per note (see PdfInkAsked).
    func pdfInkShown(_ file: NoteFile, _ controller: CanvasController) async -> Int {
        guard let dir = Self.disk(file) else { return 0 }
        var n = 0
        for source in controller.pdfSources {
            let shown = controller.pdfPagesOf(source)
            let src = dir.appendingPathComponent(PdfSources.name(source))
            let found = await Task.detached { () -> [(size: (Int, Int), strokes: [LiftedStroke])] in
                guard FileManager.default.fileExists(atPath: src.path), let json = try? CoreBridge.liftPdf(src.path, "") else { return [] }
                return LiftedStroke.pages(json)
            }.value
            for (i, p) in found.enumerated() where shown.contains(i + 1) { n += p.strokes.count }
        }
        return n
    }

    /// Renames a note from its editor (a tap on its name). A note is renamed closed, as from the Tabularium: the open one is
    /// saved and handed back first, then opened again under its new name.
    func renameNote(_ f: NoteFile, _ name: String) {
        guard let lib, let folder = lib.root.allFolders().first(where: { $0.files.contains { $0 === f } }) else { return }
        let ink = open === f, md = markdown === f
        if ink { closeNote() }
        if md { markdown = nil } // the editor saved its text before asking
        _ = attempt("rename it") { try lib.renameFile(folder, f, name) }
        if ink || md { show(f) }
    }

    /// A new Markdown note (or a quick note) starts with a "# " title line; on the way out of the editor it takes the name of
    /// what was typed there, if it still has the name it was made with (see titleName).
    func nameFromTitle(_ f: NoteFile, _ url: URL) {
        guard let lib, let folder = lib.root.allFolders().first(where: { $0.files.contains { $0 === f } }),
              let text = try? String(contentsOf: url, encoding: .utf8) else { return }
        let quick = folder.name == QUICK_NOTES_FOLDER && lib.root.folders.contains { $0 === folder }
        guard let title = titleName(f.name, inQuickNotes: quick, text) else { return }
        _ = attempt("name it after its title") { try lib.renameFile(folder, f, title) }
    }

    /// Leaves the open note: it is saved and handed back, so the core may sync it.
    func closeNote() {
        guard let f = open else { return }
        open = nil
        openPage = nil
        if let v = vault, let l = lib { v.autosave(l, nil) }
        vault?.lock.leave(f)
        changed()
    }

    // MARK: Reading pages (most recently opened first; a note being opened goes first)

    private func waiting(_ f: NoteFile) -> Bool { f.hasPages && !f.missing && f.notebook == nil && f.loadError == nil && Self.disk(f) != nil }

    private func readPages() {
        guard !reading, let vault else { return }
        var next = wanted.flatMap { waiting($0) ? $0 : nil }
        while next == nil, let f = toRead.popLast() { if waiting(f) { next = f } }
        guard let file = next, let dir = Self.disk(file) else { return }
        reading = true
        DispatchQueue.global(qos: .userInitiated).async { // reading makes only new objects; they are handed over on the main thread
            let got = Result { try vault.readPages(dir) }
            Task { @MainActor [weak self] in
                guard let self else { return }
                self.reading = false
                guard self.vault === vault else { self.readPages(); return } // the folder changed meanwhile
                switch got {
                case .success(let pages):
                    vault.attachPages(file, dir, pages) // moved meanwhile: it is read again
                    if let nb = file.notebook { NotePdfs.remember(nb, dir) }
                case .failure(let e): vault.pagesFailed(file, dir, Self.message(e))
                }
                if self.wanted === file && file.notebook != nil { self.wanted = nil }
                if self.open === file { self.changed() } else { self.changedSoon() } // draws the note, or its cover
                self.readPages()
            }
        }
    }

    // MARK: Import notes (ImportNotes.kt's importNotes; the reading and writing are StyliKit's NoteImport.bringIn and the core's)

    /// Brings in the files picked with the document picker into `folder` (nil: the Imported folder), then shows the new notes in
    /// the library and says what came of it.
    func importNotes(_ urls: [URL], into folder: Folder? = nil) {
        guard !urls.isEmpty, let vault, let lib else { return }
        let ui = self.ui, wrote = onWritten
        notice = urls.count == 1 ? "Importing the file…" : "Importing \(urls.count) files…"
        let cache = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
        let dest = folder?.diskURL
        Task { @MainActor [weak self] in
            var got = await Task.detached { () -> NoteImport.Imported in
                // A picked file is readable only inside its security scope.
                let scoped = urls.map { $0.startAccessingSecurityScopedResource() }
                defer { for (u, s) in zip(urls, scoped) where s { u.stopAccessingSecurityScopedResource() } }
                let core: (String, String, String) throws -> String = { p, n, root in
                    guard let dest else { return try CoreBridge.importNotes(p, n, root) }
                    return try CoreBridge.importNotesInto(p, n, root, dest.path)
                }
                return NoteImport.bringIn(urls.map { ($0, $0.lastPathComponent) }, vault: vault, ui: ui, cacheDir: cache, core: core)
            }.value
            if dest != nil, let folder { got.into = folder.name }
            if !got.titles.isEmpty {
                GettingStarted.shared.complete(.importNotes)
                wrote() // the core looks at the folder too
                var tries = 0
                while true { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
                    try? await Task.sleep(for: .seconds(2.5))
                    guard let self, self.vault === vault else { return } // the folder changed meanwhile
                    let seen = await Task.detached { vault.look() }.value
                    if !ui.disk.try() { continue } // a delete is under way: look again in a moment (see OnUI)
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

    /// "Import files" for a Markdown or text file (MainActivity.kt's importMarkdown): a new Markdown note in `folder` with its
    /// text. A file that is not valid text is refused.
    func importMarkdown(_ url: URL, into folder: Folder) {
        guard let vault, let lib else { return }
        let base = url.deletingPathExtension().lastPathComponent.trimmingCharacters(in: .whitespaces)
        Task { @MainActor [weak self] in
            let read = await Task.detached { () -> Result<String, Error> in
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                guard let input = InputStream(url: url) else { return .failure(ModelError.io("could not open it")) }
                defer { input.close() }
                return Result { try MarkdownDoc.decode(MarkdownDoc.readLimited(input)) }
            }.value
            guard let self, self.vault === vault else { return }
            guard case .success(let text) = read else {
                if case .failure(let e) = read { self.notice = Self.message(e) }
                return
            }
            var made: NoteFile?
            guard self.attempt("add it", { made = try lib.addFile(folder, base.isEmpty ? "Markdown" : base, .markdown) }), let file = made else { return }
            do {
                guard let disk = file.diskURL else { throw ModelError.io("it has no place on disk") }
                let doc = MarkdownDoc(disk)
                _ = try? doc.load()
                try doc.save(text)
            } catch {
                vault.discardNew(lib, file)
                self.changed()
                self.notice = "Could not copy the file: \(Self.message(error))"
                return
            }
            self.changed()
            self.notice = "Added \"\(file.name)\""
        }
    }

    /// Sums [files] up with the atrium's reader and puts the summing up in `folder` as a new Markdown note (Android's
    /// sumUp in LibraryScreen.kt): the reader is asked about the notes' IDs, off the main thread, then the note is written as
    /// the Markdown import writes one. Says why when it cannot.
    func sumUp(_ folder: Folder, _ files: [NoteFile], name: String, sourceLine: String, api: CoreAPI?) {
        guard let vault, let lib else { return }
        guard let api else { notice = "Pair this device with an atrium to sum up notes."; return }
        Task { @MainActor [weak self] in
            self?.notice = "Summing up…"
            let read = await Task.detached { () -> Result<String?, Error> in
                Result {
                    var ids: [String] = []
                    for f in files {
                        let ext = f.kind == .ink ? ".ink" : f.kind == .markdown ? ".md" : ""
                        guard !ext.isEmpty else { continue } // PDFs and the rest have nothing the reader reads
                        let rel = (lib.path(folder) + [f.name + ext]).joined(separator: "/")
                        let id = try api.noteId(rel)
                        if !id.isEmpty && !ids.contains(id) { ids.append(id) }
                        if ids.count >= PathRules.MAX_PATH_NOTES { break }
                    }
                    guard !ids.isEmpty else { return nil }
                    return try api.pathOverview(ids).text
                }
            }.value
            guard let self, self.vault === vault else { return }
            guard case .success(let text) = read else {
                if case .failure(let e) = read { self.notice = Self.message(e) }
                return
            }
            guard let text else { self.notice = "Nothing here the reader can sum up yet."; return }
            var made: NoteFile?
            guard self.attempt("add it", { made = try lib.addFile(folder, summaryName(name), .markdown) }), let file = made else { return }
            do {
                guard let disk = file.diskURL else { throw ModelError.io("it has no place on disk") }
                let doc = MarkdownDoc(disk)
                _ = try? doc.load()
                try doc.save(summaryMarkdown(name, sourceLine, text))
            } catch {
                vault.discardNew(lib, file)
                self.changed()
                self.notice = "Could not write the summing up: \(Self.message(error))"
                return
            }
            self.changed()
            self.show(file)
        }
    }

    // MARK: Templates and today's note (LibraryScreen.kt's fromTemplate and openToday)

    /// The files in the top-level Templates folder a note can be made from: Markdown ones, and ink ones too.
    func templates() -> [NoteFile] {
        guard let lib else { return [] }
        return (lib.root.folders.first { $0.name == TEMPLATES_FOLDER }?.files ?? [])
            .filter { !$0.missing && ($0.kind == .markdown || $0.kind == .ink) }
            .sorted { $0.name.lowercased() < $1.name.lowercased() }
    }

    /// A new note [name] in [folder] from the template [t]: an ink one copied page for page, a Markdown one filled in.
    func fromTemplate(_ t: NoteFile, _ folder: Folder, _ name: String) {
        guard let made = makeFrom(t, folder, name, text: { fillTemplate($0, title: name, date: isoDate($1), time: hourMinute($1)) }) else { return }
        changed()
        show(made)
    }

    /// Opens today's note in the Daily folder, making it (from the Daily template if there is one) when it is not there yet.
    func openToday(phone: Bool) {
        guard let lib else { return }
        let k = AppSettingsStore.shared.settings.dailyKind // what the Settings screen sets
        let kind: FileKind = k == 1 || (k == 0 && !phone) ? .ink : .markdown
        let name = isoDate(Int(Date().timeIntervalSince1970 * 1000))
        var folder: Folder?
        guard attempt("make the Daily folder", { folder = try lib.folderAtPath(DAILY_FOLDER) }), let folder else { return }
        if let f = folder.files.first(where: { $0.name == name && $0.kind == kind }) { show(f); GettingStarted.shared.complete(.daily); return }
        var made: NoteFile?
        if let t = templates().first(where: { $0.name == "Daily" && $0.kind == kind }) {
            made = makeFrom(t, folder, name, text: { dailyText($0, $1) })
        } else if kind == .ink {
            _ = attempt("make today's note") { made = try lib.newFile(folder, name, defaultLook(settings)) }
        } else {
            made = makeFrom(nil, folder, name, text: { dailyText($0.isEmpty ? nil : $0, $1) })
        }
        guard let made else { return }
        changed()
        show(made)
        GettingStarted.shared.complete(.daily)
    }

    /// The tour's first notes: a folder named for the subject, and a Markdown note for each part written (the core's
    /// TourFirstNotes says what goes in them). Any that were made before an error stay.
    func makeFirst(_ first: FirstNotes) throws -> TourMine {
        guard let lib else { throw ModelError.io("the notes folder isn't open yet") }
        let made = try first.made()
        let folder = try lib.newFolder(made.folder)
        defer { changed() }
        var notes: [(title: String, path: String)] = []
        for n in made.notes {
            guard let f = makeFrom(nil, folder, n.title, text: { _, _ in n.text }) else { throw ModelError.io("a note could not be written") }
            notes.append((f.name, "\(folder.name)/\(f.name).md"))
        }
        onWritten() // the core looks at the folder too
        GettingStarted.shared.complete(.folder)
        return TourMine(subject: first.name, folder: folder, notes: notes)
    }

    /// A copy of [t] (or, with no template, an empty Markdown note) called [name] in [folder]; Markdown text goes
    /// through [text] (the template's text and the time now). Nil, with a notice, if it could not be made.
    private func makeFrom(_ t: NoteFile?, _ folder: Folder, _ name: String, text: (String, Int) -> String) -> NoteFile? {
        guard let vault, let lib else { return nil }
        if let t, t.kind == .ink {
            var made: NoteFile?
            _ = attempt("copy the template") { made = try vault.copyInk(lib, t, folder, name) }
            return made
        }
        var made: NoteFile?
        guard attempt("make the note", { made = try lib.addFile(folder, name, .markdown) }), let file = made else { return nil }
        do {
            let source = try t?.diskURL.map { try MarkdownDoc($0).load() } ?? ""
            guard let disk = file.diskURL else { throw ModelError.io("it has no place on disk") }
            let doc = MarkdownDoc(disk)
            _ = try? doc.load()
            _ = try doc.save(text(source, Int(Date().timeIntervalSince1970 * 1000)))
        } catch {
            vault.discardNew(lib, file)
            changed()
            notice = "Could not write the note: \(Self.message(error))"
            return nil
        }
        return file
    }

    // MARK: Folders from other apps (the person picks a folder in Files; the core looks inside it)

    /// The note folders found in the folder picked in Files, one line each (StyliKit's FolderImport).
    @Published var foundFolders: [FoundFolder] = []
    /// The folder picked in Files, whose security scope the found folders are inside.
    private var pickedFolder: URL?

    /// Looks in `url`, the folder picked in Files, for notes from other apps: Obsidian and Logseq vaults, Markdown
    /// exports, and folders of Notability or Samsung Notes files. Apps cannot see other apps' folders on iOS, so the person
    /// picks one and Styli looks inside it.
    func findFolders(in url: URL) {
        guard let root else { return }
        pickedFolder = url
        notice = "Looking for notes…"
        Task { @MainActor [weak self] in
            let got = await Task.detached { () -> Result<[FoundFolder], Error> in
                // A picked folder is readable only inside its security scope.
                let scoped = url.startAccessingSecurityScopedResource()
                defer { if scoped { url.stopAccessingSecurityScopedResource() } }
                return Result { FolderImport.parseFound(try CoreBridge.findNoteFolders(url.path, 3, root.path)) }
            }.value
            guard let self else { return }
            switch got {
            case .success(let found):
                self.foundFolders = found
                self.notice = found.isEmpty ? "Styli found no notes from other apps there." : nil
            case .failure(let e):
                self.foundFolders = []
                self.notice = "Could not look in that folder: \(e.localizedDescription)"
            }
        }
    }

    /// Brings in the note folder `f` found by findFolders, then shows the new notes in the library and says what came of it.
    func importFolder(_ f: FoundFolder) {
        guard let root, let vault, let lib, let picked = pickedFolder else { return }
        let ui = self.ui, wrote = onWritten
        notice = "Bringing in \(f.name)…"
        Task { @MainActor [weak self] in
            let got = await Task.detached { () -> Result<String, Error> in
                // The found folder is inside the one picked in Files, so its security scope is that folder's.
                let scoped = picked.startAccessingSecurityScopedResource()
                defer { if scoped { picked.stopAccessingSecurityScopedResource() } }
                return Result { try CoreBridge.importNoteFolder(f.path, root.path) }
            }.value
            guard let self, self.vault === vault else { return } // the folder changed meanwhile
            switch got {
            case .success(let json):
                let report = FolderImport.parseReport(json)
                wrote() // the core looks at the folder too
                var tries = 0
                while true { // the files were just written: they count as settled only after a moment (see Vault.settleMs)
                    try? await Task.sleep(for: .seconds(2.5))
                    guard self.vault === vault else { return } // the folder changed meanwhile
                    let seen = await Task.detached { vault.look() }.value
                    if !ui.disk.try() { continue } // a delete is under way: look again in a moment (see OnUI)
                    let r = vault.rescan(lib, seen, nil)
                    ui.disk.unlock()
                    if r.changed { self.changed() }
                    tries += 1
                    if !r.pending || tries > 3 { break }
                }
                self.notice = report.map(FolderImport.summary) ?? "The notes were brought in."
            case .failure(let e):
                self.notice = Self.refusal(e)
            }
        }
    }

    /// The core's sentence for a refused folder import, without the code it starts with.
    nonisolated static func refusal(_ e: Error) -> String {
        let m = e.localizedDescription
        for code in ["refused: ", "not_recognised: "] where m.hasPrefix(code) {
            return String(m.dropFirst(code.count))
        }
        return m
    }

    // MARK: Add a PDF (MainActivity.kt's importPdf)

    /// "This PDF has handwriting. Make it editable?" while it is asked: how many strokes were found, and where the answer
    /// goes (true editable, false as it is, nil cancel). LibraryView shows it; answer may be called more than once.
    struct InkAsk: Identifiable {
        let id = UUID()
        let strokes: Int
        let answer: (Bool?) -> Void
    }
    @Published var inkAsk: InkAsk?

    private func askInk(_ n: Int) async -> Bool? {
        await withCheckedContinuation { (c: CheckedContinuation<Bool?, Never>) in
            var done = false
            inkAsk = InkAsk(strokes: n) { [weak self] a in
                guard !done else { return }
                done = true
                self?.inkAsk = nil
                c.resume(returning: a)
            }
        }
    }

    /// ImportNotes.kt's addPdfEditable: when the PDF at `url` has handwriting, asks; on yes the core writes the notebook into
    /// `folder` with its handwriting editable and the library picks it up as it does imported notes. False when the PDF should
    /// be added as it always is; true when it was handled here (added, failed with a notice, or cancelled).
    private func addPdfEditable(_ url: URL, into folder: Folder, name: String, preset: String?, vault: Vault, lib: Library) async -> Bool {
        guard let dir = folder.diskURL else { return false }
        let cache = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
        let tmp = cache.appendingPathComponent("pdf-\(UUID().uuidString).pdf")
        defer { try? FileManager.default.removeItem(at: tmp) }
        let strokes = await Task.detached { () -> Int in
            guard (try? FileManager.default.copyItem(at: url, to: tmp)) != nil else { return 0 }
            return CoreBridge.pdfInk(tmp.path)
        }.value
        guard strokes > 0 else { return false }
        switch await askInk(strokes) {
        case nil: return true
        case false?: return false
        case true?: break
        }
        let ui = self.ui
        let answer = await Task.detached { () -> Result<String, Error> in
            ui.disk.lock()
            defer { ui.disk.unlock() }
            vault.mark()
            return Result { try CoreBridge.importPdfEditable(tmp.path, name + ".pdf", dir.path, preset ?? "") }
        }.value
        guard case .success(let json) = answer else {
            if case .failure(let e) = answer { notice = NoteImport.errorText(name, e.localizedDescription) }
            return true
        }
        let title = (try? JSONSerialization.jsonObject(with: Data(json.utf8)) as? [String: Any])?["title"] as? String ?? name
        onWritten()
        var tries = 0
        while true { // as importNotes: the new files count as settled only after a moment
            try? await Task.sleep(for: .seconds(2.5))
            guard self.vault === vault else { return true }
            let seen = await Task.detached { vault.look() }.value
            if !ui.disk.try() { continue }
            let r = vault.rescan(lib, seen, nil)
            ui.disk.unlock()
            if r.changed { changed() }
            tries += 1
            if !r.pending || tries > 3 { break }
        }
        notice = "Added \"\(title)\" with its handwriting editable"
        return true
    }

    /// Makes a note in `folder` from the PDF at `url` (picked with the document picker): a page for each of its pages first,
    /// then the file copied in off the main thread. Anything that goes wrong leaves nothing behind.
    func importPdf(_ url: URL, into folder: Folder, preset: String? = nil) {
        guard let vault, let lib else { return }
        notice = "Adding the PDF…" // reading a big one takes a moment
        Task { @MainActor [weak self] in
            // A picked file is readable only inside its security scope, so the scope lasts until the copy is done.
            let scoped = url.startAccessingSecurityScopedResource()
            defer { if scoped { url.stopAccessingSecurityScopedResource() } }
            let sizes = await Task.detached { NotePdfs.sizes(url) }.value
            guard let self, self.vault === vault else { return } // the folder changed meanwhile
            guard let sizes, !sizes.isEmpty else { self.notice = "That file could not be read as a PDF (it may be damaged or protected by a password)"; return }
            let base = url.deletingPathExtension().lastPathComponent.trimmingCharacters(in: .whitespaces)
            if await self.addPdfEditable(url, into: folder, name: base.isEmpty ? "PDF" : base, preset: preset, vault: vault, lib: lib) { return }
            var made: NoteFile?
            guard self.attempt("add it", { made = try lib.newPdf(folder, base.isEmpty ? "PDF" : base, sizes, preset: preset) }), let file = made else { return }
            self.copying[ObjectIdentifier(file)] = true
            file.loadError = "it is still being copied" // nothing is written for it, and the core does not get it, until the PDF is in
            let copied = await Task.detached { () -> Result<Void, Error> in
                guard let input = InputStream(url: url) else { return .failure(ModelError.io("could not open it")) }
                defer { input.close() }
                return Result { try vault.storePdf(file, input) }
            }.value
            self.copying[ObjectIdentifier(file)] = nil
            if case .failure(let e) = copied {
                vault.discardNew(lib, file)
                self.changed()
                self.notice = "Could not copy the PDF: \(Self.message(e))"
                return
            }
            file.loadError = nil
            self.changed()
            PdfInkAsked.mark(file) // its handwriting, if any, was asked about as it came in
            self.notice = "Added \"\(file.name)\" (\(sizes.count == 1 ? "1 page" : "\(sizes.count) pages"))"
        }
    }

    // MARK: Saving (about a second after anything changes, and always when the app is left)

    private func autosave() {
        guard let vault, let lib else { return }
        if vault.lock.waiting && !looking { coreChanged() }
        let now = MiniJson.write(settings.snapshot())
        if now != lastSettings { try? vault.writeSettings(settings.snapshot()); lastSettings = now }
        if clips.version != lastClips { try? vault.saveClips(clips); lastClips = clips.version }
        if covers.version != lastCovers { try? vault.saveCovers(covers); lastCovers = covers.version }
        guard let failed = vault.autosave(lib, open) else { return }
        if !failed.isEmpty && failed != told { notice = "Not saved: " + failed[0] }
        told = failed
        if failed.isEmpty { onWritten() }
    }

    /// The app went to the background: everything is saved, and the folder is noted so changes made elsewhere are found on return.
    func leave() {
        guard let vault, let lib else { return }
        NotificationCenter.default.post(name: InkCanvasView.leaving, object: nil) // text being typed goes on its page first
        vault.save(lib)
        try? vault.writeSettings(settings.snapshot())
        if clips.version != lastClips { try? vault.saveClips(clips); lastClips = clips.version }
        if covers.version != lastCovers { try? vault.saveCovers(covers); lastCovers = covers.version }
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

    /// Runs `work` (StyliKit's deleteItems, restoreItems or purgeItems, given the disk lock and OnUI) off the main thread,
    /// as the core may take a while to answer; the library itself changes on the main thread. Back on it, returns the result.
    func trashWork<T>(_ work: @escaping (NSLock, OnUI) throws -> T) async -> Result<T, Error> {
        trashBusy += 1; trashEdits += 1
        defer { trashBusy -= 1; trashEdits += 1 }
        let disk = ui.disk
        return await withCheckedContinuation { (k: CheckedContinuation<Result<T, Error>, Never>) in
            DispatchQueue.global(qos: .userInitiated).async { k.resume(returning: Result { try work(disk, { try DispatchQueue.main.sync(execute: $0) }) }) }
        }
    }

    /// The sync core changed notes while the app is open: follow them.
    func coreChanged() { rescan(foreground: true, tries: 0) }

    private func rescan(foreground: Bool, tries: Int) {
        guard let vault, let lib else { return }
        let edits = trashEdits
        looking = true
        DispatchQueue.global(qos: .userInitiated).async {
            let seen = vault.look()
            let trashed = try? vault.coreTrash?.list() // the core's trash, so a delete from another device shows; nil while it is not open
            Task { @MainActor [weak self] in
                guard let self, self.vault === vault else { return }
                // A delete holds the lock while it waits for the core and for this thread (see OnUI), and what was seen before
                // it ended is out of date: look again in a moment.
                guard self.trashBusy == 0, edits == self.trashEdits, self.ui.disk.try() else {
                    try? await Task.sleep(for: .seconds(1)); self.rescan(foreground: foreground, tries: tries); return
                }
                self.looking = false
                if vault.afterCore(lib) { self.changed() } // the ink the core changed
                let r = vault.rescan(lib, seen, self.open, foreground: foreground)
                let moved = trashed.map { vault.applyCoreTrash(lib, $0) } == true
                self.ui.disk.unlock()
                if r.changed || moved { self.changed() }
                for (was, copy) in r.copies { self.notice = "\"\(was)\" was changed outside the app. Your newest ink is kept in \"\(copy)\"." }
                for f in r.conflicts { self.notice = "\"\(f.name)\" was changed outside the app. Its newest ink is not saved, so it is left as the disk has it." }
                if r.pending && tries < 3 { // a file was being written: look again once it has settled
                    Task { @MainActor [weak self] in try? await Task.sleep(for: .seconds(2.5)); self?.rescan(foreground: foreground, tries: tries + 1) }
                }
            }
        }
    }
}

/// MainActivity.kt's PdfInkAsked: the notes whose PDF handwriting was offered on first open (asked once per note on this
/// device), by when the note was made.
enum PdfInkAsked {
    // shortcut: kept per device by the note's creation time; move it into note.json if notes ever share one.
    private static func key(_ f: NoteFile) -> String { "pdfInkAsked.\(f.created)" }
    static func asked(_ f: NoteFile) -> Bool { UserDefaults.standard.bool(forKey: key(f)) }
    static func mark(_ f: NoteFile) { UserDefaults.standard.set(true, forKey: key(f)) }
}
