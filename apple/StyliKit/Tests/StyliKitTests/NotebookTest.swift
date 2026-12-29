import Foundation
import XCTest
@testable import StyliKit

final class NotebookTest: XCTestCase {
    private func cell(_ p: PageModel) -> (Int, Int) { (Int(p.page.col), Int(p.page.row)) }

    private func eq(_ e: (Int, Int), _ a: (Int, Int), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(e == a, "expected \(e), got \(a)", file: file, line: line)
    }

    private func same(_ e: PageModel?, _ a: PageModel?, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(e === a, file: file, line: line)
    }

    private func isIllegalArgument(_ e: Error) -> Bool {
        if case ModelError.illegalArgument = e { return true }
        return false
    }

    func testTheFirstPageIsAtTheOriginAndAddingDownAndRightFillsTheGrid() throws {
        let nb = Notebook()
        let first = nb.current
        eq((0, 0), cell(first))
        let below = try nb.add(first, .down)!
        eq((1, 0), (cell(below).1, cell(below).0)) // row 1, column 0
        same(below, nb.current)
        let right = try nb.add(first, .right)!
        eq((1, 0), cell(right))
        let corner = try nb.add(right, .down)!
        eq((1, 1), cell(corner))
        same(corner, nb.neighbour(below, .right)) // the grid joins up
        same(first, nb.neighbour(right, .left))
        same(right, nb.neighbour(corner, .up))
        XCTAssertNil(nb.neighbour(first, .up))
    }

    func testACellThatIsTakenIsRefusedAndNothingChanges() throws {
        let nb = Notebook()
        let first = nb.current
        let below = try nb.add(first, .down)!
        try nb.go(first)
        XCTAssertNil(try nb.add(first, .down))
        XCTAssertEqual(2, nb.pages.count)
        same(first, nb.current)
        same(below, nb.neighbour(first, .down))
    }

    func testANewPageCopiesTheSizeTemplateAndModeOfThePageItCameFrom() throws {
        let nb = Notebook()
        var look = PageSizes.withOrientation(nb.current.page, true)
        look.template = .grid; look.infinite = true
        nb.current.setPage(look)
        let next = try nb.add(nb.current, .right)!
        XCTAssertEqual(29700, next.page.width); XCTAssertEqual(21000, next.page.height)
        XCTAssertEqual(Template.grid, next.page.template)
        XCTAssertTrue(next.page.infinite)
        XCTAssertFalse(next.canUndo) // the copy is the page's start, not a step
        XCTAssertTrue(next.log.isEmpty)
    }

    func testReadingGoesRowByRowAndLeftToRightWhateverTheOrderTheyWereMade() throws {
        let nb = Notebook()
        let a = nb.current
        let d = try nb.add(a, .down)!       // (0,1)
        let e = try nb.add(d, .right)!      // (1,1)
        let b = try nb.add(a, .right)!      // (1,0)
        let c = try nb.add(b, .right)!      // (2,0)
        XCTAssertEqual([a, b, c, d, e], nb.readingOrder())
    }

    func testOnlyAnUntouchedAddedPageCanBeTakenBackAndItGoesBackToWhereItCameFrom() throws {
        let nb = Notebook()
        let first = nb.current
        XCTAssertFalse(nb.removeMade()) // the first page is never taken back
        let p = try nb.add(first, .down)!
        XCTAssertTrue(nb.removeMade())
        XCTAssertEqual([first], nb.pages)
        same(first, nb.current)
        XCTAssertNil(nb.at(0, 1))
        // With ink on it, or any step on it, it stays.
        let q = try nb.add(first, .down)!
        q.add(.pen, 0, 40, [Pt(0, 0, 0, 1), Pt(50, 0, 5, 1)])
        XCTAssertFalse(nb.removeMade())
        q.undo() // back to empty, but the undo stack still has the redo; no steps left to undo
        XCTAssertTrue(nb.removeMade())
        let r = try nb.add(first, .down)!
        r.setPage(PageSizes.withPaper(r.page, true))
        XCTAssertFalse(nb.removeMade()) // a size change is a step
        same(r, nb.current)
        XCTAssertTrue(p !== q && q !== r)
    }

