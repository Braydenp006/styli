// UNTESTED: written on Linux from the gobind headers (Mobile.objc.h) and SyncCore.kt, never compiled or run. Check every
// call against the framework's Swift interface the first time it is built on a Mac.

import Foundation
import Network
import os
import StyliKit
import Stylicore
import UIKit

/// What the Sync settings show about this device's atrium (SyncCore.kt's SyncStatus).
struct SyncStatus: Equatable {
    var paired = false
    var device = ""
    var atrium = ""
    var lastSync = ""
    var error = ""
    var waiting = 0
    var notebooks = false
    var waitingWhy: [String] = []
}

/// How a pairing is going (SyncCore.kt's PairState).
enum PairState: Equatable {
    case idle
    case working
    case emoji(chars: String, names: String)
    case failed(code: String, message: String)
}

/// This device's sync with its atrium, through the Go core inside the app (core/mobile), as SyncCore.kt. The core scans
/// the notes folder and syncs it; this starts it when the app is in front and stops it when it is not, and keeps what the
/// Settings screen shows. Everything that can block runs off the main thread. Storage and the missing notes come later.
@MainActor
final class CoreBridge: ObservableObject {
    @Published private(set) var status = SyncStatus()
    @Published private(set) var openError: String?
    @Published private(set) var syncing = false
    @Published private(set) var pairing = PairState.idle
    /// Names and addresses of atriums found on the network (empty until a search).
    @Published private(set) var found: [(String, String)] = []
    /// True while [search] is looking.
    @Published private(set) var searching = false
    private var pairListener: CorePairListener? // the core holds it only weakly from Swift's side, so it is kept here

    /// Bumped when the core changed notes on its own (a pull), so the Tabularium can look at the folder again.
    @Published private(set) var changes = 0

    @Published private var core: MobileCore? // published so views that read `api` see the core open
    /// The open core, as StyliKit's CoreAPI (SyncCore.kt's paths, cards, search and storage calls), or nil while none is
    /// open. Its calls block: run them off the main thread. Paired or not, ask `paired()` where it matters.
    var api: CoreAPI? { core }
    private var folder: URL?
    private var inFront = false // the app is in front, so a core that finishes opening starts at once
    /// The core's calls block (scans, network), so they run here, one at a time, never on the main thread.
    private let queue = DispatchQueue(label: "app.styli.core")
    /// The core's trash, for the vault (StyliKit's CoreTrash): set on the vault whatever the core's state, it follows it.
    let trash = CoreTrashBridge()
    private let logger = CoreLogger()
    private var keeper = CoreKeeper(nil) // with the open vault's lock; kept here as pairListener is, and for opening the core again
    private lazy var listener = CoreChangeListener { [weak self] in Task { @MainActor [weak self] in self?.changes += 1 } }

    /// The core's version, for Settings, About.
    nonisolated static var version: String { MobileVersion() }
    /// A document under Settings, About: "privacy", "accessibility" or "licences".
    nonisolated static func legal(_ name: String) -> String { MobileLegal(name) }
    /// What VoiceOver says for page n of count of a handwritten note, from its converted Markdown.
    nonisolated static func pageDescription(_ md: String, _ n: Int, _ count: Int) -> String { MobilePageDescription(md, n, count) }

    /// The core's Mobile.importNotes (ImportNotes.kt): brings in the file copied to `path` (a Notability .note, a Samsung
    /// Notes .sdocx, or a .zip of them; `name` is its own name) as notebooks in `notesDir`/Imported, and answers JSON. It
    /// needs no open core, so it works before pairing. Blocks: StyliKit's NoteImport.bringIn calls it off the main thread.
    /// Throws the core's sentence to show (gomobile puts the Go error's text in the NSError's description).
    nonisolated static func importNotes(_ path: String, _ name: String, _ notesDir: String) throws -> String {
        var err: NSError?
        let json = MobileImportNotes(path, name, notesDir, &err) // a C function: the error comes back through the pointer
        if let err { throw err }
        return json
    }

    /// The core's Mobile.importNotesInto: importNotes into `destDir`, a folder inside `notesDir` (the plus button's Import files).
    nonisolated static func importNotesInto(_ path: String, _ name: String, _ notesDir: String, _ destDir: String) throws -> String {
        var err: NSError?
        let json = MobileImportNotesInto(path, name, notesDir, destDir, &err)
        if let err { throw err }
        return json
    }

