import XCTest
@testable import StyliKit

final class NotebookLayoutTest: XCTestCase {
    private let gap = NotebookLayout.GAP

    private func eq<A: Equatable, B: Equatable>(_ e: (A, B), _ a: (A, B)?, file: StaticString = #filePath, line: UInt = #line) {
        guard let a = a else { return XCTFail("nil, expected \(e)", file: file, line: line) }
        XCTAssertTrue(e == a, "expected \(e), got \(a)", file: file, line: line)
    }

    private func same(_ e: PageModel?, _ a: PageModel?, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertTrue(e === a, file: file, line: line)
    }

    private func w(_ p: PageSet) -> Int { Int(p.width) }
    private func h(_ p: PageSet) -> Int { Int(p.height) }

    /// A 2 by 2 grid: A4 portrait top left, a landscape page top right, Letter bottom left, A4 bottom right.
    private func grid() throws -> (Notebook, [PageModel], NotebookLayout) {
        let nb = Notebook()
        let a = nb.current
        let b = try nb.add(a, .right)!
        b.setPage(PageSizes.withOrientation(b.page, true))
        let c = try nb.add(a, .down)!
        c.setPage(PageSizes.withPaper(c.page, true))
        let d = try nb.add(b, .down)!
        let pages = [a, b, c, d]
        return (nb, pages, NotebookLayout(pages))
    }

    func testAColumnIsAsWideAsItsWidestPageAndARowAsTallAsItsTallest() throws {
        let (_, p, l) = try grid()
        let (a, b, c, d) = (p[0], p[1], p[2], p[3])
        eq((0.0, 0.0), l.origin(a))
        eq((Double(21590 + gap), 0.0), l.origin(b)) // column 0 is the wider Letter (21590) below it
        eq((0.0, 29700.0 + Double(gap)), l.origin(c)) // row 0 is as tall as portrait A4
        eq((Double(21590 + gap), Double(29700 + gap)), l.origin(d))
        XCTAssertEqual(21590 + gap + 29700, l.worldW) // Letter column + gap + the landscape page's width
        XCTAssertEqual(29700 + gap + 27940, l.worldH) // row 0 is the A4 portrait page, row 1 the Letter page (d copies b: landscape, shorter)
    }

    func testASinglePageIsTheWholeSurfaceAndNeedsNoGap() {
        let l = NotebookLayout([PageModel()])
        XCTAssertEqual(21000, l.worldW)
        XCTAssertEqual(29700, l.worldH)
        XCTAssertEqual(1, l.columns.count)
        eq((0.0, 21000.0), l.columns.first)
    }

    func testTheGapAndEmptyCellsAreNotAPage() throws {
        let (_, p, l) = try grid()
        let (a, b, c) = (p[0], p[1], p[2])
        same(a, l.pageAt(100.0, 100.0))
        XCTAssertNil(l.pageAt(21590.0 + Double(gap / 2), 100.0)) // in the gap between the columns
        XCTAssertNil(l.pageAt(100.0, 29700.0 + Double(gap) / 2.0)) // in the gap between the rows
        same(b, l.pageAt(21590.0 + Double(gap) + 100, 100.0))
        same(c, l.pageAt(100.0, 29700.0 + Double(gap) + 100))
        XCTAssertNil(l.pageAt(-5.0, 10.0))
    }

    func testAPointInAGapOrBeyondGoesToTheClosestPage() throws {
        let (_, p, l) = try grid()
        same(p[0], l.nearest(21590.0 + 100, 100.0)) // just inside the gap, nearer to the first column
        same(p[1], l.nearest(21590.0 + Double(gap) - 100, 100.0))
        same(p[2], l.nearest(-500.0, 40000.0)) // far outside, bottom left
        same(p[3], l.nearest(1e7, 1e7))
    }

