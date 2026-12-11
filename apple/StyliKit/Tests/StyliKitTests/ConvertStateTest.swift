import XCTest
@testable import StyliKit

// The decisions behind "Convert now" on the tablet.
final class ConvertStateTest: XCTestCase {
    private var dir: URL!
    private let fm = FileManager.default
    override func setUpWithError() throws {
        dir = fm.temporaryDirectory.appendingPathComponent("conv-\(UUID().uuidString)")
        try fm.createDirectory(at: dir, withIntermediateDirectories: true)
    }
    override func tearDownWithError() throws { try? fm.removeItem(at: dir) }
    private func c(reader: Bool = true, converting: Bool = false, waiting: Bool = false, done: Int = 0, total: Int = 0, failed: Int = 0) -> Conversion {
        Conversion(reader: reader, converting: converting, waiting: waiting, done: done, total: total, failed: failed)
    }
    private func write(_ u: URL, _ s: String) throws { try s.write(to: u, atomically: false, encoding: .utf8) }
    private func mkdirs(_ u: URL) throws -> URL { try fm.createDirectory(at: u, withIntermediateDirectories: true); return u }

    func testPollsEveryTwoSecondsWhileConvertingAndEveryFifteenOtherwise() {
        XCTAssertEqual(2_000, ConvertState.pollDelayMs(c(converting: true)))
        XCTAssertEqual(15_000, ConvertState.pollDelayMs(c()))
        XCTAssertEqual(15_000, ConvertState.pollDelayMs(nil))
        XCTAssertEqual(15_000, ConvertState.pollDelayMs(c(waiting: true)))
    }

    func testPollsOnlyWhenPairedAndTheAtriumIsNotTooOld() {
        XCTAssertTrue(ConvertState.shouldPoll(paired: true, supported: true))
        XCTAssertFalse(ConvertState.shouldPoll(paired: false, supported: true))
        XCTAssertFalse(ConvertState.shouldPoll(paired: true, supported: false))
    }

    func testOnlyAnErrorFromTheAtriumStopsThePoll() {
        XCTAssertTrue(ConvertState.pollErrorStops("the atrium is too old for this; update Styli on it"))
        XCTAssertFalse(ConvertState.pollErrorStops(nil)); XCTAssertFalse(ConvertState.pollErrorStops("a file in the folder is still being written; try again in a moment")); XCTAssertFalse(ConvertState.pollErrorStops("the atrium doesn't have this notebook yet"))
        XCTAssertFalse(ConvertState.pollErrorStops("the atrium couldn't be reached"))
        XCTAssertFalse(ConvertState.pollErrorStops("this device is not paired with an atrium yet"))
        XCTAssertFalse(ConvertState.pollErrorStops("This notebook is not synced yet."))
        XCTAssertFalse(ConvertState.pollErrorStops("Sync is not running yet. Try again in a moment."))
    }

    func testAnAnswerAskedForBeforeAPressIsDropped() {
        let s = Stale()
        let asked = s.now
        XCTAssertTrue(s.fresh(asked))
        s.mark() // Convert now or Cancel pressed while the poll was out
        XCTAssertFalse(s.fresh(asked))
        XCTAssertTrue(s.fresh(s.now)) // a poll asked for after the press is used
    }

    func testTheButtonSaysWhyItCannotBeUsed() {
        XCTAssertNil(ConvertState.whyNot(paired: true, c: nil, pdf: false, busy: false)) // before the first answer it is allowed
        XCTAssertNil(ConvertState.whyNot(paired: true, c: c(), pdf: false, busy: false))
        XCTAssertNotNil(ConvertState.whyNot(paired: false, c: c(), pdf: false, busy: false))
        XCTAssertTrue(ConvertState.whyNot(paired: true, c: c(reader: false), pdf: false, busy: false)!.contains("reader"))
        XCTAssertTrue(ConvertState.whyNot(paired: true, c: c(), pdf: true, busy: false)!.contains("PDF"))
        XCTAssertTrue(ConvertState.whyNot(paired: true, c: c(converting: true), pdf: false, busy: false)!.contains("already converting"))
        XCTAssertNotNil(ConvertState.whyNot(paired: true, c: c(), pdf: false, busy: true)) // a double tap sends one
        XCTAssertTrue(ConvertState.whyNot(paired: false, c: nil, pdf: true, busy: false)!.contains("PDF")) // the PDF reason comes first
    }

    func testTheHeaderShowsTheStateOrNothing() {
        XCTAssertNil(ConvertState.headerStatus(nil))
        XCTAssertNil(ConvertState.headerStatus(c()))
        XCTAssertNil(ConvertState.headerStatus(c(reader: false, converting: true)))
        XCTAssertEqual("Converting", ConvertState.headerStatus(c(converting: true)))
        XCTAssertEqual("Waiting for you to leave this notebook", ConvertState.headerStatus(c(waiting: true)))
        XCTAssertEqual("1 page could not be read", ConvertState.headerStatus(c(failed: 1)))
        XCTAssertEqual("3 pages could not be read", ConvertState.headerStatus(c(failed: 3)))
    }

