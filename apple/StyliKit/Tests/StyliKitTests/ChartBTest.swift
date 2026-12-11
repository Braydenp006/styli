// Ported from ChartBTest.kt.

import XCTest
@testable import StyliKit

/// Kotlin's copy(...): a changed copy of a value.
fileprivate func with<T>(_ v: T, _ change: (inout T) -> Void) -> T { var c = v; change(&c); return c }

final class ChartBTest: XCTestCase {
    private func th(_ v: Double...) -> [Int] { v.map { ($0 * 1000).roundToLong() } }
    private func chart(_ kind: ChartKind, _ s: ChartSeries..., cats: [String] = []) -> Chart {
        Chart("c", kind, 0, 0, 6000, 4000, categories: cats, series: s)
    }

    private let plot = Box(0.0, 0.0, 300.0, 100.0)

    func testScatterPointsLandWhereTheirValuesSayAndIncompleteOnesAreNull() {
        let s = ChartSeries("A", 0, th(0.0, 5.0, 10.0), missing: [1], xs: th(0.0, 5.0, 10.0))
        let c = chart(.scatter, s)
        let (sx, sy) = ChartMaths.scatterScales(c)
        XCTAssertTrue(sx.lo <= 0.0 && sx.hi >= 10.0 && sy.lo <= 0.0 && sy.hi >= 10.0)
        let d = ChartMaths.dots(c, plot, ChartMaths.Scale(0.0, 10.0, 5.0), ChartMaths.Scale(0.0, 10.0, 5.0))[0]
        XCTAssertEqual(0.0, d[0]!.x, accuracy: 1e-9); XCTAssertEqual(100.0, d[0]!.y, accuracy: 1e-9) // the origin is the bottom left
        XCTAssertNil(d[1]) // a missing point
        XCTAssertEqual(300.0, d[2]!.x, accuracy: 1e-9); XCTAssertEqual(0.0, d[2]!.y, accuracy: 1e-9)
        XCTAssertEqual(0.0, d[0]!.r, accuracy: 0.0) // plain points have no size of their own
        XCTAssertNil(ChartSeries("B", 0, th(1.0, 2.0)).xAt(0)) // no x given: no point
    }

    func testABubblesAreaFollowsItsSize() {
        let s = ChartSeries("A", 0, th(1.0, 2.0), xs: th(1.0, 2.0), sizes: th(100.0, 25.0))
        let d = ChartMaths.dots(chart(.bubble, s), plot, ChartMaths.Scale(0.0, 2.0, 1.0), ChartMaths.Scale(0.0, 2.0, 1.0))[0]
        XCTAssertEqual(2.0, d[0]!.r / d[1]!.r, accuracy: 1e-9) // a quarter of the size is half the radius
        XCTAssertTrue(d[0]!.r > 0 && d[0]!.r <= 100 * 0.09 + 1e-9)
    }

    func testTheScatterTrendlineIsTheFitWithItsRSquared() {
        let s = ChartSeries("A", 0, th(3.0, 5.0, 7.0, 9.0), xs: th(0.0, 1.0, 2.0, 3.0))
        let (m, b, r2) = ChartMaths.trendXY(s)!
        XCTAssertEqual(2.0, m, accuracy: 1e-9); XCTAssertEqual(3.0, b, accuracy: 1e-9); XCTAssertEqual(1.0, r2, accuracy: 1e-9)
        let noisy = ChartSeries("A", 0, th(1.0, 3.0, 2.0, 4.0), xs: th(0.0, 1.0, 2.0, 3.0))
        XCTAssertTrue(ChartMaths.trendXY(noisy)!.2 < 1.0)
        XCTAssertNil(ChartMaths.trendXY(ChartSeries("A", 0, th(1.0, 2.0), xs: th(4.0, 4.0)))) // no spread along x: no line
        let ends = ChartMaths.trendXYEnds(s, plot, ChartMaths.Scale(0.0, 3.0, 1.0), ChartMaths.Scale(0.0, 10.0, 5.0))!
        XCTAssertEqual(0.0, ends.0.0, accuracy: 1e-9); XCTAssertEqual(300.0, ends.1.0, accuracy: 1e-9) // across the series' own span
    }

