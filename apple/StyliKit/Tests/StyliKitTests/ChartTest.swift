// Ported from ChartTest.kt.

import XCTest
@testable import StyliKit

/// Kotlin's copy(...): a changed copy of a value.
fileprivate func with<T>(_ v: T, _ change: (inout T) -> Void) -> T { var c = v; change(&c); return c }

/// Kotlin's Double equals (inside a Pair): NaN equals NaN, and 0.0 is not -0.0.
fileprivate func same(_ a: Double, _ b: Double) -> Bool { a.isNaN ? b.isNaN : a == b && a.sign == b.sign }

fileprivate func eqPair(_ e: (Double, Double), _ a: (Double, Double)?, file: StaticString = #filePath, line: UInt = #line) {
    guard let a = a else { return XCTFail("nil, expected \(e)", file: file, line: line) }
    XCTAssertTrue(same(e.0, a.0) && same(e.1, a.1), "\(e) != \(a)", file: file, line: line)
}

fileprivate func eqPairs(_ e: [(Double, Double)], _ a: [(Double, Double)], file: StaticString = #filePath, line: UInt = #line) {
    XCTAssertEqual(e.count, a.count, file: file, line: line)
    for (x, y) in zip(e, a) { eqPair(x, y, file: file, line: line) }
}

fileprivate func isChartSet(_ e: Ev, _ id: String) -> Bool { if case .chartSet(let c) = e { return c.id == id } else { return false } }
fileprivate func isChartRemoved(_ e: Ev) -> Bool { if case .chartRemoved = e { return true } else { return false } }
fileprivate func isZMoved(_ e: Ev) -> Bool { if case .zMoved = e { return true } else { return false } }

final class ChartTest: XCTestCase {
    private func series(_ name: String, _ v: Double..., missing: Set<Int> = []) -> ChartSeries {
        ChartSeries(name, Chart.colourFor(0), v.map { ($0 * 1000).roundToLong() }, missing: missing)
    }

    private func chart(_ kind: ChartKind = .bar, _ s: ChartSeries..., stacked: Bool = false) -> Chart {
        Chart("c", kind, 100, 200, 6000, 4000, title: "Sales", categories: ["Jan", "Feb", "Mar"], series: s, stacked: stacked)
    }

    func testValuesAreThousandthsAndMissingOnesAreNull() {
        let s = series("A", 12.5, 3.0, 9.0, missing: [1])
        XCTAssertEqual(12500, s.values[0])
        XCTAssertEqual(12.5, s.at(0)!, accuracy: 1e-9)
        XCTAssertNil(s.at(1))
        XCTAssertNil(s.at(7))
    }

    func testNiceScalesUseRoundSteps() {
        let a = ChartMaths.niceScale(0.0, 87.0)
        XCTAssertEqual(0.0, a.lo, accuracy: 0.0); XCTAssertEqual(100.0, a.hi, accuracy: 0.0); XCTAssertEqual(20.0, a.step, accuracy: 0.0)
        XCTAssertEqual([0.0, 20.0, 40.0, 60.0, 80.0, 100.0], a.ticks)
        let b = ChartMaths.niceScale(3.2, 9.7, zero: false)
        XCTAssertTrue(b.lo <= 3.2 && b.hi >= 9.7)
        XCTAssertEqual(2.0, b.step, accuracy: 0.0); XCTAssertEqual(2.0, b.lo, accuracy: 0.0); XCTAssertEqual(10.0, b.hi, accuracy: 0.0)
        let z = ChartMaths.niceScale(5.0, 9.0) // bars include zero
        XCTAssertEqual(0.0, z.lo, accuracy: 0.0)
        let same = ChartMaths.niceScale(4.0, 4.0, zero: false) // all the same: room round it
        XCTAssertTrue(same.lo < 4.0 && same.hi > 4.0)
        let neg = ChartMaths.niceScale(-30.0, 12.0)
        XCTAssertTrue(neg.lo <= -30.0 && neg.hi >= 12.0)
        XCTAssertEqual(0.0, neg.ticks.min(by: { abs($0) < abs($1) })!, accuracy: 1e-9) // zero is a tick
        let small = ChartMaths.niceScale(0.0, 0.0042)
        XCTAssertEqual(0.001, small.step, accuracy: 1e-12)
    }

