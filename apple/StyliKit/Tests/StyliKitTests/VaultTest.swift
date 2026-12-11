import XCTest
@testable import StyliKit

// ---- Helpers shared by the vault's tests (Java's File and JUnit's ways, on URLs) ----

/// Files.createTempDirectory: a new empty folder under the system's temporary folder.
func makeTempDir(_ prefix: String) -> URL {
    let d = URL(fileURLWithPath: FileManager.default.temporaryDirectory.path, isDirectory: false).child("\(prefix)\(UUID().uuidString)")
    try! FileManager.default.createDirectory(atPath: d.path, withIntermediateDirectories: true)
    return d
}
/// File(base, path).
func file(_ base: URL, _ path: String) -> URL { base.child(path) }
/// File(path).
func fileAt(_ path: String) -> URL { URL(fileURLWithPath: path, isDirectory: false) }
extension URL {
    func writeBytes(_ d: Data) { _ = FileManager.default.createFile(atPath: path, contents: d) }
    func writeText(_ s: String) { writeBytes(Data(s.utf8)) }
    var bytes: Data { FileManager.default.contents(atPath: path) ?? Data() }
    var text: String { String(decoding: bytes, as: UTF8.self) }
    /// Java's setLastModified, in milliseconds.
    func setLastModified(_ ms: Int) { try! FileManager.default.setAttributes([.modificationDate: Date(timeIntervalSince1970: Double(ms) / 1000)], ofItemAtPath: path) }
}
/// Kotlin's == on what MiniJson reads: maps by their entries, in any order; lists in order.
func jsonEq(_ a: Any?, _ b: Any?) -> Bool {
    switch (a, b) {
    case (nil, nil): return true
    case let (x as JsonMap, y as JsonMap): return x.count == y.count && x.allSatisfy { y.contains($0.key) && jsonEq($0.value, y[$0.key]) }
    case let (x as [Any?], y as [Any?]): return x.count == y.count && zip(x, y).allSatisfy { jsonEq($0, $1) }
    case let (x as Bool, y as Bool): return x == y
    case let (x as Int, y as Int): return x == y
    case let (x as String, y as String): return x == y
    case let (x as Decimal, y as Decimal): return x == y
    case let (x as JsonNumber, y as JsonNumber): return x == y
    default: return false
    }
}
/// java.util.concurrent.CountDownLatch.
final class CountDownLatch {
    private let cond = NSCondition()
    private var count: Int
    init(_ count: Int) { self.count = count }
    func countDown() { cond.lock(); if count > 0 { count -= 1 }; cond.broadcast(); cond.unlock() }
    func await() { cond.lock(); while count > 0 { cond.wait() }; cond.unlock() }
    /// await(timeout): true if it reached zero in time.
    func await(seconds: Double) -> Bool {
        let until = Date(timeIntervalSinceNow: seconds)
        cond.lock(); defer { cond.unlock() }
        while count > 0 { if !cond.wait(until: until) { return count == 0 } }
        return true
    }
}
let BLACK: UInt32 = 0xFF000000
struct NotSingle: Error { let count: Int }
extension Array {
    /// Kotlin's single(): the one element, or a failure (the test stops there).
    var single: Element { get throws { guard count == 1 else { throw NotSingle(count: count) }; return self[0] } }
}

