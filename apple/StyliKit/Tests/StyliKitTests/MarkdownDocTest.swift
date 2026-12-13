import XCTest
@testable import StyliKit

// The editor's saves must never write over text it has not seen.
final class MarkdownDocTest: XCTestCase {
    private var dir: URL!
    private var f: URL!
    private let fm = FileManager.default

    override func setUpWithError() throws {
        dir = fm.temporaryDirectory.appendingPathComponent("doc-\(UUID().uuidString)")
        try fm.createDirectory(at: dir, withIntermediateDirectories: true)
        f = dir.appendingPathComponent("N.md"); try write(f, "one")
    }
    override func tearDownWithError() throws { try? fm.removeItem(at: dir) }

    private func write(_ u: URL, _ s: String) throws { try s.write(to: u, atomically: false, encoding: .utf8) }
    private func readText(_ u: URL) throws -> String { try String(contentsOf: u, encoding: .utf8) }
    private func names() throws -> [String] { try fm.contentsOfDirectory(atPath: dir.path) }

    func testSavesWhatWasLoadedAndNothingElse() throws {
        let d = MarkdownDoc(f); XCTAssertEqual("one", try d.load())
        XCTAssertEqual(MarkdownDoc.OK, try d.save("one two")); XCTAssertEqual("one two", try readText(f))
        XCTAssertEqual(MarkdownDoc.OK, try d.save("three")); XCTAssertEqual("three", try readText(f))
        XCTAssertEqual(["N.md"], try names()) // no temp file or copy left
    }

    func testRefusesToOverwriteATextChangedElsewhereAndForceKeepsTheirs() throws {
        let d = MarkdownDoc(f); _ = try d.load()
        try write(f, "theirs, from a computer")
        XCTAssertEqual(MarkdownDoc.CHANGED, try d.save("mine")); XCTAssertEqual("theirs, from a computer", try readText(f))
        XCTAssertEqual("theirs, from a computer", try d.theirs())
        XCTAssertEqual(MarkdownDoc.OK, try d.save("mine", force: true))
        XCTAssertEqual("mine", try readText(f))
        XCTAssertEqual("theirs, from a computer", try readText(dir.appendingPathComponent("N (other version).md"))) // theirs is not lost
    }

    func testUsingTheirsMakesTheNextSaveGoThrough() throws {
        let d = MarkdownDoc(f); _ = try d.load(); try write(f, "theirs")
        XCTAssertEqual("theirs", try d.useTheirs())
        XCTAssertEqual(MarkdownDoc.OK, try d.save("theirs and then mine")); XCTAssertEqual("theirs and then mine", try readText(f))
        XCTAssertEqual(1, try names().count)
    }

    func testAFileThatWentAwayIsNotMadeAgainBehindTheBack() throws {
        let d = MarkdownDoc(f); _ = try d.load(); try fm.removeItem(at: f)
        XCTAssertNil(try d.theirs())
        XCTAssertEqual(MarkdownDoc.CHANGED, try d.save("mine")); XCTAssertTrue(!fm.fileExists(atPath: f.path))
        XCTAssertEqual(MarkdownDoc.OK, try d.save("mine", force: true)); XCTAssertEqual("mine", try readText(f))
    }

    func testTwoKeptCopiesDoNotOverwriteEachOther() throws {
        let d = MarkdownDoc(f); _ = try d.load()
        try write(f, "a"); try d.save("x", force: true)
        try write(f, "b"); try d.save("y", force: true)
        XCTAssertEqual(Set(["N.md", "N (other version).md", "N (other version 2).md"]), Set(try names()))
        XCTAssertEqual("y", try readText(f))
    }

    func testAFileThatIsNotTextIsRefusedNotDamaged() throws {
        try Data([0x89, 0x50, 0x4e, 0x47, 0xff, 0xfe]).write(to: f)
        do { _ = try MarkdownDoc(f).load(); XCTFail() } catch let e as IOException { XCTAssertTrue(e.message!.contains("not plain text")) }
        XCTAssertEqual(6, MarkdownDoc.length(f))
    }

    func testAByteOrderMarkIsDroppedAndTextWithAccentsRoundTrips() throws {
        try Data("\u{FEFF}café ✓".utf8).write(to: f)
        let d = MarkdownDoc(f); XCTAssertEqual("café ✓", try d.load())
        try d.save("café ✓!"); XCTAssertEqual("café ✓!", try readText(f))
    }

    // A note's sticky notes and to-dos are a block at its end that the editor never shows; saves keep the file's block.
    func testTheCardsBlockIsKeptOutOfTheEditorAndPutBackOnSave() throws {
        try write(f, "one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        let d = MarkdownDoc(f); XCTAssertEqual("one\n", try d.load())
        XCTAssertEqual("one\n", try d.theirs())
        XCTAssertEqual(MarkdownDoc.OK, try d.save("one two"))
        XCTAssertEqual("one two\n\n<!-- styli:cards -->\n- [ ] eggs\n", try readText(f))
    }

    func testAChangeToTheCardsAloneElsewhereIsTakenInQuietly() throws {
        try write(f, "one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        let d = MarkdownDoc(f); _ = try d.load()
        try write(f, "one\n\n<!-- styli:cards -->\n- [x] eggs\n") // ticked in the Nexus
        XCTAssertEqual(MarkdownDoc.OK, try d.save("one two"))
        XCTAssertEqual("one two\n\n<!-- styli:cards -->\n- [x] eggs\n", try readText(f))
        XCTAssertEqual(["N.md"], try names()) // nothing kept beside it: nothing of theirs was lost
    }

    func testCardsAddedElsewhereToANoteWithNoneAreKept() throws {
        let d = MarkdownDoc(f); _ = try d.load()
        try write(f, "one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        XCTAssertEqual(MarkdownDoc.OK, try d.save("one two"))
        XCTAssertEqual("one two\n\n<!-- styli:cards -->\n- [ ] eggs\n", try readText(f))
    }

    func testAChangeToTheTextElsewhereIsStillRefusedWhenItHasCards() throws {
        try write(f, "one\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        let d = MarkdownDoc(f); _ = try d.load()
        try write(f, "theirs\n\n<!-- styli:cards -->\n- [ ] eggs\n")
        XCTAssertEqual(MarkdownDoc.CHANGED, try d.save("mine"))
        XCTAssertEqual("theirs\n", try d.useTheirs())
        XCTAssertEqual(MarkdownDoc.OK, try d.save("mine"))
        XCTAssertEqual("mine\n\n<!-- styli:cards -->\n- [ ] eggs\n", try readText(f))
    }
}