    func testTheRangeCountsStackedBarsAsSums() {
        let c = chart(.bar, series("A", 3.0, -2.0, 1.0), series("B", 4.0, -1.0, 2.0), stacked: true)
        eqPair((-3.0, 7.0), ChartMaths.valueRange(c))
        eqPair((-2.0, 4.0), ChartMaths.valueRange(with(c) { $0.stacked = false }))
        XCTAssertNil(ChartMaths.valueRange(chart(.bar)))
        let sc = ChartMaths.scaleFor(chart(.bar))
        eqPair((0.0, 1.0), (sc.lo, sc.hi)) // no data: a plain 0 to 1 scale
    }

    func testTheLayoutKeepsEverythingInsideTheBoxAndMakesRoomForWhatIsShown() {
        let full = with(chart(.bar, series("A", 1.0, 2.0, 3.0))) { $0.xLabel = "Month"; $0.yLabel = "Units" }
        let l = ChartMaths.layout(full)
        let p = l.plot
        XCTAssertTrue(p.l > 0 && p.t > 0 && p.r < Double(full.width) && p.b < Double(full.height))
        XCTAssertTrue(l.title!.b <= p.t + 1e-6)
        XCTAssertTrue(l.legend!.t >= p.b - 1e-6 && l.xLabel != nil && l.yLabel != nil)
        let bare = with(full) { $0.title = ""; $0.xLabel = ""; $0.yLabel = ""; $0.hideLegend = true }
        let q = ChartMaths.layout(bare).plot
        XCTAssertTrue(q.r - q.l > p.r - p.l && q.b - q.t > p.b - p.t) // nothing to show, more room to plot
        XCTAssertNil(ChartMaths.layout(bare).title)
        XCTAssertNil(ChartMaths.layout(bare).legend)
    }

    func testBarsSitSideBySideOnTheZeroLineAndSkipMissingValues() {
        let c = chart(.bar, series("A", 10.0, 0.0, -5.0), series("B", 5.0, 5.0, 5.0, missing: [2]))
        let plot = Box(0.0, 0.0, 300.0, 100.0)
        let scale = ChartMaths.Scale(-10.0, 10.0, 5.0) // zero is the middle, y 50
        let bars = ChartMaths.bars(c, plot, scale)
        XCTAssertNil(bars[1][2]) // no value, no bar
        let a0 = bars[0][0]!; let b0 = bars[1][0]!
        XCTAssertEqual(0.0, a0.t, accuracy: 1e-9); XCTAssertEqual(50.0, a0.b, accuracy: 1e-9) // 10 is the top of the plot
        XCTAssertTrue(a0.r <= b0.l + 1e-9) // side by side, not overlapping
        XCTAssertEqual(25.0, b0.t, accuracy: 1e-9) // 5 is a quarter of the way up from the middle
        let neg = bars[0][2]!
        XCTAssertEqual(50.0, neg.t, accuracy: 1e-9); XCTAssertEqual(75.0, neg.b, accuracy: 1e-9) // -5 hangs down from zero
        XCTAssertEqual(50.0, bars[0][1]!.t, accuracy: 1e-9); XCTAssertEqual(50.0, bars[0][1]!.b, accuracy: 1e-9) // zero is a flat bar
        // each category has its own third of the width
        XCTAssertTrue(a0.l >= 0.0 && a0.r <= 100.0 && bars[0][1]!.l >= 100.0 && bars[0][2]!.r <= 300.0)
    }

    func testStackedBarsGrowFromZeroPositivesUpAndNegativesDown() {
        let c = chart(.bar, series("A", 3.0, -2.0, 1.0), series("B", 4.0, -1.0, 2.0), stacked: true)
        let plot = Box(0.0, 0.0, 300.0, 100.0)
        let scale = ChartMaths.Scale(-10.0, 10.0, 5.0)
        let bars = ChartMaths.bars(c, plot, scale)
        // category 0: A from 0 to 3, B from 3 to 7, one bar wide
        XCTAssertEqual(bars[0][0]!.l, bars[1][0]!.l, accuracy: 1e-9)
        XCTAssertEqual(bars[0][0]!.t, bars[1][0]!.b, accuracy: 1e-9)
        XCTAssertEqual(50 - 7 * 5.0, bars[1][0]!.t, accuracy: 1e-9)
        // category 1: both negative, stacked downwards
        XCTAssertEqual(bars[0][1]!.b, bars[1][1]!.t, accuracy: 1e-9)
        XCTAssertEqual(50 + 3 * 5.0, bars[1][1]!.b, accuracy: 1e-9)
    }

