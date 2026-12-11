import XCTest
@testable import StyliKit

// Deleting a synced notebook goes through the sync core's trash. The core itself is tested in Go (core/mobile); here it is a
// fake that asks for folders and moves them the way the real one does.
final class VaultNotebookTrashTest: XCTestCase {
    private var dir: URL!
    private var v: Vault!
    private var l: Library!
    private var core: Fake!
    private var now = 1_000

    private final class Fake: CoreTrash {
        unowned let t: VaultNotebookTrashTest
        init(_ t: VaultNotebookTrashTest) { self.t = t }
        var known = ["F/N.ink": "id1"]
        var `where`: [String: (String, Bool)] = [:] // id -> (path, this device only)
        var log: [String] = []
        var refuse: String?
        private func last(_ p: String) -> String { p.range(of: "/", options: .backwards).map { String(p[$0.upperBound...]) } ?? p }
        private func files(_ id: String, _ path: String) -> URL { file(t.dir, ".ids/trash/\(id)/files/\(last(path))") }
        private func held(_ path: String, _ move: () -> Bool) throws {
            if !t.v.lock.hold(path) { throw ModelError.io("it is open, or still being saved") }
            defer { t.v.lock.release(path, "") }
            if !move() { throw ModelError.io("could not move it") }
        }
        private func take(_ id: String, _ here: Bool) throws {
            if let r = refuse { throw ModelError.io(r) }
            let p = known.first { $0.value == id }!.key
            _ = files(id, p).parentDir.mkdirs()
            try held(p) { file(t.dir, p).renameTo(files(id, p)) }
            `where`[id] = (p, here); known[p] = nil; log.append((here ? "clear " : "everywhere ") + id)
        }
        func idFor(_ rel: String) -> String? { known[rel] }
        func deleteEverywhere(_ id: String) throws { try take(id, false) }
        func clearHere(_ id: String) throws { try take(id, true) }
        func list() throws -> [CoreTrashed] {
            `where`.map { id, w in
                let p = w.0
                let folder = p.range(of: "/", options: .backwards).map { String(p[..<$0.lowerBound]) } ?? ""
                return CoreTrashed(id, last(p), folder, 1, w.1, files(id, p).relative(to: t.dir))
            }
        }
        func restore(_ id: String) throws -> String {
            let p = `where`[id]!.0
            if file(t.dir, p).exists { throw ModelError.io("something with that name is already there") }
            _ = file(t.dir, p).parentDir.mkdirs()
            try held(p) { files(id, p).renameTo(file(t.dir, p)) }
            `where`[id] = nil; known[p] = id
            return p
        }
        func forever(_ id: String) throws { _ = files(id, `where`[id]!.0).deleteRecursively(); `where`[id] = nil }
    }

