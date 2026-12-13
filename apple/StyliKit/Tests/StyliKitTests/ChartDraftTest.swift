import XCTest
@testable import StyliKit

// The chart and table windows' drafts (ChartDialog.kt, TableDialog.kt): what is typed becomes the chart or table.
final class ChartDraftTest: XCTestCase {
    private func bars() -> Chart {
        Chart("c1", .bar, 0, 0, 6000, 4000, title: "Sales", categories: ["Jan", "Feb"],
              series: [ChartSeries("North", Chart.colourFor(0), [1500, 2000]), ChartSeries("South", Chart.colourFor(1), [500, 0], missing: [1])])
    }

    func testAChartComesBackAsItWentIn() {
        let c = bars()
        let d = ChartDraft(c)
        XCTAssertEqual(["1.5", "2"], d.cells[0])
        XCTAssertEqual(["0.5", ""], d.cells[1])
        let back = d.toChart(c)
        XCTAssertEqual(c.series, back.series)
        XCTAssertEqual(c.categories, back.categories)
        XCTAssertEqual("Sales", back.title)
    }

    func testTypedNumbersTakeACommaAndBlanksAreMissing() {
        var d = ChartDraft(bars())
        d.cells[0][0] = " 2,25 "
        d.cells[0][1] = "abc"
        let s = d.toChart(bars()).series[0]
        XCTAssertEqual(2250, s.values[0])
        XCTAssertEqual([1], s.missing)
    }

    func testRowsAndColumnsGrowAndShrinkTogether() {
        var d = ChartDraft(bars())
        d.addCategory(); d.addSeries()
        XCTAssertEqual(["Jan", "Feb", "Row 3"], d.cats)
        XCTAssertEqual(3, d.names.count)
        XCTAssertTrue(d.cells.allSatisfy { $0.count == 3 })
        d.removeCategory(); d.removeSeries()
        XCTAssertEqual(2, d.cats.count)
        XCTAssertEqual(2, d.cells.count)
    }

    func testACandlestickGetsItsFourColumns() {
        var d = ChartDraft(bars())
        d.pickKind(.candlestick)
        XCTAssertEqual(["Open", "High", "Low", "Close"], d.names)
        XCTAssertEqual(.candlestick, d.toChart(bars()).kind)
    }

    func testBecomingAComboPutsTheOthersOnASecondAxisAsLines() {
        var d = ChartDraft(bars())
        d.pickKind(.combo)
        let c = d.toChart(bars())
        XCTAssertEqual(.bar, c.series[0].kind)
        XCTAssertEqual(.line, c.series[1].kind)
        XCTAssertTrue(c.series[1].secondary)
    }

    func testUnlinkingDropsTheSource() {
        var c = bars(); c.source = ChartSource("t1", 0, 0, 3, 3, false)
        var d = ChartDraft(c)
        XCTAssertTrue(d.linked)
        XCTAssertEqual(c.source, d.toChart(c).source)
        d.linked = false
        XCTAssertNil(d.toChart(c).source)
    }

    func testATableDraftPastesAndNamesABlock() {
        let t = Table("t1", 0, 0, [1000, 1000], [500, 500], 20)
        var d = TableDraft(t)
        d.paste([["a", "b", "c"], ["1", "2", "3"], ["4", "5", "6"]])
        XCTAssertEqual(3, d.rows); XCTAssertEqual(3, d.cols)
        XCTAssertEqual("a\tb\tc\n1\t2\t3\n4\t5\t6", d.text)
        XCTAssertEqual(2, d.block()?.rows) // still rows and columns 1 to 2, as when it opened: 2 by 2 is a block
        d.toRow = "3"; d.toCol = "3"
        XCTAssertEqual(0, d.block()?.row); XCTAssertEqual(3, d.block()?.cols)
        d.toRow = "1"
        XCTAssertNil(d.block())
    }
}
