import XCTest
@testable import StyliKit

/// Kotlin's AtomicBoolean / AtomicInteger, for the threads below.
private final class Atomic<T> {
    private let l = NSLock(); private var v: T
    init(_ v: T) { self.v = v }
    func get() -> T { l.lock(); defer { l.unlock() }; return v }
    func set(_ x: T) { l.lock(); v = x; l.unlock() }
    func update(_ f: (inout T) -> Void) { l.lock(); f(&v); l.unlock() }
}
/// Kotlin's thread { }: starts at once; join waits for it.
private final class Joinable {
    private let done = DispatchSemaphore(value: 0)
    init(_ body: @escaping () -> Void) { let d = done; Thread { body(); d.signal() }.start() }
    func join() { done.wait() }
}

// The app and the sync core both write in the notebooks' folders: one never does while the other has the folder.
final class NotebookLockTest: XCTestCase {
    private var dir: URL!
    private var v: Vault!
    private var lib: Library!
    private var f: Folder!
    private var n: NoteFile!
    private var now = 1_000
    private func tick() -> Int { now += 1; return now - 1 }

    override func setUpWithError() throws {
        dir = makeTempDir("lock")
        let made = Vault(dir, clock: { self.tick() })
        do { let l = made.load(); ink(try l.newFile(try l.newFolder("F"), "N")); _ = try l.newFolder("G"); XCTAssertTrue(made.save(l).isEmpty) }
        v = Vault(dir, clock: { self.tick() }); v.settleMs = -1
        lib = v.load()
        f = try lib.root.folders.filter { $0.name == "F" }.single; n = try f.files.single
    }
    override func tearDown() { _ = dir.deleteRecursively() }

    @discardableResult private func ink(_ x: NoteFile, _ k: Int = 1) -> Item { x.notebook!.current.add(.pen, BLACK, 40, [Pt(Float(k), Float(k), 0, 0.5), Pt(Float(k) + 4, Float(k) + 4, 10, 0.5)]) }
    private func snapshot() -> [String: Data] { Dictionary(uniqueKeysWithValues: dir.walkTopDown().filter { $0.isFileOnDisk && !$0.path.contains(".styli") }.map { ($0.path, $0.bytes) }) }
    private func settled() { _ = v.autosave(lib, nil); _ = v.flush(); _ = v.autosave(lib, nil) }