    /// The core's Mobile.pdfInk (ImportNotes.kt, addPdfEditable): how many strokes of handwriting the PDF at `path` holds
    /// that can be made editable; 0 when it has none or can't be read. Blocks.
    nonisolated static func pdfInk(_ path: String) -> Int {
        var n = 0
        var err: NSError?
        guard MobilePdfInk(path, &n, &err), err == nil else { return 0 }
        return n
    }

    /// The core's Mobile.importPdfEditable (ImportNotes.kt, addPdfEditable): makes a notebook in `destDir` of the PDF at
    /// `path` with its handwriting as strokes (the PDF kept as it is), and answers JSON with its title. Blocks. Throws the
    /// core's sentence to show. `preset` is the atrium's PDF preset chosen ("" none), kept in its note.json.
    nonisolated static func importPdfEditable(_ path: String, _ name: String, _ destDir: String, _ preset: String) throws -> String {
        var err: NSError?
        let json = MobileImportPdfEditable(path, name, destDir, preset, &err)
        if let err { throw err }
        return json
    }

    /// The core's Mobile.liftPdf (MainActivity.kt, makePdfInkEditable): the handwriting found in the PDF at `path`, page by
    /// page, as JSON (see LiftedStroke.pages); with `cleanOut` not empty, the PDF without it is written there. Blocks.
    nonisolated static func liftPdf(_ path: String, _ cleanOut: String) throws -> String {
        var err: NSError?
        let json = MobileLiftPdf(path, cleanOut, &err)
        if let err { throw err }
        return json
    }

    /// The core's Mobile.findNoteFolders (ImportNotes.kt): looks inside `root`, down `depth` levels, for folders of notes
    /// from other apps that could come into `notesDir`/Imported, and answers JSON. Apps cannot see each other's folders on
    /// iOS, so the person picks one in Files and this looks inside it. Needs no open core, so it works before pairing.
    /// Blocks: StyliKit's FolderImport calls it off the main thread. Throws the core's sentence to show.
    nonisolated static func findNoteFolders(_ root: String, _ depth: Int, _ notesDir: String) throws -> String {
        var err: NSError?
        let json = MobileFindNoteFolders(root, depth, notesDir, &err) // a C function: the error comes back through the pointer
        if let err { throw err }
        return json
    }

    /// The core's Mobile.tourFirstNotes: the folder and notes the tour's first step becomes, as JSON. Needs no open core.
    nonisolated static func tourFirstNotes(_ typed: String) throws -> String {
        var err: NSError?
        let json = MobileTourFirstNotes(typed, &err) // a C function: the error comes back through the pointer
        if let err { throw err }
        return json
    }

    /// The core's Mobile.importNoteFolder (ImportNotes.kt): brings in `src`, a note folder found by findNoteFolders inside
    /// the folder picked in Files, as notebooks in `notesDir`/Imported, and answers JSON. Apps cannot see each other's
    /// folders on iOS, so the person picks one in Files. Needs no open core. Blocks. Throws the core's sentence to show.
    nonisolated static func importNoteFolder(_ src: String, _ notesDir: String) throws -> String {
        var err: NSError?
        let json = MobileImportNoteFolder(src, notesDir, &err) // a C function: the error comes back through the pointer
        if let err { throw err }
        return json
    }