    func testLineNodesAreInTheMiddleOfTheirSlotsAndGapsAreNull() {
        let c = chart(.line, series("A", 0.0, 5.0, 10.0, missing: [1]))
        let pts = ChartMaths.linePoints(c, Box(0.0, 0.0, 300.0, 100.0), ChartMaths.Scale(0.0, 10.0, 5.0))
        XCTAssertEqual(50.0, pts[0][0]!.0, accuracy: 1e-9); XCTAssertEqual(100.0, pts[0][0]!.1, accuracy: 1e-9)
        XCTAssertNil(pts[0][1])
        XCTAssertEqual(250.0, pts[0][2]!.0, accuracy: 1e-9); XCTAssertEqual(0.0, pts[0][2]!.1, accuracy: 1e-9)
    }

    func testAPieSharesTheCirclePositiveValuesOnlyStartingAtTheTop() {
        let c = chart(.pie, series("A", 1.0, 3.0, -4.0))
        let sl = ChartMaths.pie(c)
        XCTAssertEqual(2, sl.count) // the negative one has no slice
        XCTAssertEqual(0.25, sl[0].share, accuracy: 1e-9); XCTAssertEqual(0.75, sl[1].share, accuracy: 1e-9)
        XCTAssertEqual(-Double.pi / 2, sl[0].start, accuracy: 1e-9)
        XCTAssertEqual(sl[0].start + sl[0].sweep, sl[1].start, accuracy: 1e-9)
        XCTAssertEqual(2 * Double.pi, sl.map { $0.sweep }.reduce(0, +), accuracy: 1e-9)
        XCTAssertTrue(ChartMaths.pie(chart(.pie, series("A", 0.0, 0.0, 0.0))).isEmpty)
        XCTAssertTrue(ChartMaths.pie(chart(.pie)).isEmpty)
    }

    func testNumbersShowWithoutTrailingZeros() {
        XCTAssertEqual("12", ChartMaths.format(12.0))
        XCTAssertEqual("12.5", ChartMaths.format(12.5))
        XCTAssertEqual("0.125", ChartMaths.format(0.1254))
        XCTAssertEqual("-3", ChartMaths.format(-3.0))
    }

    func testAChartOnAPageAddsGoesOnTopLogsAndUndoes() {
        let m = PageModel()
        let s = m.add(.pen, 0, 40, [Pt(0, 0, 0, 1), Pt(100, 0, 5, 1)]).id
        let c = m.addChart { id in with(self.chart(.bar, self.series("A", 1.0, 2.0, 3.0))) { $0.id = id } }
        XCTAssertEqual([s, c.id], m.order)
        XCTAssertNotNil(m.chartOf(c.id))
        XCTAssertTrue(m.log.contains { isChartSet($0, c.id) })
        XCTAssertFalse(m.log.contains(where: isZMoved))
        m.log.removeAll()
        XCTAssertTrue(m.undo())
        XCTAssertNil(m.chartOf(c.id))
        XCTAssertEqual([Ev.chartRemoved(c.id)], m.log)
        XCTAssertTrue(m.redo())
        XCTAssertNotNil(m.chartOf(c.id))
    }

    func testMovingResizingAndTurningScaleTheTextToo() {
        let m = PageModel()
        let c = m.addChart { id in with(self.chart(.bar, self.series("A", 1.0))) { $0.id = id; $0.fontSize = 200 } }
        XCTAssertTrue(m.transform([c.id], Affine(2.0, 0.0, 0.0, 2.0, 100.0, 0.0)))
        let d = m.chartOf(c.id)!
        XCTAssertEqual(12000, d.width, accuracy: 0.01); XCTAssertEqual(8000, d.height, accuracy: 0.01)
        XCTAssertEqual(400, d.fontSize, accuracy: 0.01)
        XCTAssertEqual(2 * c.x + 100, d.x, accuracy: 0.01)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(c, m.chartOf(c.id))
    }