    func testTheCoreIsRefusedWhileANoteIsOpenAndUntilItIsSaved() {
        XCTAssertTrue(v.lock.use(n))
        XCTAssertFalse(v.lock.hold("F/N.ink")); XCTAssertFalse(v.lock.free("F/N.ink"))
        XCTAssertTrue(v.lock.hold("G/Other.ink"))
        let gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() } // the disk is slow
        ink(n, 9); _ = v.autosave(lib, n)
        v.lock.leave(n)
        _ = v.autosave(lib, nil)
        XCTAssertFalse(v.lock.hold("F/N.ink")) // closed, and the stroke is still on its way
        gate.countDown(); _ = v.flush()
        var told = 0; v.onLetGo = { told += 1 }
        settled()
        XCTAssertEqual(1, told)
        XCTAssertTrue(v.lock.hold("F/N.ink"))
    }

    func testAnAccentSpelledTheOtherWayIsTheSameNote() throws { // Apple's disk can spell é as e and an accent, and the core reads its names from there
        let c = try lib.newFile(f, "Caf\u{E9}"); settled()
        XCTAssertTrue(v.lock.use(c))
        XCTAssertFalse(v.lock.hold("F/Cafe\u{301}.ink")); XCTAssertFalse(v.lock.free("F/Cafe\u{301}.ink"))
        v.lock.leave(c); settled()
        XCTAssertTrue(v.lock.hold("F/Cafe\u{301}.ink")); XCTAssertFalse(v.lock.use(c))
    }

    // Drawn on while away from the atrium, with another device's page arriving as the note is still open: the core waits, is told
    // when the note is closed and saved, and then has both.
    func testAnOfflineStrokeIsOnDiskBeforeAWaitingPullIsLetIn() throws {
        let page = try file(dir, "F/N.ink").listFiles()!.filter { $0.lastPathComponent.hasPrefix("page-") }.single
        var pulled: Data?
        v.onLetGo = { [v] in if v!.lock.hold("F/N.ink") { pulled = page.bytes; v!.lock.release("F/N.ink", "") } } // as CoreBridge.notebookClosed has the core try again
        XCTAssertTrue(v.lock.use(n))
        let before = page.bytes
        ink(n, 9); _ = v.autosave(lib, n); _ = v.flush(); _ = v.autosave(lib, n)
        XCTAssertFalse(v.lock.hold("F/N.ink")) // the pull arrives: saved, but still open
        XCTAssertNil(pulled)
        ink(n, 20)
        v.lock.leave(n); settled()
        XCTAssertGreaterThan(try XCTUnwrap(pulled).count, before.count)
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertTrue(v.attachPages(n, n.disk!, try v.readPages(n.disk!)))
        XCTAssertEqual(3, n.notebook!.current.items.count)
    }

    func testANewNoteIsNotGivenBeforeItsPagesAreWritten() throws {
        let gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() }
        _ = try lib.newFile(f, "New")
        XCTAssertFalse(v.lock.hold("F/New.ink"))
        _ = v.autosave(lib, nil)
        XCTAssertFalse(v.lock.hold("F/New.ink"))
        gate.countDown(); _ = v.flush(); settled()
        XCTAssertTrue(v.lock.hold("F/New.ink"))
    }

    func testAPdfBeingCopiedIsNotGiven() throws {
        let p = try lib.newPdf(f, "P", [(100, 100)]); p.loadError = "it is still being copied"
        settled()
        XCTAssertFalse(v.lock.hold("F/P.ink"))
        p.loadError = nil
        settled()
        XCTAssertTrue(v.lock.hold("F/P.ink"))
    }

    func testWhileTheCoreHasItTheAppWritesNothingThere() throws {
        XCTAssertTrue(v.lock.hold("F/N.ink"))
        let before = snapshot()
        XCTAssertFalse(v.lock.use(n))
        let (lib, f, n, v) = (self.lib!, self.f!, self.n!, self.v!)
        let changes: [() throws -> Void] = [
            { try lib.renameFile(f, n, "M") }, { try lib.moveFile(f, n, lib.root) }, { try lib.delete(f, n) },
            { try lib.renameFolder(f, "H") }, { _ = try lib.moveFolder(f, try lib.root.folders.filter { $0.name == "G" }.single) }, { try lib.deleteFolder(f) },
            { try v.writeCover(n, CoverPage.blank()) }, { try v.removeCover(n) },
        ]
        for change in changes { XCTAssertThrowsError(try change()) { XCTAssertTrue(isIo($0), "\($0)") } }
        n.pinned = true
        XCTAssertEqual([String](), v.autosave(lib, nil))
        XCTAssertEqual(before, snapshot())
        XCTAssertEqual("N", n.name); XCTAssertTrue(try f.files.single === n); XCTAssertEqual("F", f.name)
        v.lock.release("F/N.ink", "")
        XCTAssertFalse(v.lock.use(n)) // the app has not caught up yet
        _ = v.autosave(lib, nil)
        XCTAssertEqual(before, snapshot())
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertTrue(v.lock.use(n)); XCTAssertTrue(n.pinned)
        _ = v.autosave(lib, nil)
        XCTAssertEqual(true, try MiniJson.parse(file(dir, "F/N.ink/file.json").text)["pinned"] as? Bool)
    }

    func testANameTheCoreIsAboutToMakeIsNotTaken() {
        XCTAssertTrue(v.lock.hold("F/New.ink"))
        XCTAssertThrowsError(try lib.newFile(f, "New")) { XCTAssertTrue(isIo($0)) }
        XCTAssertFalse(file(dir, "F/New.ink").exists)
    }

    func testWhatTheCoreChangedIsReadAgain() throws {
        XCTAssertEqual(1, n.notebook!.current.items.count)
        // Another device's page with two strokes, as a pull would write it.
        let other = makeTempDir("other")
        do {
            defer { _ = other.deleteRecursively() }
            _ = other.deleteRecursively(); try FileManager.default.copyItem(atPath: dir.path, toPath: other.path) // copyRecursively(overwrite = true) into an empty folder
            let v2 = Vault(other, clock: { self.tick() }); let l2 = v2.load()
            ink(try l2.root.folders.filter { $0.name == "F" }.single.files.single, 7); XCTAssertTrue(v2.save(l2).isEmpty)
            XCTAssertTrue(v.lock.hold("F/N.ink"))
            let target = file(dir, "F/N.ink")
            for src in file(other, "F/N.ink").walkTopDown() where src.isFileOnDisk { // copyRecursively(overwrite = true)
                let dst = target.child(src.relative(to: file(other, "F/N.ink"))); _ = dst.parentDir.mkdirs(); _ = dst.delete()
                try FileManager.default.copyItem(atPath: src.path, toPath: dst.path)
            }
            v.lock.release("F/N.ink", "")
        }
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertNil(n.notebook)
        XCTAssertTrue(v.attachPages(n, n.disk!, try v.readPages(n.disk!)))
        XCTAssertEqual(2, n.notebook!.current.items.count)
        XCTAssertNil(v.autosave(lib, nil)) // nothing of it is a change to write
        XCTAssertFalse(v.afterCore(lib))
    }

    func testAReadBegunBeforeIsNotHandedOver() throws {
        let pages = try v.readPages(n.disk!); let stamp = n.stamp
        _ = v.lock.hold("F/N.ink"); v.lock.release("F/N.ink", ""); _ = v.afterCore(lib)
        XCTAssertFalse(v.attachPages(n, n.disk!, pages, stamp))
    }

    func testWhatTheCoreMovedGoesAlong() throws {
        XCTAssertTrue(v.lock.hold("F/N.ink")); XCTAssertTrue(v.lock.hold("G/N.ink"))
        XCTAssertTrue(file(dir, "F/N.ink").renameTo(file(dir, "G/N.ink")))
        XCTAssertFalse(v.rescan(lib, v.look(), nil).changed) // a scan in between takes it for neither missing nor new
        XCTAssertFalse(n.missing)
        v.lock.release("F/N.ink", "G/N.ink")
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertTrue(f.files.isEmpty)
        XCTAssertTrue(try lib.root.folders.filter { $0.name == "G" }.single.files.single === n)
        XCTAssertEqual(file(dir, "G/N.ink"), n.disk)
        XCTAssertNil(v.autosave(lib, nil))
    }

    func testAMoveToAFolderTheAppDoesNotKnowWaitsForIt() throws {
        _ = v.lock.hold("F/N.ink"); _ = v.lock.hold("New/N.ink")
        _ = file(dir, "New").mkdirs(); XCTAssertTrue(file(dir, "F/N.ink").renameTo(file(dir, "New/N.ink")))
        v.lock.release("F/N.ink", "New/N.ink")
        XCTAssertFalse(v.afterCore(lib)); XCTAssertTrue(v.lock.waiting); XCTAssertFalse(v.lock.use(n))
        _ = v.rescan(lib, v.look(), nil, foreground: true)
        XCTAssertTrue(v.afterCore(lib)); XCTAssertFalse(v.lock.waiting)
        XCTAssertTrue(try lib.root.folders.filter { $0.name == "New" }.single.files.single === n)
    }

    func testWhatTheCoreDeletedLeavesTheListAndIsNotMissing() {
        _ = v.lock.hold("F/N.ink"); _ = file(dir, "F/N.ink").deleteRecursively(); v.lock.release("F/N.ink", "")
        _ = v.rescan(lib, v.look(), nil, foreground: true)
        XCTAssertFalse(n.missing)
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertTrue(f.files.isEmpty)
        _ = v.autosave(lib, nil)
        XCTAssertFalse(file(dir, "F/N.ink").exists)
    }

    func testWhatTheCorePulledAppears() throws {
        _ = v.lock.hold("G/New.ink")
        try FileManager.default.copyItem(atPath: file(dir, "F/N.ink").path, toPath: file(dir, "G/New.ink").path); _ = file(dir, "G/New.ink/file.json").delete()
        v.lock.release("G/New.ink", "")
        XCTAssertTrue(v.afterCore(lib))
        XCTAssertEqual(["New"], try lib.root.folders.filter { $0.name == "G" }.single.files.map { $0.name })
        XCTAssertNil(v.autosave(lib, nil))
    }

    func testAClosingScreenWaitsForTheCoreAndThenRefusesIt() {
        XCTAssertTrue(v.lock.hold("F/N.ink"))
        let done = Atomic(false); let v = self.v!
        let t = Joinable { Thread.sleep(forTimeInterval: 0.15); done.set(true); v.lock.release("F/N.ink", "") }
        v.lock.shut()
        XCTAssertTrue(done.get()); t.join()
        XCTAssertFalse(v.lock.hold("G/Other.ink"))
    }

    // The core pulls over and over in one thread while the person opens, draws and closes in the other: no stroke is lost,
    // and neither ever has the folder while the other does.
    func testTwoThreads() throws {
        let stop = Atomic(false); let pulls = Atomic(0)
        let bad = Atomic([String]())
        let page = try file(dir, "F/N.ink").listFiles()!.filter { $0.lastPathComponent.hasPrefix("page-") }.single
        let inside = Atomic(false); let v = self.v!
        let core = Joinable {
            while !stop.get() {
                if !v.lock.hold("F/N.ink") { Thread.sleep(forTimeInterval: 0.001); continue }
                inside.set(true)
                let bytes = page.bytes // checks it, and replaces it with the same: a stroke added in between would go
                Thread.sleep(forTimeInterval: 0.001)
                let tmp = page.parentDir.child(".tmp"); tmp.writeBytes(bytes); _ = tmp.renameTo(page)
                pulls.update { $0 += 1 }
                inside.set(false)
                v.lock.release("F/N.ink", "")
                Thread.sleep(forTimeInterval: 0.001)
            }
        }
        var drawn = 1; var opens = 0
        // At least 1.5 s, and on until each side has had 10 turns: a busy Mac can give the core thread only a few turns in 1.5 s.
        let start = Date()
        while Date() < start.addingTimeInterval(1.5) || ((pulls.get() < 10 || opens < 10) && Date() < start.addingTimeInterval(20)) {
            _ = v.afterCore(lib)
            if n.notebook == nil { v.attachPages(n, n.disk!, try v.readPages(n.disk!), n.stamp) }
            if !v.lock.use(n) { Thread.sleep(forTimeInterval: 0.001); continue }
            opens += 1
            if inside.get() { bad.update { $0.append("opened while the core was inside") } }
            if n.notebook!.current.items.count != drawn { let c = n.notebook!.current.items.count; bad.update { $0.append("opened with \(c) strokes of \(drawn)") } }
            ink(n, drawn); drawn += 1
            _ = v.autosave(lib, n)
            v.lock.leave(n)
            settled()
        }
        stop.set(true); core.join()
        XCTAssertTrue(bad.get().isEmpty, "\(bad.get())")
        XCTAssertTrue(pulls.get() > 5 && opens > 5, "pulls \(pulls.get()), opens \(opens)")
        _ = v.afterCore(lib)
        XCTAssertEqual(drawn, try InkLogReader.read(page.bytes).page.items.count)
        XCTAssertNotNil(n.disk)
    }
}
