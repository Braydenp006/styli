import XCTest
@testable import StyliKit

// note.json is what belongs to a note and syncs (title, kind, made); a note with no pages left shows a blank one.
final class VaultNoteJsonTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { let v = Vault(dir, clock: { self.now += 1; return self.now - 1 }); v.settleMs = -1; return v }
    override func setUp() { dir = makeTempDir("notejson") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func json(_ p: String) throws -> JsonMap { try MiniJson.parse(file(dir, p).text) }
    private func put(_ p: String, _ text: String) { file(dir, p).writeText(text) }
    @discardableResult private func made(_ name: String = "N", pdf: Bool = false) throws -> NoteFile {
        let v = vault(); let l = v.load()
        let f = pdf ? try l.newPdf(l.root, name, [(100, 100)]) : try l.newFile(l.root, name)
        _ = f.notebook!.current.add(.pen, BLACK, 40, [Pt(1, 1, 0, 0.5), Pt(5, 5, 10, 0.5)])
        XCTAssertTrue(v.save(l).isEmpty)
        return f
    }
    private func one(_ v: Vault? = nil) throws -> NoteFile { try (v ?? vault()).load().root.files.single }
    private func pages(_ d: String = "N.ink") -> [String] { file(dir, d).listNames()!.filter { $0.hasPrefix("page-") } }
    private func emptied() throws { try made(); _ = file(dir, "N.ink/.deleted").mkdirs(); pages().forEach { _ = file(dir, "N.ink/\($0)").renameTo(file(dir, "N.ink/.deleted/\($0)")) } }

    func testANewNoteHasOneAndOpeningOrPinningDoesNotTouchIt() throws {
        let f = try made()
        XCTAssertTrue(jsonEq(["title": "N", "kind": "ink", "made": f.created] as JsonMap, try json("N.ink/note.json")))
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        let nj = file(dir, "N.ink/note.json"); nj.setLastModified(5000); let before = nj.lastModified
        l.open(n); l.setPinned(n, true); v.save(l)
        XCTAssertEqual(before, file(dir, "N.ink/note.json").lastModified)
    }

    func testAPdfAddedWithAPresetSaysSoAndKeepsItOnRename() throws {
        let v = vault(); let l = v.load()
        let f = try l.newPdf(l.root, "D", [(100, 100)], preset: "lab")
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertTrue(jsonEq(["title": "D", "kind": "pdf", "made": f.created, "preset": "lab"] as JsonMap, try json("D.ink/note.json")))
        try l.renameFile(l.root, f, "E"); XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual("lab", try json("E.ink/note.json")["preset"] as? String)
        let v2 = vault(); let l2 = v2.load(); XCTAssertTrue(v2.save(l2).isEmpty) // read back from disk, not added here: kept as it is
        XCTAssertEqual("lab", try json("E.ink/note.json")["preset"] as? String)
    }

    func testAPdfNoteArrivesAsOneWithoutItsFileJson() throws {
        let f = try made(pdf: true)
        _ = file(dir, "N.ink/file.json").delete() // it does not sync
        let it = try one(); XCTAssertEqual(FileKind.pdf, it.kind); XCTAssertEqual(f.created, it.created)
    }

    func testATitleThatIsNoFileNameIsKept() throws {
        try made("A/B?")
        _ = file(dir, "A_B_.ink/file.json").delete()
        XCTAssertEqual("A/B?", try one().name)
    }

    func testNoteJsonWinsOverFileJson() throws {
        try made()
        put("N.ink/file.json", #"{"name": "Old", "kind": "ink", "created": 7, "opened": 8, "pinned": true}"#)
        put("N.ink/note.json", #"{"title": "N", "kind": "pdf", "made": 42}"#)
        let it = try one(); XCTAssertEqual("N", it.name); XCTAssertEqual(FileKind.pdf, it.kind); XCTAssertEqual(42, it.created); XCTAssertTrue(it.pinned); XCTAssertEqual(8, it.opened)
    }

    func testAnOlderNoteGetsOneOnce() throws {
        let f = try made(pdf: true)
        _ = file(dir, "N.ink/note.json").delete()
        let v = vault(); let l = v.load(pages: false)
        XCTAssertEqual([String](), v.autosave(l, nil))
        XCTAssertTrue(jsonEq(["title": "N", "kind": "pdf", "made": f.created] as JsonMap, try json("N.ink/note.json")))
        XCTAssertNil(v.autosave(l, nil))
        let v2 = vault(); XCTAssertNil(v2.autosave(v2.load(pages: false), nil))
    }

    func testATimeNobodyKnowsIsNotMadeUp() throws {
        try made()
        _ = file(dir, "N.ink/note.json").delete(); _ = file(dir, "N.ink/file.json").delete()
        let v = vault(); v.save(v.load())
        XCTAssertFalse(try json("N.ink/note.json").contains("made"))
        XCTAssertEqual("N", try json("N.ink/note.json")["title"] as? String)
    }

    func testRenamingChangesTheTitleAndNothingElse() throws {
        try made()
        put("N.ink/note.json", #"{"title": "N", "made": 42, "kind": "ink", "x": [1, 2.50, {"a": [true, null]}], "big": -1.5e+300}"#)
        let v = vault(); let l = v.load()
        try l.renameFile(l.root, try l.root.files.single, "M")
        let m = try json("M.ink/note.json")
        XCTAssertEqual("M", m["title"] as? String); XCTAssertEqual(42, m["made"] as? Int)
        XCTAssertTrue(jsonEq([1, Decimal(string: "2.50")!, ["a": [true, nil] as [Any?]] as JsonMap] as [Any?], m["x"]))
        XCTAssertTrue(jsonEq(JsonNumber(text: "-1.5e+300"), m["big"])) // too big for Decimal: kept as its text (Kotlin's BigDecimal)
        XCTAssertEqual("M", try one().name)
    }

    func testAFolderRenamedElsewhereShowsItsNewNameAndTheTitleIsLeft() throws { // a parked "(moving)" one, say: both devices would write theirs
        try made(); _ = file(dir, "N.ink").renameTo(file(dir, "N (moving).ink"))
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        XCTAssertEqual("N (moving)", n.name)
        l.open(n); v.save(l)
        XCTAssertEqual("N", try json("N (moving).ink/note.json")["title"] as? String)
    }

    func testOneThatCannotBeReadIsLeftAlone() throws {
        try made(); put("N.ink/note.json", "{\"title\": ")
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        XCTAssertEqual("N", n.name)
        try l.renameFile(l.root, n, "M"); v.save(l)
        XCTAssertEqual("{\"title\": ", file(dir, "M.ink/note.json").text)
        XCTAssertEqual("M", try one().name)
    }

    func testATitleChangedByTheCoreIsFollowed() throws {
        try made("A/B"); let v = vault(); let l = v.load(); let n = try l.root.files.single
        _ = v.lock.hold("A_B.ink"); put("A_B.ink/note.json", #"{"title":"A:B","kind":"ink","made":1}"#); v.lock.release("A_B.ink", "")
        v.afterCore(l)
        XCTAssertEqual("A:B", n.name)
        v.save(l)
        XCTAssertEqual("A:B", try json("A_B.ink/note.json")["title"] as? String)
    }

    func testANotebookWithNoPagesShowsAndGetsOneOnlyWhenOpened() throws {
        try emptied()
        let v = vault(); let l = v.load(pages: false); let n = try l.root.files.single
        XCTAssertTrue(v.attachPages(n, n.disk!, try v.readPages(n.disk!)))
        XCTAssertEqual(1, n.notebook!.pages.count)
        l.setPinned(n, true); v.save(l)
        XCTAssertTrue(pages().isEmpty) // pinned, and still not there
        XCTAssertTrue(v.lock.hold("N.ink")); v.lock.release("N.ink", ""); v.afterCore(l) // nor does it keep the core out
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        XCTAssertTrue(v.lock.use(n)); l.open(n)
        v.autosave(l, n); v.flush()
        XCTAssertEqual(1, pages().count)
        v.lock.leave(n); v.autosave(l, nil); v.flush(); v.autosave(l, nil)
        XCTAssertTrue(v.lock.hold("N.ink"))
        XCTAssertEqual(1, try one().notebook!.pages.count)
    }

    func testAStrokeOnTheBlankPageIsSavedEvenIfClosedAtOnce() throws {
        try emptied()
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        _ = v.lock.use(n)
        _ = n.notebook!.current.add(.pen, BLACK, 40, [Pt(1, 1, 0, 0.5), Pt(5, 5, 10, 0.5)])
        v.lock.leave(n)
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual(1, try one().notebook!.current.items.count)
    }

    func testLookedAtForLessThanASecondTheCoreStillGetsIt() throws {
        try emptied()
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        _ = v.lock.use(n); v.lock.leave(n)
        v.save(l)
        XCTAssertTrue(pages().isEmpty); XCTAssertTrue(v.lock.hold("N.ink"))
    }

    func testPagesThatComeBackTakeTheBlankOnesPlace() throws {
        try emptied()
        let v = vault(); let l = v.load(); let n = try l.root.files.single
        _ = v.lock.hold("N.ink")
        file(dir, "N.ink/.deleted").listFiles()!.forEach { _ = $0.renameTo(file(dir, "N.ink/\($0.lastPathComponent)")) }
        v.lock.release("N.ink", ""); v.afterCore(l)
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        XCTAssertEqual(1, n.notebook!.pages.count); XCTAssertEqual(1, n.notebook!.current.items.count)
        _ = v.lock.use(n); l.open(n); v.save(l)
        XCTAssertEqual(1, pages().count)
    }

    func testConflictLogsAreNotPages() throws {
        try made(); try FileManager.default.copyItem(atPath: file(dir, "N.ink/\(try pages().single)").path, toPath: file(dir, "N.ink/conflict-page-001-abc.stylog").path)
        XCTAssertEqual(1, try one().notebook!.pages.count); XCTAssertTrue(try one().contested)
    }

    func testAClashInTheNotebooksMarkdownMakesTheCardContested() throws {
        try made(); let md = file(dir, "N.ink/N.md")
        md.writeText("# T\n\nfine\n"); XCTAssertFalse(try one().contested)
        md.writeText("# T\n<<<<<<< this device\nmine\n=======\ntheirs\n>>>>>>> atrium\n"); XCTAssertTrue(try one().contested)
        md.writeText("# T\nwrote <<<<<<< this device in a sentence\n"); XCTAssertFalse(try one().contested) // only a line that starts with it
        file(dir, "N.ink/Other.md").writeText("<<<<<<< this device\n"); XCTAssertFalse(try one().contested) // only the file named after the folder
    }

    func testAConflictShowsWhenTheSyncMakesOneAndNoLongerOnceSettled() throws {
        try made(); let v = vault(); let l = v.load(); let n = try l.root.files.single
        XCTAssertFalse(n.contested)
        func core(_ change: () throws -> Void) rethrows { XCTAssertTrue(v.lock.hold("N.ink")); try change(); v.lock.release("N.ink", ""); v.afterCore(l) }
        let copy = file(dir, "N.ink/conflict-page-001-abc.stylog")
        try core { try FileManager.default.copyItem(atPath: file(dir, "N.ink/\(try pages().single)").path, toPath: copy.path) }
        XCTAssertTrue(n.contested)
        core { _ = copy.delete() }
        XCTAssertFalse(n.contested)
    }

    func testThePictureIsMadeAgainWhenTheSyncChangedThePage() throws { // a page read again counts its changes from the start
        try made(); let v = vault(); let l = v.load(); let n = try l.root.files.single
        let before = Covers.version(n)
        _ = v.lock.hold("N.ink"); v.lock.release("N.ink", ""); v.afterCore(l)
        v.attachPages(n, n.disk!, try v.readPages(n.disk!))
        XCTAssertTrue(Covers.version(n) != before)
    }
}