    func testGoingToAPageThatIsNotInTheNotebookIsRefused() {
        let nb = Notebook()
        XCTAssertThrowsError(try nb.go(PageModel())) { XCTAssertTrue(self.isIllegalArgument($0)) }
        XCTAssertThrowsError(try nb.add(PageModel(), .down)) { XCTAssertTrue(self.isIllegalArgument($0)) }
    }

    func testARunIsTheUnbrokenLineOfPagesThroughAPage() throws {
        let nb = Notebook()
        let a = nb.pages[0]
        let b = try nb.add(a, .right)!
        let c = try nb.add(b, .right)!
        let d = try nb.add(b, .down)!
        let e = try nb.add(a, .up)! // above the first
        XCTAssertEqual([a, b, c], nb.run(b, true))
        XCTAssertEqual([b, d], Array(nb.run(d, false).suffix(2)))
        XCTAssertEqual([e, a], nb.run(a, false))
        XCTAssertEqual([d], nb.run(d, true))
        XCTAssertEqual(c, nb.end(a, .right))
        XCTAssertEqual(d, nb.end(b, .down))
        XCTAssertEqual(e, nb.end(a, .up))
        XCTAssertEqual(a, nb.end(a, .left))
    }

    func testPagesCanBeAddedAboveAndLeftOfTheFirst() throws {
        let nb = Notebook()
        let a = nb.pages[0]
        let up = try nb.add(a, .up)!
        let left = try nb.add(a, .left)!
        XCTAssertEqual(0, up.page.col); XCTAssertEqual(-1, up.page.row)
        XCTAssertEqual(-1, left.page.col); XCTAssertEqual(0, left.page.row)
        XCTAssertEqual(Set([up, left, a].map(ObjectIdentifier.init)), Set(nb.pages.map(ObjectIdentifier.init)))
    }

    func testTheLastAddedPageGoesEvenIfYouStayedOnAnother() throws {
        let nb = Notebook()
        let first = nb.current
        let a = try nb.add(first, .right)!
        let b = try nb.add(first, .down)!
        try nb.go(first) // the view stays where it was after an add
        XCTAssertTrue(nb.removeMade()) // takes back b, the last
        same(first, nb.current)
        XCTAssertNil(nb.at(0, 1))
        same(a, nb.at(1, 0))
        XCTAssertTrue(nb.removeMade()) // then a
        XCTAssertFalse(nb.removeMade()) // and never the first page
        XCTAssertEqual([first], nb.pages)
        XCTAssertTrue(b !== a)
    }

    private func three() throws -> (Notebook, PageModel, PageModel) {
        let nb = Notebook()
        let a = nb.current
        let b = try nb.add(a, .right)!
        _ = try nb.add(b, .right)
        return (nb, a, b)
    }

    func testMovingToAnEmptyCellAndSwappingAreOneStepEachAndUndoable() throws {
        let (nb, a, b) = try three()
        XCTAssertTrue(nb.movePage(a, 0, 3))
        eq((0, 3), cell(a))
        XCTAssertTrue(nb.movePage(a, 1, 0)) // b is there: swap
        eq((1, 0), cell(a)); eq((0, 3), cell(b))
        XCTAssertFalse(nb.movePage(a, 1, 0)) // already there
        XCTAssertTrue(nb.undoPage()); eq((0, 3), cell(a)); eq((1, 0), cell(b))
        XCTAssertTrue(nb.undoPage()); eq((0, 0), cell(a))
        XCTAssertFalse(nb.undoPage())
        XCTAssertTrue(nb.redoPage()); eq((0, 3), cell(a))
    }

    func testReadingOrderFollowsAMove() throws {
        let (nb, a, b) = try three()
        let c = nb.pages.last!
        nb.movePage(a, 5, 0)
        XCTAssertEqual([b, c, a], nb.readingOrder())
    }

    func testTheMoveIsInThePagesLogAndIsNotADrawingUndoStep() throws {
        let (nb, a, _) = try three()
        a.log.removeAll()
        nb.movePage(a, 0, 4)
        XCTAssertFalse(a.canUndo)
        XCTAssertEqual(1, a.log.filter { if case .pageChanged = $0 { return true } else { return false } }.count)
    }

