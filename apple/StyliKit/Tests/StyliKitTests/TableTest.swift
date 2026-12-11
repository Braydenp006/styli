// Ported from TableTest.kt.

import XCTest
@testable import StyliKit

fileprivate func isTransformed(_ e: Ev) -> Bool { if case .transformed = e { return true } else { return false } }
fileprivate func transformedIds(_ e: Ev) -> [String]? { if case .transformed(let ids, _) = e { return ids } else { return nil } }
fileprivate func tableSetTable(_ e: Ev) -> Table? { if case .tableSet(let t) = e { return t } else { return nil } }

final class TableTest: XCTestCase {
    private func model() -> PageModel { PageModel() }
    private func stroke() -> [Pt] { [Pt(0, 0, 0, 1), Pt(100, 0, 10, 1)] }

    private func replay(_ log: [Ev]) -> [String: Table] {
        var out: [String: Table] = [:]
        for e in log {
            switch e {
            case .tableSet(let t): out[t.id] = t
            case .tableRemoved(let id): out[id] = nil
            default: break
            }
        }
        return out
    }

    func testANewTableDividesTheRectangleIntoEqualCellsAsOneUndoableStep() {
        let m = model()
        let t = m.addTable(100, 200, 6000, 2000, 2, 3)!
        XCTAssertEqual([2000, 2000, 2000], t.colWidths)
        XCTAssertEqual([1000, 1000], t.rowHeights)
        XCTAssertEqual(3, t.cols); XCTAssertEqual(2, t.rows)
        XCTAssertEqual(6000, t.width, accuracy: 0.01); XCTAssertEqual(2000, t.height, accuracy: 0.01)
        XCTAssertEqual(0, t.color)
        XCTAssertEqual([Ev.tableSet(t)], m.log)
        XCTAssertTrue(m.undo())
        XCTAssertTrue(m.tables.isEmpty)
        XCTAssertEqual(Ev.tableRemoved(t.id), m.log.last)
        XCTAssertTrue(m.redo())
        XCTAssertEqual([t.id], m.tables.map { $0.id }) // back under its old ID
    }

    func testATableNeedsRealSizesAndASaneCount() {
        let m = model()
        XCTAssertNil(m.addTable(0, 0, 6000, 2000, 0, 3))
        XCTAssertNil(m.addTable(0, 0, 6000, 2000, 2, 0))
        XCTAssertNil(m.addTable(0, 0, 60000, 20000, Table.MAX_LINES + 1, 3))
        XCTAssertNil(m.addTable(0, 0, 60000, 20000, 3, Table.MAX_LINES + 1))
        XCTAssertNil(m.addTable(0, 0, 1000, 2000, 1, 3)) // 3.3 mm wide cells: under 5 mm
        XCTAssertNil(m.addTable(0, 0, 6000, 1000, 3, 1)) // 3.3 mm tall cells
        XCTAssertFalse(m.canUndo)
        XCTAssertTrue(m.log.isEmpty)
        XCTAssertNotNil(m.addTable(0, 0, 1500, 500, 1, 3)) // exactly 5 mm cells
        XCTAssertNotNil(m.addTable(0, 0, 60000, 60000, Table.MAX_LINES, Table.MAX_LINES))
    }

    func testAMovedInnerLineMakesTheTwoCellsBesideItTradeSize() throws {
        let t = model().addTable(0, 0, 6000, 3000, 3, 3)!
        let moved = try t.moveLine(true, 1, 500)
        XCTAssertEqual([2500, 1500, 2000], moved.colWidths)
        XCTAssertEqual(t.width, moved.width, accuracy: 0.01) // the table's size does not change
        XCTAssertEqual(t.x, moved.x, accuracy: 0)
        XCTAssertEqual(t.rowHeights, moved.rowHeights)
        let up = try t.moveLine(false, 2, -300)
        XCTAssertEqual([1000, 700, 1300], up.rowHeights)
        XCTAssertEqual(t.colWidths, up.colWidths)
        XCTAssertEqual(t.id, moved.id)
    }

