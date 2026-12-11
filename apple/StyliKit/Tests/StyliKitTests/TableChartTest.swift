// Ported from TableChartTest.kt.

import XCTest
@testable import StyliKit

fileprivate func isChartSet(_ e: Ev) -> Bool { if case .chartSet = e { return true } else { return false } }
fileprivate func isTableSet(_ e: Ev) -> Bool { if case .tableSet = e { return true } else { return false } }

final class TableChartTest: XCTestCase {
    private let sample = [["Item", "Jan", "Feb"], ["Tea", "2.5", "3"], ["Cake", "1,200", "n/a"]]

    private func page() -> (PageModel, Table) {
        let m = PageModel()
        let t = m.addTable(1000, 1000, 6000, 3000, 3, 3)!
        _ = m.setTable(t.withData(sample, true, [0, 2, 2]))
        XCTAssertEqual(1, m.tables.count)
        return (m, m.tables[0])
    }

    func testNumbersAreReadLeniently() {
        XCTAssertEqual(12.5, TableChart.number("12.5")!, accuracy: 0.0)
        XCTAssertEqual(1234.5, TableChart.number("1,234.5")!, accuracy: 1e-9)
        XCTAssertEqual(1234.5, TableChart.number("1.234,5")!, accuracy: 1e-9)
        XCTAssertEqual(12.5, TableChart.number("12,5")!, accuracy: 1e-9)
        XCTAssertEqual(1200.0, TableChart.number("1,200")!, accuracy: 1e-9)
        XCTAssertEqual(1234567.0, TableChart.number("1,234,567")!, accuracy: 1e-9)
        XCTAssertEqual(-12.0, TableChart.number("(12)")!, accuracy: 0.0)
        XCTAssertEqual(-3.0, TableChart.number("−3")!, accuracy: 0.0)
        XCTAssertEqual(9.99, TableChart.number("£ 9.99")!, accuracy: 1e-9)
        XCTAssertEqual(45.0, TableChart.number("45%")!, accuracy: 0.0)
        XCTAssertEqual(7.0, TableChart.number("  7  ")!, accuracy: 0.0)
        for bad in ["", "  ", "n/a", "abc", "1.2.3", "--4", "12 apples", "NaN", "Infinity"] { XCTAssertNil(TableChart.number(bad), bad) }
    }

    func testTextFromASpreadsheetBecomesRows() {
        XCTAssertEqual([["a", "b"], ["1", "2"]], TableChart.parseDelimited("a\tb\n1\t2\n"))
        XCTAssertEqual([["a", "b"], ["1", "2"]], TableChart.parseDelimited("a,b\r\n1,2"))
        XCTAssertEqual([["a", "b"], ["1,5", "2"]], TableChart.parseDelimited("a;b\n1,5;2")) // semicolons when there are more of them
        XCTAssertEqual([["x, y", "say \"hi\""], ["1", ""]], TableChart.parseDelimited("\"x, y\",\"say \"\"hi\"\"\"\n1,"))
        XCTAssertEqual([["two\nlines", "b"]], TableChart.parseDelimited("\"two\nlines\",b")) // a quoted cell may hold a new line
        XCTAssertEqual([["one"], ["two"]], TableChart.parseDelimited("one\ntwo")) // no separator: one column
        XCTAssertEqual([["a", "b"], ["1"]], TableChart.parseDelimited("a,b\n1")) // short rows stay short
        XCTAssertEqual([["a", "b"]], TableChart.parseDelimited("a, b \n\n\n")) // cells trimmed, blank end dropped
        XCTAssertTrue(TableChart.parseDelimited("").isEmpty)
        XCTAssertEqual([["", "x"]], TableChart.parseDelimited("\tx"))
    }

