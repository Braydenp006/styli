import XCTest
@testable import StyliKit

// Deleting a synced Markdown file goes through the sync core's trash (see CoreTrash); anything the core does not track keeps the
// app's own trash. The core itself is tested in Go (core/mobile); here it is a fake that moves files the way the real one does.
// Kotlin runs deleteItems and the rest as coroutines under a Mutex; here they are plain calls under an NSLock.
final class VaultCoreTrashTest: XCTestCase {
    private var dir: URL!
    private func vault() -> Vault { let v = Vault(dir); v.settleMs = -1; return v }
    override func setUp() { dir = makeTempDir("ct") }
    override func tearDown() { _ = dir.deleteRecursively() }

    private final class Fake: CoreTrash {
        let root: URL
        init(_ root: URL) { self.root = root }
        var known: [String: String] = [:] // path -> id
        var heldOrder: [String] = [] // the ids of [held], in the order they came (Kotlin's map keeps it)
        var held: [String: (String, Data)] = [:] { // id -> (path, text) while in the core's trash
            didSet { heldOrder = heldOrder.filter { held[$0] != nil } + held.keys.filter { !heldOrder.contains($0) }.sorted() }
        }
        var log: [String] = []
        var refuse: String?
        var onClear: () throws -> Void = {}
        var starting = false // the core is not open yet
        var onCall: () -> Void = {}
        func idFor(_ rel: String) throws -> String? { onCall(); if starting { throw ModelError.io("sync is still starting; try again in a moment") }; return known[rel] }
        private func take(_ id: String) { let p = known.first { $0.value == id }!.key; let f = root.child(p); held[id] = (p, f.bytes); _ = f.delete() }
        func deleteEverywhere(_ id: String) throws { onCall(); if let r = refuse { throw ModelError.io(r) }; take(id); log.append("everywhere \(id)") }
        func clearHere(_ id: String) throws { try onClear(); if let r = refuse { throw ModelError.io(r) }; take(id); log.append("clear \(id)") }
        func list() throws -> [CoreTrashed] {
            heldOrder.map { id in
                let p = held[id]!.0
                let name = p.range(of: "/", options: .backwards).map { String(p[$0.upperBound...]) } ?? p
                let folder = p.range(of: "/", options: .backwards).map { String(p[..<$0.lowerBound]) } ?? ""
                return CoreTrashed(id, name, folder, 1, log.contains("clear \(id)"))
            }
        }
        func restore(_ id: String) throws -> String {
            let (p, b) = held[id]!; let f = root.child(p)
            if f.exists { throw ModelError.io("a file with that name is already there") }
            _ = f.parentDir.mkdirs(); f.writeBytes(b); held[id] = nil; return p
        }
        func forever(_ id: String) throws { held[id] = nil }
    }

    private func setup() -> (Vault, Library, Fake) {
        let v = vault(); let l = v.load()
        let core = Fake(dir); v.coreTrash = core
        return (v, l, core)
    }

    func testDeleteEverywhereGoesThroughTheCoreAndRestoreBringsItBack() throws {
        let (_, l, core) = setup()
        let f = try l.newFolder("F"); let n = try l.addFile(f, "Pasta", .markdown)
        file(dir, "F/Pasta.md").writeText("keep me"); core.known["F/Pasta.md"] = "id1"
        XCTAssertNil(try del(l, [n], .everywhere))
        XCTAssertEqual(["everywhere id1"], core.log)
        XCTAssertFalse(file(dir, "F/Pasta.md").exists); XCTAssertFalse(file(dir, ".trash").exists && !file(dir, ".trash").listNames()!.isEmpty)
        let t = try l.trash.single; XCTAssertEqual("id1", t.coreId); XCTAssertFalse(t.stillOnAtrium)
        XCTAssertNil(try restoreItems(l, [t], NSLock()).1)
        XCTAssertEqual("keep me", file(dir, "F/Pasta.md").text); XCTAssertEqual(file(dir, "F/Pasta.md"), n.disk); XCTAssertTrue(l.trash.isEmpty)
    }