    func testAnOuterEdgeStretchesTheTableAndTheOtherEdgeStaysPut() throws {
        let t = model().addTable(100, 200, 6000, 3000, 3, 3)!
        let right = try t.moveLine(true, 3, 700)
        XCTAssertEqual([2000, 2000, 2700], right.colWidths)
        XCTAssertEqual(t.x, right.x, accuracy: 0)
        let left = try t.moveLine(true, 0, -700) // the left edge goes left: the first column grows, the corner moves with it
        XCTAssertEqual([2700, 2000, 2000], left.colWidths)
        XCTAssertEqual(-600, left.x, accuracy: 0.01)
        XCTAssertEqual(t.lineX(3), left.lineX(3), accuracy: 0.01) // the right edge did not move
        let top = try t.moveLine(false, 0, 400) // the top edge goes down: the first row shrinks
        XCTAssertEqual([600, 1000, 1000], top.rowHeights)
        XCTAssertEqual(600, top.y, accuracy: 0.01)
        XCTAssertEqual(t.lineY(3), top.lineY(3), accuracy: 0.01)
        let bottom = try t.moveLine(false, 3, -400)
        XCTAssertEqual([1000, 1000, 600], bottom.rowHeights)
    }

    func testNoCellIsSqueezedUnderTheMinimumAndAnImpossibleMoveChangesNothing() throws {
        let t = model().addTable(0, 0, 3000, 3000, 2, 2)! // 1500 cells
        let squeezed = try t.moveLine(true, 1, 99999) // as far right as the second column allows
        XCTAssertEqual([2500, Table.MIN_CELL], squeezed.colWidths)
        XCTAssertEqual([Table.MIN_CELL, 2500], try t.moveLine(true, 1, -99999).colWidths)
        XCTAssertEqual([Table.MIN_CELL, 1500], Array(try t.moveLine(true, 0, 99999).colWidths.prefix(2))) // edge in as far as it can
        XCTAssertEqual(Table.MIN_CELL, try t.moveLine(true, 2, -99999).colWidths[1], accuracy: 0)
        XCTAssertTrue(squeezed === (try squeezed.moveLine(true, 1, 10))) // already as far as it goes that way: the same table
        XCTAssertTrue(t === (try t.moveLine(true, 1, 0)))
        XCTAssertThrowsError(try t.moveLine(true, 3, 1), "accepted a line that is not there")
    }

    func testMovingALineIsOneStepAndTheLogHoldsTheWholeTable() throws {
        let m = model()
        let t = m.addTable(0, 0, 6000, 3000, 3, 3)!
        XCTAssertTrue(m.setTable(try t.moveLine(true, 1, 400)))
        XCTAssertEqual([2400, 1600, 2000], m.tables[0].colWidths)
        XCTAssertTrue(m.undo())
        XCTAssertEqual([2000, 2000, 2000], m.tables[0].colWidths)
        XCTAssertEqual([2000, 2000, 2000], tableSetTable(m.log.last!)!.colWidths) // undo writes the old state whole
        XCTAssertFalse(m.setTable(Table(String(repeating: "0", count: 32), 0, 0, [1], [1], 1))) // no such table
    }

    func testMovingAndResizingMoveTheCornerAndScaleTheCellsButNotTheLineWidth() {
        let m = model()
        let t = m.addTable(100, 100, 4000, 2000, 2, 2, lineWidth: 40)!
        XCTAssertTrue(m.transform([t.id], Affine(2.0, 0.0, 0.0, 2.0, 10.0, 20.0)))
        do {
            let s = m.tables[0]
            XCTAssertEqual([210, 220], [s.x, s.y])
            XCTAssertEqual([4000, 4000], s.colWidths)
            XCTAssertEqual([2000, 2000], s.rowHeights)
            XCTAssertEqual(40, s.lineWidth, accuracy: 0)
        }
        XCTAssertFalse(m.log.contains(where: isTransformed), "only a table: no Transformed event, it is written whole")
        m.undo()
        XCTAssertEqual([100, 100], [m.tables[0].x, m.tables[0].y])
        XCTAssertEqual([2000, 2000], m.tables[0].colWidths)
    }