    /// The core's own folder: Application Support/core, never inside the notes folder (it holds this device's key).
    nonisolated static func configDir() throws -> URL { // also read by Notify.check
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        let dir = support.appendingPathComponent("core", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        // The key must not leave this device in a backup restored elsewhere.
        var v = URLResourceValues(); v.isExcludedFromBackup = true
        var d = dir; try? d.setResourceValues(v)
        return dir
    }

    /// Opens the core on `notes` (closing one open on another folder). Only one core may be at a folder at a time. `lock` is
    /// the vault's on that folder; nil when the core was only closed for a while, and the vault is still the same.
    func open(notes: URL, lock: NotebookLock? = nil) {
        if folder == notes { return } // open, or opening, on this folder already
        close()
        folder = notes
        if let lock { keeper = CoreKeeper(lock) }
        openError = nil
        Notify.rememberNotes(notes)
        let name = String(UIDevice.current.name.unicodeScalars.filter { !CharacterSet.controlCharacters.contains($0) }.prefix(100))
        let device = name.trimmingCharacters(in: .whitespaces).isEmpty ? UIDevice.current.model : name
        let logger = self.logger, keeper = self.keeper, listener = self.listener
        queue.async {
            let result = Result<MobileCore, Error> {
                let config = try Self.configDir()
                var err: NSError?
                // A C function, so the error comes back through the pointer rather than as a throw.
                guard let c = MobileOpen(notes.path, config.path, device, logger, keeper, &err) else {
                    throw err ?? NSError(domain: "styli", code: 1, userInfo: [NSLocalizedDescriptionKey: "could not open the sync core"])
                }
                c.setChangeListener(listener)
                c.setNativeAIRunner(LocalLlamaEngine())
                c.setSpeakerEmbedder(VoiceEmbedder())
                return c
            }
            Task { @MainActor [weak self] in self?.opened(result, on: notes) }
        }
    }

    private func opened(_ result: Result<MobileCore, Error>, on notes: URL) {
        switch result {
        case .success(let c):
            if folder == notes { core = c; trash.set(c, nil); refresh(); if inFront { start() } } else { queue.async { c.close() } } // the folder changed meanwhile
        case .failure(let e):
            if folder == notes { folder = nil; openError = e.localizedDescription; trash.set(nil, e.localizedDescription) }
        }
    }

    /// The app came to the front: scan and sync.
    func start() {
        inFront = true
        guard let c = core else { return }
        queue.async { c.start() }
    }

    /// The app left the front: stop the core (a pass cut off halfway is finished by the next one). iOS is asked to keep the
    /// app awake until the core has stopped, so it is not suspended halfway.
    func stop() {
        inFront = false
        guard let c = core else { return }
        var task = UIBackgroundTaskIdentifier.invalid
        task = UIApplication.shared.beginBackgroundTask { UIApplication.shared.endBackgroundTask(task) }
        let id = task
        queue.async {
            c.stop()
            Task { @MainActor in UIApplication.shared.endBackgroundTask(id) }
        }
    }

    /// Runs `body` with the core on its queue (the conflict screen's calls, SyncCore.kt's `asked`), off the main thread.
    /// Throws, in words for the person, when the core is not open yet or refused.
    func call<T>(_ body: @escaping (MobileCore) throws -> T) async throws -> T {
        guard let c = core else { throw NSError(domain: "styli", code: 2, userInfo: [NSLocalizedDescriptionKey: openError ?? "sync is still starting; try again in a moment"]) }
        return try await withCheckedThrowingContinuation { k in queue.async { k.resume(with: Result { try body(c) }) } }
    }

    /// [call] for work that takes a while (an AI writing a note up): beside the queue, so nothing else waits for it.
    func callSlow<T>(_ body: @escaping (MobileCore) throws -> T) async throws -> T {
        guard let c = core else { throw NSError(domain: "styli", code: 2, userInfo: [NSLocalizedDescriptionKey: openError ?? "sync is still starting; try again in a moment"]) }
        return try await withCheckedThrowingContinuation { k in DispatchQueue.global(qos: .userInitiated).async { k.resume(with: Result { try body(c) }) } }
    }

    /// Waits while the core is still opening, at the app's start.
    func opened() async {
        while core == nil, openError == nil, folder != nil { try? await Task.sleep(for: .milliseconds(50)) }
    }

    // ---- Missing notes (SyncCore.kt's missing, getBack, deleteMissing; see core/mobile/missing.go) ----

    /// The notes whose files were all removed from the notes folder outside the app; empty when not paired.
    func missing() async throws -> [MissingNote] {
        try await call { c in c.paired() ? try parseMissing(try c.missingJSON()) : [] }
    }

    /// Brings a missing note back from the atrium, on the sync this starts. Throws the core's sentence when it cannot.
    func getBack(_ id: String) async throws {
        try await call { c in try c.getBack(id) }
        coreDidChange()
    }

    /// Deletes a missing note everywhere (to the trash, as every delete). Throws the core's sentence when it cannot.
    func deleteMissing(_ id: String) async throws {
        try await call { c in try c.deleteMissing(id) }
        coreDidChange()
    }

    /// The app changed notes through the core (a conflict settled): the Tabularium looks at the folder again.
    func coreDidChange() { changes += 1 }

    /// Something in the folder changed (the app saved or moved a file): have the core look.
    func rescan() {
        guard let c = core else { return }
        queue.async { c.rescan() }
    }

    /// The app let a notebook go: what waited for it can come.
    func notebookClosed() {
        guard let c = core else { return }
        queue.async { c.notebookClosed() }
    }

    /// Reads the core's status into `status`.
    func refresh() {
        guard let c = core else { return }
        queue.async {
            let s = Self.parse(c.status())
            Task { @MainActor [weak self] in if let s { self?.status = s } }
        }
    }

    /// One sync pass now. Returns what went wrong, or nil.
    func syncNow() async -> String? {
        guard let c = core else { return "the sync core is not open" }
        syncing = true
        defer { syncing = false; refresh() }
        return await withCheckedContinuation { (k: CheckedContinuation<String?, Never>) in
            queue.async {
                do { try c.syncNow(); k.resume(returning: nil) } catch { k.resume(returning: error.localizedDescription) }
            }
        }
    }

    // ---- Pairing (SyncCore.kt) ----

    /// Looks for atriums on the network for two seconds. On iOS the core's own look (FindAtriums) needs Apple's multicast
    /// entitlement, so Apple's Bonjour browser looks instead (docs/APPLE.md); the core still does the pairing.
    func search() async {
        searching = true
        defer { searching = false }
        found = await AtriumBrowser.find(seconds: 2)
    }

    /// How the magic words being typed read so far: see StyliKit's WordReading. Quick, so it runs as they are typed.
    func readWords(_ words: String) -> WordReading { (try? WordReading.parse(MobileReadWords(words))) ?? WordReading.EMPTY }

    /// Starts pairing; `typed` says the address was typed rather than found. Progress shows in `pairing`.
    func pair(_ addr: String, _ words: String, _ typed: Bool) {
        guard let c = core else { return }
        pairing = .working
        let listener = CorePairListener(
            emoji: { chars, names in Task { @MainActor [weak self] in self?.pairing = .emoji(chars: chars, names: names) } },
            finished: { code, message in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    self.pairing = code.isEmpty ? .idle : .failed(code: code, message: message)
                    self.refresh()
                    if code.isEmpty { GettingStarted.shared.complete(.pair); self.start() }
                }
            })
        pairListener = listener
        queue.async {
            do { try c.pair(addr, words: words, typed: typed, l: listener) } catch {
                let message = error.localizedDescription
                Task { @MainActor [weak self] in self?.pairing = .failed(code: "error", message: message.isEmpty ? "could not start pairing" : message) }
            }
        }
    }