    @discardableResult private func ink(_ x: NoteFile) -> Item { x.notebook!.current.add(.pen, BLACK, 40, [Pt(1, 1, 0, 0.5), Pt(5, 5, 10, 0.5)]) }
    private func start() { v = Vault(dir, clock: { self.now += 1; return self.now - 1 }); v.settleMs = -1; l = v.load(pages: false) }
    private var f: Folder { get throws { try l.root.folders.single } }
    private var n: NoteFile { get throws { try f.files.single } }
    private func read(_ x: NoteFile, file: StaticString = #filePath, line: UInt = #line) throws { XCTAssertTrue(v.attachPages(x, x.disk!, try v.readPages(x.disk!)), file: file, line: line) }
    private func del(_ scope: DeleteScope, _ x: Any...) throws -> String? { try deleteItems(l, x, scope, NSLock()) }
    private func restore() throws -> String? { try restoreItems(l, l.trash, NSLock()).1 }
    private func settled() { v.afterCore(l); v.autosave(l, nil); v.flush(); v.afterCore(l); v.autosave(l, nil) }

    override func setUpWithError() throws {
        dir = makeTempDir("nt")
        let first = Vault(dir, clock: { self.now += 1; return self.now - 1 })
        let x = first.load(); let p = try x.newPdf(try x.newFolder("F"), "N", [(100, 100)]); ink(p); x.setPinned(p, true); XCTAssertTrue(first.save(x).isEmpty)
        start(); core = Fake(self); v.coreTrash = core; try read(try n)
    }
    override func tearDown() { _ = dir.deleteRecursively() }

    func testEverywhereGoesThroughTheCoreAndComesBackWhole() throws {
        let x = try n; let made = x.created
        XCTAssertNil(try del(.everywhere, x))
        XCTAssertEqual(["everywhere id1"], core.log)
        XCTAssertTrue(try f.files.isEmpty); XCTAssertEqual("id1", try l.trash.single.coreId); XCTAssertFalse(try l.trash.single.stillOnAtrium)
        XCTAssertFalse(file(dir, ".trash").exists)
        settled() // what the core did there is followed, and changes nothing more
        XCTAssertFalse(file(dir, "F/N.ink").exists); XCTAssertEqual(1, l.trash.count)
        XCTAssertThrowsError(try l.restore(try l.trash.single)) { XCTAssertTrue(isIo($0)) } // only the core can take it out
        XCTAssertNil(try restore())
        XCTAssertNil(try n.notebook) // read again: the core may have put back something else
        settled()
        XCTAssertTrue(try x === n); XCTAssertEqual(file(dir, "F/N.ink"), try n.disk); XCTAssertTrue(l.trash.isEmpty)
        try read(try n); XCTAssertEqual(1, try n.notebook!.current.items.count); XCTAssertTrue(try n.pinned); XCTAssertEqual(made, try n.created)
        XCTAssertNil(v.autosave(l, nil)); XCTAssertTrue(v.lock.use(try n))
    }

    func testThisDeviceIsMarkedStillOnTheAtrium() throws {
        XCTAssertNil(try del(.thisDevice, try n))
        XCTAssertEqual(["clear id1"], core.log); XCTAssertTrue(try l.trash.single.stillOnAtrium)
    }

    func testARefusalChangesNothing() throws {
        core.refuse = "this note has changes the atrium doesn't have yet"
        XCTAssertTrue(try del(.thisDevice, try n)!.contains("atrium doesn't have"))
        XCTAssertTrue(l.trash.isEmpty); XCTAssertTrue(file(dir, "F/N.ink").isDir); XCTAssertTrue(v.lock.use(try n))
    }

    func testAStrokeNotSavedYetGoesWithIt() throws {
        let x = try n
        _ = v.lock.use(x); ink(x); v.lock.leave(x) // closed a moment ago
        XCTAssertNil(try del(.everywhere, x))
        XCTAssertNil(try restore()); settled()
        try read(try n); XCTAssertEqual(2, try n.notebook!.current.items.count)
    }

    func testAnOpenNoteIsNotDeleted() throws {
        _ = v.lock.use(try n)
        XCTAssertTrue(try del(.everywhere, try n)!.contains("open"))
        XCTAssertTrue(file(dir, "F/N.ink").isDir); XCTAssertTrue(l.trash.isEmpty)
    }

    func testAfterARestartTheTrashShowsItAsItIsAndRestoringKeepsIt() throws {
        let made = try n.created
        XCTAssertNil(try del(.everywhere, try f))
        XCTAssertTrue(l.root.folders.isEmpty)
        start(); v.coreTrash = core
        XCTAssertTrue(v.applyCoreTrash(l, try core.list()))
        let t = try l.trash.single
        XCTAssertEqual("N", t.file.name); XCTAssertEqual(FileKind.pdf, t.file.kind); XCTAssertEqual(made, t.file.created); XCTAssertEqual(["F"], t.from)
        try read(t.file); XCTAssertEqual(1, t.file.notebook!.current.items.count) // its cover can be drawn
        settled(); v.save(l)
        XCTAssertNil(try restore()); settled()
        XCTAssertEqual("N", try n.name); XCTAssertNil(try n.notebook); XCTAssertEqual(file(dir, "F/N.ink"), try n.disk); try read(try n)
        XCTAssertTrue(jsonEq(["title": "N", "kind": "pdf", "made": made] as JsonMap, try MiniJson.parse(file(dir, "F/N.ink/note.json").text)))
        XCTAssertEqual(made, try MiniJson.parse(file(dir, "F/N.ink/file.json").text)["created"] as? Int)
    }

    func testNothingIsEverWrittenInTheCoresTrash() throws {
        XCTAssertNil(try del(.everywhere, try n))
        start(); v.coreTrash = core; v.applyCoreTrash(l, try core.list())
        func look() -> [String: Data] { Dictionary(uniqueKeysWithValues: file(dir, ".ids").walkTopDown().filter { $0.isFileOnDisk }.map { ($0.path, $0.bytes) }) }
        let before = look()
        try read(try l.trash.single.file); l.setPinned(try l.trash.single.file, false)
        v.autosave(l, nil); v.save(l)
        XCTAssertEqual(before, look())
    }

    func testANameTakenSinceIsRefusedAndNothingIsLost() throws {
        XCTAssertNil(try del(.everywhere, try n)); settled()
        _ = file(dir, "F/N.ink").mkdirs(); file(dir, "F/N.ink/mine").writeText("x")
        XCTAssertTrue(try restore()!.contains("already there"))
        XCTAssertEqual("x", file(dir, "F/N.ink/mine").text); XCTAssertEqual(1, l.trash.count); XCTAssertTrue(core.where["id1"] != nil)
    }

    func testRestoredBesideOneThatShowsTheSameNameBothStay() throws { // the disk's names differ, so nothing is in the way
        XCTAssertNil(try del(.everywhere, try n)); settled()
        let other = NoteFile("N", .pdf, nil, 1, 1); other.missing = true
        try f.files.append(other)
        XCTAssertNil(try restore()); settled()
        let back = try f.files.filter { $0 !== other }.single
        XCTAssertEqual(file(dir, "F/N.ink"), back.disk); try read(back); XCTAssertEqual(1, back.notebook!.current.items.count)
    }

    func testDeletedForGood() throws {
        XCTAssertNil(try del(.everywhere, try n))
        XCTAssertNil(try purgeItems(l, l.trash, NSLock()))
        XCTAssertTrue(l.trash.isEmpty && core.where.isEmpty); settled()
        XCTAssertFalse(file(dir, "F/N.ink").exists)
    }

    func testADeleteFromElsewhereMovesItToTheTrashOnce() throws {
        try core.deleteEverywhere("id1") // a sync pulled it
        v.rescan(l, v.look(), nil, foreground: true); v.afterCore(l)
        XCTAssertTrue(v.applyCoreTrash(l, try core.list())); XCTAssertTrue(try f.files.isEmpty); XCTAssertEqual(1, l.trash.count)
        XCTAssertFalse(v.applyCoreTrash(l, try core.list()))
    }

    func testOneTheCoreDoesNotKnowKeepsTheAppsTrash() throws {
        core.known.removeAll()
        XCTAssertTrue(try del(.everywhere, try n)!.contains("does not sync"))
        XCTAssertNil(try del(.thisDevice, try n))
        XCTAssertNil(try l.trash.single.coreId); XCTAssertEqual(1, file(dir, ".trash").listNames()!.filter { $0.hasSuffix(".ink") }.count)
        XCTAssertNil(try restore()); XCTAssertTrue(file(dir, "F/N.ink").isDir)
    }
}