    func testAMixedMoveAndDeleteTakeStrokesTextBoxesAndTablesInOneStep() {
        let m = model()
        let s = m.add(.pen, 0, 40, stroke())
        let b = m.addText(500, 0, 400, 40, "t")
        let t = m.addTable(0, 600, 3000, 1000, 1, 2)!
        m.transform([s.id, b.id, t.id], Affine(1.0, 0.0, 0.0, 1.0, 50.0, 0.0))
        let tr = m.log.compactMap(transformedIds)
        XCTAssertEqual(1, tr.count); XCTAssertEqual([s.id], tr.first) // only strokes ride in Transformed
        XCTAssertEqual(50, m.tables[0].x, accuracy: 0)
        XCTAssertEqual(550, m.texts[0].x, accuracy: 0)
        m.undo()
        XCTAssertEqual(0, m.tables[0].x, accuracy: 0)
        XCTAssertEqual(500, m.texts[0].x, accuracy: 0)
        XCTAssertTrue(m.delete([s.id, b.id, t.id]))
        XCTAssertTrue(m.items.isEmpty && m.texts.isEmpty && m.tables.isEmpty)
        XCTAssertTrue(m.log.contains(Ev.tableRemoved(t.id)))
        m.undo()
        XCTAssertEqual([t.id], m.tables.map { $0.id })
        XCTAssertEqual([b.id], m.texts.map { $0.id })
        XCTAssertEqual([s.id], m.items.map { $0.id })
        XCTAssertFalse(m.delete(["nothing"]))
    }

    func testTheLogRebuildsTheSameTablesAfterEditsMovesDeletesAndUndos() throws {
        let m = model()
        let a = m.addTable(0, 0, 3000, 1000, 1, 2)!
        let b = m.addTable(0, 2000, 3000, 1000, 1, 3)!
        m.setTable(try m.tables.first { $0.id == a.id }!.moveLine(true, 1, 300))
        m.transform([b.id], Affine(1.5, 0.0, 0.0, 1.5, 3.0, 4.0))
        m.delete([a.id])
        m.undo()
        m.setTable(m.tables.first { $0.id == b.id }!.copy(lineWidth: 80, color: 0xFFC62828))
        m.undo(); m.undo(); m.redo()
        let got = replay(m.log)
        XCTAssertEqual(Set(m.tables.map { $0.id }), Set(got.keys))
        for t in m.tables {
            let r = got[t.id]!
            XCTAssertEqual([t.x, t.y], [r.x, r.y]); XCTAssertEqual(t.colWidths, r.colWidths); XCTAssertEqual(t.rowHeights, r.rowHeights)
            XCTAssertEqual(t.lineWidth, r.lineWidth); XCTAssertEqual(t.color, r.color)
        }
    }

    func testATableAndAPageChangeSitInTheSameUndoHistory() {
        let m = model()
        let t = m.addTable(0, 0, 3000, 1000, 1, 2)!
        m.setPage(PageSizes.withOrientation(m.page, true))
        m.undo() // the page
        XCTAssertEqual([t.id], m.tables.map { $0.id })
        XCTAssertFalse(PageSizes.isLandscape(m.page))
        m.undo() // the table
        XCTAssertTrue(m.tables.isEmpty)
        m.redo(); m.redo()
        XCTAssertEqual([t.id], m.tables.map { $0.id })
        XCTAssertTrue(PageSizes.isLandscape(m.page))
    }