    func testThisDeviceAsksTheAtriumFirstAndMarksTheEntryStillOnTheAtrium() throws {
        let (_, l, core) = setup()
        let n = try l.addFile(l.root, "A", .markdown); file(dir, "A.md").writeText("x"); core.known["A.md"] = "id1"
        try l.store!.prepareDelete(n, .thisDevice)
        XCTAssertEqual(["clear id1"], core.log)
        try l.delete(l.root, n)
        XCTAssertEqual(["clear id1"], core.log) // not asked a second time
        XCTAssertTrue(try l.trash.single.stillOnAtrium)
    }

    func testARefusedClearLeavesTheFileAndTheLibraryAsTheyWere() throws {
        let (_, l, core) = setup()
        let n = try l.addFile(l.root, "A", .markdown); file(dir, "A.md").writeText("x"); core.known["A.md"] = "id1"
        core.refuse = "this note has changes the atrium doesn't have yet"
        var e: Error?; do { try l.store!.prepareDelete(n, .thisDevice) } catch { e = error }
        XCTAssertTrue(e.map { isIo($0) && Vault.message($0).contains("atrium") } == true)
        XCTAssertEqual("x", file(dir, "A.md").text); XCTAssertTrue(l.root.files.contains { $0 === n }); XCTAssertTrue(l.trash.isEmpty)
    }

    func testAFileTheCoreDoesNotTrackKeepsTheAppsOwnTrash() throws {
        let (_, l, core) = setup()
        let n = try l.addFile(l.root, "New", .markdown); file(dir, "New.md").writeText("x")
        XCTAssertTrue(try del(l, [n], .everywhere)!.contains("does not sync")); XCTAssertTrue(l.root.files.contains { $0 === n })
        XCTAssertNil(try del(l, [n]))
        XCTAssertTrue(core.log.isEmpty); XCTAssertNil(try l.trash.single.coreId)
        XCTAssertTrue(file(dir, ".trash").listNames()!.contains { $0.hasSuffix(".mdnote") })
    }

    func testPurgeAndTheCoresOwnListShowInTheTrash() throws {
        let (v, l, core) = setup()
        core.held["id9"] = ("Old/Gone.md", Data("t".utf8))
        XCTAssertTrue(v.applyCoreTrash(l, try core.list()))
        let t = try l.trash.single; XCTAssertEqual("id9", t.coreId); XCTAssertEqual(["Old"], t.from); XCTAssertEqual("Gone", t.file.name)
        XCTAssertFalse(v.applyCoreTrash(l, try core.list())) // nothing new the second time
        XCTAssertNil(try purgeItems(l, [t], NSLock()))
        XCTAssertTrue(core.held.isEmpty && l.trash.isEmpty)
        core.held["id10"] = ("X.md", Data()); v.applyCoreTrash(l, try core.list()); core.held.removeAll()
        XCTAssertTrue(v.applyCoreTrash(l, try core.list()) && l.trash.isEmpty) // restored or emptied elsewhere: it leaves the list
    }

    func testARestoreThatTheCoreRefusesChangesNothing() throws {
        let (v, l, core) = setup()
        core.held["id1"] = ("A.md", Data("old".utf8)); v.applyCoreTrash(l, try core.list())
        file(dir, "A.md").writeText("taken") // a file with that name appeared outside the app, which the library has not seen
        let t = try l.trash.single
        XCTAssertTrue(try restoreItems(l, [t], NSLock()).1!.contains("already there"))
        XCTAssertEqual("taken", file(dir, "A.md").text)
        XCTAssertTrue(try l.trash.single === t && core.held["id1"] != nil && l.root.files.isEmpty)
    }

