// UNTESTED: written on Linux from the gobind headers (Mobile.objc.h) and SyncCore.kt, never compiled or run. Check every
// call against the framework's Swift interface the first time it is built on a Mac.

import Foundation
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

/// This device's sync with its atrium, through the Go core inside the app (core/mobile), as SyncCore.kt. The core scans
/// the notes folder and syncs it; this starts it when the app is in front and stops it when it is not, and keeps what the
/// Settings screen shows. Everything that can block runs off the main thread. Pairing, trash, storage and the rest of
/// SyncCore.kt come later, each with its own screen.
@MainActor
final class CoreBridge: ObservableObject {
    @Published private(set) var status = SyncStatus()
    @Published private(set) var openError: String?
    @Published private(set) var syncing = false

    /// Bumped when the core changed notes on its own (a pull), so the Tabularium can look at the folder again.
    @Published private(set) var changes = 0

    private var core: MobileCore?
    private var folder: URL?
    private var inFront = false // the app is in front, so a core that finishes opening starts at once
    /// The core's calls block (scans, network), so they run here, one at a time, never on the main thread.
    private let queue = DispatchQueue(label: "app.styli.core")
    private let logger = CoreLogger()
    private let keeper = CoreKeeper()
    private lazy var listener = CoreChangeListener { [weak self] in Task { @MainActor [weak self] in self?.changes += 1 } }

    /// The core's version, for Settings, About.
    nonisolated static var version: String { MobileVersion() }

    /// The core's own folder: Application Support/core, never inside the notes folder (it holds this device's key).
    private nonisolated static func configDir() throws -> URL {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
        let dir = support.appendingPathComponent("core", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        // The key must not leave this device in a backup restored elsewhere.
        var v = URLResourceValues(); v.isExcludedFromBackup = true
        var d = dir; try? d.setResourceValues(v)
        return dir
    }

    /// Opens the core on `notes` (closing one open on another folder). Only one core may be at a folder at a time.
    func open(notes: URL) {
        if folder == notes { return } // open, or opening, on this folder already
        close()
        folder = notes
        openError = nil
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
                return c
            }
            Task { @MainActor [weak self] in self?.opened(result, on: notes) }
        }
    }

    private func opened(_ result: Result<MobileCore, Error>, on notes: URL) {
        switch result {
        case .success(let c):
            if folder == notes { core = c; refresh(); if inFront { start() } } else { queue.async { c.close() } } // the folder changed meanwhile
        case .failure(let e):
            if folder == notes { folder = nil; openError = e.localizedDescription }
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

    /// The app changed notes through the core (a conflict settled): the Tabularium looks at the folder again.
    func coreDidChange() { changes += 1 }

    /// Something in the folder changed (the app saved or moved a file): have the core look.
    func rescan() {
        guard let c = core else { return }
        queue.async { c.rescan() }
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

    func close() {
        folder = nil // a core still opening is closed when it arrives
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

// The core's callbacks. gomobile makes a protocol and a class of the same name for each Go interface; Swift imports the
// protocol as `<Name>Protocol`. They are called from the core's own threads.

/// The core's log lines, to the system log.
final class CoreLogger: NSObject, MobileLoggerProtocol {
    func log(_ line: String?) { NSLog("StyliCore: %@", line ?? "") }
}

/// The core heard that notes changed on their own (a pull, a move, a delete), at most about once a second.
final class CoreChangeListener: NSObject, MobileChangeListenerProtocol {
    private let changed: @Sendable () -> Void
    init(_ changed: @escaping @Sendable () -> Void) { self.changed = changed }
    func onChanged() { changed() }
}

/// The app's side of the lock on the notebooks' folders (NotebookLock.kt). The core is locked while it calls these, so
/// they must answer at once and never call the core.
/// TODO: StyliKit's NotebookLock, once the canvas opens notebooks. Until then no notebook is open, so every one is free.
final class CoreKeeper: NSObject, MobileNotebookKeeperProtocol {
    func free(_ dir: String?) -> Bool { true }
    func hold(_ dir: String?) -> Bool { true }
    func release(_ from: String?, to: String?) {}
}

/// How a pairing goes: the six emoji to check, then the end (an empty code means paired). The pairing screen comes later.
final class CorePairListener: NSObject, MobilePairListenerProtocol {
    private let emoji: (String, String) -> Void
    private let finished: (String, String) -> Void
    init(emoji: @escaping (String, String) -> Void, finished: @escaping (String, String) -> Void) { self.emoji = emoji; self.finished = finished }
    func onEmoji(_ chars: String?, names: String?) { emoji(chars ?? "", names ?? "") }
    func onFinished(_ code: String?, message: String?) { finished(code ?? "", message ?? "") }
}