    func testOnlyThePagesOnScreenAreDrawn() throws {
        let (_, p, l) = try grid()
        XCTAssertEqual([p[0]], l.visible(0.0, 0.0, 1000.0, 1000.0))
        XCTAssertEqual(p, l.visible(-10.0, -10.0, 1e7, 1e7))
        XCTAssertEqual([p[0], p[1]], l.visible(20990.0, 0.0, 22500.0, 100.0)) // the first page's edge and the next page
        XCTAssertTrue(l.visible(21590.0 + 10, 0.0, 21590.0 + Double(gap) - 10, 100.0).isEmpty) // only gap
    }

    func testAPageIsAddedBelowTheLowestPageOfTheColumnAndBesideTheRightmostOfTheRow() throws {
        let (_, p, l) = try grid()
        same(p[2], l.bottomOfColumnAt(100.0)) // column 0: its lowest is the Letter page
        same(p[3], l.bottomOfColumnAt(21590.0 + Double(gap) + 500))
        same(p[3], l.bottomOfColumnAt(21590.0 + Double(gap) * 0.6)) // the gap: the nearest column, here the right one
        same(p[1], l.rightOfRowAt(100.0)) // row 0: its right-most is the landscape page
        same(p[3], l.rightOfRowAt(29700.0 + Double(gap) + 100))
    }

    func testColumnsAndRowsThatHoldNoPageStillTakeRoomButAreNotSettleTargets() throws {
        let nb = Notebook()
        let a = nb.current
        let far = try nb.add(try nb.add(a, .right)!, .right)! // columns 0, 1, 2 ...
        let l = NotebookLayout([a, far]) // ... but only columns 0 and 2 hold one
        XCTAssertEqual(2, l.columns.count)
        eq((0.0, 21000.0), l.columns[0])
        eq((2 * (21000.0 + Double(gap)), 21000.0), l.columns[1]) // the empty column 1 keeps its room
        XCTAssertNotNil(l.pageAt(2 * (21000.0 + Double(gap)) + 10, 10.0))
    }

    func testAPageViewIsTheSinglePageGeometryWithThePagesPlaceFoldedIn() {
        let g = PageGeometry(60000, 40000, false, 0.05)
        g.fit(1000, 700)
        let v = PageView(g, 30000.0, 10000.0, 21000, 29700, false)
        for sx in [0.0, 123.4, 999.0] { XCTAssertEqual(sx, v.toScreenX(v.toPageX(sx)), accuracy: 1e-6) }
        XCTAssertEqual(g.toScreenX(30000.0), v.toScreenX(0.0), accuracy: 1e-9) // the page's own origin is where it sits
        XCTAssertEqual(g.toScreenY(10000.0 + 500.0), v.toScreenY(500.0), accuracy: 1e-9)
        XCTAssertEqual(g.visible()[0] - 30000.0, v.visible()[0], accuracy: 1e-9)
        XCTAssertEqual(g.tx + 30000.0 * g.scale, v.tx, accuracy: 1e-9)
        v.panBy(0.0, -50.0) // scrolling goes through to the surface
        XCTAssertEqual(g.ty + 10000.0 * g.scale, v.ty, accuracy: 1e-9)
    }

    func testAScrollSettlesOnAColumnOnlyWhenCloseAndOnlyByAMargin() {
        let cols = [(0.0, 21000.0), (21800.0, 21000.0)]
        let scale = 0.05 // a page is 1050 px wide; the view is 1100: it fits, so it settles centred
        let centred1 = Double(1100 - 1050) / 2.0 - 21800.0 * scale
        XCTAssertEqual(centred1, PageSnap.target(centred1 + 80, scale, 1100, cols, 24.0, 200.0)!, accuracy: 1e-9)
        XCTAssertNil(PageSnap.target(centred1 + 0.2, scale, 1100, cols, 24.0, 200.0)) // already there
        XCTAssertNil(PageSnap.target(-500.0, scale, 1100, cols, 24.0, 100.0)) // far from both: left alone
        XCTAssertEqual(25.0, PageSnap.target(-60.0, scale, 1100, [(0.0, 21000.0)], 24.0, 200.0)!, accuracy: 1e-9) // column 0 centred: 25
    }

