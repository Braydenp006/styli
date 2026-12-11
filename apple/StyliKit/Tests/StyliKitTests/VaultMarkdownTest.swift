import XCTest
@testable import StyliKit

// A Markdown file is a plain `Name.md` in its folder: exactly its text, nothing added. Its pin and opened time are kept in
// the folder's `.folder.json` (the root's too). It is made, renamed, moved, trashed and restored like any note.
final class VaultMarkdownTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { let v = Vault(dir, clock: { self.now += 1; return self.now - 1 }); v.settleMs = -1; return v }

    override func setUp() { dir = makeTempDir("md") }
    override func tearDown() { _ = dir.deleteRecursively() }

    func testANewFileIsAnEmptyPlainFileAndItsTextIsNeverTouched() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F")
        let n = try l.addFile(f, "Pasta", .markdown)
        let disk = file(dir, "F/Pasta.md")
        XCTAssertTrue(disk.isFileOnDisk); XCTAssertEqual(0, disk.length); XCTAssertEqual(disk, n.disk)
        disk.writeText("# Pasta\nboil water\n") // what the editor does
        l.setPinned(n, true); l.open(n)
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual("# Pasta\nboil water\n", disk.text) // the app's saves leave the text alone
    }

    func testPinAndOpenedTimeComeBackAfterALoadAndTheFolderFileHoldsThem() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.addFile(f, "Pasta", .markdown)
        let top = try l.addFile(l.root, "Loose", .markdown)
        l.setPinned(n, true); now = 5_000; l.open(n); l.setPinned(top, true)
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertTrue(file(dir, "F/.folder.json").text.contains("Pasta.md"))
        XCTAssertTrue(file(dir, ".folder.json").text.contains("Loose.md")) // the root keeps its own
        let back = vault().load()
        let p = try back.root.folders.single.files.single
        XCTAssertEqual("Pasta", p.name); XCTAssertEqual(FileKind.markdown, p.kind); XCTAssertTrue(p.pinned); XCTAssertEqual(5_000, p.opened)
        XCTAssertTrue(try back.root.files.single.pinned)
    }

    func testAnOutsideFileWithNoDetailsLoadsWithItsFileTimes() throws {
        _ = file(dir, "Notes").mkdirs(); file(dir, "Notes/Idea.MD").writeText("x"); file(dir, "Notes/.hidden.md").writeText("x"); file(dir, "Notes/readme.txt").writeText("x")
        let l = vault().load()
        XCTAssertEqual(["Idea"], try l.root.folders.single.files.map { $0.name })
        XCTAssertFalse(try l.root.folders.single.files.single.pinned)
    }

    func testRenamingAndMovingMoveTheFileAndNeverOverwriteOne() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFolder("A"); let b = try l.newFolder("B")
        let n = try l.addFile(a, "N", .markdown); file(dir, "A/N.md").writeText("one")
        file(dir, "B/N.md").writeText("two") // a different file already there (outside the app)
        try l.renameFile(a, n, "M")
        XCTAssertEqual("one", file(dir, "A/M.md").text); XCTAssertFalse(file(dir, "A/N.md").exists)
        try l.moveFile(a, n, b)
        XCTAssertEqual("one", file(dir, "B/M.md").text); XCTAssertEqual("two", file(dir, "B/N.md").text)
        try l.renameFolder(b, "C")
        XCTAssertEqual(file(dir, "C/M.md"), n.disk); XCTAssertEqual("one", n.disk!.text)
    }

    func testTheTrashKeepsTheFileAndRestoreBringsItBackAndPurgeIsTheOnlyWayOut() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.addFile(f, "Pasta", .markdown)
        file(dir, "F/Pasta.md").writeText("keep me"); l.setPinned(n, true)
        try l.delete(f, n)
        XCTAssertFalse(file(dir, "F/Pasta.md").exists)
        let t = try l.trash.single
        XCTAssertEqual("keep me", try t.file.disk!.listFiles()!.filter { $0.lastPathComponent == "Pasta.md" }.single.text)
        let reloaded = vault().load()
        XCTAssertEqual("keep me", try reloaded.trash.single.file.disk!.listFiles()!.filter { $0.lastPathComponent == "Pasta.md" }.single.text) // listed after a restart
        XCTAssertTrue(try reloaded.trash.single.file.pinned)
        try l.restore(t)
        XCTAssertEqual("keep me", file(dir, "F/Pasta.md").text)
        XCTAssertFalse(t.file.disk!.parentDir.listFiles()!.contains { $0.lastPathComponent.hasSuffix(".mdnote") }) // the wrapper is gone
        try l.delete(f, n); try l.purge(try l.trash.single)
        XCTAssertTrue(file(dir, ".trash").listFiles()!.isEmpty) // only now is it gone
    }

    func testARestoreWillNotOverwriteAFileThatTookItsName() throws {
        let v = vault(); let l = v.load(); _ = v
        let n = try l.addFile(l.root, "N", .markdown); file(dir, "N.md").writeText("old")
        try l.delete(l.root, n)
        file(dir, "N.md").writeText("new, made by someone else")
        try l.restore(try l.trash.single)
        XCTAssertEqual("new, made by someone else", file(dir, "N.md").text)
        XCTAssertEqual("old", file(dir, "N (2).md").text)
    }

    func testTheScanFindsNewAndRemovedFilesAndNotesATextChange() throws {
        let v = vault(); let l = v.load()
        let n = try l.addFile(l.root, "N", .markdown); file(dir, "N.md").writeText("a")
        XCTAssertTrue(v.save(l).isEmpty); v.mark()
        file(dir, "Fresh.md").writeText("b")
        file(dir, "N.md").writeText("changed, longer"); file(dir, "N.md").setLastModified(99_000)
        let r = v.rescan(l, v.look(), nil)
        XCTAssertTrue(r.changed)
        XCTAssertEqual(Set(["N", "Fresh"]), Set(l.root.files.map { $0.name }))
        XCTAssertEqual(99_000, n.modified)
        v.mark(); _ = file(dir, "Fresh.md").delete()
        v.rescan(l, v.look(), nil)
        XCTAssertEqual(["N"], l.root.files.map { $0.name })
    }

    func testAnUnpluggedFolderDropsNothing() throws {
        let v = vault(); let l = v.load()
        try l.addFile(l.root, "N", .markdown); file(dir, "N.md").writeText("a")
        XCTAssertTrue(v.save(l).isEmpty); v.mark()
        let moved = dir.parentDir.child(dir.lastPathComponent + "-away"); XCTAssertTrue(dir.renameTo(moved))
        defer { _ = moved.renameTo(dir) }
        v.rescan(l, v.look(), nil); XCTAssertEqual(1, l.root.files.count)
    }

    func testARenameOrMoveKeepsThePinAfterARestart() throws { // the info file must follow the new name and folder
        let v = vault(); let l = v.load()
        let a = try l.newFolder("A"); let b = try l.newFolder("B")
        let n = try l.addFile(a, "N", .markdown); l.setPinned(n, true)
        XCTAssertTrue(v.save(l).isEmpty)
        try l.renameFile(a, n, "M"); XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertTrue(try vault().load().root.folders.first { $0.name == "A" }!.files.single.pinned)
        try l.moveFile(a, n, b); XCTAssertTrue(v.save(l).isEmpty)
        let back = vault().load()
        XCTAssertEqual(0, back.root.folders.first { $0.name == "A" }!.files.count)
        let m = try back.root.folders.first { $0.name == "B" }!.files.single
        XCTAssertEqual("M", m.name); XCTAssertTrue(m.pinned)
        try l.delete(b, n); XCTAssertTrue(v.save(l).isEmpty)
        try l.restore(try l.trash.single); XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertTrue(try vault().load().root.folders.first { $0.name == "B" }!.files.single.pinned)
    }

    func testTheForegroundScanFollowsMarkdownButLeavesInkAlone() throws {
        let v = vault(); let l = v.load()
        let ink = try l.newFile(l.root, "Draw"); _ = ink.notebook!.current.add(.pen, BLACK, 40, [Pt(1, 1, 0, 0.5), Pt(5, 5, 10, 0.5)])
        XCTAssertTrue(v.save(l).isEmpty); v.mark()
        // The app writes more ink, then a sync drops a Markdown file in.
        _ = ink.notebook!.current.add(.pen, BLACK, 40, [Pt(2, 2, 0, 0.5), Pt(6, 6, 10, 0.5)])
        XCTAssertTrue(v.save(l).isEmpty)
        file(dir, "Pulled.md").writeText("from the atrium")
        let pages = ink.notebook
        let r = v.rescan(l, v.look(), nil, foreground: true)
        XCTAssertTrue(r.changed)
        XCTAssertEqual(Set(["Draw", "Pulled"]), Set(l.root.files.map { $0.name }))
        XCTAssertTrue(ink.notebook === pages && r.reloaded.isEmpty, "the ink was read again under the pen")
    }
}