    func testTheTableKnowsWhereItsLinesAreAndWhatIsInsideIt() {
        let t = model().addTable(100, 200, 6000, 3000, 3, 3)!
        XCTAssertEqual([100, 2100, 4100, 6100], (0...3).map { t.lineX($0) })
        XCTAssertEqual([200, 1200, 2200, 3200], (0...3).map { t.lineY($0) })
        XCTAssertTrue(t.contains(100, 200) && t.contains(6100, 3200) && t.contains(3000, 1000))
        XCTAssertFalse(t.contains(99, 1000)); XCTAssertFalse(t.contains(3000, 3201))
    }

    func testTheSizeRuleIsOneFunctionThePreviewAndTheModelShare() {
        XCTAssertTrue(Table.fits(1500, 500, 1, 3)) // exactly 5 mm cells
        XCTAssertFalse(Table.fits(1499, 500, 1, 3))
        XCTAssertFalse(Table.fits(1500, 499, 1, 3))
        XCTAssertTrue(Table.fits(10000, 10000, 20, 20))
        XCTAssertFalse(Table.fits(99999, 99999, Table.MAX_LINES + 1, 1))
        XCTAssertFalse(Table.fits(99999, 99999, 1, 0))
        XCTAssertFalse(Table.fits(0, 0, 1, 1)) // a tap
    }

    private let loop: [Float] = [0, 0, 1000, 0, 1000, 1000, 0, 1000] // 0..1000 each way

    private func tableAt(_ x: Float, _ y: Float, _ w: Float, _ h: Float) -> Table { Table("t\(x)\(y)", x, y, [w / 2, w / 2], [h], 40) }

    func testALoopTakesTheTablesMoreThanHalfInsideByArea() {
        let inside = tableAt(100, 100, 600, 300)
        let mostly = tableAt(500, 100, 800, 300) // 500 of 800 wide inside
        let half = tableAt(500, 150, 1000, 300) // exactly half (its own spot, so its own ID)
        let outside = tableAt(2000, 100, 600, 300)
        let got = LassoGeometry.selectedTables([inside, mostly, half, outside], loop)
        XCTAssertEqual(4, Set([inside, mostly, half, outside].map { $0.id }).count)
        XCTAssertEqual([inside.id, mostly.id], got)
        XCTAssertEqual(Set<String>(), LassoGeometry.selectedTables([inside], [0, 0, 10, 10])) // under three points
    }

    func testEveryLineHasOneHandleOnItAndNoTwoHandlesMeetForAnyTableShape() {
        let t = model().addTable(100, 200, 6000, 3000, 3, 3)!
        let h = t.lineHandles()
        XCTAssertEqual(8, h.count) // 4 vertical lines and 4 horizontal ones
        XCTAssertEqual([100, 2100, 4100, 6100], h.filter { $0.vertical }.map { $0.x }) // each on its own line
        XCTAssertTrue(h.filter { $0.vertical }.allSatisfy { $0.y == 200 + 500 }) // in the middle of the top row
        XCTAssertEqual([200, 1200, 2200, 3200], h.filter { !$0.vertical }.map { $0.y })
        XCTAssertTrue(h.filter { !$0.vertical }.allSatisfy { $0.x == 100 + 1000 }) // in the middle of the first column
        XCTAssertEqual(Array(0...3), h.filter { $0.vertical }.map { $0.index })
        // For every size from 1 by 1 to 20 by 20, no two handles share a spot.
        struct Spot: Hashable { let x: Float, y: Float }
        for rows in 1...20 { for cols in 1...20 {
            let tt = Table("t", 0, 0, Array(repeating: 500, count: cols), Array(repeating: 500, count: rows), 40)
            let pts = tt.lineHandles().map { Spot(x: $0.x, y: $0.y) }
            XCTAssertEqual(pts.count, Set(pts).count, "\(rows) x \(cols)")
        } }
    }