    func confirmEmoji(_ match: Bool) {
        guard let c = core else { return }
        queue.async { c.confirmEmoji(match) }
        pairing = .working
    }

    func dismissFailure() { if case .failed = pairing { pairing = .idle } }

    // ---- Moving the atrium, and replacing one that is gone (AtriumMove.kt, SyncCore.kt) ----

    /// Whether the atrium is moving, and a new atrium to follow.
    func atriumMove() async -> AtriumMove {
        guard let c = core else { return .NONE }
        return await withCheckedContinuation { (k: CheckedContinuation<AtriumMove, Never>) in queue.async { k.resume(returning: AtriumMove.parse(c.status())) } }
    }

    /// Follows the new atrium another device confirmed, after the person's tap. Returns what went wrong, or nil.
    func followMovedAtrium() async -> String? {
        guard let c = core else { return "the sync core is not open" }
        defer { refresh() }
        return await withCheckedContinuation { (k: CheckedContinuation<String?, Never>) in
            queue.async {
                do { try c.followMovedAtrium(); k.resume(returning: nil) } catch {
                    let m = error.localizedDescription
                    k.resume(returning: m.isEmpty ? "could not follow it" : m)
                }
            }
        }
    }

    /// Confirms, from this paired device, a new atrium that replaces a lost one, with its words; then follows it. Progress
    /// shows in `pairing`, as when pairing (the emoji are compared after).
    func confirmAtrium(_ addr: String, _ words: String, _ typed: Bool) {
        guard let c = core else { return }
        pairing = .working
        let listener = CorePairListener(
            emoji: { chars, names in Task { @MainActor [weak self] in self?.pairing = .emoji(chars: chars, names: names) } },
            finished: { code, message in
                Task { @MainActor [weak self] in
                    guard let self else { return }
                    self.pairing = code.isEmpty ? .idle : .failed(code: code, message: message)
                    self.refresh()
                }
            })
        pairListener = listener
        queue.async {
            do { try c.confirmAtrium(addr, words: words, typed: typed, l: listener) } catch {
                let message = error.localizedDescription
                Task { @MainActor [weak self] in self?.pairing = .failed(code: "error", message: message.isEmpty ? "could not start" : message) }
            }
        }
    }