    func testTheHistogramCountsEverySampleOnceInEqualBins() {
        let s = ChartSeries("A", 0, th(1.0, 2.0, 2.0, 3.0, 3.0, 3.0, 4.0, 10.0))
        let h = ChartMaths.histogram(with(chart(.histogram, s)) { $0.bins = 3 })!
        XCTAssertEqual(3, h.counts.count); XCTAssertEqual(4, h.edges.count)
        XCTAssertEqual(8, h.counts.reduce(0, +))
        XCTAssertEqual(1.0, h.edges.first!, accuracy: 1e-9); XCTAssertEqual(10.0, h.edges.last!, accuracy: 1e-9)
        XCTAssertEqual([6, 1, 1], h.counts) // [1,4) has six, [4,7) the 4, and the last bin takes the 10
        let w = ChartMaths.histogram(with(chart(.histogram, s)) { $0.binWidth = 2000 })!
        XCTAssertEqual(0.0, w.edges.first!.truncatingRemainder(dividingBy: 2.0), accuracy: 1e-9) // bins start on a multiple of the width
        XCTAssertEqual(8, w.counts.reduce(0, +))
        XCTAssertEqual(5, w.counts.count) // 0 to 10 in twos: the 10 stays in the last bin, no sixth bin for it
        let auto = ChartMaths.histogram(chart(.histogram, s))!
        XCTAssertEqual(8, auto.counts.reduce(0, +))
        let step = auto.edges[1] - auto.edges[0]
        XCTAssertTrue([1.0, 2.0, 5.0, 10.0].contains { abs(step - $0) < 1e-9 }) // round edges
        XCTAssertEqual(0.0, auto.edges.first!.truncatingRemainder(dividingBy: step), accuracy: 1e-9)
        XCTAssertEqual("0.33", ChartMaths.formatShort(1.0 / 3))
        XCTAssertEqual(1, ChartMaths.histogram(chart(.histogram, ChartSeries("A", 0, th(5.0, 5.0))))!.counts.count) // all equal: one bin
        XCTAssertNil(ChartMaths.histogram(chart(.histogram, ChartSeries("A", 0, th(1.0), missing: [0]))))
    }

    func testABoxPlotHasQuartilesWhiskersAndOutliers() {
        let s = ChartSeries("A", 0, th(1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 50.0))
        let b = ChartMaths.boxStats(s)!
        XCTAssertEqual(10, b.n)
        XCTAssertEqual(3.25, b.q1, accuracy: 1e-9); XCTAssertEqual(5.5, b.median, accuracy: 1e-9); XCTAssertEqual(7.75, b.q3, accuracy: 1e-9)
        XCTAssertEqual(1.0, b.lowWhisker, accuracy: 1e-9); XCTAssertEqual(9.0, b.highWhisker, accuracy: 1e-9) // 50 is past the fence
        XCTAssertEqual([50.0], b.outliers)
        XCTAssertEqual(9.5, b.mean, accuracy: 1e-9)
        XCTAssertEqual(1, ChartMaths.boxStats(ChartSeries("A", 0, th(4.0)))!.n) // one sample is a flat box
        XCTAssertNil(ChartMaths.boxStats(ChartSeries("A", 0, [])))
        let c = chart(.boxplot, s, ChartSeries("B", 0, th(10.0, 20.0, 30.0)))
        let shapes = ChartMaths.boxes(c, plot, ChartMaths.boxScale(c))
        XCTAssertEqual(2, shapes.count)
        XCTAssertTrue(shapes[0]!.q3 < shapes[0]!.q1 && shapes[0]!.median < shapes[0]!.q1) // higher is further up the screen
        XCTAssertEqual(75.0, shapes[0]!.x - 0.0, accuracy: 75.0 + 1e-9) // the first box is in the first half of the plot
        XCTAssertTrue(ChartMaths.boxScale(c).hi >= 50.0) // the axis reaches the outlier
    }

