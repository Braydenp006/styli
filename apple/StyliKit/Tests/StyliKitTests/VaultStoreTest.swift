import XCTest
@testable import StyliKit

// Folders and notes change on disk the moment they are asked to (Vault as the Library's Store), and memory only after.
final class VaultStoreTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }

    override func setUp() { dir = makeTempDir("store") }
    override func tearDown() {
        for f in dir.walkTopDown() { try? FileManager.default.setAttributes([.posixPermissions: f.isDir ? 0o755 : 0o644], ofItemAtPath: f.path) }
        _ = dir.deleteRecursively()
    }

    private func pts(_ xy: Int...) -> [Pt] { stride(from: 0, to: xy.count, by: 2).enumerated().map { i, k in Pt(Float(xy[k]), Float(xy[k + 1]), i * 10, 0.5) } }
    @discardableResult private func ink(_ f: NoteFile, _ k: Int = 1) -> Item { f.notebook!.current.add(.pen, BLACK, 40, pts(k, k, k + 4, k + 4)) }
    private func reload() -> Library { vault().load() }
    private func setWritable(_ f: URL, _ w: Bool) { try? FileManager.default.setAttributes([.posixPermissions: w ? 0o755 : 0o555], ofItemAtPath: f.path) }

    func testMakingRenamingAndMovingHappenOnDiskAtOnce() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F")
        let n = try l.newFile(f, "N")
        XCTAssertTrue(file(dir, "F/N.ink/file.json").exists) // no save was asked for
        try l.renameFile(f, n, "N2")
        XCTAssertTrue(file(dir, "F/N2.ink").isDir); XCTAssertFalse(file(dir, "F/N.ink").exists)
        try l.renameFolder(f, "G")
        XCTAssertTrue(file(dir, "G/N2.ink").isDir); XCTAssertFalse(file(dir, "F").exists)
        try l.moveFile(f, n, l.root)
        XCTAssertTrue(file(dir, "N2.ink").isDir)
        _ = v.autosave(l, nil); _ = v.flush() // a note is listed once its first page is written
        let back = reload()
        XCTAssertEqual(["N2"], back.root.files.map { $0.name })
        XCTAssertEqual(["G"], back.root.folders.map { $0.name }); XCTAssertTrue(try back.root.folders.single.files.isEmpty)
    }

    func testInkFollowsANoteThatWasRenamedOrMoved() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N")
        ink(n); XCTAssertTrue(v.autosave(l, nil)!.isEmpty); _ = v.flush()
        ink(n, 9) // not saved yet when it moves
        try l.renameFolder(f, "G"); try l.moveFile(f, n, l.root); try l.renameFile(l.root, n, "Moved")
        _ = v.autosave(l, nil); _ = v.flush()
        XCTAssertEqual(2, try reload().root.files.single.notebook!.current.items.count)
    }

    func testARefusedChangeLeavesMemoryAndDiskAsTheyWere() throws {
        try XCTSkipIf(getuid() == 0, "running as root: an unwritable folder can still be written")
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N")
        setWritable(file(dir, "F"), false) // nothing inside can be renamed
        do { try l.renameFile(f, n, "X"); XCTFail("the rename should be refused") } catch let e where isIo(e) {}
        do { try l.moveFile(f, n, l.root); XCTFail("the move should be refused") } catch let e where isIo(e) {}
        setWritable(file(dir, "F"), true)
        XCTAssertEqual("N", n.name); XCTAssertTrue(f.files.count == 1 && f.files[0] === n)
        XCTAssertTrue(file(dir, "F/N.ink").isDir)
        _ = v.autosave(l, nil); _ = v.flush()
        XCTAssertEqual(["N"], try reload().root.folders.single.files.map { $0.name })
    }

    func testADeletedNoteGoesToTheTrashWithItsUnsavedInkAndComesBack() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N")
        ink(n) // drawn a moment ago: autosave has not written it
        try l.delete(f, n)
        XCTAssertFalse(file(dir, "F/N.ink").exists)
        let back = reload()
        XCTAssertEqual(["N"], back.trash.map { $0.file.name }); XCTAssertEqual(["F"], try back.trash.single.from)
        XCTAssertEqual(1, try back.trash.single.file.notebook!.current.items.count)
        _ = v.autosave(l, nil); _ = v.save(l) // neither may drop the trash's note of where it came from
        XCTAssertEqual(1, reload().trash.count)
        _ = try l.restore(try l.trash.single)
        XCTAssertTrue(file(dir, "F/N.ink/file.json").exists); XCTAssertFalse(file(dir, "F/N.ink/trash.json").exists)
        let again = reload()
        XCTAssertTrue(again.trash.isEmpty)
        XCTAssertEqual(1, try again.root.folders.single.files.single.notebook!.current.items.count)
    }

    func testDeletingAFolderTrashesEveryNoteInItThenRemovesTheFolders() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let sub = try l.newFolder("Sub", parent: f)
        _ = try l.newFile(f, "A"); ink(try l.newFile(sub, "B"))
        _ = v.autosave(l, nil); _ = v.flush()
        try l.deleteFolder(f)
        XCTAssertFalse(file(dir, "F").exists)
        let back = reload()
        XCTAssertTrue(back.root.folders.isEmpty)
        XCTAssertEqual(["A": ["F"], "B": ["F", "Sub"]], Dictionary(back.trash.map { ($0.file.name, $0.from) }, uniquingKeysWith: { _, b in b }))
        XCTAssertEqual(1, back.trash.first { $0.file.name == "B" }!.file.notebook!.current.items.count)
    }

    func testDeletingForGoodOnlyEverRemovesSomethingInTheTrash() throws {
        let v = vault(); let l = v.load()
        let keep = try l.newFile(l.root, "Keep"); let gone = try l.newFile(l.root, "Gone")
        try l.delete(l.root, gone)
        try l.purge(try l.trash.single)
        XCTAssertTrue(file(dir, ".trash").listNames()!.isEmpty)
        // A file whose place is not in the trash is never deleted, whatever the screen asks.
        try l.delete(l.root, keep)
        let elsewhere = file(dir, "Elsewhere.ink"); _ = elsewhere.mkdirs()
        try l.trash.single.file.disk = elsewhere
        do { try l.emptyTrash(); XCTFail("deleting outside the trash should be refused") } catch let e where isIo(e) {}
        XCTAssertTrue(file(dir, "Elsewhere.ink").isDir); XCTAssertEqual(1, l.trash.count)
    }

    func testInkStillOnItsWayIsNotLostWhenTheNotesFolderIsRenamed() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N")
        let gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() }
        ink(n); _ = v.autosave(l, nil) // handed to the writer, which waits
        Thread { Thread.sleep(forTimeInterval: 0.1); gate.countDown() }.start()
        try l.renameFolder(f, "G") // waits for the write, then renames
        v.beforeWrite = nil
        _ = v.autosave(l, nil); _ = v.flush()
        let back = reload()
        XCTAssertEqual("G", try back.root.folders.single.name)
        XCTAssertEqual(1, try back.root.folders.single.files.single.notebook!.current.items.count)
    }

    func testAfterAFolderChangeTheAutosaveHasNothingLeftToDo() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let g = try l.newFolder("G")
        XCTAssertNil(v.autosave(l, nil))
        try l.renameFolder(f, "F2"); XCTAssertNil(v.autosave(l, nil))
        _ = try l.moveFolder(g, f); XCTAssertNil(v.autosave(l, nil))
        XCTAssertEqual(["G"], try reload().root.folders.single.folders.map { $0.name })
    }

    func testACrashBetweenTheRenameAndItsInfoFileStillLoadsTheNote() throws {
        let v = vault(); let l = v.load()
        let n = try l.newFile(l.root, "N"); ink(n); _ = v.autosave(l, nil); _ = v.flush()
        let info = file(dir, "N.ink/file.json").text
        try l.renameFile(l.root, n, "Renamed")
        file(dir, "Renamed.ink/file.json").writeText(info) // as if the app died before writing the new name
        let back = try reload().root.files.single
        XCTAssertEqual("Renamed", back.name) // the new name on disk wins over the stale info file (the same as a rename outside the app)
        XCTAssertEqual(1, back.notebook!.current.items.count)
    }

    func testTwoNotesWithOneNameEndUpSideBySide() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let a = try l.newFile(l.root, "Same"); _ = try l.newFile(f, "Same")
        try l.moveFile(l.root, a, f)
        XCTAssertEqual(Set(["Same", "Same 2"]), Set(f.files.map { $0.name }))
        XCTAssertEqual(2, file(dir, "F").listNames()!.filter { $0.hasSuffix(".ink") }.count)
        _ = v.autosave(l, nil); _ = v.flush()
        XCTAssertEqual(Set(["Same", "Same 2"]), Set(try reload().root.folders.single.files.map { $0.name }))
    }

    func testASaveAfterLaunchDoesNotRewriteFolderInfoFilesThatDidNotChange() throws {
        let v = vault(); let l = v.load()
        _ = try l.newFolder("F"); _ = try l.newFolder("G")
        _ = v.save(l)
        let info = file(dir, "G/.folder.json"); info.setLastModified(1_000_000)
        let v2 = vault(); let l2 = v2.load() // a new launch: nothing is remembered yet
        l2.setPinned(l2.root.folders.first { $0.name == "F" }!, true) // G is in the same list, so its info file is checked
        _ = v2.autosave(l2, nil); _ = v2.flush()
        XCTAssertEqual(1_000_000, info.lastModified) // G did not change, so it is left alone
        XCTAssertTrue(reload().root.folders.first { $0.name == "F" }!.pinned)
    }
}