    func testTheHandlesFollowATableThatHasBeenResized() throws {
        let t = model().addTable(0, 0, 4000, 2000, 2, 2)!
        let moved = try t.moveLine(true, 1, 600) // the middle vertical line goes right
        let v = moved.lineHandles().first { $0.vertical && $0.index == 1 }!
        XCTAssertEqual(2600, v.x, accuracy: 0.01)
        XCTAssertEqual(500, v.y, accuracy: 0.01)
        let firstColumn = moved.lineHandles().first { !$0.vertical && $0.index == 1 }!
        XCTAssertEqual(1300, firstColumn.x, accuracy: 0.01) // the middle of the (now wider) first column
    }

    // A 3 by 3 table of 1000 by 500 cells at (0, 0): x 0..3000, y 0..1500. Strokes and a text box sit in its cells.
    private func filled() -> (PageModel, Table, [String: String]) {
        let m = model()
        let t = m.addTable(0, 0, 3000, 1500, 3, 3)!
        func dot(_ x: Float, _ y: Float) -> String { m.add(.pen, 0, 40, [Pt(x - 10, y, 0, 1), Pt(x + 10, y, 5, 1)]).id }
        // made in this order, as Kotlin's mapOf builds them
        let r0 = dot(500, 250) // row 0, column 0
        let r1 = dot(500, 750) // row 1, column 0
        let r2 = dot(1500, 1250) // row 2, column 1
        let out = dot(500, 1800) // below the table
        let box = m.addText(2100, 800, 700, 40, "x").id // row 1, column 2 (judged by the top middle: 2450, 800)
        return (m, t, ["r0": r0, "r1": r1, "r2": r2, "out": out, "box": box])
    }

    private func y(_ m: PageModel, _ id: String) -> Float { m.items.first { $0.id == id }!.pts[0].y }

    func testATableInsertsAndDeletesALineAndKeepsItsCorner() throws {
        let t = model().addTable(10, 20, 3000, 1500, 3, 3)!
        let row = try t.inserted(false, 1, 500)
        XCTAssertEqual([500, 500, 500, 500], row.rowHeights)
        XCTAssertEqual(t.colWidths, row.colWidths)
        XCTAssertEqual([10, 20], [row.x, row.y])
        XCTAssertEqual([1000, 1000, 1000, 700], try t.inserted(true, 3, 700).colWidths) // at the end
        XCTAssertEqual([700, 1000, 1000, 1000], try t.inserted(true, 0, 700).colWidths) // at the start
        XCTAssertEqual([500, 500], try t.deleted(false, 1).rowHeights)
        XCTAssertEqual(t.id, try t.deleted(true, 0).id)
        XCTAssertThrowsError(try t.inserted(false, 4, 1), "accepted")
        XCTAssertThrowsError(try Table("t", 0, 0, [1], [1], 1).deleted(true, 0), "deleted the last column")
        XCTAssertEqual(0x99FFEB3B, t.copy(fill: 0x99FFEB3B).fill)
        XCTAssertEqual(0, t.fill)
    }

    func testInsertingARowMovesWhatIsInsideTheTableBelowItAndNothingElse() {
        let (m, t, ids) = filled()
        XCTAssertTrue(m.insertLine(t.id, false, 1)) // a new row between row 0 and row 1
        XCTAssertEqual([500, 500, 500, 500], m.tables[0].rowHeights) // as big as the row it went next to
        XCTAssertEqual(250, y(m, ids["r0"]!), accuracy: 0) // above: stays
        XCTAssertEqual(1250, y(m, ids["r1"]!), accuracy: 0) // moved down by the new row's 500
        XCTAssertEqual(1750, y(m, ids["r2"]!), accuracy: 0)
        XCTAssertEqual(1800, y(m, ids["out"]!), accuracy: 0) // outside the table: stays
        XCTAssertEqual(1300, m.texts[0].y, accuracy: 0)
        XCTAssertEqual(500, m.items.first { $0.id == ids["r1"]! }!.pts[0].x + 10, accuracy: 0) // sideways untouched
    }

