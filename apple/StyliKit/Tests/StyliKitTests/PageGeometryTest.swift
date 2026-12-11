import XCTest
@testable import StyliKit

final class PageGeometryTest: XCTestCase {
    private let px = 0.05 // pixels per unit at real size (about 127 dpi)

    private func a4() -> PageGeometry { let g = PageGeometry(21000, 29700, false, px); g.fit(1000, 700); return g }
    private func canvas() -> PageGeometry { let g = PageGeometry(21000, 29700, true, px); g.fit(1000, 700); return g }

    private func assertPair(_ e: (Int, Int), _ a: (Int, Int), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(e.0, a.0, file: file, line: line)
        XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    func testPageSizes() {
        assertPair((21000, 29700), PageSizes.of(false, false))
        assertPair((29700, 21000), PageSizes.of(false, true))
        assertPair((21590, 27940), PageSizes.of(true, false))
        assertPair((27940, 21590), PageSizes.of(true, true))
    }

    func testFixedPageStartsFittedToTheWidth() {
        let g = a4()
        XCTAssertEqual(24.0, g.toScreenX(0.0), accuracy: 1e-9)
        XCTAssertEqual(976.0, g.toScreenX(21000.0), accuracy: 1e-9)
        XCTAssertEqual(24.0, g.toScreenY(0.0), accuracy: 1e-9)
    }

    func testScreenAndPageRoundTrip() {
        let g = a4()
        g.zoomBy(1.7, 300.0, 200.0)
        g.panBy(-40.0, -90.0)
        XCTAssertEqual(1234.5, g.toPageX(g.toScreenX(1234.5)), accuracy: 1e-6)
        XCTAssertEqual(-77.0, g.toPageY(g.toScreenY(-77.0)), accuracy: 1e-6)
    }

    func testZoomKeepsThePointUnderTheFingerStill() {
        for g in [a4(), canvas()] {
            g.panBy(0.0, -50.0)
            let page = g.toPageY(300.0)
            g.zoomBy(1.5, 400.0, 300.0)
            XCTAssertEqual(page, g.toPageY(300.0), accuracy: 1e-6)
        }
    }

    func testZoomStopsAtItsLimits() {
        let g = canvas()
        g.zoomBy(1e6, 0.0, 0.0)
        XCTAssertEqual(px * 8, g.scale, accuracy: 1e-12)
        g.zoomBy(1e-9, 0.0, 0.0)
        XCTAssertEqual(px * 0.1, g.scale, accuracy: 1e-12)
        let f = a4()
        f.zoomBy(1e-9, 0.0, 0.0)
        XCTAssertTrue(f.scale > 0)
        // You can zoom out until the whole page is visible, and a little more.
        XCTAssertTrue(Double(f.pageH) * f.scale <= 700)
    }

    func testFixedPageCannotBePannedOffTheScreen() {
        let g = a4()
        g.panBy(5000.0, 5000.0)
        XCTAssertEqual(24.0, g.toScreenX(0.0), accuracy: 1e-9)
        XCTAssertEqual(24.0, g.toScreenY(0.0), accuracy: 1e-9)
        g.panBy(-1e9, -1e9)
        XCTAssertEqual(700.0 - 24.0, g.toScreenY(29700.0), accuracy: 1e-6)
        XCTAssertEqual(976.0, g.toScreenX(21000.0), accuracy: 1e-6) // width still fits: only up and down
    }

    func testSmallPageStaysOnTheScreenAndMovesFreely() {
        let g = a4()
        g.zoomBy(1e-9, 500.0, 350.0)
        for (dx, dy) in [(-1e9, -1e9), (1e9, 1e9)] {
            g.panBy(dx, dy)
            XCTAssertTrue(g.toScreenX(0.0) >= -1e-6 && g.toScreenX(21000.0) <= 1000.0 + 1e-6) // the page is wholly in view
            XCTAssertTrue(g.toScreenY(0.0) >= -1e-6 && g.toScreenY(29700.0) <= 700.0 + 1e-6)
        }
        XCTAssertTrue(g.toScreenX(0.0) > 100.0) // and it did move off the middle
    }

    func testCanvasPansFarButHasALimit() {
        let g = canvas()
        g.panBy(-1e15, 1e15)
        XCTAssertTrue(g.toPageX(0.0) <= PageGeometry.LIMIT + 1)
        XCTAssertTrue(g.toPageY(0.0) >= -PageGeometry.LIMIT - 1)
        XCTAssertTrue(g.toPageX(0.0) < 2.0e9) // far inside a 32-bit coordinate
    }

    func testLinesFallOnTheStepsInsideTheRange() {
        XCTAssertEqual([1600, 2400, 3200], PageGeometry.lines(1000.0, 3300.0, 800, 1600, 0.05))
        XCTAssertEqual([-800, 0, 800], PageGeometry.lines(-800.0, 800.0, 800, 0, 0.05)) // ends included
        XCTAssertEqual([Int](), PageGeometry.lines(10.0, 20.0, 800, 0, 0.05))
        XCTAssertEqual([Int](), PageGeometry.lines(5.0, 1.0, 800, 0, 0.05))
    }

    func testLinesVanishWhenTooDense() {
        XCTAssertTrue(PageGeometry.lines(0.0, 100000.0, 500, 0, 0.001).isEmpty) // 0.5 px apart
        XCTAssertEqual(201, PageGeometry.lines(0.0, 100000.0, 500, 0, 0.05).count)
    }

    func testLinesOfAHugeRangeAreBoundedByTheScreen() {
        let g = canvas()
        let v = g.visible()
        let (l, t, r, b) = (v[0], v[1], v[2], v[3])
        XCTAssertTrue(PageGeometry.lines(t, b, 500, 0, g.scale).count < 700 / 6 + 2)
        XCTAssertTrue(PageGeometry.lines(l, r, 500, 0, g.scale).count < 1000 / 6 + 2)
    }

    func testPanByReportsWhatTheEdgesWouldNotLetMove() {
        let g = a4() // fitted to the width, at the top: the sides have no room, the top is at its limit
        let (leftX, leftY) = g.panBy(30.0, 100.0)
        XCTAssertEqual(30.0, leftX, accuracy: 1e-9) // no room sideways: all of it is left over
        XCTAssertEqual(100.0, leftY, accuracy: 1e-9) // already at the top edge
        let ty = g.ty
        let (_, within) = g.panBy(0.0, -50.0) // down the page is allowed
        XCTAssertEqual(0.0, within, accuracy: 1e-9)
        XCTAssertEqual(ty - 50.0, g.ty, accuracy: 1e-9)
        let (_, partly) = g.panBy(0.0, 80.0) // 50 back up to the top, 30 beyond it
        XCTAssertEqual(30.0, partly, accuracy: 1e-9)
    }

    func testZoomIsAPercentageOfTheFittedPage() {
        let g = PageGeometry(21000, 29700, false, 0.1)
        XCTAssertEqual(100, g.percent()) // nothing laid out yet
        g.fit(1000, 1600)
        XCTAssertEqual(100, g.percent())
        g.zoomBy(2.0, 500.0, 800.0)
        XCTAssertEqual(200, g.percent())
        g.zoomBy(0.5, 500.0, 800.0)
        XCTAssertEqual(100, g.percent())
        g.zoomBy(0.1, 500.0, 800.0) // the zoom-out limit: well past the whole page in view
        XCTAssertEqual(35, g.percent())
    }

    func testASurfaceIsMeasuredAgainstThePageToFit() {
        // The surface is wide (two pages and a gap); 100% is still one page's width across the screen.
        let g = PageGeometry(50000, 29700, false, 0.1)
        g.fit(1000, 1600, fitW: 21000)
        XCTAssertEqual(100, g.percent(21000))
        XCTAssertTrue(g.percent(50000) != 100) // measured against the whole surface it would not be
    }

    func testACanvasIsAtOneHundredAtRealSize() {
        let g = PageGeometry(21000, 29700, true, 0.1)
        g.fit(1000, 1600)
        XCTAssertEqual(100, g.percent())
        g.zoomBy(3.0, 500.0, 800.0)
        XCTAssertEqual(300, g.percent())
    }

    func testTheViewCanBeSetToAZoomAndOffsetInOneGo() {
        let g = PageGeometry(21000, 60200, false, 0.1) // two pages tall
        g.fit(1000, 1600, fitW: 21000)
        let fit = g.fitScale(21000)
        g.zoomBy(0.8, 500.0, 800.0) // seen from afar
        XCTAssertTrue(g.percent(21000) < 90)
        // Into the first page: fitted, its top left at the corner.
        g.viewTo(fit, PageGeometry.MARGIN, PageGeometry.MARGIN)
        XCTAssertEqual(100, g.percent(21000))
        XCTAssertEqual(PageGeometry.MARGIN, g.toScreenY(0.0), accuracy: 1e-6)
        // Into the last page, which is shorter than the screen: the surface's own end keeps it from sitting at the top.
        g.viewTo(fit, PageGeometry.MARGIN, PageGeometry.MARGIN - 30500 * fit)
        XCTAssertEqual(1600 - PageGeometry.MARGIN, g.toScreenY(60200.0), accuracy: 1e-6) // its bottom at the margin
        // The zoom limit still applies.
        g.viewTo(1e-9, 0.0, 0.0)
        XCTAssertTrue(g.scale > 1e-9)
    }

    func testTheFirstAndLastPageOfASurfaceCanScrollToTheMiddleOfTheScreen() {
        // Two pages 29700 tall with a gap, on a 2000 px tall screen at 0.0549 px per unit: each is 1630 px, shorter than the screen.
        let g = PageGeometry(21000, 60200, false, 0.1, startW: 21000, endW: 21000, startH: 29700, endH: 29700)
        g.fit(1200, 2000, fitW: 21000)
        let s = g.scale
        g.viewTo(s, PageGeometry.MARGIN, 1e6) // as far down (towards the start) as it goes
        XCTAssertEqual((2000 - 29700 * s) / 2, g.ty, accuracy: 1e-6) // the first page in the middle of the screen
        g.viewTo(s, PageGeometry.MARGIN, -1e6)
        XCTAssertEqual(2000 - 29700 * s - (2000 - 29700 * s) / 2 - 30500 * s, g.ty, accuracy: 1e-6) // the last page in the middle
        XCTAssertEqual((2000 - 29700 * s) / 2, g.toScreenY(60200.0 - 29700.0), accuracy: 1e-6) // its top is as far from the top as its bottom is from the bottom
    }

    func testZoomedOutTheSurfaceMovesUntilOnePageIsLeft() {
        // Three columns of A4: the surface is three pages wide.
        let g = PageGeometry(3 * 21000 + 2000, 29700, false, px, startW: 21000, endW: 21000, startH: 29700, endH: 29700)
        g.fit(1000, 700, fitW: 21000)
        g.panBy(-1e9, 0.0) // fitted: the last page stops with its edge at the margin
        XCTAssertTrue(g.toScreenX(3 * 21000 + 2000.0) > 900.0)
        g.zoomBy(0.1, 500.0, 350.0) // as far out as it goes
        g.panBy(-1e9, 0.0)
        // Only the last page is left, wholly on the screen at the left edge.
        let lastLeft = g.toScreenX(2 * 21000 + 2000.0)
        XCTAssertEqual(0.0, lastLeft, accuracy: 1.0)
        g.panBy(1e9, 0.0) // and the other way: only the first page, wholly on the screen at the right edge
        XCTAssertEqual(1000.0, g.toScreenX(21000.0), accuracy: 1.0)
    }
}