    func testARescanDuringASlowDeleteWaitsAndNothingIsLostOrListedTwice() throws {
        let (v, l, core) = setup()
        let f = try l.newFolder("F")
        let files = try ["A", "B"].map { n -> NoteFile in let x = try l.addFile(f, n, .markdown); file(dir, "F/\(n).md").writeText(n); core.known["F/\(n).md"] = "id\(n)"; return x }
        let lock = NSLock(); let started = DispatchSemaphore(value: 0); var order: [String] = []; let orderLock = NSLock()
        var once = false
        core.onClear = { if !once { once = true; started.signal() }; Thread.sleep(forTimeInterval: 0.05) }
        let g = DispatchGroup()
        DispatchQueue.global().async(group: g) {
            started.wait()
            lock.lock(); orderLock.lock(); order.append("rescan"); orderLock.unlock()
            v.rescan(l, v.look(), nil, foreground: true); v.applyCoreTrash(l, try! core.list()); lock.unlock()
        }
        XCTAssertNil(try deleteItems(l, [f], .thisDevice, lock)); orderLock.lock(); order.append("deleted"); orderLock.unlock()
        g.wait()
        XCTAssertEqual(Set(["rescan", "deleted"]), Set(order))
        XCTAssertEqual(Set(["idA", "idB"]), Set(l.trash.map { $0.coreId })); XCTAssertEqual(2, l.trash.count)
        XCTAssertTrue(l.root.folders.isEmpty && !files.contains { x in l.root.files.contains { $0 === x } })
    }

    func testARefusalStopsTheRestAndTheFolderStays() throws {
        let (_, l, core) = setup()
        let f = try l.newFolder("F")
        for n in ["A", "B"] { try l.addFile(f, n, .markdown); file(dir, "F/\(n).md").writeText(n); core.known["F/\(n).md"] = "id\(n)" }
        core.onClear = { if core.held.count == 1 { throw ModelError.io("changed here") } }
        XCTAssertTrue(try del(l, [f])!.contains("changed here"))
        XCTAssertEqual(["idA"], l.trash.map { $0.coreId }); XCTAssertEqual("B", file(dir, "F/B.md").text); XCTAssertTrue(l.root.folders.contains { $0 === f })
    }

    func testRestoringIntoAFolderThatIsGoneMakesItOnce() throws {
        let (_, l, core) = setup()
        let f = try l.newFolder("F"); let n = try l.addFile(f, "A", .markdown); file(dir, "F/A.md").writeText("x"); core.known["F/A.md"] = "id1"
        XCTAssertNil(try del(l, [f]))
        XCTAssertFalse(file(dir, "F").exists)
        XCTAssertNil(try restoreItems(l, l.trash, NSLock()).1)
        XCTAssertEqual("x", file(dir, "F/A.md").text); XCTAssertEqual(["F"], l.root.folders.map { $0.name }); XCTAssertFalse(file(dir, "F (2)").exists)
        XCTAssertTrue(try l.root.folders.single.files.contains { $0 === n })
    }

    func testOnlyWhatSyncsCanBeDeletedEverywhere() throws {
        let (_, l, _) = setup()
        let f = try l.newFolder("F"); try l.addFile(f, "A", .markdown)
        XCTAssertTrue(canDeleteEverywhere([f], false)); XCTAssertTrue(canDeleteEverywhere([f], true))
        let ink = NoteFile("Ink", .ink, nil, 1, 1); f.files.append(ink)
        XCTAssertFalse(canDeleteEverywhere([f], false)); XCTAssertFalse(canDeleteEverywhere([ink], false))
        XCTAssertTrue(canDeleteEverywhere([f], true)); XCTAssertTrue(canDeleteEverywhere([ink], true))
    }