    func testHeatCellsShadeFromTheSmallestToTheLargest() {
        let c = chart(.heatmap, ChartSeries("Mon", 0, th(1.0, 5.0)), ChartSeries("Tue", 0, th(3.0, 9.0)), cats: ["am", "pm"])
        let cells = ChartMaths.heatCells(c, plot)
        XCTAssertEqual(4, cells.count)
        XCTAssertEqual(0.0, cells.first { $0.row == 0 && $0.col == 0 }!.t, accuracy: 1e-9) // 1 is the smallest
        XCTAssertEqual(1.0, cells.first { $0.row == 1 && $0.col == 1 }!.t, accuracy: 1e-9) // 9 the largest
        XCTAssertEqual(0.25, cells.first { $0.row == 0 && $0.col == 1 }!.t, accuracy: 1e-9) // (3 - 1) / 8
        let a = cells.first { $0.row == 0 && $0.col == 0 }!.box; let b = cells.first { $0.row == 0 && $0.col == 1 }!.box
        XCTAssertTrue(a.r < b.l) // columns run left to right
        XCTAssertTrue(cells.allSatisfy { $0.box.l >= 0 && $0.box.r <= 300 && $0.box.t >= 0 && $0.box.b <= 100 })
        XCTAssertEqual(0xFF808080 as UInt32, (ChartMaths.lerp(0xFF000000, 0xFFFFFFFF, 0.5) & 0xFF000000) | 0x808080)
        XCTAssertEqual(0xFF0D47A1 as UInt32, ChartMaths.heatColour(c, 1.0))
        XCTAssertEqual(0xFF112233 as UInt32, ChartMaths.heatColour(with(c) { $0.heatHigh = 0xFF112233 }, 1.0))
        XCTAssertNil(ChartMaths.heatCells(chart(.heatmap, ChartSeries("A", 0, th(1.0), missing: [0]), cats: ["x"]), plot).first!.value)
    }

    func testTreemapTilesFillTheBoxInProportionAndGroupsNest() {
        let c = chart(.treemap, ChartSeries("A", 0, th(6.0, 3.0, 2.0, 1.0, 0.0)), cats: ["a", "b", "c", "d", "zero"])
        let tiles = ChartMaths.treemap(c, plot)
        XCTAssertEqual(4, tiles.count) // a zero size has no tile
        let area = { (t: ChartMaths.Tile) in (t.box.r - t.box.l) * (t.box.b - t.box.t) }
        XCTAssertEqual(300.0 * 100.0, tiles.map(area).reduce(0.0, +), accuracy: 1e-6)
        XCTAssertEqual(6.0 / 12 * 30000, area(tiles.first { $0.index == 0 }!), accuracy: 1e-6)
        XCTAssertEqual(1.0 / 12 * 30000, area(tiles.first { $0.index == 3 }!), accuracy: 1e-6)
        XCTAssertTrue(tiles.allSatisfy { $0.box.l >= -1e-9 && $0.box.r <= 300 + 1e-9 && $0.box.t >= -1e-9 && $0.box.b <= 100 + 1e-9 })
        for i in tiles.indices { for j in (i + 1)..<tiles.count { // no two overlap
            let a = tiles[i].box; let b = tiles[j].box
            XCTAssertFalse(a.l < b.r - 1e-6 && b.l < a.r - 1e-6 && a.t < b.b - 1e-6 && b.t < a.b - 1e-6)
        } }
        let g = ChartMaths.treemap(with(c) { $0.groups = ["x", "x", "y", "y", "y"] }, plot)
        XCTAssertEqual(4, g.count)
        XCTAssertEqual(Set([0, 1]), Set(g.map { $0.group }))
        let x = g.filter { $0.group == g.first { t in t.index == 0 }!.group }
        XCTAssertEqual(Set([0, 1]), Set(x.map { $0.index })) // members stay together
        let inGroup = { (grp: Int) in g.filter { $0.group == grp }.map { $0.box } }
        let gx0 = inGroup(g.first { $0.index == 0 }!.group); let gy = inGroup(g.first { $0.index == 2 }!.group)
        let apart1 = gx0.map { $0.r }.max()! <= gy.map { $0.l }.min()! + 1e-6 || gy.map { $0.r }.max()! <= gx0.map { $0.l }.min()! + 1e-6
        let apart2 = gx0.map { $0.b }.max()! <= gy.map { $0.t }.min()! + 1e-6 || gy.map { $0.b }.max()! <= gx0.map { $0.t }.min()! + 1e-6
        XCTAssertTrue(apart1 || apart2) // the groups are apart
        XCTAssertEqual(["x", "y"], ChartMaths.legendNames(with(c) { $0.groups = ["x", "x", "y", "y", "y"] }))
        XCTAssertTrue(ChartMaths.treemap(chart(.treemap), plot).isEmpty)
    }

