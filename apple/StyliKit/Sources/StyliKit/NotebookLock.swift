import Foundation

/// Keeps the app and the sync core out of each other's way in the notebooks' folders, which both write in (see vault.Keeper
/// in the core). The core asks for a folder before it changes one, and is told no while the app uses it; the app leaves a
/// folder alone from the core's yes until it has caught up with what the core did there ([Vault.afterCore]).
///
/// Everything that decides is short and runs under this object's own monitor, so neither side waits for the other's work.
/// The app's own changes to folders are made holding it too (`lock.synchronized { }`), and must not call the core meanwhile.
public final class NotebookLock {
    /// What the core did in two folders: the first changed, or moved to the second, or is gone (the disk says which).
    public final class Done {
        public let from: URL?
        public let to: URL?
        public init(_ from: URL?, _ to: URL?) { self.from = from; self.to = to }
    }

    private let root: URL
    private var opened: [NoteFile] = [] // on the screen (an identity set)
    private var saving: [NoteFile] = [] // closed or just made, and not known to be on disk yet (an identity set)
    private var core = Set<URL>() // the core is changing these now
    private var done: [Done] = [] // it is finished with these, and the app has not caught up
    private var isShut = false // Kotlin's `shut`, renamed beside the function of that name

    // Java's object monitor: reentrant, with wait and notifyAll. Swift has no such lock, so it is built on an NSCondition.
    private let cond = NSCondition()
    private var owner: pthread_t?
    private var depth = 0

    public init(_ root: URL) { self.root = root }

    /// Runs [body] holding this object's monitor (Kotlin's `synchronized(lock)`); the same thread may take it again inside.
    public func synchronized<T>(_ body: () throws -> T) rethrows -> T {
        enter(); defer { exit() }
        return try body()
    }

    private func enter() {
        cond.lock()
        let me = pthread_self()
        while let o = owner, pthread_equal(o, me) == 0 { cond.wait() }
        owner = me; depth += 1
        cond.unlock()
    }

    private func exit() {
        cond.lock()
        depth -= 1
        if depth == 0 { owner = nil; cond.broadcast() }
        cond.unlock()
    }

    /// Object.wait(ms) under the monitor: lets go of it while waiting, and takes it back (at the same depth) after.
    private func waitMonitor(_ ms: Int) {
        cond.lock()
        let held = depth
        owner = nil; depth = 0; cond.broadcast()
        _ = cond.wait(until: Date().addingTimeInterval(Double(ms) / 1000))
        let me = pthread_self()
        while owner != nil { cond.wait() }
        owner = me; depth = held
        cond.unlock()
    }

    private func notifyAll() { cond.lock(); cond.broadcast(); cond.unlock() }

    private func file(_ dir: String) -> URL { root.child(dir) }

    private func has(_ list: [NoteFile], _ f: NoteFile) -> Bool { list.contains { $0 === f } }

    // ---- The core's side (any thread) ----

    public func free(_ dir: String) -> Bool {
        synchronized { let d = file(dir).path; return !isShut && !(opened + saving).contains { $0.disk?.path == d } } // as text, so an accent spelled another way on disk still matches
    }

    public func hold(_ dir: String) -> Bool {
        synchronized { let ok = free(dir); if ok { core.insert(file(dir)) }; return ok }
    }

    public func release(_ from: String, _ to: String) {
        synchronized {
            let d = Done(from.isEmpty ? nil : file(from), to.isEmpty ? nil : file(to))
            [d.from, d.to].compactMap { $0 }.forEach { core.remove($0) }
            done.append(d)
            notifyAll()
        }
    }

    /// The screen is going away: the core gets no more folders, and what it is doing now is waited for (it needs nothing from the app).
    public func shut() {
        synchronized {
            isShut = true
            let end = Int(Date().timeIntervalSince1970 * 1000) + 3000
            while !core.isEmpty && Int(Date().timeIntervalSince1970 * 1000) < end { waitMonitor(100) }
        }
    }

    // ---- The app's side (UI thread) ----

    /// The app starts using [f]. False if the core has its folder: try again in a moment.
    public func use(_ f: NoteFile) -> Bool {
        synchronized {
            if let d = f.disk, held(d) { return false }
            if !has(opened, f) { opened.append(f) }
            return true
        }
    }

    public func isOpen(_ f: NoteFile) -> Bool { synchronized { has(opened, f) } }

    /// [f] is off the screen; the core can have it once it is saved.
    public func leave(_ f: NoteFile) {
        synchronized {
            if has(opened, f) { opened.removeAll { $0 === f }; if !has(saving, f) { saving.append(f) } }
        }
    }

    /// [f] was just made, and its pages are not on disk yet.
    public func made(_ f: NoteFile) { synchronized { if !has(saving, f) { saving.append(f) } } }

    /// Lets go of the notes that are [saved]. True if there was one.
    public func letGo(_ saved: (NoteFile) -> Bool) -> Bool {
        synchronized {
            let before = saving.count
            saving.removeAll { f in !has(opened, f) && saved(f) }
            return saving.count != before
        }
    }

    /// True if the core has [dir] or a folder inside it.
    public func held(_ dir: URL) -> Bool {
        synchronized { (Array(core) + done.flatMap { [$0.from, $0.to].compactMap { $0 } }).contains { startsWith($0, dir) } }
    }

    /// Throws, in plain words, if the core has one of [dirs] or a folder inside. Call it under the monitor, and make the change there.
    public func check(_ dirs: URL?...) throws {
        try synchronized {
            if dirs.contains(where: { $0 != nil && held($0!) }) { throw ModelError.io("it is being synced; try again in a moment") }
        }
    }

    /// True if the app has something to catch up with.
    public var waiting: Bool { synchronized { !done.isEmpty } }

    /// Runs [follow] for each thing the core has finished, under the monitor; one it returns false for is kept for next time.
    public func catchUp(_ follow: (Done) -> Bool) {
        synchronized {
            for d in done {
                if let f = d.from, core.contains(f) { continue } // it is there again
                if let t = d.to, core.contains(t) { continue }
                if follow(d) { done.removeAll { $0 === d } }
            }
        }
    }

    /// Java's File.startsWith: [a] is [b] or inside it, by whole path names.
    private func startsWith(_ a: URL, _ b: URL) -> Bool {
        let x = a.pathComponents, y = b.pathComponents
        return x.count >= y.count && Array(x.prefix(y.count)) == y
    }
}