    func testDrawingUndoNeverMovesAPageAndPageUndoNeverUndrawsInk() throws {
        let (nb, a, _) = try three()
        var p = a.page
        p.template = .grid
        a.setPage(p)
        a.add(.pen, 0, 100, [Pt(1, 1, 0, 1), Pt(5, 5, 0, 1)])
        nb.movePage(a, 0, 3)
        XCTAssertTrue(a.undo()); XCTAssertTrue(a.undo()) // the stroke, then the template
        eq((0, 3), cell(a))
        XCTAssertEqual(Template.lined, a.page.template)
        XCTAssertTrue(a.redo()); XCTAssertTrue(a.redo())
        eq((0, 3), cell(a))
        XCTAssertEqual(1, a.items.count)
        XCTAssertTrue(nb.undoPage())
        XCTAssertEqual(1, a.items.count) // the ink stays
        eq((0, 0), cell(a))
    }

    func testADeletedPageComesBackWithItsInkAndItsUndoSteps() throws {
        let (nb, a, b) = try three()
        b.add(.pen, 0, 100, [Pt(1, 1, 0, 1), Pt(5, 5, 0, 1)])
        try nb.go(b)
        XCTAssertTrue(nb.deletePage(b))
        XCTAssertFalse(nb.pages.contains(b))
        same(a, nb.current) // a nearest page takes over (a tie goes to the earlier page)
        XCTAssertEqual([b], nb.trash)
        XCTAssertTrue(nb.undoPage())
        same(b, nb.at(1, 0))
        XCTAssertEqual(1, b.items.count)
        XCTAssertTrue(b.canUndo)
        XCTAssertTrue(nb.trash.isEmpty)
        XCTAssertTrue(nb.redoPage())
        XCTAssertFalse(nb.pages.contains(b))
    }

    func testANotebookKeepsThePictureStoreItIsGivenAndStartsEmptyWithoutOne() {
        let page = PageModel()
        let store = PictureStore()
        let shared = Notebook(page, pictureFiles: store)
        XCTAssertTrue(shared.pictureFiles === store)
        let sha = store.put(Data([1, 2, 3]))
        XCTAssertEqual(store.get(sha), shared.pictureFiles.get(sha)) // the same bytes, not a copy
        let own = Notebook(page)
        XCTAssertFalse(own.pictureFiles === store)
        XCTAssertNil(own.pictureFiles.get(sha))
        XCTAssertEqual(0, own.pictureFiles.size)
    }

    func testTheLastPageCannotBeDeleted() {
        let nb = Notebook()
        XCTAssertFalse(nb.deletePage(nb.current))
        XCTAssertEqual(1, nb.pages.count)
        XCTAssertFalse(nb.canUndoPage)
    }

    func testAddingAPageStartsPageHistoryAfresh() throws {
        let (nb, a, _) = try three()
        nb.movePage(a, 0, 3)
        _ = try nb.add(a, .right)
        XCTAssertFalse(nb.canUndoPage)
    }

    func testAPageCanBeAddedIntoAnyEmptyCellTakingItsLookFromANeighbour() {
        let nb = Notebook()
        let a = nb.current
        a.setPage(PageSizes.withOrientation(a.page, true))
        let far = nb.addAt(nb.neighbourOfCell(1, 1) ?? a, 1, 1)!
        eq((1, 1), cell(far))
        XCTAssertEqual(a.page.width, far.page.width)
        XCTAssertNil(nb.addAt(a, 1, 1)) // taken
        XCTAssertNil(nb.neighbourOfCell(5, 5))
        same(far, nb.neighbourOfCell(1, 0)) // below it; the order tried is up, down, left, right
    }

    func testAPageMovedIntoAnEmptyCellTakesTheCellsSizeButASwapKeepsBoth() throws {
        let (nb, a, b) = try three()
        let landscape = PageSizes.withOrientation(a.page, true)
        XCTAssertTrue(nb.movePage(b, 0, 5, look: landscape))
        XCTAssertTrue(PageSizes.isLandscape(b.page))
        eq((0, 5), cell(b))
        XCTAssertTrue(b.undo()) // turning it was a drawing step of the page
        eq((0, 5), cell(b)) // and the drawing undo leaves the cell alone
        XCTAssertFalse(PageSizes.isLandscape(b.page))
        let c = nb.pages.last!
        XCTAssertTrue(nb.movePage(c, Int(a.page.col), Int(a.page.row), look: landscape)) // swap: no resize
        XCTAssertFalse(PageSizes.isLandscape(a.page) && PageSizes.isLandscape(c.page))
    }
}
