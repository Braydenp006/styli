import XCTest
@testable import StyliKit

// From OverviewTapsTest.kt. Seen from afar, adding a page takes two taps (the first shows a plus in the empty cell, a tap on
// the plus adds the page), and while pages are chosen for a PDF a tap ticks or unticks a page. The PDF has the ticked pages in reading order.
final class OverviewTapsTest: XCTestCase {
    private let min = 48.0
    // A cell 200 by 280 pixels on the screen, at (100, 100): its plus is in the middle, at (200, 240).
    private func tap(_ armed: (Int, Int)?, _ cell: (Int, Int), _ x: Double, _ y: Double) -> OverviewTaps.EmptyTap {
        OverviewTaps.emptyCell(armed, cell, 100, 100, 300, 380, x, y, minRadius: min)
    }

    func testTheFirstTapOnAnEmptyCellOnlyShowsThePlus() {
        XCTAssertEqual(.showPlus, tap(nil, (2, 0), 200, 240))
    }

    func testATapOnThePlusAddsThePage() {
        XCTAssertEqual(.addPage, tap((2, 0), (2, 0), 200, 240))
        XCTAssertEqual(.addPage, tap((2, 0), (2, 0), 250, 240)) // 50 px off the middle: within a third of the 200 px side
    }

    func testATapInTheCellButAwayFromThePlusAddsNothing() {
        XCTAssertEqual(.showPlus, tap((2, 0), (2, 0), 110, 110)) // the cell's corner
    }

    func testATapOnAnotherEmptyCellMovesThePlusThere() {
        XCTAssertEqual(.showPlus, tap((2, 0), (3, 1), 200, 240))
    }

    func testThePlusOfATinyCellIsStillAFingertipWide() {
        XCTAssertEqual(min, OverviewTaps.plusRadius(0, 0, 30, 40, minRadius: min))
        XCTAssertTrue(OverviewTaps.onPlus(0, 0, 30, 40, 15 + 40, 20, minRadius: min))
        XCTAssertFalse(OverviewTaps.onPlus(0, 0, 30, 40, 15 + 60, 20, minRadius: min))
    }

    func testATapTicksAPageAndASecondUnticksIt() {
        let ticked = OverviewTaps.toggle(Set<String>(), "b")
        XCTAssertEqual(["b"], ticked)
        XCTAssertEqual(Set<String>(), OverviewTaps.toggle(ticked, "b"))
    }

    func testChosenPagesGoOutInReadingOrderWhateverOrderTheyWereTapped() {
        let nb = Notebook()
        let a = nb.current
        let b = try! nb.add(a, .right)!
        let c = try! nb.add(a, .down)!
        let d = try! nb.add(b, .down)!
        XCTAssertTrue(nb.readingOrder().elementsEqual([a, b, c, d], by: ===))
        XCTAssertTrue(OverviewTaps.inOrder(nb.readingOrder(), [d, a, c]).elementsEqual([a, c, d], by: ===)) // tapped bottom right first
        XCTAssertTrue(OverviewTaps.inOrder(nb.readingOrder(), []).isEmpty)
        XCTAssertTrue(PdfExport.order(nb, only: [d, b]).elementsEqual([b, d], by: ===))
        XCTAssertEqual(4, PdfExport.order(nb).count)
    }
}
