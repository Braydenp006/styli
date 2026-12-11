import XCTest
@testable import StyliKit

// Words of a PDF page taken in with the highlighter are kept as a TextHighlight: boxes by line, the colour and the quoted words.
final class TextHighlightTest: XCTestCase {
    private let yellow: UInt32 = 0x99FFEB3B
    private func line(_ l: Float, _ r: Float, _ t: Float = 100, _ b: Float = 120) -> HRect { HRect(l, t, r, b) }

    func testWordsOnOneLineBecomeOneBarWithTheLinesFullHeight() {
        let words = [line(10, 40, 100, 118), line(46, 80, 102, 122), line(86, 120, 99, 119)] // gaps of 6: a space
        XCTAssertEqual([HRect(10, 99, 120, 122)], TextLines.merge(words))
    }

    func testTwoLinesStayTwoBarsAndAWideGapSplitsAColumn() {
        let out = TextLines.merge([line(10, 50, 100, 120), line(10, 60, 130, 150), line(200, 250, 100, 120)])
        XCTAssertEqual([HRect(10, 100, 50, 120), HRect(200, 100, 250, 120), HRect(10, 130, 60, 150)], out)
    }

    func testOverlappingBoxesDoNotDoubleUpAndEmptyOnesAreDropped() {
        XCTAssertEqual([HRect(10, 100, 90, 120)], TextLines.merge([line(10, 60), line(40, 90), HRect(5, 5, 5, 9)]))
        XCTAssertTrue(TextLines.merge([]).isEmpty)
    }

    func testAHighlightIsOneUndoStepAndGoesAndComesBackWithItsWords() throws {
        let p = PageModel()
        let h = p.addHighlight(yellow, [line(10, 90)], "the quoted words")!
        XCTAssertEqual([h], p.highlights); XCTAssertEqual([String](), p.order) // not a layer
        XCTAssertTrue(p.undo()); XCTAssertTrue(p.highlights.isEmpty)
        XCTAssertTrue(p.redo()); XCTAssertEqual("the quoted words", try p.highlights.single.text)
    }

    func testNothingToHighlightAddsNothing() {
        let p = PageModel(); XCTAssertNil(p.addHighlight(yellow, [], "")); XCTAssertFalse(p.canUndo)
    }

    func testTheEraserTakesAHighlightOnlyWhereItTouchesAndOnlyIfAllowed() {
        let p = PageModel(); _ = p.addHighlight(yellow, [line(10, 90)], "words")
        XCTAssertFalse(p.erase(500, 500, 5, partial: false, only: .highlights)) // far away
        XCTAssertFalse(p.erase(50, 110, 5, partial: false, only: .ink)) // not the kind it may touch
        XCTAssertEqual(1, p.highlights.count)
        XCTAssertTrue(p.erase(50, 125, 6, partial: false, only: .highlights)) // the disc reaches the bar's edge
        p.endErase()
        XCTAssertTrue(p.highlights.isEmpty)
        XCTAssertTrue(p.undo()); XCTAssertEqual(1, p.highlights.count)
    }

    func testTheLogCarriesItAndAReaderRebuildsItExactly() throws {
        let p = PageModel(); let h = p.addHighlight(yellow, [line(10, 90), line(10, 40, 130, 150)], "two lines of words")!
        let w = InkLogWriter("a", seq: 0, clock: { 1 })
        let read = try InkLogReader.read(w.header() + w.encode([Ev.pageChanged(p.page)] + p.log)).page
        XCTAssertEqual([h.copy(id: h.id)], read.highlights)
        // and a removal
        _ = p.undo()
        let w2 = InkLogWriter("a", seq: 10, clock: { 1 })
        let gone = try InkLogReader.read(w2.header() + w2.encode([Ev.pageChanged(p.page)] + p.log)).page
        XCTAssertTrue(gone.highlights.isEmpty)
    }
}

final class TextHighlightLassoTest: XCTestCase {
    private let yellow: UInt32 = 0x99FFEB3B
    private func square(_ l: Float, _ t: Float, _ r: Float, _ b: Float) -> [Float] { [l, t, r, t, r, b, l, b] }

