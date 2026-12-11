import XCTest
@testable import StyliKit

// The app reads the library without the ink first (quick), then each note's pages in the background. A note whose pages
// are not read yet, or could not be read, is never written: its page files stay exactly as they are.
final class VaultLoadTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }

    override func setUp() { dir = makeTempDir("load") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func pts(_ xy: Int...) -> [Pt] { stride(from: 0, to: xy.count, by: 2).enumerated().map { i, k in Pt(Float(xy[k]), Float(xy[k + 1]), i * 10, 0.5) } }
    @discardableResult private func ink(_ f: NoteFile, _ k: Int = 1) -> Item { f.notebook!.current.add(.pen, BLACK, 40, pts(k, k, k + 4, k + 4)) }

    /// A library on disk: folder F with note N (two strokes), and note Loose at the top.
    private func made() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N"); ink(n); ink(n, 9)
        ink(try l.newFile(l.root, "Loose"))
        XCTAssertTrue(v.save(l).isEmpty)
    }

    func testTheQuickLoadReadsNoInkThenEachNotesPagesArriveIntact() throws {
        try made()
        let v = vault(); let l = v.load(pages: false)
        let n = try l.root.folders.single.files.single
        XCTAssertNil(n.notebook); XCTAssertEqual("N", n.name)
        XCTAssertTrue(v.attachPages(n, n.disk!, try v.readPages(n.disk!)))
        XCTAssertEqual(2, n.notebook!.current.items.count)
        XCTAssertNil(v.autosave(l, nil)) // pages arriving is not a change to write
    }

    func testANoteWithUnreadablePagesStillListsWhenLoadedQuickly() throws {
        try made()
        pageFile(dir, "Loose.ink/page-001").writeBytes(Data([1, 2, 3]))
        let l = vault().load(pages: false)
        XCTAssertEqual(Set(["Loose"]), Set(l.root.files.map { $0.name })) // the full load would leave it out
    }

    func testANoteNotReadYetIsRenamedMovedTrashedAndRestoredWithoutItsPagesChanging() throws {
        try made()
        let before = pageFile(dir, "F/N.ink/page-001").bytes
        let v = vault(); let l = v.load(pages: false)
        let f = try l.root.folders.single; let n = try f.files.single
        try l.renameFile(f, n, "N2"); v.autosave(l, nil)
        try l.moveFile(f, n, l.root); v.autosave(l, nil)
        l.open(n); v.autosave(l, n); v.autosave(l, nil) // opened (its info changes) and left
        try l.delete(l.root, n); v.save(l)
        try l.restore(try l.trash.single); v.save(l)
        XCTAssertEqual(before, pageFile(dir, "N2.ink/page-001").bytes)
        let back = vault().load()
        XCTAssertEqual(2, back.root.files.first { $0.name == "N2" }!.notebook!.current.items.count)
    }

    func testANoteWhosePagesCannotBeReadIsNeverWritten() throws {
        try made()
        let bad = pageFile(dir, "Loose.ink/page-001"); bad.writeBytes(Data([1, 2, 3]))
        let v = vault(); let l = v.load(pages: false)
        let loose = try l.root.files.single
        do { _ = try v.readPages(loose.disk!); XCTFail("the broken page should not read") } catch { XCTAssertTrue(isIo(error)); v.pagesFailed(loose, loose.disk!, Vault.message(error)) }
        XCTAssertNotNil(loose.loadError); XCTAssertNil(loose.notebook)
        l.open(loose); l.setPinned(loose, true); try l.renameFile(l.root, loose, "Still loose")
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual(Data([1, 2, 3]), pageFile(dir, "Still loose.ink/page-001").bytes)
        XCTAssertEqual(1, file(dir, "Still loose.ink").listNames()!.filter { $0.hasSuffix(".stylog") }.count)
    }

    func testPagesReadFromWhereANoteWasBeforeItMovedAreNotHandedOver() throws {
        try made()
        let v = vault(); let l = v.load(pages: false)
        let loose = try l.root.files.single; let was = loose.disk!
        let pages = try v.readPages(was)
        try l.renameFile(l.root, loose, "Renamed") // moved while its pages were being read
        XCTAssertFalse(v.attachPages(loose, was, pages))
        XCTAssertNil(loose.notebook)
        v.pagesFailed(loose, was, "gone") // a failure from the old place does not count either
        XCTAssertNil(loose.loadError)
        XCTAssertTrue(v.attachPages(loose, loose.disk!, try v.readPages(loose.disk!)))
        XCTAssertEqual(1, loose.notebook!.current.items.count)
    }

    func testInkDrawnAfterThePagesArriveIsSaved() throws {
        try made()
        let v = vault(); let l = v.load(pages: false)
        let loose = try l.root.files.single
        v.attachPages(loose, loose.disk!, try v.readPages(loose.disk!))
        ink(loose, 20)
        XCTAssertTrue(v.save(l).isEmpty)
        try XCTAssertEqual(2, vault().load().root.files.single.notebook!.current.items.count)
    }

    func testTheTrashIsReadQuicklyTooAndARestoredNoteStillHasItsInk() throws {
        try made()
        do { let v = vault(); let l = v.load(); try l.delete(l.root, try l.root.files.single); _ = v }
        let v = vault(); let l = v.load(pages: false)
        let t = try l.trash.single; XCTAssertNil(t.file.notebook)
        try l.restore(t); v.save(l)
        let back = vault().load()
        try XCTAssertEqual(1, back.root.files.single.notebook!.current.items.count)
    }
}