    func testTheBarCountsPages() {
        XCTAssertEqual("2 of 5 pages", ConvertState.barCount(c(done: 2, total: 5)))
        XCTAssertEqual(0.4, ConvertState.barFraction(c(done: 2, total: 5)), accuracy: 0.001)
        XCTAssertEqual(0, ConvertState.barFraction(c(total: 0)), accuracy: 0)
        XCTAssertEqual(1, ConvertState.barFraction(c(done: 9, total: 5)), accuracy: 0)
    }

    func testAConversionThatEndsWhileTheNoteIsOpenAsksToCloseIt() {
        XCTAssertTrue(ConvertState.nextEnded(false, c(converting: true), c()))
        XCTAssertFalse(ConvertState.nextEnded(false, c(converting: true), c(waiting: true))) // put off: nothing new to bring in
        XCTAssertFalse(ConvertState.nextEnded(false, c(), c())) // nothing was running
        XCTAssertFalse(ConvertState.nextEnded(false, nil, c())) // the first answer
        XCTAssertTrue(ConvertState.nextEnded(true, c(), c())) // stays until the note is closed
        XCTAssertFalse(ConvertState.nextEnded(true, c(), c(converting: true))) // a new run starts over
    }

    func testTheMarkerLinesAreLeftOut() {
        let text = "<!-- styli:page 1 -->\n# Title\n\nbody <!-- not a marker -->\n  <!-- styli:tags a, b -->\nlast\n"
        XCTAssertEqual("# Title\n\nbody <!-- not a marker -->\nlast", ConvertState.stripMarkers(text))
        XCTAssertEqual("", ConvertState.stripMarkers("<!-- styli:page 1 -->\n"))
        XCTAssertEqual("a\nb", ConvertState.stripMarkers("a\r\nb\r\n")) // CRLF shows as plain lines
    }

    func testOnlyALineStartingWithTheMarkIsAClash() {
        XCTAssertTrue(ConvertState.hasClash(["x", "<<<<<<< this device", "y"]))
        XCTAssertFalse(ConvertState.hasClash(["x", " <<<<<<< this device", "a <<<<<<< this device", "<<<<<<< atrium"]))
    }

    func testMarkdownIsReadFromTheFileNamedAfterTheFolderAndOnlyThere() throws {
        let nb = try mkdirs(dir.appendingPathComponent("Maths.ink"))
        XCTAssertNil(ConvertState.readText(nb)) // no file: the placeholder
        XCTAssertNil(ConvertState.readText(nil))
        try write(nb.appendingPathComponent("Other.md"), "not me")
        XCTAssertNil(ConvertState.readText(nb))
        try write(nb.appendingPathComponent("Maths.md"), "<!-- styli:page 1 -->\nHello\n")
        XCTAssertEqual("Hello", ConvertState.readText(nb))
        XCTAssertEqual(nb.appendingPathComponent("Maths.md").path, ConvertState.markdownOf(nb)?.path)
        try Data([0xC3, 0x28]).write(to: nb.appendingPathComponent("Maths.md")) // not text
        XCTAssertNil(ConvertState.readText(nb))
    }

    func testTheStampChangesWhenTheFileDoes() throws {
        let f = dir.appendingPathComponent("a.md"); XCTAssertNil(ConvertState.stampOf(f)); try write(f, "one")
        let a = try XCTUnwrap(ConvertState.stampOf(f)); try write(f, "three")
        try fm.setAttributes([.modificationDate: Date(timeIntervalSince1970: Double(a.modified + 5000) / 1000)], ofItemAtPath: f.path)
        XCTAssertTrue(a != ConvertState.stampOf(f))
    }

    func testTheRelativePathIsInsideTheNotesFolderWithSlashes() {
        let root = dir.appendingPathComponent("Tabularium")
        XCTAssertEqual("Maths/Algebra.ink", ConvertState.relPath(root, root.appendingPathComponent("Maths/Algebra.ink")))
        XCTAssertEqual("N.ink", ConvertState.relPath(root, root.appendingPathComponent("N.ink")))
        XCTAssertNil(ConvertState.relPath(root, root))
        XCTAssertNil(ConvertState.relPath(root, dir.appendingPathComponent("Elsewhere/N.ink")))
    }

    func testAClashFileIsFoundWithoutReadingWhatIsNotAClash() throws {
        let nb = try mkdirs(dir.appendingPathComponent("N.ink"))
        XCTAssertFalse(ConvertState.markdownContested(nb))
        try write(nb.appendingPathComponent("N.md"), "fine\n"); XCTAssertFalse(ConvertState.markdownContested(nb))
        try write(nb.appendingPathComponent("N.md"), "fine\n<<<<<<< this device\n"); XCTAssertTrue(ConvertState.markdownContested(nb))
    }
}