    func testATableHoldsTypedTextAndGrowsToFitAGrid() {
        let (_, t) = page()
        XCTAssertEqual("Tea", t.cellTextAt(1, 0)); XCTAssertEqual("", t.cellTextAt(9, 0)) // out of range reads as none
        XCTAssertTrue(t.headerRow); XCTAssertEqual(2, t.alignOf(1)); XCTAssertEqual(0, t.alignOf(0))
        let big = t.withData([["a", "b", "c", "d"], ["e"], ["f", "g"], ["h"], ["i"]], false, [])
        XCTAssertEqual(5, big.rows); XCTAssertEqual(4, big.cols)
        XCTAssertEqual("d", big.cellTextAt(0, 3)); XCTAssertEqual("", big.cellTextAt(1, 2)); XCTAssertEqual("i", big.cellTextAt(4, 0))
        XCTAssertEqual(t.colWidths.last!, big.colWidths.last!, accuracy: 0) // a new column is as wide as the last
        XCTAssertTrue(big.colAlign.isEmpty) // all left: nothing stored
        XCTAssertTrue(t.withData([["", ""]], false, []).cellText.isEmpty) // all empty: nothing stored
        let tooBig = t.withData(Array(repeating: ["x"], count: Table.MAX_LINES + 10), false, [])
        XCTAssertEqual(Table.MAX_LINES, tooBig.rows)
        XCTAssertEqual(sample, t.textGrid())
    }

    func testInsertingAndDeletingKeepTheTextAndAlignmentWithTheirCells() throws {
        let (_, t) = page()
        let withRow = try t.inserted(false, 1, 500)
        XCTAssertEqual("Item", withRow.cellTextAt(0, 0)); XCTAssertEqual("", withRow.cellTextAt(1, 1)); XCTAssertEqual("Tea", withRow.cellTextAt(2, 0))
        let withCol = try t.inserted(true, 1, 500)
        XCTAssertEqual("Item", withCol.cellTextAt(0, 0)); XCTAssertEqual("", withCol.cellTextAt(0, 1)); XCTAssertEqual("Jan", withCol.cellTextAt(0, 2))
        XCTAssertEqual([0, 0, 2, 2], withCol.colAlign) // the new column is left, the others keep theirs
        let noRow = try t.deleted(false, 1)
        XCTAssertEqual("Cake", noRow.cellTextAt(1, 0)); XCTAssertEqual(2, noRow.rows)
        let noCol = try t.deleted(true, 0)
        XCTAssertEqual("Jan", noCol.cellTextAt(0, 0)); XCTAssertEqual("n/a", noCol.cellTextAt(2, 1)); XCTAssertEqual([2, 2], noCol.colAlign)
        XCTAssertTrue(try t.copy(cellText: []).inserted(false, 0, 500).cellText.isEmpty) // no text stays no text
    }

    private func src(row: Int = 0, col: Int = 0, rows: Int = 3, cols: Int = 3, inRows: Bool = false) -> ChartSource { ChartSource("t", row, col, rows, cols, inRows) }

    func testABlockOfCellsBecomesCategoriesAndSeries() {
        let (_, t) = page()
        let base = Chart("c", .bar, 0, 0, 100, 100)
        let byCol = TableChart.fill(base, t, src().copy(table: t.id))
        XCTAssertEqual(["Tea", "Cake"], byCol.categories)
        XCTAssertEqual(["Jan", "Feb"], byCol.series.map { $0.name })
        XCTAssertEqual([2500, 1200000], byCol.series[0].values) // "1,200" is twelve hundred
        XCTAssertEqual([1], byCol.series[1].missing) // n/a is a blank
        XCTAssertEqual(3000, byCol.series[1].values[0])
        let byRow = TableChart.fill(base, t, src(inRows: true).copy(table: t.id))
        XCTAssertEqual(["Jan", "Feb"], byRow.categories)
        XCTAssertEqual(["Tea", "Cake"], byRow.series.map { $0.name })
        XCTAssertEqual([1], byRow.series[1].missing) // Cake's Feb
        let part = TableChart.fill(base, t, src(row: 1, col: 1, rows: 2, cols: 2).copy(table: t.id)) // rows 1-2, columns 1-2: labels are the first of those
        XCTAssertEqual(["1,200"], part.categories); XCTAssertEqual(["3"], part.series.map { $0.name })
        XCTAssertEqual(base, TableChart.fill(base, t, src(rows: 1)))  // under 2 by 2: unchanged
        XCTAssertEqual(2, TableChart.fill(base, t, src(rows: 9, cols: 9).copy(table: t.id)).source!.rows - 1) // cut to the table
    }

