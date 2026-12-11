import XCTest
@testable import StyliKit

// What a notebook on disk must promise before two devices' logs can be merged (DESIGN.md, Sync protocol).
final class VaultMergeReadyTest: XCTestCase {
    private var dir: URL!
    override func setUp() { dir = makeTempDir("mr") }
    override func tearDown() { _ = dir.deleteRecursively() }
    private func ink(_ n: Notebook, _ x: Int) { _ = n.current.add(.pen, 0xFF000000, 40, [Pt(Float(x), 1, 0, 1), Pt(Float(x) + 50, 90, 10, 1)]) }
    private func pages() -> [URL] { file(dir, "N.ink").listFiles()!.filter { $0.lastPathComponent.hasPrefix("page-") }.sorted { utf16Less($0.lastPathComponent, $1.lastPathComponent) } }

    func testInkWrittenAfterACrashCutTheLastRecordIsNotLost() throws {
        do { let v = Vault(dir); let l = v.load(); ink(try l.newFile(l.root, "N").notebook!, 1); ink(try l.root.files.single.notebook!, 200); v.save(l) }
        let log = try pages().single
        log.writeBytes(log.bytes.dropLast(3)) // the crash
        for later in [true, false] {
            let v = Vault(dir); let l = v.load(); let f = try l.root.files.single
            ink(f.notebook!, 400)
            if later { v.autosave(l, f); XCTAssertTrue(v.flush().isEmpty) } else { XCTAssertTrue(v.save(l).isEmpty) }
        }
        let back = Vault(dir); let l = back.load()
        XCTAssertEqual([String](), back.problems)
        try XCTAssertEqual(3, l.root.files.single.notebook!.pages.single.items.count) // the first, and the two after the crash
    }

    func testTwoPagesInOneCellAreBothReachableAndPushNoOtherPageOut() throws {
        do { let v = Vault(dir); let l = v.load(); let nb = try l.newFile(l.root, "N").notebook!; ink(nb, 1); _ = try nb.add(nb.current, .down); v.save(l) }
        let ps = pages(); let first = ps[0], below = ps[1]
        try FileManager.default.copyItem(atPath: first.path, toPath: file(dir, "N.ink/page-001-ffffffffffffffff.stylog").path) // the other device's page, in the first one's cell
        let before = Dictionary(uniqueKeysWithValues: pages().map { ($0.lastPathComponent, $0.bytes) })
        let v = Vault(dir); let l = v.load(); let nb = try l.root.files.single.notebook!
        XCTAssertEqual(Set([[0, 0], [0, 1], [0, 2]]), Set(nb.pages.map { [Int($0.page.col), Int($0.page.row)] }))
        XCTAssertTrue(nb.at(0, 1)!.items.isEmpty) // the page that was there ([below]) still is
        v.save(l)
        XCTAssertEqual(before, Dictionary(uniqueKeysWithValues: pages().map { ($0.lastPathComponent, $0.bytes) }))
        XCTAssertTrue(below.exists)
    }

    func testEveryOpeningWritesUnderItsOwnNameAndPagesNeverShareAFileName() throws {
        let copy = makeTempDir("mr2")
        defer { _ = copy.deleteRecursively() }
        do { let v = Vault(dir); let l = v.load(); ink(try l.newFile(l.root, "N").notebook!, 1); v.save(l) }
        _ = copy.deleteRecursively(); try FileManager.default.copyItem(atPath: dir.path, toPath: copy.path) // the same folder on two devices, with the same next number
        func addPage(_ root: URL) throws { let v = Vault(root); let l = v.load(); let nb = try l.root.files.single.notebook!; ink(nb, 300); _ = try nb.add(nb.current, .down); v.save(l) }
        try addPage(dir); try addPage(copy)
        func names(_ root: URL) -> [String] { file(root, "N.ink").listNames()!.filter { $0.hasPrefix("page-") }.sorted(by: utf16Less) }
        XCTAssertEqual(2, names(dir).count); XCTAssertEqual(names(dir)[0], names(copy)[0])
        XCTAssertTrue(names(dir)[1] != names(copy)[1] && names(dir)[1].hasPrefix("page-002-"))
        func writers(_ root: URL) throws -> Set<String> { Set(try InkLogReader.read(file(root, "N.ink/" + names(root)[0]).bytes).lastSeq.keys) }
        XCTAssertEqual(1, try writers(dir).intersection(try writers(copy)).count) // only the one that wrote before they parted
        XCTAssertEqual(2, try writers(dir).count)
    }

    func testOldPageNamesStillLoadAndKeepTheirOrder() throws {
        do { let v = Vault(dir); let l = v.load(); let nb = try l.newFile(l.root, "N").notebook!; ink(nb, 1); v.save(l) }
        let old = file(dir, "N.ink/page-001.stylog"); XCTAssertTrue(try pages().single.renameTo(old))
        let v = Vault(dir); let l = v.load(); let nb = try l.root.files.single.notebook!
        _ = try nb.add(nb.current, .left); v.save(l)
        XCTAssertTrue(pages()[0] == old && pages()[1].lastPathComponent.hasPrefix("page-002-"))
        try XCTAssertEqual(1, Vault(dir).load().root.files.single.notebook!.pages.first!.items.count) // the first page is still the first
    }

    func testADamagedLogIsNeverCut() {
        for bad in [Data(), Data([50, 1, 2]), Data(repeating: 0xFF, count: 9)] {
            let f = file(dir, "x"); f.writeBytes(bad)
            let h = FileHandle(forReadingAtPath: f.path)!
            defer { try? h.close() }
            XCTAssertThrowsError(try InkLogReader.wholeLength(h)) { e in XCTAssertTrue(isIo(e)) }
        }
    }
}

/// Java's IOException.
func isIo(_ e: Error) -> Bool { if case ModelError.io = e { return true }; return false }

/// The page file whose name starts with [path] in [root] (its name ends in a random part); one that does not exist if there is none.
func pageFile(_ root: URL, _ path: String) -> URL {
    let f = root.child(path)
    return f.parentDir.listFiles()?.first { $0.lastPathComponent.hasPrefix(f.lastPathComponent) && $0.lastPathComponent.hasSuffix(".stylog") } ?? root.child("\(path).stylog")
}