    func testARowOrColumnAddedAboveOrLeftGrowsTheTableBackwardsAndTheRestStaysPut() {
        let m = model()
        let t = m.addTable(1500, 2000, 3000, 1500, 3, 3)!
        let r0 = m.add(.pen, 0, 40, [Pt(1990, 2250, 0, 1), Pt(2010, 2250, 5, 1)]).id // row 0
        let r1 = m.add(.pen, 0, 40, [Pt(1990, 2750, 0, 1), Pt(2010, 2750, 5, 1)]).id // row 1
        XCTAssertTrue(m.insertLine(t.id, false, 1, growBack: true)) // above row 1
        XCTAssertEqual(1500, m.tables[0].y, accuracy: 0) // the top moved up by the new row
        XCTAssertEqual(4, m.tables[0].rows)
        XCTAssertEqual(1750, y(m, r0), accuracy: 0) // before the new row: moved up with the table's top
        XCTAssertEqual(2750, y(m, r1), accuracy: 0) // from the new row on: where it was
        XCTAssertTrue(m.insertLine(t.id, true, 0, growBack: true)) // a column on the left
        XCTAssertEqual(500, m.tables[0].x, accuracy: 0) // 1500 - 1000
        XCTAssertTrue(m.undo()); XCTAssertTrue(m.undo())
        XCTAssertEqual(2000, m.tables[0].y, accuracy: 0)
        XCTAssertEqual(2250, y(m, r0), accuracy: 0)
        // No room above the sheet's top: it grows downwards as before.
        let m2 = model(); let t2 = m2.addTable(0, 0, 3000, 1500, 3, 3)!
        XCTAssertTrue(m2.insertLine(t2.id, false, 0, growBack: true))
        XCTAssertEqual(0, m2.tables[0].y, accuracy: 0)
        XCTAssertEqual(4, m2.tables[0].rows)
    }

    func testAnInsertIsOneStepAndUndoPutsEverythingBack() {
        let (m, t, ids) = filled()
        m.insertLine(t.id, false, 1)
        let tr = m.log.compactMap(transformedIds)
        XCTAssertEqual(1, tr.count)
        XCTAssertEqual(Set([ids["r1"]!, ids["r2"]!]), Set(tr.first ?? []))
        XCTAssertTrue(m.undo())
        XCTAssertEqual([500, 500, 500], m.tables[0].rowHeights)
        XCTAssertEqual(750, y(m, ids["r1"]!), accuracy: 0.001)
        XCTAssertEqual(800, m.texts[0].y, accuracy: 0)
        XCTAssertTrue(m.redo())
        XCTAssertEqual(1250, y(m, ids["r1"]!), accuracy: 0.001)
    }

    func testInsertingAColumnAtTheEndAndAtTheStartAndTheLimits() {
        let (m, t, ids) = filled()
        XCTAssertTrue(m.insertLine(t.id, true, 0)) // a column on the left: everything moves right
        XCTAssertEqual(4, m.tables[0].cols)
        XCTAssertEqual(1500, m.items.first { $0.id == ids["r0"]! }!.pts[0].x + 10, accuracy: 0.001)
        XCTAssertEqual(3100, m.texts[0].x, accuracy: 0)
        XCTAssertTrue(m.insertLine(m.tables[0].id, true, 4)) // after the last: nothing to move
        XCTAssertEqual(5, m.tables[0].cols)
        XCTAssertFalse(m.insertLine(t.id, true, 99)) // no such place
        XCTAssertFalse(m.insertLine(String(repeating: "0", count: 32), true, 0)) // no such table
        let big = model().addTable(0, 0, 60000, 60000, Table.MAX_LINES, Table.MAX_LINES)!
        let m2 = model(); _ = m2.addTable(0, 0, 60000, 60000, Table.MAX_LINES, Table.MAX_LINES)
        XCTAssertFalse(m2.insertLine(m2.tables[0].id, false, 0)) // already as many rows as there can be
        XCTAssertEqual(Table.MAX_LINES, big.rows)
    }

