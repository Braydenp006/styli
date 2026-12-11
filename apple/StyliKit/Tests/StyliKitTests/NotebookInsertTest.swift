import XCTest
@testable import StyliKit

// A blank page can be put anywhere in a column, which is how a PDF gets extra pages between its own.
final class NotebookInsertTest: XCTestCase {
    private let sizes = [(21000, 29700), (29700, 21000), (21590, 27940)]
    private func pdfNote() throws -> Notebook { let l = Library { 1 }; return try l.newPdf(l.root, "Slides", sizes).notebook! }
    private func order(_ nb: Notebook) -> [Int] { nb.readingOrder().map { Int($0.page.pdfPage) } }
    private func rows(_ nb: Notebook) -> [Int] { nb.readingOrder().map { Int($0.page.row) } }
    private func size(_ p: PageModel) -> [Int] { [Int(p.page.width), Int(p.page.height)] }

    func testABlankPageGoesBetweenAndPushesTheOnesBelowDown() throws {
        let nb = try pdfNote()
        let made = nb.insertAfter(nb.pages[0])!
        XCTAssertEqual([1, 0, 2, 3], order(nb))
        XCTAssertEqual([0, 1, 2, 3], rows(nb))
        XCTAssertEqual([sizes[0].0, sizes[0].1], size(made)) // the size of the page it follows
        XCTAssertTrue(made === nb.current)
    }

    func testAfterTheLastPageItJustAddsOne() throws {
        let nb = try pdfNote()
        _ = nb.insertAfter(nb.pages.last!)
        XCTAssertEqual([1, 2, 3, 0], order(nb))
    }

    func testPagesInOtherColumnsStayWhereTheyAre() throws {
        let nb = try pdfNote()
        let side = nb.addAt(nb.pages[1], 1, 2)! // beside the second page
        _ = nb.insertAfter(nb.pages[0])
        XCTAssertEqual([1, 2], [Int(side.page.col), Int(side.page.row)])
    }

    func testAnInfiniteCanvasIsRefused() {
        let nb = Notebook(PageModel(NewFileLook(infinite: true).pageSet()))
        XCTAssertNil(nb.insertAfter(nb.pages[0])); XCTAssertEqual(1, nb.pages.count)
    }

    func testTakingTheBlankPageBackMovesThePagesUpAgain() throws {
        let nb = try pdfNote()
        _ = nb.insertAfter(nb.pages[0])
        XCTAssertTrue(nb.removeMade())
        XCTAssertEqual([1, 2, 3], order(nb)); XCTAssertEqual([0, 1, 2], rows(nb))
    }

    func testTwoInsertsInARowComeBackOutInOrder() throws {
        let nb = try pdfNote()
        _ = nb.insertAfter(nb.pages[0]); _ = nb.insertAfter(nb.pages.first { $0.page.pdfPage == 2 }!)
        XCTAssertEqual([1, 0, 2, 0, 3], order(nb))
        XCTAssertTrue(nb.removeMade()); XCTAssertTrue(nb.removeMade())
        XCTAssertEqual([1, 2, 3], order(nb)); XCTAssertEqual([0, 1, 2], rows(nb))
    }

    private let extra = [(21000, 29700), (29700, 21000)]

    func testAPdfAddedToANoteGoesBelowTheRunOfTheCurrentPage() throws {
        let nb = try pdfNote()
        let added = nb.appendPdf(nb.pages[0], extra, 1) // from the first page: below the whole run, not right after it
        XCTAssertEqual([1, 2, 3, 1, 2], order(nb))
        XCTAssertEqual([0, 0, 0, 1, 1], nb.readingOrder().map { Int($0.page.pdfSource) })
        XCTAssertEqual([3, 4], added.map { Int($0.page.row) }); XCTAssertEqual(extra.map { [$0.0, $0.1] }, added.map(size))
        XCTAssertTrue(added[0] === nb.current)
    }

    func testAPageInTheWayIsSkippedPast() throws {
        let nb = try pdfNote()
        XCTAssertNotNil(nb.addAt(nb.pages[2], 0, 4)) // a page two cells below the run, with a gap between
        let added = nb.appendPdf(nb.pages[0], extra, 1)
        XCTAssertEqual([3, 5], added.map { Int($0.page.row) })
    }