    /// Stops a confirmation or pairing that is under way.
    func cancelPairing() {
        if let c = core { queue.async { c.cancelPair() } }
        pairing = .idle
    }

    /// After "revoked_key": make this device a new key (the old one is kept aside). Returns what went wrong, or nil.
    func newKey() async -> String? {
        guard let c = core else { return nil }
        return await withCheckedContinuation { (k: CheckedContinuation<String?, Never>) in
            queue.async {
                do { try c.newKey(); k.resume(returning: nil) } catch { k.resume(returning: error.localizedDescription) }
            }
        }
    }

    /// Saves the pairing setup step's choices (what this device keeps, the room for opened notes) once paired, keeping the
    /// rest of the storage settings (StyliKit's setupStorage). Returns what went wrong, or nil.
    func applySetup(_ choice: StorageChoice, _ roomMb: Int) async -> String? {
        guard let c = core else { return "the sync core is not open" }
        return await withCheckedContinuation { (k: CheckedContinuation<String?, Never>) in
            queue.async {
                do {
                    if let js = try setupStorage(try c.storageJSON(), choice, roomMb) { try c.setStorage(js) }
                    k.resume(returning: nil)
                } catch { k.resume(returning: error.localizedDescription) }
            }
        }
    }

    /// The atrium's side of pairing a new device from this one (StyliKit's OtherPairing): step "" for how it stands, or
    /// "open", "approve" or "cancel". Throws the core's sentence; one starting with OtherPairing.NOT_ALLOWED means this
    /// device may not, and the section stays hidden.
    func pairOther(_ step: String) async throws -> OtherPairing {
        guard let c = core else { throw NSError(domain: "Styli", code: 1, userInfo: [NSLocalizedDescriptionKey: "the sync core is not open"]) }
        return try await withCheckedThrowingContinuation { (k: CheckedContinuation<OtherPairing, Error>) in
            queue.async {
                do { k.resume(returning: OtherPairing.parse(try c.pairOther(step))) } catch { k.resume(throwing: error) }
            }
        }
    }

    func close() {
        folder = nil // a core still opening is closed when it arrives
        trash.set(nil, nil)
        guard let c = core else { return }
        core = nil
        status = SyncStatus()
        queue.async { c.stop(); c.close() }
    }

    /// The core's status JSON: {"paired","device","atrium","last_sync","error","waiting":[{"path","reason"}],"notebooks"}.
    nonisolated static func parse(_ json: String) -> SyncStatus? {
        guard let data = json.data(using: .utf8), let o = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else { return nil }
        let waiting = (o["waiting"] as? [[String: Any]]) ?? []
        return SyncStatus(
            paired: o["paired"] as? Bool ?? false, device: o["device"] as? String ?? "", atrium: o["atrium"] as? String ?? "",
            lastSync: o["last_sync"] as? String ?? "", error: o["error"] as? String ?? "", waiting: waiting.count,
            notebooks: o["notebooks"] as? Bool ?? false,
            waitingWhy: waiting.map { "\($0["path"] as? String ?? ""): \($0["reason"] as? String ?? "")" })
    }
}

/// The Go core as StyliKit sees it: every CoreAPI method is one of the core's own (core/mobile), as gomobile names it.
extension MobileCore: @retroactive CoreAPI {} // the throwing forms it needs are in CoreThrows.swift

// The core's callbacks. gomobile makes a protocol and a class of the same name for each Go interface; Swift imports the
// protocol as `<Name>Protocol`. They are called from the core's own threads.

/// The core's log lines, to the system log. They can name notes, folders and the atrium's address, so they are
/// marked private: Console and a sysdiagnose show them redacted unless the phone is set up for debugging.
final class CoreLogger: NSObject, MobileLoggerProtocol {
    private static let logger = Logger(subsystem: "app.styli.ink", category: "core")
    func log(_ line: String?) { Self.logger.log("StyliCore: \(line ?? "", privacy: .private)") }
}

