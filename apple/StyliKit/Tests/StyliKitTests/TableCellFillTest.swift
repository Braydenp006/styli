// Ported from TableCellFillTest.kt.

import XCTest
@testable import StyliKit

final class TableCellFillTest: XCTestCase {
    private let red: UInt32 = 0xFFFF0000
    private let blue: UInt32 = 0xFF0000FF

    // 2 rows by 3 columns, red at (0, 1) and blue at (1, 2).
    private func table() -> Table {
        Table("t", 0, 0, [1000, 1000, 1000], [500, 500], 40).withCellFill(0, 1, red).withCellFill(1, 2, blue)
    }

    func testCellsKeepTheirOwnColour() {
        let t = table()
        XCTAssertEqual(red, t.cellFill(0, 1))
        XCTAssertEqual(blue, t.cellFill(1, 2))
        XCTAssertEqual(0, t.cellFill(0, 0))
        XCTAssertEqual(6, t.cellFills.count)
    }

    func testClearingTheLastColourDropsTheList() {
        let t = Table("t", 0, 0, [1000], [500], 40).withCellFill(0, 0, red).withCellFill(0, 0, 0)
        XCTAssertTrue(t.cellFills.isEmpty)
    }

    func testAnInsertedRowOrColumnIsEmptyAndTheRestStayPut() throws {
        let col = try table().inserted(true, 1, 1000) // a column between the first and the red one
        XCTAssertEqual(8, col.cellFills.count)
        XCTAssertEqual(red, col.cellFill(0, 2))
        XCTAssertEqual(blue, col.cellFill(1, 3))
        XCTAssertEqual(0, col.cellFill(0, 1))
        let row = try table().inserted(false, 0, 500) // a row on top
        XCTAssertEqual(red, row.cellFill(1, 1))
        XCTAssertEqual(blue, row.cellFill(2, 2))
        XCTAssertEqual(0, row.cellFill(0, 1))
    }

    func testDeletingARowOrColumnTakesItsColoursAway() throws {
        let col = try table().deleted(true, 1) // the red column
        XCTAssertEqual(4, col.cellFills.count)
        XCTAssertEqual(blue, col.cellFill(1, 1))
        XCTAssertEqual(0, col.cellFill(0, 1))
        let row = try table().deleted(false, 1) // the blue row
        XCTAssertEqual(red, row.cellFill(0, 1))
        XCTAssertEqual(3, row.cellFills.count)
    }

    func testATableWithoutCellColoursStaysWithout() throws {
        let t = Table("t", 0, 0, [1000, 1000], [500], 40)
        XCTAssertTrue(try t.inserted(true, 0, 1000).cellFills.isEmpty)
        XCTAssertTrue(try t.deleted(true, 0).cellFills.isEmpty)
    }
}
