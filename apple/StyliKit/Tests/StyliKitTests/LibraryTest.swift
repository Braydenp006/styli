import XCTest
@testable import StyliKit

/// Object identities, for comparing lists of folders and notes the way Kotlin's equals (identity) does.
func ids(_ xs: [AnyObject]) -> [ObjectIdentifier] { xs.map(ObjectIdentifier.init) }
func isIllegal(_ e: Error) -> Bool { if case ModelError.illegalArgument = e { return true }; return false }

final class LibraryTest: XCTestCase {
    private var now = 1000
    private lazy var lib = Library { [unowned self] in self.now += 1; return self.now - 1 }

    func testNewFileUsesTheChosenLook() throws {
        let f = try lib.newFolder("Maths")
        let file = try lib.newFile(f, "Week 1", NewFileLook(paper: .letter, landscape: true, infinite: false, template: .grid))
        let p = file.notebook!.current.page
        XCTAssertEqual(27940, p.width); XCTAssertEqual(21590, p.height)
        XCTAssertEqual(.grid, p.template)
        XCTAssertEqual(FileKind.ink, file.kind)
    }

    func testNamesAreTrimmedAndUniqueInTheirFolder() throws {
        let f = try lib.newFolder(" Maths ")
        XCTAssertEqual("Maths", f.name)
        XCTAssertEqual("Maths 2", try lib.newFolder("Maths").name)
        XCTAssertEqual("Maths", try lib.newFolder("Maths", parent: f).name) // another parent, no clash
        _ = try lib.newFile(f, "Notes")
        XCTAssertEqual("Notes 2", try lib.newFile(f, "Notes").name)
        XCTAssertThrowsError(try lib.newFile(f, "   ")) { XCTAssertTrue(isIllegal($0)) }
    }

    func testTakenIgnoresCaseAndSpaces() {
        XCTAssertTrue(Library.taken(" work ", ["Ideas", "Work"]))
        XCTAssertFalse(Library.taken("Works", ["Work"]))
    }

    func testPutBackUndoesAMoveUnlessItMovedSince() throws {
        let a = try lib.newFolder("A"), b = try lib.newFolder("B")
        let file = try lib.newFile(a, "Plan")
        _ = try lib.newFile(b, "Plan")
        try lib.moveFile(a, file, b)
        XCTAssertEqual("Plan 2", file.name)
        XCTAssertTrue(try lib.putBack(file, was: a, "Plan", now: b, "Plan 2"))
        XCTAssertTrue(a.files.contains { $0 === file }); XCTAssertEqual("Plan", file.name)
        try lib.moveFile(a, file, b) // moved again, then renamed: the old undo must not act
        try lib.renameFile(b, file, "Other")
        XCTAssertFalse(try lib.putBack(file, was: a, "Plan", now: b, "Plan 2"))
        XCTAssertTrue(b.files.contains { $0 === file })
    }

    func testPutBackUndoesAFolderMove() throws {
        let a = try lib.newFolder("A"), b = try lib.newFolder("B")
        let inner = try lib.newFolder("Inner", parent: a)
        XCTAssertTrue(try lib.moveFolder(inner, b))
        XCTAssertTrue(try lib.putBack(inner, was: a, "Inner", now: b, "Inner"))
        XCTAssertTrue(inner.parent === a)
        XCTAssertFalse(try lib.putBack(inner, was: a, "Inner", now: b, "Inner")) // already back
    }

    func testRenameKeepsOwnNameFree() throws {
        let f = try lib.newFolder("A")
        let a = try lib.newFile(f, "One")
        _ = try lib.newFile(f, "Two")
        try lib.renameFile(f, a, "One") // its own name is not a clash
        XCTAssertEqual("One", a.name)
        try lib.renameFile(f, a, "Two")
        XCTAssertEqual("Two 2", a.name)
    }

    func testFoldersNestAndHavePaths() throws {
        let a = try lib.newFolder("Physics")
        let b = try lib.newFolder("Labs", parent: a)
        let c = try lib.newFolder("Week 3", parent: b)
        XCTAssertEqual(["Physics", "Labs", "Week 3"], lib.path(c))
        XCTAssertTrue(lib.path(lib.root).isEmpty)
        XCTAssertEqual(ids([a, b, c]), ids(a.allFolders()))
    }

    func testMoveFolderRefusesItsOwnSubtree() throws {
        let a = try lib.newFolder("A"); let b = try lib.newFolder("B", parent: a); let c = try lib.newFolder("C", parent: b)
        XCTAssertFalse(try lib.moveFolder(a, a))
        XCTAssertFalse(try lib.moveFolder(a, c))
        XCTAssertEqual(["A"], lib.path(a))
        XCTAssertTrue(try lib.moveFolder(c, lib.root)) // out to the top
        XCTAssertEqual(["C"], lib.path(c)); XCTAssertTrue(b.folders.isEmpty)
        XCTAssertTrue(try lib.moveFolder(b, c))
        XCTAssertEqual(["C", "B"], lib.path(b))
    }

    func testMoveFolderRenamesOnClash() throws {
        let a = try lib.newFolder("A"); let x = try lib.newFolder("X"); let inner = try lib.newFolder("X", parent: a)
        XCTAssertTrue(try lib.moveFolder(x, a))
        XCTAssertEqual(["X", "X 2"], a.folders.map { $0.name })
        XCTAssertTrue(a === x.parent); XCTAssertTrue(a === inner.parent)
    }

