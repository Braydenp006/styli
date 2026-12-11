import XCTest
@testable import StyliKit

// Another app or a computer changes the folder while Styli is away. The scan changes only what the app holds in memory:
// it never writes, moves or deletes a file, and a note whose folder is gone is kept (missing), never made again by itself.
final class VaultRescanTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { let v = Vault(dir, clock: { self.now += 1; return self.now - 1 }); v.settleMs = -1; return v } // nothing counts as freshly written

    override func setUp() { dir = makeTempDir("rescan") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func pts(_ k: Int) -> [Pt] { [Pt(Float(k), Float(k), 0, 0.5), Pt(Float(k) + 4, Float(k) + 4, 10, 0.5)] }
    @discardableResult private func ink(_ f: NoteFile, _ k: Int = 1) -> Item { f.notebook!.current.add(.pen, BLACK, 40, pts(k)) }
    private func strokes(_ f: NoteFile) -> Int { f.notebook!.current.items.count }

    /// The app has left: its state is saved and the disk looked at. Returns the vault and library, as the app would hold them.
    private func left() -> (Vault, Library) {
        let v = vault(); let l = v.load()
        XCTAssertTrue(v.save(l).isEmpty); v.mark()
        return (v, l)
    }
    private func made() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); ink(try l.newFile(f, "N")); ink(try l.newFile(l.root, "Loose"), 7)
        XCTAssertTrue(v.save(l).isEmpty)
    }
    @discardableResult private func back(_ v: Vault, _ l: Library, open: NoteFile? = nil) -> Vault.Rescanned { v.rescan(l, v.look(), open) }
    private func snapshot() -> [String: String] { Dictionary(uniqueKeysWithValues: dir.walkTopDown().filter { $0.isFileOnDisk }.map { ($0.path, "\($0.bytes.base64EncodedString()) \($0.lastModified)") }) }
    private func copyDir(_ from: URL, _ to: URL) throws { _ = to.parentDir.mkdirs(); try FileManager.default.copyItem(atPath: from.path, toPath: to.path) }

    func testANoteFolderWithNoPagesYetIsNotMissing() throws { // a new note, or a PDF being copied in: its pages are written a moment later
        try made(); let (v, l) = left()
        let n = try l.root.folders.single.files.single
        _ = pageFile(n.disk!, "page-001").delete()
        back(v, l)
        XCTAssertFalse(n.missing)
    }

    func testNothingChangedMeansNothingHappens() throws {
        try made(); let (v, l) = left()
        let before = snapshot()
        let r = back(v, l)
        XCTAssertFalse(r.changed); XCTAssertTrue(r.reloaded.isEmpty)
        XCTAssertEqual(before, snapshot())
    }

    func testANoteAndAFolderAddedOutsideAppear() throws {
        try made(); let (v, l) = left()
        try copyDir(file(dir, "F/N.ink"), file(dir, "Fresh/Copy.ink"))
        file(dir, "Fresh/Copy.ink/file.json").writeText(#"{"name":"Copy","kind":"ink","created":5,"opened":5,"pinned":false}"#)
        let r = back(v, l)
        XCTAssertTrue(r.changed)
        let fresh = try l.root.folders.filter { $0.name == "Fresh" }.single
        XCTAssertEqual(["Copy"], fresh.files.map { $0.name })
        XCTAssertNil(v.autosave(l, nil)) // arriving is not a change to write
    }

    func testANoteDeletedOutsideIsKeptMissingAndNeverWrittenBack() throws {
        try made(); let (v, l) = left()
        _ = file(dir, "F/N.ink").deleteRecursively()
        let n = try l.root.folders.single.files.single
        back(v, l)
        XCTAssertTrue(n.missing)
        n.pinned = true // a change to a missing note: the autosave must not make its folder again
        v.autosave(l, nil); v.save(l)
        XCTAssertFalse(file(dir, "F/N.ink").exists)
        XCTAssertTrue(try l.root.folders.single.files.single === n) // still listed
    }

    func testAMissingNoteIsPutBackFromWhatTheAppHolds() throws {
        try made(); let (v, l) = left()
        let f = try l.root.folders.single; let n = try f.files.single
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        _ = file(dir, "F").deleteRecursively()
        back(v, l)
        XCTAssertTrue(n.missing)
        XCTAssertNil(v.putBack(l, f, n))
        XCTAssertFalse(n.missing)
        let again = vault().load()
        let x = try again.root.folders.single.files.single
        XCTAssertEqual(1, try vault().readPages(x.disk!).notebook.current.items.count)
    }

    func testAFolderAndANoteRenamedOutsideShowTheirNewNames() throws {
        try made(); let (v, l) = left()
        XCTAssertTrue(file(dir, "F").renameTo(file(dir, "Renamed")))
        XCTAssertTrue(file(dir, "Renamed/N.ink").renameTo(file(dir, "Renamed/Newer.ink")))
        back(v, l)
        let f = try l.root.folders.single
        XCTAssertEqual("Renamed", f.name); XCTAssertEqual(["Newer"], f.files.map { $0.name })
        v.save(l)
        XCTAssertTrue(file(dir, "Renamed/Newer.ink").exists); XCTAssertFalse(file(dir, "F").exists) // saving does not rename them back
        XCTAssertEqual("Renamed", try vault().load(pages: false).root.folders.single.name)
    }

    func testNamesWithSpacesWork() throws {
        try made(); let (v, l) = left()
        XCTAssertTrue(file(dir, "F").renameTo(file(dir, "Maths test")))
        back(v, l)
        XCTAssertEqual("Maths test", try l.root.folders.single.name)
        v.save(l); v.mark()
        XCTAssertTrue(file(dir, "Maths test/N.ink").renameTo(file(dir, "Maths test/Calculus notes test.ink")))
        back(v, l)
        XCTAssertEqual(["Calculus notes test"], try l.root.folders.single.files.map { $0.name })
    }

    func testANoteRenamedOutsideFollowsItsNewPlace() throws {
        try made(); let (v, l) = left()
        let n = try l.root.files.single
        XCTAssertTrue(file(dir, "Loose.ink").renameTo(file(dir, "F/Elsewhere.ink")))
        let r = back(v, l)
        XCTAssertFalse(n.missing)
        XCTAssertEqual(file(dir, "F/Elsewhere.ink"), n.disk)
        XCTAssertTrue(l.root.files.isEmpty); XCTAssertTrue(try l.root.folders.single.files.contains { $0 === n })
        XCTAssertTrue(r.reloaded.count == 1 && r.reloaded[0] === n)
    }

    func testANoteChangedOutsideIsReadAgainAndAStaleReadIsRefused() throws {
        try made(); let (v, l) = left()
        let n = try l.root.folders.single.files.single
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        let old = try v.readPages(n.disk!); let stamp = n.stamp
        do { let o = vault(); let ol = o.load(); ink(try ol.root.folders.single.files.single, 30); XCTAssertTrue(o.save(ol).isEmpty) } // another app draws
        let r = back(v, l)
        XCTAssertTrue(r.reloaded.count == 1 && r.reloaded[0] === n); XCTAssertNil(n.notebook)
        XCTAssertFalse(v.attachPages(n, n.disk!, old, stamp)) // a read begun before the change is not handed over
        XCTAssertTrue(v.attachPages(n, n.disk!, try v.readPages(n.disk!)))
        XCTAssertEqual(2, strokes(n))
        XCTAssertNil(v.autosave(l, nil))
    }

    func testANoteWithUnsavedInkThatChangedOutsideKeepsItsInkAsACopy() throws {
        try made(); let (v, l) = left()
        let f = try l.root.folders.single; let n = try f.files.single
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        do { let o = vault(); let ol = o.load(); ink(try ol.root.folders.single.files.single, 30); XCTAssertTrue(o.save(ol).isEmpty) } // another app draws
        let page = pageFile(n.disk!, "page-001"); let onDisk = page.bytes
        ink(n, 50) // drawn here before the scan, not saved yet
        let r = back(v, l, open: n)
        XCTAssertTrue(r.copies.count == 1 && r.copies[0] == ("N", "N (this device)")); XCTAssertTrue(r.conflicts.isEmpty)
        XCTAssertEqual(onDisk, page.bytes) // the outside version is left exactly as it is
        XCTAssertNil(n.notebook); XCTAssertNil(n.loadError) // and is read again
        _ = try f.files.filter { $0.name == "N (this device)" }.single // the copy
        v.save(l); v.flush()
        let again = vault().load()
        let saved = try again.root.folders.single.files.filter { $0.name == "N (this device)" }.single
        XCTAssertEqual(2, saved.notebook!.current.items.count) // the first stroke and the new one
        let x = vault(); let l2 = x.load(); XCTAssertNil(x.autosave(l2, nil))
    }

    func testIfTheCopyCannotBeWrittenTheInkStaysInMemoryAndNothingIsWritten() throws {
        try made(); let (v, l) = left()
        let f = try l.root.folders.single; let n = try f.files.single
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        do { let o = vault(); let ol = o.load(); ink(try ol.root.folders.single.files.single, 30); XCTAssertTrue(o.save(ol).isEmpty) }
        let page = pageFile(n.disk!, "page-001"); let onDisk = page.bytes
        ink(n, 50)
        let blocker = file(dir, "F"); try FileManager.default.setAttributes([.posixPermissions: 0o555], ofItemAtPath: blocker.path) // no new folder can be made in F
        let probe = file(blocker, "probe"); let writable = probe.mkdirs(); _ = probe.delete() // Kotlin's mkdir: the parent exists
        if writable { try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: blocker.path) }
        try XCTSkipIf(writable, "running as root: permissions do not apply") // Kotlin's Assume
        do {
            defer { try? FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: blocker.path) }
            let r = back(v, l, open: n)
            XCTAssertTrue(r.copies.isEmpty); XCTAssertTrue(r.conflicts.count == 1 && r.conflicts[0] === n); XCTAssertNotNil(n.loadError); XCTAssertEqual(2, strokes(n))
        }
        v.autosave(l, n); v.save(l)
        XCTAssertEqual(onDisk, page.bytes)
    }

    func testAFileStillBeingWrittenIsLeftForTheNextScan() throws {
        try made(); let (v, l) = left()
        v.settleMs = 60_000 // everything just written counts as fresh
        try copyDir(file(dir, "F/N.ink"), file(dir, "F/Late.ink"))
        file(dir, "F/Late.ink/file.json").writeText(#"{"name":"Late","kind":"ink","created":9,"opened":9,"pinned":false}"#)
        let r = back(v, l)
        XCTAssertTrue(r.pending)
        XCTAssertEqual(["N"], try l.root.folders.single.files.map { $0.name })
        v.settleMs = -1
        XCTAssertTrue(back(v, l).changed)
        XCTAssertEqual(Set(["N", "Late"]), Set(try l.root.folders.single.files.map { $0.name }))
    }

    func testTheScanItselfNeverTouchesTheDisk() throws {
        try made(); let (v, l) = left()
        _ = file(dir, "F/N.ink").deleteRecursively()
        _ = file(dir, "Loose.ink").renameTo(file(dir, "Moved.ink"))
        let before = snapshot()
        back(v, l)
        XCTAssertEqual(before, snapshot())
    }

    func testAnUnplugedRootMarksNothingMissing() throws {
        try made(); let (v, l) = left()
        let moved = dir.parentDir.child(dir.lastPathComponent + "-away"); XCTAssertTrue(dir.renameTo(moved))
        defer { _ = moved.renameTo(dir) }
        back(v, l); XCTAssertTrue(!l.root.allFiles().contains { $0.1.missing })
    }
}