    func testAColumnWiderThanTheScreenSettlesWithItsEdgeAtTheMargin() {
        let cols = [(0.0, 21000.0)] // 2100 px wide at 0.1, in a 1000 px view
        XCTAssertEqual(24.0, PageSnap.target(-40.0, 0.1, 1000, cols, 24.0, 100.0)!, accuracy: 1e-9) // near its left edge
        XCTAssertEqual(1000 - 24.0 - 2100.0, PageSnap.target(-1100.0 - 20, 0.1, 1000, cols, 24.0, 100.0)!, accuracy: 1e-9) // near its right edge
        XCTAssertNil(PageSnap.target(-600.0, 0.1, 1000, cols, 24.0, 100.0)) // in the middle of it: free
    }

    func testTheSurfaceCanBeRestoredAfterItIsRebuiltAndScrolledToAPoint() {
        let old = PageGeometry(60000, 100000, false, 0.05)
        old.fit(1000, 700); old.panBy(0.0, -300.0)
        let rebuilt = PageGeometry(60000, 200000, false, 0.05)
        rebuilt.fit(1000, 700); rebuilt.restore(old)
        XCTAssertEqual(old.ty, rebuilt.ty, accuracy: 1e-9)
        rebuilt.scrollTo(0.0, 30000.0)
        XCTAssertEqual(PageGeometry.MARGIN, rebuilt.toScreenY(30000.0), accuracy: 1e-6)
        rebuilt.slideBy(1e9) // as far as the edges allow
        XCTAssertTrue(rebuilt.tx <= PageGeometry.MARGIN + 1e-9 || rebuilt.tx == (1000 - 60000 * rebuilt.scale) / 2)
    }

    func testALockedScrollKeepsToTheFirstAndLastPageOfItsRun() {
        // Two pages 21000 wide with an 800 gap, on a 1100 px screen at 0.05 px per unit: each is 1050 px, centred when at 25.
        let spans = [(0.0, 21000.0), (21800.0, 21000.0)]
        let (lo, hi) = PageSnap.range(1100, 0.05, spans, 24.0)
        XCTAssertEqual(25.0, hi, accuracy: 1e-9) // the first page, centred
        XCTAssertEqual(25.0 - 21800.0 * 0.05, lo, accuracy: 1e-9) // the last page, centred
        // One page taller than the screen: it scrolls freely from its top at the margin to its bottom at the margin.
        let (bottom, top) = PageSnap.range(800, 0.05, [(0.0, 29700.0)], 24.0)
        XCTAssertEqual(24.0, top, accuracy: 1e-9)
        XCTAssertEqual(800 - 24.0 - 29700.0 * 0.05, bottom, accuracy: 1e-9)
        // Pages out of order, and nothing at all.
        eq(PageSnap.range(1100, 0.05, spans, 24.0), PageSnap.range(1100, 0.05, spans.reversed(), 24.0))
        eq((0.0, 0.0), PageSnap.range(1100, 0.05, [], 24.0))
    }

    func testAVerticalScrollSettlesOnARowTheSameWayAsASidewaysOneOnAColumn() {
        let rows = [(0.0, 29700.0), (30500.0, 29700.0)] // two tall pages, taller than a 800 px screen at 0.05
        // A little short of the first page's bottom edge at the margin (-709): settles there.
        XCTAssertEqual(-709.0, PageSnap.target(-739.0, 0.05, 800, rows, 24.0, 200.0)!, accuracy: 1e-9)
        XCTAssertNil(PageSnap.target(-600.0, 0.05, 800, rows, 24.0, 20.0)) // in the middle of the first page: free
    }

    func testDropCellsAreTheGridPlusOneRingAndFindTheCellUnderAPoint() throws {
        let (_, pages, l) = try grid()
        XCTAssertEqual(16, l.slots().count) // 2 columns + 2 for the ring, the same for rows
        let a = pages[0]
        let q = l.slotRect(Int(a.page.col), Int(a.page.row), w(a.page), h(a.page))
        XCTAssertEqual(l.origin(a).0, q[0], accuracy: 0.0)
        let above = l.slotRect(0, -1, w(a.page), h(a.page))
        XCTAssertEqual(Double(-gap) - Double(a.page.height), above[1], accuracy: 0.0)
        eq((0, 0), l.slotAt(q[0] + 10, q[1] + 10))
        eq((0, -1), l.slotAt(above[0] + 10, above[1] + 10))
        // Kotlin: assertNull(l.slotAt(...).takeIf { false }), which always holds: far points now find a cell (see the next test)
        _ = l.slotAt(q[0] + q[2] + Double(gap) / 2.0 + 1.0, q[1] + 10)
    }