    func testTheCoresTrashListIsRead() throws {
        let got = try parseCoreTrash("""
            [{"id":"a1","name":"Pasta.md","path":"Food/Pasta.md","folder":"Food","deleted_at":"2026-12-01T10:00:00Z","local_only":true,"dir":""},
             {"id":"b2","name":"Sketch.ink","folder":"","deleted_at":"2026-12-01T10:00:00.5Z","dir":".styli/trash/b2"},
             {"id":"c3","name":"Odd.md"},
             {"id":"d4","name":"Late.md","deleted_at":"2026-12-01T11:00:00.123456789+01:00"}]
            """)
        XCTAssertEqual(["a1", "b2", "c3", "d4"], got.map { $0.id })
        XCTAssertEqual("Pasta.md", got[0].name); XCTAssertEqual("Food", got[0].folder); XCTAssertTrue(got[0].stillOnAtrium); XCTAssertNil(got[0].dir)
        XCTAssertEqual(1_796_119_200_000, got[0].deletedAt); XCTAssertEqual(1_796_119_200_500, got[1].deletedAt)
        XCTAssertFalse(got[1].stillOnAtrium); XCTAssertEqual(".styli/trash/b2", got[1].dir)
        XCTAssertEqual("", got[2].folder); XCTAssertEqual(0, got[2].deletedAt) // missing: empty, and no time
        XCTAssertEqual(1_796_119_200_123, got[3].deletedAt) // nanoseconds and an offset
        XCTAssertTrue(try parseCoreTrash("[]").isEmpty)
        XCTAssertThrowsError(try parseCoreTrash(#"[{"name":"No id.md"}]"#))
        XCTAssertThrowsError(try parseCoreTrash("not json"))
    }

    func testTheMissingNotesListIsRead() throws {
        let got = try parseMissing(#"[{"id":"m1","paths":["Food/Pasta.md","Food/Pasta.pdf"]},{"id":"m2","paths":null},{"id":"m3"}]"#)
        XCTAssertEqual([MissingNote("m1", ["Food/Pasta.md", "Food/Pasta.pdf"]), MissingNote("m2", []), MissingNote("m3", [])], got)
        XCTAssertTrue(try parseMissing("[]").isEmpty)
        XCTAssertThrowsError(try parseMissing(#"[{"paths":["A.md"]}]"#))
    }

    func testACoreThatRefusesOrIsStillStartingChangesNothing() throws {
        let (_, l, core) = setup()
        let f = try l.newFolder("F"); let n = try l.addFile(f, "A", .markdown); file(dir, "F/A.md").writeText("x"); core.known["F/A.md"] = "id1"
        core.refuse = "the atrium cannot be reached"
        XCTAssertTrue(try del(l, [f], .everywhere)!.contains("cannot be reached"))
        core.refuse = nil; core.starting = true
        XCTAssertTrue(try del(l, [n])!.contains("still starting"))
        XCTAssertEqual("x", file(dir, "F/A.md").text); XCTAssertTrue(f.files.contains { $0 === n } && l.root.folders.contains { $0 === f })
        XCTAssertTrue(l.trash.isEmpty && core.held.isEmpty && core.log.isEmpty)
    }

    func testTheCoreIsAskedOutsideOnUIAndTheLibraryChangesInsideIt() throws {
        let (_, l, core) = setup()
        let n = try l.addFile(l.root, "A", .markdown); file(dir, "A.md").writeText("x"); core.known["A.md"] = "id1"
        var inUI = false, askedInUI = false, uiRuns = 0
        core.onCall = { if inUI { askedInUI = true } }
        let onUI: OnUI = { body in inUI = true; uiRuns += 1; defer { inUI = false }; try body() }
        XCTAssertNil(try deleteItems(l, [n], .everywhere, NSLock(), onUI: onUI))
        XCTAssertFalse(askedInUI); XCTAssertEqual(2, uiRuns); XCTAssertEqual("id1", try l.trash.single.coreId)
        XCTAssertNil(try restoreItems(l, l.trash, NSLock(), onUI: onUI).1)
        XCTAssertTrue(l.root.files.contains { $0 === n } && l.trash.isEmpty)
    }

    private func del(_ l: Library, _ items: [Any], _ scope: DeleteScope = .thisDevice) throws -> String? { try deleteItems(l, items, scope, NSLock()) }
}