    func testAnEditIsOneUndoStepAndDeleteTakesTheChartOffTheLayers() {
        let m = PageModel()
        let c = m.addChart { id in with(self.chart(.line, self.series("A", 1.0, 2.0, 3.0))) { $0.id = id } }
        XCTAssertTrue(m.setChart(with(c) { $0.title = "New" }))
        XCTAssertEqual("New", m.chartOf(c.id)!.title)
        XCTAssertTrue(m.undo())
        XCTAssertEqual("Sales", m.chartOf(c.id)!.title)
        XCTAssertFalse(m.setChart(with(c) { $0.id = "nope" }))
        XCTAssertTrue(m.delete([c.id]))
        XCTAssertTrue(m.charts.isEmpty && m.order.isEmpty)
        XCTAssertTrue(isChartRemoved(m.log.last!))
        XCTAssertTrue(m.undo())
        XCTAssertEqual([c.id], m.order)
    }

    func testTheEraserNeverTouchesAChart() {
        let m = PageModel()
        let c = m.addChart { id in with(self.chart(.bar, self.series("A", 1.0))) { $0.id = id } }
        let at = c.toPage(c.width / 2, c.height / 2)
        _ = m.erase(at.0, at.1, 5000, partial: false)
        m.endErase()
        XCTAssertEqual([c], m.charts)
    }

    func testALoopOrATapSelectsAChartAndItsClipKeepsItWithNewIds() {
        let c = with(chart(.bar, series("A", 1.0, 2.0, 3.0))) { $0.x = 1000; $0.y = 1000; $0.width = 2000; $0.height = 1000 }
        let round: [Float] = [900, 900, 3100, 900, 3100, 2100, 900, 2100]
        XCTAssertEqual(["c"], LassoGeometry.selectedCharts([c], round))
        XCTAssertTrue(LassoGeometry.selectedCharts([c], [900, 900, 1900, 900, 1900, 2100, 900, 2100]).isEmpty)
        XCTAssertTrue(c.contains(2000, 1500)); XCTAssertFalse(c.contains(500, 500))
        let m = PageModel()
        let made = m.addChart { id in with(c) { $0.id = id } }
        let clip = Clip.of("k", m, [made.id]) { id in
            m.chartOf(id).map { ch in
                let k = ch.corners()
                return Box(Double(k.map { $0.0 }.min()!), Double(k.map { $0.1 }.min()!), Double(k.map { $0.0 }.max()!), Double(k.map { $0.1 }.max()!))
            }
        }!
        XCTAssertEqual(1, clip.charts.count)
        XCTAssertEqual(0, clip.charts[0].x, accuracy: 0.01)
        let n = PageModel()
        let ids = n.paste(clip, 700, 800)
        XCTAssertEqual(1, n.charts.count)
        let q = n.charts[0]
        XCTAssertEqual([q.id], ids)
        XCTAssertTrue(q.id != made.id)
        XCTAssertEqual(made.series, q.series); XCTAssertEqual(made.categories, q.categories)
        XCTAssertEqual(700, q.x, accuracy: 0.01); XCTAssertEqual(800, q.y, accuracy: 0.01)
        XCTAssertEqual(made.width, q.width, accuracy: 0.01)
    }

    private func ch(_ kind: ChartKind, _ s: ChartSeries..., cats: [String] = ["a", "b", "c"]) -> Chart {
        Chart("c", kind, 0, 0, 6000, 4000, categories: cats, series: s)
    }

    private let plot = Box(0.0, 0.0, 300.0, 100.0)

    func testAHundredPercentStackTurnsEachCategoryIntoSharesOfOneHundred() {
        let c = with(ch(.bar, series("A", 1.0, 3.0, 0.0), series("B", 3.0, 1.0, 0.0))) { $0.stacked = true; $0.percent = true }
        let e = ChartMaths.effective(c)
        XCTAssertEqual(25.0, e.series[0].at(0)!, accuracy: 1e-9); XCTAssertEqual(75.0, e.series[1].at(0)!, accuracy: 1e-9)
        XCTAssertEqual(0.0, e.series[0].at(2)!, accuracy: 1e-9) // an empty category stays empty, not NaN
        let sc = ChartMaths.scaleFor(c)
        XCTAssertEqual(0.0, sc.lo, accuracy: 0.0); XCTAssertEqual(100.0, sc.hi, accuracy: 0.0)
        let bars = ChartMaths.bars(c, plot, sc)
        XCTAssertEqual(0.0, bars[1][0]!.t, accuracy: 1e-6) // the stack fills the plot
        XCTAssertEqual(100.0, bars[0][0]!.b, accuracy: 1e-6)
    }