    func testTheLookOfAChartIsKeptWhenItsNumbersChange() {
        let (_, t) = page()
        let look = Chart("c", .combo, 0, 0, 100, 100, title: "Mine", series: [
            ChartSeries("x", 0xFF123456, [], kind: .line, secondary: true, trendline: true), ChartSeries("y", 0xFF654321, [])])
        let c = TableChart.fill(look, t, src().copy(table: t.id))
        XCTAssertEqual(0xFF123456, c.series[0].color); XCTAssertEqual(ChartKind.line, c.series[0].kind); XCTAssertTrue(c.series[0].secondary && c.series[0].trendline)
        XCTAssertEqual(0xFF654321, c.series[1].color); XCTAssertEqual("Mine", c.title); XCTAssertEqual(ChartKind.combo, c.kind)
    }

    func testALinkedChartFollowsItsTableInTheSameUndoStepAndLetsGoWhenItIsGone() throws {
        let (m, t) = page()
        let chart = m.addChart { TableChart.fill(Chart($0, .bar, 0, 3000, 6000, 4000), t, self.src().copy(table: t.id)) }
        XCTAssertEqual(["Tea", "Cake"], m.chartOf(chart.id)!.categories)
        // typing in the table changes the chart, as one step
        let steps = m.log.count
        var typed = sample; typed[1][1] = "10"
        XCTAssertTrue(m.setTable(m.tables[0].withData(typed, true, [])))
        XCTAssertEqual(10000, m.chartOf(chart.id)!.series[0].values[0])
        XCTAssertTrue(m.log.dropFirst(steps).contains(where: isChartSet) && m.log.dropFirst(steps).contains(where: isTableSet))
        XCTAssertTrue(m.undo()) // one undo takes back both
        XCTAssertEqual(2500, m.chartOf(chart.id)!.series[0].values[0]); XCTAssertEqual("2.5", m.tables[0].cellTextAt(1, 1))
        XCTAssertTrue(m.redo()); XCTAssertEqual(10000, m.chartOf(chart.id)!.series[0].values[0])
        // a row added to the table inside the block (the block is the old size) leaves the chart as it is unless the text moved
        XCTAssertTrue(m.setTable(try m.tables[0].inserted(false, 1, 500)))
        XCTAssertEqual(2, m.chartOf(chart.id)!.categories.count)
        // the table goes: the chart keeps its numbers and lets go
        let before = m.chartOf(chart.id)!.series
        XCTAssertTrue(m.delete([t.id]))
        XCTAssertNil(m.chartOf(chart.id)!.source); XCTAssertEqual(before, m.chartOf(chart.id)!.series)
        XCTAssertTrue(m.undo()); XCTAssertNotNil(m.chartOf(chart.id)!.source) // and undo brings the link back
    }

    func testAChartMovedAwayWithoutItsTableLetsGoButOneCopiedWithItKeepsFollowing() {
        let (m, t) = page()
        let chart = m.addChart { TableChart.fill(Chart($0, .bar, 0, 3000, 6000, 4000), t, self.src().copy(table: t.id)) }
        let box = { (id: String) -> Box? in id.isEmpty ? nil : Box(0.0, 0.0, 10.0, 10.0) }
        let alone = Clip.of("a", m, [chart.id], box)!
        XCTAssertEqual(1, alone.charts.count)
        XCTAssertNil(alone.charts[0].source) // its table was left behind
        let both = Clip.of("b", m, [chart.id, t.id], box)!
        let n = PageModel()
        _ = n.paste(both, 100, 100)
        XCTAssertEqual(1, n.tables.count); XCTAssertEqual(1, n.charts.count)
        let tn = n.tables[0]; let cn = n.charts[0]
        XCTAssertTrue(tn.id != t.id)
        XCTAssertEqual(tn.id, cn.source!.table) // follows the copy
        var typed = sample; typed[1][1] = "99"
        XCTAssertTrue(n.setTable(tn.withData(typed, true, [])))
        XCTAssertEqual(99000, n.charts[0].series[0].values[0])
        XCTAssertEqual(2500, m.charts[0].series[0].values[0]) // the original is not touched
    }

    func testTheTableAsTextRoundTripsThroughASpreadsheet() {
        let (_, t) = page()
        let text = TableChart.toText(t)
        XCTAssertEqual("Item\tJan\tFeb\nTea\t2.5\t3\nCake\t1,200\tn/a", text)
        XCTAssertEqual(sample, TableChart.parseDelimited(text))
        XCTAssertFalse(TableChart.toText(t.copy(cellText: ["a\tb", "c\nd", "", "", "", "", "", "", ""])).contains("\u{0009}\u{0009}\u{0009}")) // a tab or new line inside a cell would break the rows
    }
}