    func testDeletingARowRemovesItsContentAndPullsTheRestBackAsOneStep() {
        let (m, t, ids) = filled()
        XCTAssertTrue(m.deleteLine(t.id, false, 1)) // row 1
        XCTAssertEqual([500, 500], m.tables[0].rowHeights)
        XCTAssertFalse(m.items.contains { $0.id == ids["r1"]! }, "the stroke in the row is gone")
        XCTAssertTrue(m.texts.isEmpty, "so is the text box in it")
        XCTAssertEqual(250, y(m, ids["r0"]!), accuracy: 0)
        XCTAssertEqual(750, y(m, ids["r2"]!), accuracy: 0) // pulled up by the row's 500
        XCTAssertEqual(1800, y(m, ids["out"]!), accuracy: 0)
        XCTAssertTrue(m.log.contains(Ev.erased(ids["r1"]!)))
        XCTAssertTrue(m.undo())
        XCTAssertEqual([500, 500, 500], m.tables[0].rowHeights)
        XCTAssertEqual(ids["r1"]!, m.items.first { $0.id == ids["r1"]! }!.id) // back under its own ID
        XCTAssertEqual(750, y(m, ids["r1"]!), accuracy: 0)
        XCTAssertEqual(1250, y(m, ids["r2"]!), accuracy: 0)
        XCTAssertEqual(1, m.texts.count)
    }

    func testDeletingAColumnWorksSidewaysAndTheLastLineCannotGo() {
        let (m, t, ids) = filled()
        XCTAssertTrue(m.deleteLine(t.id, true, 0))
        XCTAssertFalse(m.items.contains { $0.id == ids["r0"]! || $0.id == ids["r1"]! }) // both were in column 0
        XCTAssertEqual(500, m.items.first { $0.id == ids["r2"]! }!.pts[0].x + 10, accuracy: 0.001) // column 1 is column 0 now
        XCTAssertEqual(1100, m.texts[0].x, accuracy: 0) // 2100 less the column's 1000
        XCTAssertFalse(m.deleteLine(t.id, true, 5))
        let one = model(); let tb = one.addTable(0, 0, 1000, 500, 1, 1)!
        XCTAssertFalse(one.deleteLine(tb.id, true, 0)) // the last column
        XCTAssertFalse(one.deleteLine(tb.id, false, 0)) // the last row
        XCTAssertEqual(1, one.tables[0].cols)
    }

    func testSeveralTablesAreRecolouredInOneStep() {
        let m = model()
        let a = m.addTable(0, 0, 1500, 500, 1, 3)!
        let b = m.addTable(0, 1000, 1500, 500, 1, 3)!
        XCTAssertTrue(m.setTables([a.copy(color: 0xFFC62828, fill: 0x99FFEB3B), b.copy(lineWidth: 160, color: 0xFFC62828)]))
        XCTAssertEqual([0xFFC62828, 0xFFC62828], m.tables.map { $0.color })
        XCTAssertEqual([0x99FFEB3B, 0], m.tables.map { $0.fill })
        m.undo()
        XCTAssertEqual([0, 0], m.tables.map { $0.color })
        XCTAssertFalse(m.setTables([Table(String(repeating: "0", count: 32), 0, 0, [1], [1], 1)]))
    }