    func testOnePageChangeUndoTakesTheWholePdfBackAndRedoBringsItBackWithItsInk() throws {
        let nb = try pdfNote()
        let added = nb.appendPdf(nb.pages[0], extra, 1)
        _ = added[1].add(.pen, BLACK, 40, [Pt(5, 5, 0, 0.5), Pt(9, 9, 10, 0.5)])
        XCTAssertTrue(nb.undoPage())
        XCTAssertEqual([1, 2, 3], order(nb))
        XCTAssertTrue(nb.redoPage())
        XCTAssertEqual([1, 2, 3, 1, 2], order(nb))
        XCTAssertEqual(1, nb.readingOrder().last!.items.count) // the ink is still on its page
        XCTAssertFalse(nb.canRedoPage)
    }

    func testAddingNothingChangesNothing() throws {
        let nb = try pdfNote()
        XCTAssertTrue(nb.appendPdf(nb.pages[0], [], 1).isEmpty); XCTAssertFalse(nb.canUndoPage)
    }
}

final class NotebookInsertSavedTest: XCTestCase {
    private var dir: URL!
    private var now = 1_000
    private func vault() -> Vault { Vault(dir, clock: { self.now += 1; return self.now - 1 }) }
    override func setUp() { dir = makeTempDir("insert") }
    override func tearDown() { _ = dir.deleteRecursively() }

    func testTheNewOrderAndTheBlankPageSurviveSavingAndReloading() throws {
        let v = vault(); let l = v.load()
        let n = try l.newPdf(l.root, "Slides", [(21000, 29700), (21000, 29700), (21000, 29700)])
        try v.storePdf(n, InputStream(data: Data(count: 10)))
        XCTAssertTrue(v.save(l).isEmpty)
        let blank = n.notebook!.insertAfter(n.notebook!.pages[1])!
        _ = blank.add(.pen, BLACK, 40, [Pt(5, 5, 0, 0.5), Pt(9, 9, 10, 0.5)])
        XCTAssertTrue(v.save(l).isEmpty)

        let v2 = vault(); let l2 = v2.load(pages: false)
        let back = try l2.root.files.single
        v2.attachPages(back, back.disk!, try v2.readPages(back.disk!))
        let ordered = back.notebook!.readingOrder()
        XCTAssertEqual([1, 2, 0, 3], ordered.map { Int($0.page.pdfPage) })
        XCTAssertEqual([0, 1, 2, 3], ordered.map { Int($0.page.row) })
        XCTAssertEqual(1, ordered[2].items.count)
        XCTAssertNil(v2.autosave(l2, nil))
    }

    func testASecondPdfIsKeptBesideTheFirstAndItsPagesNameIt() throws {
        let v = vault(); let l = v.load()
        let n = try l.newPdf(l.root, "Slides", [(21000, 29700)])
        try v.storePdf(n, InputStream(data: Data([1, 2, 3])))
        XCTAssertEqual(1, v.nextPdfSource(n))
        try v.storePdf(n, InputStream(data: Data([4, 5, 6])), 1)
        XCTAssertEqual(2, v.nextPdfSource(n))
        XCTAssertEqual(n.disk!.child("source-2.pdf"), n.pdfFile(1))
        _ = n.notebook!.appendPdf(n.notebook!.pages[0], [(21000, 29700), (21000, 29700)], 1)
        XCTAssertTrue(v.save(l).isEmpty)
        XCTAssertEqual([1, 2, 3], [UInt8](n.disk!.child("source.pdf").bytes)) // the first one untouched
        XCTAssertEqual([4, 5, 6], [UInt8](n.disk!.child("source-2.pdf").bytes))

        let v2 = vault(); let l2 = v2.load(pages: false); let back = try l2.root.files.single
        v2.attachPages(back, back.disk!, try v2.readPages(back.disk!))
        let pages = back.notebook!.readingOrder()
        XCTAssertEqual([[1, 0], [1, 1], [2, 1]], pages.prefix(3).map { [Int($0.page.pdfPage), Int($0.page.pdfSource)] })
        XCTAssertNil(v2.autosave(l2, nil))
    }

    func testAnInkNoteWithNoPdfYetGetsItsFirstAsSourceDotPdf() throws {
        let v = vault(); let l = v.load()
        let n = try l.newFile(l.root, "Plain")
        XCTAssertEqual(0, v.nextPdfSource(n))
    }

    func testACopyThatCannotBeKeptIsDroppedAndNeverReplacesAnother() throws {
        let v = vault(); let l = v.load()
        let n = try l.newFile(l.root, "Plain")
        try v.storePdf(n, InputStream(data: Data([1])), 0)
        do { try v.storePdf(n, InputStream(data: Data([9])), 0); XCTFail("should refuse") } catch let e where isIo(e) {}
        XCTAssertEqual([1], [UInt8](n.disk!.child("source.pdf").bytes))
        v.dropPdf(n, 1); XCTAssertTrue(n.disk!.child("source.pdf").exists) // dropping another number leaves it alone
    }
}