// Saves a library to a temporary folder, reads it back with a new Vault (as if the app restarted), and checks the files on disk.
final class VaultTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func lib() -> Library { Library { self.now += 1; return self.now - 1 } }
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }

    override func setUp() { dir = makeTempDir("vault") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private func pts(_ xy: Int...) -> [Pt] { stride(from: 0, to: xy.count, by: 2).enumerated().map { i, k in Pt(Float(xy[k]), Float(xy[k + 1]), i * 10, 0.5) } }

    private func reload() -> Library { vault().load() }

    func testFoldersFilesAndTheirDetailsSurviveARestart() throws {
        let v = vault(); let l = v.load()
        let physics = try l.newFolder("Physics", 0xFF4A78C2); let labs = try l.newFolder("Labs", parent: physics)
        let a = try l.newFile(physics, "Lecture 1"); try l.newFile(labs, "Pendulum"); try l.newFile(l.root, "Loose")
        l.setPinned(a, true); l.setPinned(physics, true)
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(100, 100, 200, 220))
        XCTAssertTrue(v.save(l).isEmpty)
        let back = reload()
        XCTAssertEqual(["Physics"], back.root.folders.map { $0.name })
        let p = try back.root.folders.single
        XCTAssertEqual(0xFF4A78C2, p.color); XCTAssertTrue(p.pinned)
        XCTAssertEqual(["Labs"], p.folders.map { $0.name })
        XCTAssertEqual(["Lecture 1"], p.files.map { $0.name }); try XCTAssertTrue(p.files.single.pinned)
        try XCTAssertEqual(1, p.files.single.notebook!.current.items.count)
        try XCTAssertEqual(["Pendulum"], p.folders.single.files.map { $0.name })
        XCTAssertEqual(["Loose"], back.root.files.map { $0.name })
        try XCTAssertEqual(a.created, p.files.single.created)
    }

    func testEditsAreAppendedNotRewrittenAndUndoneStrokesStayUndone() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "N"); let page = f.notebook!.current
        _ = page.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.save(l)
        let log = pageFile(dir, "N.ink/page-001")
        let size1 = log.length
        let s = page.add(.pen, BLACK, 40, pts(9, 9, 12, 12))
        v.save(l)
        XCTAssertTrue(log.length > size1)
        _ = page.undo(); v.save(l) // the undo is written as an erase, the log only grows
        let got = try reload().root.files.single.notebook!.current
        XCTAssertEqual(1, got.items.count); XCTAssertFalse(got.items.contains { $0.id == s.id })
    }

    func testRenamingAndMovingMoveTheFilesOnDisk() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFolder("A"); let b = try l.newFolder("B")
        let f = try l.newFile(a, "Note"); _ = f.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.save(l)
        try l.renameFile(a, f, "Renamed"); try l.moveFile(a, f, b); try l.renameFolder(b, "B2")
        v.save(l)
        XCTAssertFalse(file(dir, "A/Note.ink").exists); XCTAssertTrue(pageFile(dir, "B2/Renamed.ink/page-001").exists)
        XCTAssertEqual(["Renamed"], reload().root.folders.first { $0.name == "B2" }!.files.map { $0.name })
        try l.moveFolder(b, a); v.save(l) // a folder with a file in it moves as one
        XCTAssertTrue(pageFile(dir, "A/B2/Renamed.ink/page-001").exists)
        try l.renameFile(b, f, "Again"); v.save(l) // and what is inside still follows
        XCTAssertTrue(file(dir, "A/B2/Again.ink").isDir)
    }

    func testDeletingMovesToTrashAndRestoreAndPurgeWork() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFolder("A"); let keep = try l.newFile(a, "Keep"); try l.newFile(a, "Gone")
        _ = keep.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.save(l)
        try l.delete(a, keep); try l.deleteFolder(a) // the folder goes too, with Gone inside it
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertFalse(file(dir, "A").exists)
        XCTAssertEqual(2, file(dir, ".trash").listFiles()!.count)
        let back = reload()
        XCTAssertEqual(Set(["Keep", "Gone"]), Set(back.trash.map { $0.file.name }))
        XCTAssertEqual(["A"], back.trash.first { $0.file.name == "Keep" }!.from)
        let vv = vault(); let l2 = vv.load()
        try l2.restore(l2.trash.first { $0.file.name == "Keep" }!); vv.save(l2)
        XCTAssertTrue(pageFile(dir, "A/Keep.ink/page-001").exists); XCTAssertFalse(file(dir, "A/Keep.ink/trash.json").exists)
        XCTAssertEqual(1, l2.trash.count)
        try l2.purge(l2.trash.single); vv.save(l2)
        XCTAssertEqual(0, file(dir, ".trash").listFiles()!.count)
        try XCTAssertEqual(1, vault().load().root.folders.single.files.count) // Keep is still there
    }

    func testADeletedPageKeepsItsFileAndAnUndoBringsItBack() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "N"); let nb = f.notebook!
        let p1 = nb.current; _ = p1.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        let p2 = try nb.add(p1, .right)!; _ = p2.add(.pen, BLACK, 40, pts(7, 7, 9, 9))
        v.save(l)
        try XCTAssertEqual(2, reload().root.files.single.notebook!.pages.count)
        _ = nb.deletePage(p2); v.save(l)
        XCTAssertTrue(pageFile(dir, "N.ink/.deleted/page-002").exists)
        try XCTAssertEqual(1, reload().root.files.single.notebook!.pages.count)
        _ = nb.undoPage(); v.save(l)
        try XCTAssertEqual(2, reload().root.files.single.notebook!.pages.count)
    }

    func testOddNamesAreSafeAndNeverClash() throws {
        let v = vault(); let l = v.load()
        try l.newFile(l.root, "a/b"); try l.newFile(l.root, "a_b"); try l.newFile(l.root, ".hidden")
        XCTAssertTrue(v.save(l).isEmpty)
        let back = reload()
        XCTAssertEqual(Set(["a/b", "a_b", ".hidden"]), Set(back.root.files.map { $0.name }))
        XCTAssertEqual(3, back.root.files.count)
    }

    func testAnUnreadableFileIsLeftAloneAndReported() throws {
        let v = vault(); let l = v.load()
        try l.newFile(l.root, "Fine"); try l.newFile(l.root, "Broken")
        v.save(l)
        let broken = pageFile(dir, "Broken.ink/page-001")
        broken.writeBytes(Data([1, 2, 3, 4]))
        let v2 = vault(); let back = v2.load()
        XCTAssertEqual(["Fine"], back.root.files.map { $0.name })
        XCTAssertEqual(1, v2.problems.count)
        XCTAssertTrue(broken.exists) // never touched
    }

    func testCleanSavesChangeNothingAndNumbersNeverRepeat() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "N"); _ = f.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.save(l); XCTAssertFalse(v.dirty(l))
        let seq1 = Int(file(dir, ".styli/seq").text.trimmingCharacters(in: .whitespaces))!
        let l2 = vault().load(); let v2 = vault()
        _ = try l2.root.files.single.notebook!.current.add(.pen, BLACK, 40, pts(2, 2, 6, 6))
        v2.save(l2)
        let numbers = try InkLogReader.read(pageFile(dir, "N.ink/page-001").bytes).lastSeq.values.max()
        XCTAssertNotNil(numbers); XCTAssertTrue(numbers! >= seq1) // the second run carried on after the first one's numbers
    }

    func testAnEmptyOrMissingFolderLoadsAsAnEmptyLibrary() {
        let l = Vault(file(dir, "nothing-here")).load()
        XCTAssertTrue(l.root.folders.isEmpty && l.root.files.isEmpty && l.trash.isEmpty)
        XCTAssertNil(l.root.disk)
    }

    func testAPictureAndItsFileComeBack() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "Pics"); let nb = f.notebook!
        let bytes = Data([9, 8, 7, 6, 5])
        let sha = nb.pictureFiles.put(bytes)
        _ = nb.current.addPicture { Picture($0, 0, 0, 500, 400, "\(sha).jpg", sha, 50, 40) }
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertTrue(file(dir, "Pics.ink/pictures/\(sha).jpg").exists)
        let back = try reload().root.files.single.notebook!
        try XCTAssertEqual(sha, back.current.pictures.single.sha)
        XCTAssertEqual(bytes, back.pictureFiles.get(sha)!)
    }

    func testAPictureWhoseFileIsMissingIsReportedAndStaysUnsaved() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "Pics")
        _ = f.notebook!.current.addPicture { Picture($0, 0, 0, 500, 400, "zz.jpg", String(repeating: "zz", count: 32), 50, 40) } // its bytes were never stored
        XCTAssertEqual(1, v.save(l).count)
        XCTAssertTrue(v.dirty(l)) // still waiting, tried again next time
    }

    func testSettingsSurviveARestartAndBadValuesAreIgnored() {
        let v = vault(); let s = AppSettings()
        s.pLines = 0; s.pHold = 3; s.solid = true; s.gridScroll = false; s.scroll = 1
        try! v.writeSettings(s.snapshot())
        let back = AppSettings(); if let m = vault().readSettings() { back.restore(m) }
        XCTAssertTrue(jsonEq(s.snapshot(), back.snapshot()))
        let odd = AppSettings(); odd.restore(["pLines": 9, "pHold": -1, "solid": "yes", "scroll": 3])
        XCTAssertEqual(2, odd.pLines); XCTAssertEqual(1, odd.pHold); XCTAssertFalse(odd.solid); XCTAssertEqual(3, odd.scroll)
        let v3 = vault(); _ = file(dir, ".styli/settings.json").delete(); XCTAssertNil(v3.readSettings())
    }

    func testClipsAndTheirPicturesSurviveARestartInOrder() throws {
        let m = PageModel()
        let a = m.add(.pen, BLACK, 40, pts(100, 100, 200, 220))
        let t = m.addText(300, 400, 2000, 400, "hello")
        let tb = m.addTable(500, 500, 6000, 3000, 3, 4)!
        let pic = m.addPicture { Picture($0, 10, 10, 800, 600, "ab.jpg", String(repeating: "ab", count: 32), 80, 60) }
        _ = m.arrange([a.id], .front)
        let clip = Clip.of("My clip", m, [a.id, t.id, tb.id, pic.id]) { _ in Box(0.0, 0.0, 1000.0, 800.0) }!
        let shelf = ClipShelf(); let added = shelf.add(clip); _ = shelf.pictures.put(Data([1, 2, 3]))
        let v = vault()
        try v.saveClips(shelf)
        let back = vault().loadClips()
        XCTAssertEqual(1, back.clips.count)
        let c = try back.clips.single
        XCTAssertEqual("My clip", c.name); XCTAssertEqual(added.order, c.order)
        XCTAssertEqual(added.items.map { $0.id }, c.items.map { $0.id }); XCTAssertEqual(added.tables.map { $0.id }, c.tables.map { $0.id })
        XCTAssertEqual(added.width, c.width); XCTAssertEqual(added.height, c.height)
        // renaming and deleting rewrite the files: no stale clip is left to come back
        try shelf.rename(shelf.clips.single, "Renamed"); try v.saveClips(shelf)
        try XCTAssertEqual("Renamed", vault().loadClips().clips.single.name)
        try shelf.remove(shelf.clips.single); try v.saveClips(shelf)
        XCTAssertEqual(0, vault().loadClips().clips.count)
        XCTAssertEqual([String](), file(dir, ".styli/clips").listNames()!.filter { $0.hasPrefix("clip-") })
    }

    func testPenSettingsAreKept() {
        let s = AppSettings(); s.penColor = 0xFFAA0000; s.penWidth = 80; s.highlighterColor = 0x66112233; s.highlighterWidth = 600
        try! vault().writeSettings(s.snapshot())
        let b = AppSettings(); if let m = vault().readSettings() { b.restore(m) }
        XCTAssertTrue(jsonEq(s.snapshot(), b.snapshot()))
        let odd = AppSettings(); odd.restore(["penWidth": 0, "highlighterWidth": 99999])
        XCTAssertEqual(40, odd.penWidth); XCTAssertEqual(400, odd.highlighterWidth)
    }

    func testANotesOwnToolViewAndPensAreKeptWithIt() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "N"); try l.newFile(l.root, "Other")
        f.view = ["tool": "LASSO", "zoom": 1500, "left": -300, "top": 12000, "penColor": Int(Int32(bitPattern: 0xFFAA0000)), "penWidth": 60]
        XCTAssertTrue(v.dirty(l)); v.save(l); XCTAssertFalse(v.dirty(l))
        let back = reload().root.files
        let n = back.first { $0.name == "N" }!; let o = back.first { $0.name == "Other" }!
        XCTAssertEqual(InkTool.lasso, NoteView.tool(n.view))
        let vs = NoteView.view(n.view)!
        XCTAssertEqual(1.5, vs.zoom, accuracy: 0.0); XCTAssertEqual(-300.0, vs.left, accuracy: 0.0); XCTAssertEqual(12000.0, vs.top, accuracy: 0.0)
        XCTAssertEqual(0xFFAA0000, UInt32(truncatingIfNeeded: n.view!["penColor"] as! Int))
        XCTAssertNil(o.view); XCTAssertNil(NoteView.tool(o.view)); XCTAssertNil(NoteView.view(o.view)) // a note never left has nothing kept
        XCTAssertNil(NoteView.view(["zoom": 0, "left": 0, "top": 0])) // a zoom of nothing is ignored
        XCTAssertNil(NoteView.tool(["tool": "NOT_A_TOOL"]))
        f.view!.put("top", 13000); XCTAssertTrue(v.dirty(l)) // moving the view makes it save again
    }

    func testPenDefaultsAndStartingViewSettingsAreKept() {
        let s = AppSettings(); s.pens = 1; s.defPenColor = 0xFF1B3A8A; s.defPenWidth = 60; s.defHighlighterColor = 0x9969F0AE; s.defHighlighterWidth = 600; s.startFit = true
        try! vault().writeSettings(s.snapshot())
        let b = AppSettings(); if let m = vault().readSettings() { b.restore(m) }
        XCTAssertTrue(jsonEq(s.snapshot(), b.snapshot()))
        let odd = AppSettings(); odd.restore(["pens": 7, "defPenWidth": 0])
        XCTAssertEqual(0, odd.pens); XCTAssertEqual(40, odd.defPenWidth)
    }

    func testAPickedFolderBecomesAPathAndOddOnesAreRefused() {
        let primary = fileAt("/storage/emulated/0")
        XCTAssertEqual(file(primary, "Documents/Notes"), Storage.treeIdToFile("primary:Documents/Notes", primary))
        XCTAssertEqual(primary, Storage.treeIdToFile("primary:", primary))
        XCTAssertEqual(fileAt("/storage/1A2B-3C4D/Notes"), Storage.treeIdToFile("1A2B-3C4D:Notes", primary))
        XCTAssertNil(Storage.treeIdToFile("raw:/data/x", primary)) // not a storage volume
        XCTAssertNil(Storage.treeIdToFile("primary:a/../../etc", primary))
        XCTAssertNil(Storage.treeIdToFile("nocolon", primary))
        XCTAssertTrue(Storage.overlaps(file(dir, "a"), file(dir, "a/b"))); XCTAssertTrue(Storage.overlaps(file(dir, "a/b"), file(dir, "a")))
        XCTAssertFalse(Storage.overlaps(file(dir, "a"), file(dir, "ab"))) // a name that only starts the same is another folder
    }

    func testMovingCopiesEverythingAndLeavesTheOldFolderAlone() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFile(try l.newFolder("A"), "N"); _ = f.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        try l.delete(l.root.folders.single, f)
        v.save(l); try v.writeSettings(AppSettings().snapshot())
        let dest = file(makeTempDir("moved"), "Notes")
        defer { _ = dest.parentDir.deleteRecursively() }
        XCTAssertNil(v.copyTo(dest))
        let back = Vault(dest).load()
        XCTAssertEqual(1, back.trash.count); try XCTAssertEqual(1, back.trash.single.file.notebook!.current.items.count)
        XCTAssertNotNil(Vault(dest).readSettings())
        XCTAssertFalse(file(dir, ".trash").listNames()!.isEmpty) // the old folder is untouched
        XCTAssertNotNil(v.copyTo(dest)) // a folder that now has notes in it is refused, not merged
    }

    func testSmallJsonRoundTrips() throws {
        let m: JsonMap = ["name": "A \"q\"\n\\ é", "n": 5_000_000_000, "b": true, "x": nil, "l": ["a", "b c"] as [Any?], "e": [Any?]()]
        XCTAssertTrue(jsonEq(m, try MiniJson.parse(MiniJson.write(m))))
    }

    // ---- autosave: while a note is open only that note is written ----

    func testAutosaveWritesOnlyTheOpenNote() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A"); let b = try l.newFile(l.root, "B")
        XCTAssertTrue(v.save(l).isEmpty); v.autosave(l, a) // the first call after opening settles on the open note
        try l.renameFile(l.root, b, "B2") // a change outside the open note
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        XCTAssertTrue(v.autosave(l, a)!.isEmpty) // outside changed, so this one is the full save
        _ = file(dir, "B2.ink/file.json").delete() // now only the open note may be touched
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(9, 9, 12, 12))
        XCTAssertTrue(v.autosave(l, a)!.isEmpty)
        XCTAssertFalse(file(dir, "B2.ink/file.json").exists) // the other note was not visited
        v.flush(); v.autosave(l, a) // the finished write is settled
        XCTAssertNil(v.autosave(l, a)) // nothing new: nothing written
        v.flush()
        XCTAssertEqual(2, reload().root.files.first { $0.name == "A" }!.notebook!.current.items.count)
        XCTAssertTrue(v.autosave(l, nil)!.isEmpty) // leaving the note: its scroll position is saved now
        XCTAssertNil(v.autosave(l, nil)) // and everything else was already saved when it changed
    }

    func testAutosaveKeepsEveryStrokeAcrossManySavesAndRenamesWaitForNothingLost() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A")
        v.save(l)
        for k in 0..<5 {
            _ = a.notebook!.current.add(.pen, BLACK, 40, pts(k, k, k + 3, k + 3))
            XCTAssertTrue(v.autosave(l, a)!.isEmpty)
        }
        try l.renameFile(l.root, a, "A renamed") // the open note itself is renamed: that is a full save
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(7, 7, 9, 9))
        XCTAssertTrue(v.autosave(l, a)!.isEmpty)
        v.flush()
        try XCTAssertEqual(6, reload().root.files.single.notebook!.current.items.count)
        try XCTAssertEqual("A renamed", reload().root.files.single.name)
    }

    func testScrollingAloneIsSavedWhenTheNoteIsLeftNotEverySecond() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A")
        v.save(l); v.autosave(l, a)
        a.view = ["x": 5]
        XCTAssertNil(v.autosave(l, a)) // still in the note: nothing written
        XCTAssertFalse(file(dir, "A.ink/view.json").exists)
        XCTAssertTrue(v.autosave(l, nil)!.isEmpty) // leaving it
        XCTAssertTrue(file(dir, "A.ink/view.json").exists)
    }

    func testStrokesAddedWhileAWriteIsInFlightAreNotLostOrWrittenTwice() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A"); v.save(l); v.autosave(l, a)
        let gate = CountDownLatch(1)
        v.beforeWrite = { gate.await() } // the first write waits here, on the writer thread
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        XCTAssertTrue(v.autosave(l, a)!.isEmpty) // handed to the writer, not yet on disk
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(9, 9, 12, 12))
        XCTAssertTrue(v.autosave(l, a)!.isEmpty) // the first stroke is not sent again
        gate.countDown(); v.beforeWrite = nil
        XCTAssertTrue(v.flush().isEmpty)
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(20, 20, 25, 25))
        v.autosave(l, a); v.flush()
        try XCTAssertEqual(3, reload().root.files.single.notebook!.current.items.count)
        XCTAssertNil(v.autosave(l, a).flatMap { $0.isEmpty ? nil : $0 }) // nothing left over
    }

    func testAFailedBackgroundWriteIsReportedAndTheStrokesAreSentAgain() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A"); v.save(l); v.autosave(l, a)
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.beforeWrite = { throw ModelError.io("disk full") }
        v.autosave(l, a)
        let failed = v.flush()
        try XCTAssertTrue(failed.single.contains("disk full"))
        v.beforeWrite = nil
        XCTAssertTrue(v.autosave(l, a)!.isEmpty) // tried again
        v.flush()
        try XCTAssertEqual(1, reload().root.files.single.notebook!.current.items.count)
    }

    func testAFullSaveWaitsForTheBackgroundWritesFirst() throws {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A"); v.save(l); v.autosave(l, a)
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.autosave(l, a)
        try l.renameFile(l.root, a, "Renamed")
        XCTAssertTrue(v.save(l).isEmpty) // no flush by hand: save does it
        try XCTAssertEqual(1, reload().root.files.single.notebook!.current.items.count)
    }

    // ---- autosave saves only what changed: opening, pinning, renaming and moving no longer walk the library ----

    private func twoNotes() throws -> (Library, Vault, (NoteFile, NoteFile)) {
        let v = vault(); let l = v.load()
        let a = try l.newFile(l.root, "A"); let b = try l.newFile(l.root, "B")
        _ = a.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        XCTAssertTrue(v.save(l).isEmpty)
        return (l, v, (a, b))
    }

    func testOpeningANoteWritesOnlyThatNote() throws {
        let (l, v, ab) = try twoNotes(); let a = ab.0
        _ = file(dir, "B.ink/file.json").delete(); _ = file(dir, "A.ink/file.json").delete()
        l.open(a)
        XCTAssertTrue(v.autosave(l, a)!.isEmpty)
        XCTAssertTrue(file(dir, "A.ink/file.json").exists)
        XCTAssertFalse(file(dir, "B.ink/file.json").exists) // the other note was not visited
    }

    func testPinningANoteOrAFolderWritesOnlyItsOwnFile() throws {
        let (l, v, ab) = try twoNotes(); let a = ab.0
        let f = try l.newFolder("F"); v.save(l)
        _ = file(dir, "B.ink/file.json").delete()
        l.setPinned(a, true); l.setPinned(f, true)
        XCTAssertTrue(v.autosave(l, nil)!.isEmpty)
        XCTAssertFalse(file(dir, "B.ink/file.json").exists)
        let back = reload()
        XCTAssertTrue(back.root.files.first { $0.name == "A" }!.pinned); try XCTAssertTrue(back.root.folders.single.pinned)
    }

    func testRenamingAndMovingANoteOrAFolderIsSavedWithoutTheFullPass() throws {
        let (l, v, ab) = try twoNotes(); let a = ab.0
        let f = try l.newFolder("F"); let g = try l.newFolder("G"); let inside = try l.newFile(f, "Inside"); v.save(l)
        _ = file(dir, "B.ink/file.json").delete() // a note nobody touches: the pass must not visit it
        try l.renameFile(l.root, a, "A2")
        try l.moveFile(f, inside, g)
        try l.renameFolder(f, "F2")
        let got = v.autosave(l, nil); XCTAssertEqual([String](), got)
        XCTAssertFalse(file(dir, "B.ink/file.json").exists)
        let back = reload()
        XCTAssertEqual(Set(["A2", "B"]), Set(back.root.files.map { $0.name }))
        XCTAssertEqual(1, back.root.files.first { $0.name == "A2" }!.notebook!.current.items.count) // the ink moved with it
        XCTAssertEqual(["F2", "G"], back.root.folders.map { $0.name }.sorted())
        XCTAssertEqual(["Inside"], back.root.folders.first { $0.name == "G" }!.files.map { $0.name })
        XCTAssertTrue(back.root.folders.first { $0.name == "F2" }!.files.isEmpty)
    }

    func testRenamingAFolderKeepsTheNotesInsideItAndANewNoteOrADeleteIsSaved() throws {
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let n = try l.newFile(f, "N")
        _ = n.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        v.save(l)
        try l.renameFolder(f, "Renamed")
        XCTAssertNil(v.autosave(l, nil)) // the rename happened on the spot: nothing is left to save
        _ = n.notebook!.current.add(.pen, BLACK, 40, pts(9, 9, 12, 12)) // the note's path moved: writes must follow
        try l.newFile(f, "Fresh")
        try l.delete(l.root.folders.single, n) // to the trash
        XCTAssertTrue(v.autosave(l, nil)!.isEmpty); v.flush()
        let back = reload()
        try XCTAssertEqual(["Fresh"], back.root.folders.single.files.map { $0.name })
        XCTAssertEqual(["N"], back.trash.map { $0.file.name })
        try XCTAssertEqual(2, back.trash.single.file.notebook!.current.items.count)
    }

    func testANoteMovedOutOfAFolderThatIsRenamedInTheSameSaveStillMoves() throws { // the full save used to fail on this, every time
        let v = vault(); let l = v.load()
        let f = try l.newFolder("F"); let g = try l.newFolder("G"); let inside = try l.newFile(f, "Inside")
        _ = inside.notebook!.current.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        XCTAssertTrue(v.save(l).isEmpty)
        try l.moveFile(f, inside, g); try l.renameFolder(f, "F2")
        XCTAssertEqual([String](), v.save(l))
        try XCTAssertEqual(1, reload().root.folders.first { $0.name == "G" }!.files.single.notebook!.current.items.count)
    }

    func testADeletedPageBroughtBackByAnUndoIsBackOnDiskAfterAnAutosave() throws { // the autosave used to skip it: the page came back empty after a restart
        let v = vault(); let l = v.load()
        let f = try l.newFile(l.root, "N"); let nb = f.notebook!
        let p1 = nb.current; _ = p1.add(.pen, BLACK, 40, pts(1, 1, 5, 5))
        let p2 = try nb.add(p1, .right)!; _ = p2.add(.pen, BLACK, 40, pts(7, 7, 9, 9))
        v.autosave(l, f); v.flush()
        _ = nb.deletePage(p2); v.autosave(l, f); v.flush()
        XCTAssertTrue(pageFile(dir, "N.ink/.deleted/page-002").exists)
        _ = nb.undoPage(); v.autosave(l, f); v.flush()
        XCTAssertTrue(pageFile(dir, "N.ink/page-002").exists)
        try XCTAssertEqual(2, reload().root.files.single.notebook!.pages.count)
    }
}