    func testSidewaysBarsRunLeftToRightFromTheTopCategoryDown() {
        let c = with(ch(.bar, series("A", 10.0, 5.0, 0.0))) { $0.horizontal = true }
        let sc = ChartMaths.Scale(0.0, 10.0, 5.0)
        let bars = ChartMaths.bars(c, plot, sc)
        XCTAssertEqual(0.0, bars[0][0]!.l, accuracy: 1e-9); XCTAssertEqual(300.0, bars[0][0]!.r, accuracy: 1e-9) // 10 fills the width
        XCTAssertEqual(150.0, bars[0][1]!.r, accuracy: 1e-9)
        XCTAssertTrue(bars[0][0]!.b <= bars[0][1]!.t + 1e-9) // the first category is above the second
        XCTAssertTrue(bars[0][0]!.t >= 0.0 && bars[0][2]!.b <= 100.0)
    }

    func testAPyramidPutsTheFirstSeriesLeftOfZeroAndTheSecondRight() {
        let c = with(ch(.bar, series("M", 4.0, 3.0, 2.0), series("F", 5.0, 3.0, 1.0))) { $0.pyramid = true }
        let range = ChartMaths.valueRange(c)!
        eqPair((-4.0, 5.0), range)
        let sc = ChartMaths.scaleFor(c)
        let bars = ChartMaths.bars(c, plot, sc)
        let zero = ChartMaths.xOf(plot, sc, 0.0)
        XCTAssertEqual(zero, bars[0][0]!.r, accuracy: 1e-9) // the first runs left from zero
        XCTAssertEqual(zero, bars[1][0]!.l, accuracy: 1e-9) // the second runs right
        XCTAssertEqual(bars[0][0]!.t, bars[1][0]!.t, accuracy: 1e-9) // on the same row
    }

    func testAWaterfallFloatsStepsAndStandsTotalsOnZero() {
        let c = with(ch(.waterfall, series("A", 10.0, -4.0, 0.0, 6.0), cats: ["start", "cost", "x", "end"])) { $0.totals = [3] }
        let lv = ChartMaths.waterfallLevels(c)
        eqPairs([(0.0, 10.0), (10.0, 6.0), (6.0, 6.0), (0.0, 6.0)], lv) // the last is a total: the running level
        eqPair((0.0, 10.0), ChartMaths.valueRange(c))
        let sc = ChartMaths.Scale(0.0, 10.0, 5.0)
        let bars = ChartMaths.waterfall(c, plot, sc)
        XCTAssertEqual(ChartMaths.StepBar.UP, bars[0].kind); XCTAssertEqual(ChartMaths.StepBar.DOWN, bars[1].kind); XCTAssertEqual(ChartMaths.StepBar.TOTAL, bars[3].kind)
        XCTAssertEqual(bars[0].box.t, 0.0, accuracy: 1e-9) // the first step rises to 10
        XCTAssertEqual(bars[0].box.t, bars[1].box.t, accuracy: 1e-9) // the fall starts where the rise ended
        XCTAssertEqual(100.0, bars[3].box.b, accuracy: 1e-9) // the total stands on zero
    }

    func testStackedAreasSitOnEachOtherAndAPlainAreaOnZero() {
        let c = ch(.area, series("A", 1.0, 2.0, 3.0), series("B", 1.0, 1.0, 1.0))
        let sc = ChartMaths.Scale(0.0, 10.0, 5.0)
        let plain = ChartMaths.areas(c, plot, sc)
        XCTAssertEqual(100.0, plain[1]!.bottom[0]!.1, accuracy: 1e-9)
        let st = ChartMaths.areas(with(c) { $0.stacked = true }, plot, sc)
        XCTAssertEqual(st[0]!.top[1]!.1, st[1]!.bottom[1]!.1, accuracy: 1e-9) // B starts where A ends
        XCTAssertEqual(100.0 - 3 * 10, st[1]!.top[1]!.1, accuracy: 1e-9)
        eqPair((0.0, 4.0), ChartMaths.valueRange(with(c) { $0.stacked = true })) // the biggest stack: 3 + 1
    }