/// The core heard that notes changed on their own (a pull, a move, a delete), at most about once a second.
final class CoreChangeListener: NSObject, MobileChangeListenerProtocol {
    private let changed: @Sendable () -> Void
    init(_ changed: @escaping @Sendable () -> Void) { self.changed = changed }
    func onChanged() { changed() }
}

/// The app's side of the lock on the notebooks' folders (NotebookLock.kt). The core is locked while it calls these, so
/// they must answer at once and never call the core. With no lock to ask, no notebook is given. The library follows what
/// the core did once a second (LibraryModel.autosave), so a release needs no signal of its own.
final class CoreKeeper: NSObject, MobileNotebookKeeperProtocol {
    private let lock: NotebookLock?
    init(_ lock: NotebookLock?) { self.lock = lock }
    func free(_ dir: String?) -> Bool { lock?.free(dir ?? "") ?? false }
    func hold(_ dir: String?) -> Bool { lock?.hold(dir ?? "") ?? false }
    func release(_ from: String?, to: String?) { lock?.release(from ?? "", to ?? "") }
}

/// How a pairing goes: the six emoji to check, then the end (an empty code means paired). Settings, Sync shows it.
final class CorePairListener: NSObject, MobilePairListenerProtocol {
    private let emoji: (String, String) -> Void
    private let finished: (String, String) -> Void
    init(emoji: @escaping (String, String) -> Void, finished: @escaping (String, String) -> Void) { self.emoji = emoji; self.finished = finished }
    func onEmoji(_ chars: String?, names: String?) { emoji(chars ?? "", names ?? "") }
    func onFinished(_ code: String?, message: String?) { finished(code ?? "", message ?? "") }
}

/// Finds atriums with Apple's Bonjour browser (the `_styli._tcp` service they advertise), as the core's FindAtriums does
/// with its own mDNS: name and "host:port" for each. Finding one grants no trust: pairing still needs the words.
enum AtriumBrowser {
    static func find(seconds: Double) async -> [(String, String)] {
        await withCheckedContinuation { (k: CheckedContinuation<[(String, String)], Never>) in
            let q = DispatchQueue(label: "app.styli.browse") // every handler below runs here, one at a time
            let browser = NWBrowser(for: .bonjour(type: "_styli._tcp", domain: nil), using: .tcp)
            var results: [NWBrowser.Result] = []
            browser.browseResultsChangedHandler = { r, _ in results = Array(r) }
            browser.start(queue: q)
            q.asyncAfter(deadline: .now() + seconds) {
                browser.cancel()
                var out: [(String, String)] = []
                let group = DispatchGroup()
                for r in results {
                    guard case let .service(name, _, _, _) = r.endpoint else { continue }
                    group.enter()
                    resolve(r.endpoint, q) { addr in
                        if let addr { out.append((name, addr)) }
                        group.leave()
                    }
                }
                group.notify(queue: q) { k.resume(returning: out) }
            }
        }
    }

    /// The service's IPv4 address and port. Bonjour on iOS has no plain resolve in Network.framework, so a connection is
    /// opened and closed again as soon as it knows where it went. nil if it does not get there within two seconds.
    private static func resolve(_ e: NWEndpoint, _ q: DispatchQueue, _ done: @escaping (String?) -> Void) {
        let params = NWParameters.tcp
        (params.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options)?.version = .v4
        let c = NWConnection(to: e, using: params)
        var finished = false
        func finish(_ addr: String?) {
            if finished { return }
            finished = true
            c.cancel()
            done(addr)
        }
        c.stateUpdateHandler = { state in
            switch state {
            case .ready:
                guard case let .hostPort(host, port)? = c.currentPath?.remoteEndpoint else { finish(nil); return }
                switch host {
                case .ipv4(let a): finish("\(String("\(a)".prefix { $0 != "%" })):\(port.rawValue)")
                case .ipv6(let a): finish("[\(String("\(a)".prefix { $0 != "%" }))]:\(port.rawValue)")
                case .name(let n, _): finish("\(n):\(port.rawValue)")
                @unknown default: finish(nil)
                }
            case .failed, .cancelled: finish(nil)
            default: break
            }
        }
        c.start(queue: q)
        q.asyncAfter(deadline: .now() + 2) { finish(nil) }
    }
}