    func testALoopTakesAHighlightMostlyInsideItAndNotOneMostlyOutside() {
        let p = PageModel()
        let a = p.addHighlight(yellow, [HRect(100, 100, 500, 140)], "a")!
        let b = p.addHighlight(yellow, [HRect(100, 300, 500, 340)], "b")!
        XCTAssertEqual([a.id], LassoGeometry.selectedHighlights(p.highlights, square(50, 80, 520, 160)))
        XCTAssertEqual([a.id], LassoGeometry.selectedHighlights(p.highlights, square(50, 80, 330, 160))) // the left 57% of a counts
        XCTAssertTrue(LassoGeometry.selectedHighlights(p.highlights, square(300, 80, 520, 160)).isEmpty) // under half
        XCTAssertEqual([a.id, b.id], LassoGeometry.selectedHighlights(p.highlights, square(0, 0, 600, 400)))
        XCTAssertTrue(LassoGeometry.selectedHighlights(p.highlights, [1, 1, 2, 2]).isEmpty) // not a loop
    }

    func testDeletingAndRecolouringAreOneUndoStepEach() {
        let p = PageModel()
        let a = p.addHighlight(yellow, [HRect(100, 100, 500, 140)], "a")!
        let b = p.addHighlight(yellow, [HRect(100, 300, 500, 340)], "b")!
        let green: UInt32 = 0x9976FF03
        XCTAssertTrue(p.recolorHighlights([a.id], green))
        XCTAssertEqual([green, yellow], p.highlights.map { $0.color })
        XCTAssertFalse(p.recolorHighlights([a.id], green)) // already that colour: no step
        XCTAssertTrue(p.undo()); XCTAssertEqual([yellow, yellow], p.highlights.map { $0.color })
        XCTAssertTrue(p.delete([a.id, b.id])); XCTAssertTrue(p.highlights.isEmpty)
        XCTAssertTrue(p.undo()); XCTAssertEqual([a.id, b.id], p.highlights.map { $0.id })
    }
}

final class TextHighlightSavedTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }
    override func setUp() { dir = makeTempDir("hl") }
    override func tearDown() { _ = dir.deleteRecursively() }

    func testAHighlightSurvivesSavingReloadingAndBeingPutBack() throws {
        let v = vault(); let l = v.load()
        let n = try l.newPdf(l.root, "Slides", [(21000, 29700)])
        try v.storePdf(n, InputStream(data: Data(count: 10)))
        let page = n.notebook!.pages[0]
        let h = page.addHighlight(0x99FFEB3B, [HRect(100, 200, 900, 260)], "kept words")!
        XCTAssertTrue(v.save(l).isEmpty)

        let v2 = vault(); let l2 = v2.load(pages: false); let back = try l2.root.files.single
        v2.attachPages(back, back.disk!, try v2.readPages(back.disk!))
        XCTAssertEqual([h], back.notebook!.pages[0].highlights)
        XCTAssertNil(v2.autosave(l2, nil))

        // written whole again (a missing note put back from memory) it is still there
        _ = file(dir, "Slides.ink").deleteRecursively()
        _ = v2.rescan(l2, v2.look(), nil)
        let folder = l2.root
        XCTAssertTrue(back.missing)
        XCTAssertNil(v2.putBack(l2, folder, back))
        let v3 = vault(); let l3 = v3.load(pages: false); let again = try l3.root.files.single
        v3.attachPages(again, again.disk!, try v3.readPages(again.disk!))
        XCTAssertEqual("kept words", try again.notebook!.pages[0].highlights.single.text)
    }
}

// The list of a note's highlights: PDF page numbers, reading order, top to bottom on a page.
final class HighlightListTest: XCTestCase {
    func testListsByPdfPageNumberThenTopToBottom() {
        let a = PageModel(); let b = PageModel()
        var ap = a.page; ap.pdfPage = 5; _ = a.setPage(ap)
        var bp = b.page; bp.pdfPage = 2; bp.row = 1; _ = b.setPage(bp)
        _ = a.addHighlight(1, [HRect(0, 200, 9, 210)], "lower"); _ = a.addHighlight(2, [HRect(0, 50, 9, 60)], "upper")
        _ = b.addHighlight(3, [HRect(0, 10, 9, 20)], "second sheet")
        let nb = Notebook(a); nb.adopt(b)
        XCTAssertEqual(["5 upper", "5 lower", "2 second sheet"], nb.highlightList().map { "\($0.number) \($0.text)" })
    }
}