    func testAComboKeepsEachAxisToItsOwnSeriesAndParetoSortsAndAccumulates() {
        let c = ch(.combo, series("Sales", 100.0, 200.0, 300.0), ChartSeries("Rate", 0, [1000, 2000, 3000], kind: .line, secondary: true))
        eqPair((100.0, 300.0), ChartMaths.valueRange(c))
        eqPair((1.0, 3.0), ChartMaths.valueRange(c, secondary: true))
        XCTAssertEqual(0.0, ChartMaths.scaleFor(c).lo, accuracy: 0.0) // the bars' axis includes zero
        let bars = ChartMaths.bars(c, plot, ChartMaths.scaleFor(c), scale2: ChartMaths.scaleFor(c, secondary: true))
        XCTAssertNil(bars[1][0]) // the line is not a bar
        let p = ChartMaths.pareto(ch(.bar, series("Faults", 5.0, 20.0, 15.0), cats: ["x", "y", "z"]))
        XCTAssertEqual(["y", "z", "x"], p.categories)
        XCTAssertEqual(ChartKind.combo, p.kind)
        XCTAssertEqual(50.0, p.series[1].at(0)!, accuracy: 1e-9); XCTAssertEqual(87.5, p.series[1].at(1)!, accuracy: 1e-9); XCTAssertEqual(100.0, p.series[1].at(2)!, accuracy: 1e-9)
        XCTAssertTrue(p.series[1].secondary && p.series[1].kind == .line)
    }

    func testSmoothCurvesPassThroughEveryPointAndStepsGoAcrossThenUp() {
        let pts = [(0.0, 0.0), (10.0, 5.0), (20.0, 0.0)]
        let segs = ChartMaths.smooth(pts)
        XCTAssertEqual(2, segs.count)
        eqPair(pts[1], (segs[0].x1, segs[0].y1)); eqPair(pts[1], (segs[1].x0, segs[1].y0))
        eqPairs([(0.0, 0.0), (10.0, 0.0), (10.0, 5.0), (20.0, 5.0), (20.0, 0.0)], ChartMaths.steps(pts))
        XCTAssertTrue(ChartMaths.smooth([(1.0, 1.0)]).isEmpty)
    }

    func testATrendlineIsTheLineOfBestFitAndNeedsTwoValues() {
        let s = series("A", 1.0, 3.0, 5.0, 7.0)
        let (slope, intercept) = ChartMaths.trend(s, 4)!
        XCTAssertEqual(2.0, slope, accuracy: 1e-9); XCTAssertEqual(1.0, intercept, accuracy: 1e-9)
        XCTAssertEqual(18.0 / 7, ChartMaths.trend(series("A", 1.0, 99.0, 5.0, 9.0, missing: [1]), 4)!.0, accuracy: 1e-9) // blanks are skipped: the points at 0, 2 and 3
        XCTAssertNil(ChartMaths.trend(series("A", 1.0), 1))
        let c = ch(.line, s, cats: ["a", "b", "c", "d"])
        let ends = ChartMaths.trendEnds(c, s, plot, ChartMaths.Scale(0.0, 10.0, 5.0))!
        XCTAssertEqual(37.5, ends.0.0, accuracy: 1e-9) // the middle of the first slot of four
        XCTAssertEqual(90.0, ends.0.1, accuracy: 1e-9) // 1 on a 0 to 10 scale
        XCTAssertEqual(30.0, ends.1.1, accuracy: 1e-9) // 7
    }

    func testCandlesNeedAllFourValuesAndColourByDirection() {
        let c = ch(.candlestick, series("O", 10.0, 20.0, 5.0), series("H", 15.0, 25.0, 6.0), series("L", 8.0, 12.0, 4.0), series("C", 14.0, 15.0, 5.0, missing: [2]))
        let k = ChartMaths.candles(c, plot, ChartMaths.Scale(0.0, 30.0, 10.0))
        XCTAssertTrue(k[0]!.up); XCTAssertFalse(k[1]!.up)
        XCTAssertNil(k[2]) // a missing close: no candle
        XCTAssertTrue(k[0]!.high < k[0]!.low) // higher values are further up the screen (smaller y)
        XCTAssertEqual(50.0, k[0]!.x, accuracy: 1e-9)
    }