    func testGanttBarsRunFromStartToEndTopTaskFirstAndShowProgress() {
        let c = with(chart(.gantt, ChartSeries("Start", 0, th(0.0, 5.0, 10.0)), ChartSeries("End", 0, th(5.0, 10.0, 20.0)), ChartSeries("Done %", 0, th(100.0, 50.0, 0.0)), cats: ["a", "b", "c"])) { $0.marker = 7000 }
        let sc = ChartMaths.ganttScale(c)
        XCTAssertTrue(sc.lo <= 0.0 && sc.hi >= 20.0)
        let bars = ChartMaths.gantt(c, plot, ChartMaths.Scale(0.0, 20.0, 5.0))
        XCTAssertEqual(0.0, bars[0]!.box.l, accuracy: 1e-9); XCTAssertEqual(75.0, bars[0]!.box.r, accuracy: 1e-9)
        XCTAssertEqual(75.0, bars[1]!.box.l, accuracy: 1e-9); XCTAssertEqual(150.0, bars[1]!.box.r, accuracy: 1e-9)
        XCTAssertTrue(bars[0]!.box.b <= bars[1]!.box.t) // the first task is above the second
        XCTAssertEqual(1.0, bars[0]!.done, accuracy: 0.0); XCTAssertEqual(0.5, bars[1]!.done, accuracy: 0.0)
        let rev = chart(.gantt, ChartSeries("S", 0, th(10.0)), ChartSeries("E", 0, th(5.0)), cats: ["x"])
        XCTAssertTrue(ChartMaths.gantt(rev, plot, ChartMaths.Scale(0.0, 20.0, 5.0))[0]!.box.r > ChartMaths.gantt(rev, plot, ChartMaths.Scale(0.0, 20.0, 5.0))[0]!.box.l) // end before start is still a bar
        XCTAssertNil(ChartMaths.gantt(chart(.gantt, ChartSeries("S", 0, th(1.0), missing: [0]), ChartSeries("E", 0, th(2.0)), cats: ["x"]), plot, sc)[0])
        XCTAssertTrue(ChartMaths.ganttScale(with(c) { $0.marker = 99000 }).hi >= 99.0) // the marker is on the axis
    }

    func testDatesAreDayNumbersAndRoundTrip() {
        let d = ChartMaths.parseDate("2026-12-01")!
        XCTAssertEqual("2026-12-01", ChartMaths.dateText(d))
        XCTAssertEqual("Dec 1", ChartMaths.dateLabel(d))
        XCTAssertEqual("Dec 2", ChartMaths.dateLabel(d + 1.4))
        XCTAssertNil(ChartMaths.parseDate("tomorrow"))
        XCTAssertNil(ChartMaths.parseDate("2026-13-01"))
        XCTAssertEqual(0.0, ChartMaths.parseDate("1970-01-01")!, accuracy: 0.0)
    }

    func testTheLayoutReservesRoomForEveryNewKindWithinTheBox() {
        for k in [ChartKind.scatter, .bubble, .histogram, .boxplot, .heatmap, .treemap, .gantt] {
            for d3 in [false, true] {
                let l = ChartMaths.layout(with(chart(k, ChartSeries("A", 0, th(1.0)), cats: ["a long name"])) { $0.title = "T"; $0.threeD = d3 }).plot
                XCTAssertTrue(l.l >= 0 && l.t >= 0 && l.r <= 6000.0 && l.b <= 4000.0 && l.r > l.l && l.b > l.t, "\(k)")
            }
        }
        let gantt = chart(.gantt, ChartSeries("S", 0, th(1.0)), cats: ["a very long task name"])
        XCTAssertTrue(ChartMaths.layout(gantt).plot.l > ChartMaths.layout(with(gantt) { $0.categories = ["a"] }).plot.l) // room for the names down the side
    }
}