    func testHandlesKeepTheirOtherCoordinateFromTheTableAsItWasWhenADragBegan() throws {
        let t = model().addTable(0, 0, 3000, 1500, 3, 3)!
        let dragged = try t.moveLine(true, 1, 400) // the first column grows: its middle moves, so loose handles would drift
        let loose = dragged.lineHandles().first { !$0.vertical && $0.index == 1 }!
        let steady = dragged.lineHandles(t).first { !$0.vertical && $0.index == 1 }!
        XCTAssertEqual(700, loose.x, accuracy: 0.01)
        XCTAssertEqual(500, steady.x, accuracy: 0.01) // stays at the middle of the first column as it was
        let line = dragged.lineHandles(t).first { $0.vertical && $0.index == 1 }!
        XCTAssertEqual(1400, line.x, accuracy: 0.01) // the line being moved goes where it really is
        XCTAssertEqual(250, line.y, accuracy: 0.01)
    }

    func testANewLineIsAsBigAsTheOneItGoesNextToOrTheLastWhenItGoesAtTheEnd() throws {
        let m = model()
        let t = m.addTable(0, 0, 3000, 2000, 2, 3)!
        m.setTable(try t.moveLine(false, 1, 300)) // rows are now 1300 and 700
        let id = t.id
        m.insertLine(id, false, 1) // goes next to row 1 (700 tall): takes that size
        XCTAssertEqual([1300, 700, 700], m.tables[0].rowHeights)
        m.insertLine(id, false, 0) // at the top: next to row 0
        XCTAssertEqual([1300, 1300, 700, 700], m.tables[0].rowHeights)
        m.insertLine(id, false, 4) // at the end: the same as the last row
        XCTAssertEqual([1300, 1300, 700, 700, 700], m.tables[0].rowHeights)
    }

    func testHandlesOfVerticalLinesStayPutWhenARowChangesSizeDuringADrag() throws {
        let t = model().addTable(0, 0, 3000, 3000, 3, 3)!
        let dragged = try t.moveLine(false, 1, 200) // the first row grows from 1000 to 1200
        let loose = dragged.lineHandles().first { $0.vertical && $0.index == 1 }!.y
        let steady = dragged.lineHandles(t).first { $0.vertical && $0.index == 1 }!.y
        XCTAssertEqual(600, loose, accuracy: 0.01)
        XCTAssertEqual(500, steady, accuracy: 0.01)
    }

    func testAPointIsInTheCellItIsInAndALineBelongsToTheCellAfterIt() {
        let t = model().addTable(100, 200, 3000, 1500, 3, 3)! // cells 1000 by 500 from (100, 200)
        XCTAssertTrue((0, 0) == t.cellAt(150, 250)!)
        XCTAssertTrue((1, 2) == t.cellAt(2500, 800)!)
        XCTAssertTrue((2, 1) == t.cellAt(1500, 1600)!)
        XCTAssertTrue((1, 1) == t.cellAt(1100, 700)!) // exactly on the line between columns 0 and 1, rows 0 and 1: the later cell
        XCTAssertTrue((2, 2) == t.cellAt(3100, 1700)!) // the bottom right corner is still the last cell
        XCTAssertNil(t.cellAt(99, 250))
        XCTAssertNil(t.cellAt(500, 1701))
    }

    func testATapNearALinePicksTheTableButNotTheMiddleOfACell() {
        let t = model().addTable(100, 200, 3000, 1500, 3, 3)! // vertical lines at 100, 1100, 2100, 3100; horizontal at 200, 700, 1200, 1700
        XCTAssertTrue(t.nearLine(1105, 900, 20)) // on an inner vertical line
        XCTAssertTrue(t.nearLine(600, 705, 20)) // on an inner horizontal line
        XCTAssertTrue(t.nearLine(95, 900, 20)) // just outside the outline still counts
        XCTAssertTrue(t.nearLine(3115, 1700, 20)) // near a corner
        XCTAssertFalse(t.nearLine(600, 450, 20)) // the middle of a cell
        XCTAssertFalse(t.nearLine(1105, 1800, 20)) // beside the line but past the table's end
        XCTAssertFalse(t.nearLine(-500, -500, 20))
    }
}
