import XCTest
@testable import StyliKit

/// PageSet is a value type in Swift, so Kotlin's assertSame on a page becomes assertEqual.
final class PageSetTest: XCTestCase {
    private let a4 = PageModel.A4_LINED
    private func stroke() -> [Pt] { [Pt(100, 28000, 0, 1), Pt(900, 28000, 10, 1)] } // low on an A4 page

    private func sized(_ p: PageSet, _ w: UInt32? = nil, _ h: UInt32? = nil) -> PageSet {
        var b = p
        if let w = w { b.width = w }
        if let h = h { b.height = h }
        return b
    }

    func testOrientationIsWidthLargerThanHeight() {
        XCTAssertFalse(PageSizes.isLandscape(a4))
        XCTAssertTrue(PageSizes.isLandscape(PageSizes.withOrientation(a4, true)))
        XCTAssertFalse(PageSizes.isLandscape(sized(a4, 21000, 21000))) // a square is portrait
    }

    func testTurningThePageSwapsTheSidesAndKeepsThePaperAndTheOtherSettings() {
        let land = PageSizes.withOrientation(a4, true)
        XCTAssertEqual(29700, land.width); XCTAssertEqual(21000, land.height)
        XCTAssertEqual(Template.lined, land.template)
        XCTAssertEqual(false, PageSizes.isLetter(land))
        XCTAssertEqual(land, PageSizes.withOrientation(land, true)) // already landscape: nothing to do
        XCTAssertEqual(a4, PageSizes.withOrientation(land, false)) // and back
    }

    func testChangingPaperKeepsTheOrientation() {
        let letterLand = PageSizes.withPaper(PageSizes.withOrientation(a4, true), true)
        XCTAssertEqual(27940, letterLand.width); XCTAssertEqual(21590, letterLand.height)
        XCTAssertEqual(true, PageSizes.isLetter(letterLand))
        let l = PageSizes.withPaper(a4, true)
        XCTAssertEqual(21590, l.width); XCTAssertEqual(27940, l.height)
        XCTAssertNil(PageSizes.isLetter(sized(a4, 10000, 15000))) // some other paper
    }

    func testASizeChangeIsOneUndoStepAndALogEvent() {
        let m = PageModel()
        let land = PageSizes.withOrientation(a4, true)
        XCTAssertTrue(m.setPage(land))
        XCTAssertEqual(land, m.page)
        XCTAssertEqual([Ev.pageChanged(land)], m.log)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(a4, m.page)
        XCTAssertEqual(Ev.pageChanged(a4), m.log.last)
        XCTAssertTrue(m.redo())
        XCTAssertEqual(land, m.page)
        XCTAssertFalse(m.undo() && m.undo()) // only one step to undo
    }

    func testNothingHappensForTheSamePageOrAPageWithNoSize() {
        let m = PageModel()
        XCTAssertFalse(m.setPage(a4))
        XCTAssertFalse(m.setPage(sized(a4, 0, nil)))
        XCTAssertFalse(m.setPage(sized(a4, nil, 0)))
        XCTAssertEqual(a4, m.page)
        XCTAssertFalse(m.canUndo)
        XCTAssertTrue(m.log.isEmpty)
    }

    func testInkAndTextStayWhereTheyAreWhenThePageChangesShapeAndComeBackWithTheOldSize() {
        let m = PageModel()
        let s = m.add(.pen, 0, 40, stroke())
        let t = m.addText(100, 27000, 5000, 400, "low down")
        m.setPage(PageSizes.withOrientation(a4, true)) // 21 cm tall now: both are off the sheet
        XCTAssertEqual(1, m.items.count); XCTAssertTrue(s === m.items[0])
        XCTAssertEqual(1, m.texts.count); XCTAssertTrue(t === m.texts[0])
        XCTAssertEqual(28000, m.items[0].pts[0].y, accuracy: 0)
        m.undo()
        XCTAssertEqual(a4, m.page)
        XCTAssertEqual(2, [m.items.count, m.texts.count].reduce(0, +))
    }

    func testPageChangesInterleaveWithStrokesInTheUndoOrder() {
        let m = PageModel()
        let s1 = m.add(.pen, 0, 40, stroke())
        m.setPage(PageSizes.withPaper(a4, true))
        let s2 = m.add(.pen, 0, 40, stroke())
        m.undo() // the second stroke
        XCTAssertEqual([s1.id], m.items.map { $0.id })
        XCTAssertEqual(true, PageSizes.isLetter(m.page))
        m.undo() // the paper
        XCTAssertEqual(a4, m.page)
        m.undo() // the first stroke
        XCTAssertTrue(m.items.isEmpty)
        m.redo(); m.redo(); m.redo()
        XCTAssertEqual([s1.id, s2.id], m.items.map { $0.id })
        XCTAssertEqual(true, PageSizes.isLetter(m.page))
    }

    func testTheLogRebuildsThePageAfterChangesAndUndos() {
        let m = PageModel()
        m.setPage(PageSizes.withOrientation(a4, true))
        m.setPage(PageSizes.withPaper(m.page, true))
        var p = m.page
        p.template = .grid; p.infinite = true
        m.setPage(p)
        m.undo()
        m.undo()
        m.redo()
        var rebuilt: PageSet = a4
        for e in m.log { if case let .pageChanged(page) = e { rebuilt = page } }
        XCTAssertEqual(m.page, rebuilt)
    }

    func testEachPageHasItsOwnSize() {
        let a = PageModel()
        let b = PageModel()
        a.setPage(PageSizes.withOrientation(a4, true))
        XCTAssertNotEqual(a.page, b.page)
        XCTAssertEqual(a4, b.page)
        XCTAssertTrue(b.log.isEmpty)
    }
}