    func testPolarRadarFunnelAndGaugeGeometry() {
        let pol = ChartMaths.polar(ch(.polar, series("A", 2.0, 4.0, 1.0)))
        XCTAssertEqual(3, pol.count); XCTAssertEqual(1.0, pol[1].radius, accuracy: 1e-9); XCTAssertEqual(0.5, pol[0].radius, accuracy: 1e-9)
        XCTAssertEqual(pol[0].sweep, pol[2].sweep, accuracy: 1e-9)
        let (scale, radar) = ChartMaths.radar(ch(.radar, series("A", 0.0, 10.0, 5.0)), 100.0, 100.0, 50.0)
        XCTAssertEqual(1, radar.count)
        XCTAssertEqual(100.0, radar[0][0].0, accuracy: 1e-6); XCTAssertEqual(100.0, radar[0][0].1, accuracy: 1e-6) // zero sits at the middle
        XCTAssertTrue(radar[0][1].0 > 100.0 || radar[0][1].1 != 100.0) // a value away from zero is away from the middle
        XCTAssertTrue(scale.hi >= 10.0)
        let fun3 = ChartMaths.funnel(ch(.funnel, series("A", 100.0, 50.0, 25.0)), plot)
        XCTAssertEqual(300.0, fun3[0].topW, accuracy: 1e-9); XCTAssertEqual(150.0, fun3[1].topW, accuracy: 1e-9)
        XCTAssertEqual(fun3[1].topW, fun3[0].bottomW, accuracy: 1e-9) // each stage narrows to the next
        XCTAssertTrue(fun3[0].bottom <= fun3[1].top)
        let g = ChartMaths.gauge(ch(.gauge, series("A", 75.0, 90.0), cats: ["value", "target"]))!
        XCTAssertEqual(0.75, g.fraction, accuracy: 1e-9); XCTAssertEqual(0.9, g.target!, accuracy: 1e-9)
        let custom = with(ch(.gauge, series("A", 50.0))) { $0.gaugeMin = 0; $0.gaugeMax = 200000 }
        XCTAssertEqual(0.25, ChartMaths.gauge(custom)!.fraction, accuracy: 1e-9)
        XCTAssertEqual(0.0, ChartMaths.gauge(ch(.gauge, series("A", -5.0)))!.fraction, accuracy: 0.0) // off the dial stops at its end
    }

    func testTheLayoutFitsEveryKindAndMakesRoomForSideNamesDepthAndASecondAxis() {
        for k in ChartKind.allCases {
            let l = ChartMaths.layout(with(ch(k, series("A", 1.0, 2.0, 3.0))) { $0.title = "T" })
            XCTAssertTrue(l.plot.l >= 0 && l.plot.t >= 0 && l.plot.r <= 6000.0 && l.plot.b <= 4000.0 && l.plot.r > l.plot.l && l.plot.b > l.plot.t, "\(k)")
        }
        let base = ch(.bar, series("A", 1.0, 2.0, 3.0), cats: ["a very long category", "b", "c"])
        let side = ChartMaths.layout(with(base) { $0.horizontal = true }).plot
        XCTAssertTrue(side.l > ChartMaths.layout(base).plot.l) // room for the names down the side
        let d3 = ChartMaths.layout(with(base) { $0.threeD = true }).plot
        XCTAssertTrue(d3.t > ChartMaths.layout(base).plot.t && d3.r < ChartMaths.layout(base).plot.r) // room for the depth
        let two = ch(.combo, series("A", 1.0, 2.0, 3.0), ChartSeries("B", 0, [1, 2, 3], kind: .line, secondary: true))
        XCTAssertTrue(ChartMaths.layout(two).plot.r < ChartMaths.layout(with(two) { $0.series = two.series.map { s in with(s) { $0.secondary = false } } }).plot.r)
        XCTAssertNil(ChartMaths.layout(with(ch(.sparkline, series("A", 1.0))) { $0.title = "T" }).title) // a sparkline is only the line
        XCTAssertTrue(ChartMaths.legendNames(ch(.gauge, series("A", 1.0))).isEmpty)
        XCTAssertEqual(["a", "b", "c"], ChartMaths.legendNames(ch(.pie, series("A", 1.0))))
    }
}