    func testDropCellsReachAsFarAsTheViewShowsAndAnyPointFindsItsCell() throws {
        let (_, pages, l) = try grid()
        let w = self.w(pages[0].page); let h = self.h(pages[0].page)
        let far = l.slotRect(-5, 0, w, h)
        eq((-5, 0), l.slotAt(far[0] + 10, far[1] + 10))
        let farRight = l.slotRect(9, 7, w, h)
        eq((9, 7), l.slotAt(farRight[0] + 10, farRight[1] + 10))
        // a view that shows far to the left lists those cells; a small one lists only the first ring
        let wide = l.slots([-10.0 * Double(w + gap), 0.0, 100.0, 100.0])
        XCTAssertTrue(wide.contains { $0 == (-4, 0) })
        XCTAssertTrue(wide.contains { $0 == (-2, 0) })
        XCTAssertTrue(l.slots([0.0, 0.0, 100.0, 100.0]).contains { $0 == (-1, 0) })
        XCTAssertFalse(l.slots([0.0, 0.0, 100.0, 100.0]).contains { $0 == (-2, 0) })
    }

    func testAPageAddedIntoAFarCellKeepsItsDistance() {
        let nb = Notebook()
        let a = nb.current
        let l0 = NotebookLayout(nb.pages)
        let (c, r) = l0.slotAt(l0.slotRect(-6, 0, w(a.page), h(a.page))[0] + 5, 5.0)
        eq((-6, 0), (c, r))
        let far = nb.addAt(a, c, r)!
        let l1 = NotebookLayout(nb.pages)
        XCTAssertEqual(0.0, l1.origin(far).0, accuracy: 0.0)
        XCTAssertEqual(6.0 * Double(w(a.page) + gap), l1.origin(a).0, accuracy: 0.0) // the five empty columns between keep their room
    }

    func testAnEmptyCellAbovePortraitPagesIsShownInTheGivenSize() {
        let nb = Notebook()
        let a = nb.current
        let l = NotebookLayout(nb.pages)
        let land = PageSizes.withOrientation(a.page, true)
        let q = l.slotRect(0, -1, w(land), h(land))
        XCTAssertEqual(Double(land.width), q[2], accuracy: 0.0) // landscape, though the column below is portrait
        XCTAssertEqual(Double(land.height), q[3], accuracy: 0.0)
    }

    func testLandscapeEmptyCellsFitTheirColumnsAndRowsWithNoOverhangOrGap() {
        let nb = Notebook()
        let a = nb.current // a portrait page
        let land = PageSizes.withOrientation(a.page, true)
        let l = NotebookLayout(nb.pages, refW: w(land), refH: h(land))
        // the portrait page's column is wide enough for a landscape cell, so the next column starts after it
        let right = l.slotRect(1, 0, w(land), h(land))
        let here = l.slotRect(0, 1, w(land), h(land))
        XCTAssertEqual(Double(land.width) + Double(gap), right[0], accuracy: 0.0)
        XCTAssertTrue(here[0] + here[2] <= right[0])
        // two empty landscape rows below it sit one gap apart, none of the portrait height between them
        let r2 = l.slotRect(0, 2, w(land), h(land))
        XCTAssertEqual(here[1] + Double(land.height) + Double(gap), r2[1], accuracy: 0.0)
        // and far out the steps are landscape ones too
        let far = l.slotRect(0, 5, w(land), h(land))
        XCTAssertEqual(here[1] + 4.0 * Double(h(land) + gap), far[1], accuracy: 0.0)
    }
}