    func testDeleteGoesToTrashAndRestoreBringsItBack() throws {
        let f = try lib.newFolder("A")
        let file = try lib.newFile(f, "One")
        try lib.delete(f, file)
        XCTAssertTrue(f.files.isEmpty); XCTAssertEqual(1, lib.trash.count)
        try lib.deleteFolder(f) // the folder is gone too
        let back = try lib.restore(try lib.trash.single)
        XCTAssertEqual("A", back.name)
        XCTAssertTrue(file === (try back.files.single))
        XCTAssertTrue(lib.trash.isEmpty)
    }

    func testDeletingAFolderTrashesTheWholeSubtreeAndRestoreRebuildsThePath() throws {
        let a = try lib.newFolder("A"); let b = try lib.newFolder("B", parent: a)
        let x = try lib.newFile(a, "One"); let y = try lib.newFile(b, "Deep")
        try lib.deleteFolder(a)
        XCTAssertTrue(lib.folders.isEmpty); XCTAssertFalse(lib.contains(b))
        XCTAssertEqual(2, lib.trash.count)
        let back = try lib.restore(lib.trash.first { $0.file === y }!)
        XCTAssertEqual(["A", "B"], lib.path(back))
        XCTAssertTrue(y === (try back.files.single))
        _ = try lib.restore(try lib.trash.single)
        XCTAssertTrue(x === (try lib.folders.single.files.single)) // joins the folder just remade
    }

    func testPurgeAndEmptyTrashRemoveOnlyWhatIsAsked() throws {
        let f = try lib.newFolder("A")
        let one = try lib.newFile(f, "One"); let two = try lib.newFile(f, "Two"); let three = try lib.newFile(f, "Three")
        try lib.delete(f, one); try lib.delete(f, two); try lib.delete(f, three)
        try lib.purge(lib.trash.first { $0.file === two }!)
        XCTAssertEqual(Set(ids([one, three])), Set(ids(lib.trash.map { $0.file })))
        XCTAssertThrowsError(try lib.purge(Trashed(two, [], 0))) // not in the trash any more
        try lib.emptyTrash()
        XCTAssertTrue(lib.trash.isEmpty)
    }

    func testMoveFileRenamesOnClash() throws {
        let a = try lib.newFolder("A"); let b = try lib.newFolder("B")
        let x = try lib.newFile(a, "Note"); _ = try lib.newFile(b, "Note")
        try lib.moveFile(a, x, b)
        XCTAssertEqual(["Note", "Note 2"], b.files.map { $0.name })
        XCTAssertTrue(a.files.isEmpty)
    }

    func testRecentSearchAndKindFilter() throws {
        let f = try lib.newFolder("A"); let g = try lib.newFolder("G", parent: f)
        let one = try lib.newFile(f, "Alpha"); let two = try lib.newFile(g, "Beta")
        let md = try lib.addFile(f, "Betamd", .markdown)
        XCTAssertEqual(ids([md, two, one]), ids(lib.recent().map { $0.1 }))
        lib.open(one)
        XCTAssertTrue(one === lib.recent().first!.1)
        XCTAssertEqual(Set(ids([two, md])), Set(ids(lib.search(" bet ").map { $0.1 })))
        XCTAssertEqual(ids([md]), ids(lib.search("bet", .markdown).map { $0.1 }))
        XCTAssertEqual(Set(ids([one, two])), Set(ids(lib.recent(kind: .ink).map { $0.1 })))
        XCTAssertTrue(lib.search("").isEmpty)
        XCTAssertThrowsError(try lib.addFile(f, "x", .ink)) { XCTAssertTrue(isIllegal($0)) }
    }

    func testPinsReachDeepItems() throws {
        let a = try lib.newFolder("A"); let b = try lib.newFolder("B", parent: a); let c = try lib.newFolder("C", parent: b)
        let file = try lib.newFile(c, "Deep"); _ = try lib.newFile(c, "Other")
        lib.setPinned(c, true); lib.setPinned(file, true)
        XCTAssertEqual(ids([c]), ids(lib.pinnedFolders()))
        XCTAssertEqual(ids([file]), ids(lib.pinnedFiles().map { $0.1 }))
        XCTAssertTrue(c === (try lib.pinnedFiles().single.0))
        lib.setPinned(c, false)
        XCTAssertTrue(lib.pinnedFolders().isEmpty)
    }

    func testSorting() throws {
        let f = try lib.newFolder("A")
        let b = try lib.newFile(f, "banana"); let a = try lib.newFile(f, "Apple"); let c = try lib.newFile(f, "cherry")
        lib.open(b)
        XCTAssertEqual(ids([a, b, c]), ids(lib.sorted(f.files, .name)))
        XCTAssertEqual(ids([b, c, a]), ids(lib.sorted(f.files, .edited)))
        XCTAssertEqual(ids([c, a, b]), ids(lib.sorted(f.files, .created)))
    }

    func testFolderColour() throws {
        let f = try lib.newFolder("A", 0xFF4A78C2)
        XCTAssertEqual(0xFF4A78C2, f.color)
        XCTAssertNil(try lib.newFolder("B").color)
    }

    func testAgoText() {
        XCTAssertEqual("Edited just now", agoText(100_000, 70_000))
        XCTAssertEqual("Edited 5 min ago", agoText(600_000, 300_000))
        XCTAssertEqual("Edited 3 h ago", agoText(3 * 3_600_000, 0))
        XCTAssertEqual("Edited 2 days ago", agoText(2 * 86_400_000, 0))
    }
}
