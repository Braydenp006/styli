// Ported from ChartCTest.kt.

import XCTest
@testable import StyliKit

/// Kotlin's copy(...): a changed copy of a value.
fileprivate func with<T>(_ v: T, _ change: (inout T) -> Void) -> T { var c = v; change(&c); return c }

final class ChartCTest: XCTestCase {
    private func th(_ v: Double...) -> [Int] { v.map { ($0 * 1000).roundToLong() } }
    private func th(_ v: [Double]) -> [Int] { v.map { ($0 * 1000).roundToLong() } }
    private func chart(_ kind: ChartKind, _ cats: [String], _ s: ChartSeries...) -> Chart {
        Chart("c", kind, 0, 0, 6000, 4000, categories: cats, series: s, fontSize: 5) // small text, as the plots here are only 300 wide
    }
    private let plot = Box(0.0, 0.0, 300.0, 100.0)

    // ---- Sankey ----

    private func flows(_ f: (String, String, Double)...) -> Chart {
        with(chart(.sankey, f.map { $0.0 }, ChartSeries("Flow", 0, th(f.map { $0.2 })))) { $0.groups = f.map { $0.1 } }
    }

    func testSankeyNodesSitInColumnsByDistanceAndAreAsTallAsTheirBusierSide() {
        let c = flows(("Wages", "Budget", 100.0), ("Gifts", "Budget", 20.0), ("Budget", "Rent", 60.0), ("Budget", "Food", 40.0), ("Budget", "Savings", 20.0))
        let s = ChartMaths.sankey(c, plot)!
        var by: [String: ChartMaths.SankeyNode] = [:]
        for n in s.nodes { by[n.name] = n }
        XCTAssertEqual(0, by["Wages"]!.level); XCTAssertEqual(1, by["Budget"]!.level); XCTAssertEqual(2, by["Rent"]!.level)
        XCTAssertEqual(120.0, by["Budget"]!.total, accuracy: 1e-9) // 120 in, 120 out
        XCTAssertTrue(by["Wages"]!.box.r <= by["Budget"]!.box.l && by["Budget"]!.box.r <= by["Rent"]!.box.l, "columns") // columns run left to right
        let unit = (by["Budget"]!.box.b - by["Budget"]!.box.t) / 120.0
        XCTAssertEqual(60.0 * unit, by["Rent"]!.box.b - by["Rent"]!.box.t, accuracy: 1e-6, "height") // a node's height follows its flow
        // the ribbons leaving a node fill it from the top down, and never leave it
        for n in s.nodes {
            let out = s.links.filter { s.nodes[$0.from] === n }
            XCTAssertTrue(out.reduce(0.0) { $0 + $1.thickness } <= n.box.b - n.box.t + 1e-6, "out \(n.name)")
            for l in out { XCTAssertTrue(l.y0 >= n.box.t - 1e-6 && l.y0 + l.thickness <= n.box.b + 1e-6, "y0 \(n.name)") }
            for l in s.links.filter({ s.nodes[$0.to] === n }) { XCTAssertTrue(l.y1 >= n.box.t - 1e-6 && l.y1 + l.thickness <= n.box.b + 1e-6) }
        }
        XCTAssertTrue(s.nodes.allSatisfy { $0.box.t >= -1e-6 && $0.box.b <= 100 + 1e-6 && $0.box.l >= -1e-6 && $0.box.r <= 300 + 1e-6 }, "inside \(s.nodes.map { $0.box })")
        // nodes in a column do not overlap
        for k in 0...2 {
            let col = s.nodes.filter { $0.level == k }.sorted { $0.box.t < $1.box.t }
            for i in stride(from: 0, to: col.count - 1, by: 1) { XCTAssertTrue(col[i].box.b <= col[i + 1].box.t + 1e-6) }
        }
        XCTAssertEqual(5, s.links.count); XCTAssertEqual(100.0, s.links[0].value, accuracy: 0.0)
    }

    func testSankeySkipsBadRowsAndSurvivesALoop() {
        let c = flows(("A", "B", 5.0), ("B", "C", 5.0), ("C", "A", 3.0), ("X", "X", 9.0), ("", "B", 2.0), ("B", "D", -4.0), ("B", "E", 0.0))
        let s = ChartMaths.sankey(c, plot)!
        XCTAssertEqual(3, s.links.count) // the loop's three flows only
        XCTAssertTrue(s.nodes.allSatisfy { $0.box.b.isFinite && $0.box.t.isFinite })
        XCTAssertNil(ChartMaths.sankey(flows(("A", "A", 1.0)), plot))
        XCTAssertNil(ChartMaths.sankey(chart(.sankey, []), plot))
        let one = ChartMaths.sankey(flows(("A", "B", 1.0)), plot)!
        XCTAssertTrue(one.nodes[0].box.r <= one.nodes[1].box.l)
    }

    // ---- sunburst ----

    func testSunburstRingsNestAndShareTheCircleInProportion() {
        let c = chart(.sunburst, ["Food/Fruit/Apple", "Food/Fruit/Pear", "Food/Veg", "Drink", "Drink/Tea"],
                      ChartSeries("v", 0, th(3.0, 1.0, 4.0, 2.0, 5.0)))
        let arcs = ChartMaths.sunburst(c)
        var by: [String: ChartMaths.Arc] = [:]
        for a in arcs { by[a.path.joined(separator: "/")] = a }
        XCTAssertEqual(8.0, by["Food"]!.value, accuracy: 1e-9) // 3 + 1 + 4
        XCTAssertEqual(5.0, by["Drink"]!.value, accuracy: 1e-9) // its tea (5) is more than its own 2
        XCTAssertEqual(0, by["Food"]!.depth); XCTAssertEqual(1, by["Food/Fruit"]!.depth); XCTAssertEqual(2, by["Food/Fruit/Apple"]!.depth)
        XCTAssertEqual(2 * Double.pi, arcs.filter { $0.depth == 0 }.reduce(0.0) { $0 + $1.sweep }, accuracy: 1e-9)
        XCTAssertEqual(8.0 / 13 * 2 * Double.pi, by["Food"]!.sweep, accuracy: 1e-9)
        // children lie inside their parent
        let food = by["Food"]!; let fruit = by["Food/Fruit"]!; let apple = by["Food/Fruit/Apple"]!
        XCTAssertTrue(fruit.start >= food.start - 1e-9 && fruit.start + fruit.sweep <= food.start + food.sweep + 1e-9)
        XCTAssertTrue(apple.start >= fruit.start - 1e-9 && apple.start + apple.sweep <= fruit.start + fruit.sweep + 1e-9)
        XCTAssertEqual(by["Food"]!.top, by["Food/Fruit/Apple"]!.top) // a ring segment is coloured as the top item it belongs to
        XCTAssertTrue(by["Drink"]!.top != by["Food"]!.top)
        XCTAssertEqual(-Double.pi / 2, food.start, accuracy: 1e-9) // starts at the top
        XCTAssertTrue(ChartMaths.sunburst(chart(.sunburst, ["/", " > "], ChartSeries("v", 0, th(1.0, 2.0)))).isEmpty) // no real path
        XCTAssertEqual(["A", "B"], ChartMaths.sunburst(chart(.sunburst, ["A > B"], ChartSeries("v", 0, th(1.0)))).map { $0.path.last! }) // ">" splits too
    }

    // ---- timeline ----

    func testTimelineEventsAreOrderedByWhenAndLabelsDoNotOverlapInALane() {
        let c = chart(.timeline, ["Start", "Close one", "Close two", "Close three", "End", "Undated"],
                      ChartSeries("When", 0, th(0.0, 50.0, 52.0, 54.0, 100.0, 0.0), missing: [5]))
        let sc = ChartMaths.timelineScale(c)
        XCTAssertTrue(sc.lo <= 0.0 && sc.hi >= 100.0)
        let ev = ChartMaths.timeline(c, plot, sc) { _ in 60.0 }
        XCTAssertNil(ev[5]) // no date: no event
        XCTAssertTrue(ev[0]!.x < ev[1]!.x && ev[1]!.x < ev[4]!.x)
        // labels that would overlap are put in different lanes or on different sides
        let near = [ev[1]!, ev[2]!, ev[3]!]
        for a in near { for b in near { if a !== b && a.above == b.above { XCTAssertTrue(a.lane != b.lane) } } }
        // in every lane on a side, label boxes (60 wide) are apart
        for side in [true, false] { for lane in 0...5 {
            let inLane = ev.compactMap { $0 }.filter { $0.above == side && $0.lane == lane }.sorted { $0.x < $1.x }
            for i in stride(from: 0, to: inLane.count - 1, by: 1) { XCTAssertTrue(inLane[i].x + 30 <= inLane[i + 1].x - 30 + 1e-6) }
        } }
        XCTAssertTrue(ev.compactMap { $0 }.allSatisfy { $0.x >= 0.0 && $0.x <= 300.0 })
        XCTAssertEqual(Set([true, false]), Set(ev.compactMap { $0 }.map { $0.above })) // both sides are used
    }

    func testATimelineSpanHasAnEnd() {
        let c = chart(.timeline, ["War", "Peace"], ChartSeries("Start", 0, th(10.0, 60.0)), ChartSeries("End", 0, th(40.0, 0.0), missing: [1]))
        let ev = ChartMaths.timeline(c, plot, ChartMaths.Scale(0.0, 100.0, 20.0)) { _ in 20.0 }
        XCTAssertEqual(90.0, ev[0]!.x2! - ev[0]!.x, accuracy: 1e-9) // 30 of 100 across 300 wide is 90
        XCTAssertNil(ev[1]!.x2)
    }

    // ---- calendar ----

    func testTheCalendarFillsWholeWeeksMondayFirstAndShadesByValue() {
        let dates = ["2026-12-01", "2026-12-02", "2026-12-10", "2026-12-20"] // Tuesday, Wednesday, Thursday, Sunday
        let c = chart(.calendar, dates, ChartSeries("v", 0, th(1.0, 5.0, 3.0, 9.0)))
        let cal = ChartMaths.calendar(c, plot)!
        XCTAssertEqual(3, cal.weeks) // Nov 30 (Monday) to Dec 20 (Sunday)
        XCTAssertEqual(21, cal.days.count)
        let tue = cal.days.first { $0.value == 1.0 }!
        XCTAssertEqual(0, tue.col); XCTAssertEqual(1, tue.row) // Tuesday is the second row
        XCTAssertEqual(Int(ChartMaths.parseDate("2026-12-01")!), tue.day)
        let sun = cal.days.first { $0.value == 9.0 }!
        XCTAssertEqual(2, sun.col); XCTAssertEqual(6, sun.row) // Sunday is the last row, in the last week
        XCTAssertEqual(0.0, tue.t, accuracy: 1e-9); XCTAssertEqual(1.0, sun.t, accuracy: 1e-9); XCTAssertEqual(0.5, cal.days.first { $0.value == 5.0 }!.t, accuracy: 1e-9)
        XCTAssertNil(cal.days.first { $0.value == nil }!.value) // days between have no value
        XCTAssertEqual(17, cal.days.filter { $0.value == nil }.count)
        XCTAssertTrue(cal.days.allSatisfy { $0.box.l >= 0 && $0.box.r <= 300 + 1e-6 && $0.box.t >= 0 && $0.box.b <= 100 + 1e-6 })
        XCTAssertTrue(cal.days.first { $0.col == 0 && $0.row == 0 }!.box.r <= cal.days.first { $0.col == 1 && $0.row == 0 }!.box.l) // weeks run left to right
        let firstMonth = cal.months.prefix(1).map { "\($0.col) \($0.name)" }
        XCTAssertEqual(["0 Dec"], firstMonth) // December starts in the first week, so it names it, not November
        XCTAssertNil(ChartMaths.calendar(chart(.calendar, ["soon"], ChartSeries("v", 0, th(1.0))), plot))
        let sameDay = ChartMaths.calendar(chart(.calendar, ["2026-12-01", "2026-12-01"], ChartSeries("v", 0, th(2.0, 3.0))), plot)!
        XCTAssertEqual(5.0, sameDay.days.first { $0.value != nil }!.value!, accuracy: 1e-9) // two rows for one day add up
    }

    // ---- error bars ----

    func testErrorBarsSitOnTheValueAndTheAxisReachesThem() {
        let s = ChartSeries("A", 0, th(10.0, 20.0, 30.0), errors: th(2.0, 0.0, 5.0))
        let c = chart(.bar, ["a", "b", "c"], s)
        let range = ChartMaths.valueRange(c)!
        XCTAssertEqual(8.0, range.0); XCTAssertEqual(35.0, range.1) // the first bar's 10 - 2 to the last bar's 30 + 5
        XCTAssertEqual(0.0, ChartMaths.scaleFor(c).lo, accuracy: 0.0) // and bars always reach down to zero
        let sc = ChartMaths.Scale(0.0, 40.0, 10.0)
        let bars = ChartMaths.bars(c, plot, sc)
        let e = ChartMaths.errorBars(c, plot, sc)[0]
        XCTAssertEqual((bars[0][0]!.l + bars[0][0]!.r) / 2, e[0]!.x, accuracy: 1e-9) // on the middle of the bar
        XCTAssertEqual(100.0 - 12.0 / 40 * 100, e[0]!.top, accuracy: 1e-9); XCTAssertEqual(100.0 - 8.0 / 40 * 100, e[0]!.bottom, accuracy: 1e-9)
        XCTAssertNil(e[1]) // zero error: none
        XCTAssertTrue(e[2]!.top < e[2]!.bottom) // higher is further up the screen
        let line = ChartMaths.errorBars(with(c) { $0.kind = .line }, plot, sc)[0]
        XCTAssertEqual(50.0, line[0]!.x, accuracy: 1e-9) // a line's point is the middle of the slot
        XCTAssertTrue(ChartMaths.errorBars(with(c) { $0.stacked = true }, plot, sc)[0].isEmpty) // stacked bars have none
        XCTAssertTrue(ChartMaths.errorBars(chart(.bar, ["a"], ChartSeries("B", 0, th(1.0))), plot, sc)[0].isEmpty) // none given
        let sc2 = chart(.scatter, [], ChartSeries("P", 0, th(5.0), xs: th(1.0), errors: th(4.0)))
        XCTAssertTrue(ChartMaths.scatterScales(sc2).1.lo < 1.0) // the axis reaches 5 - 4
    }

    // ---- function graphs ----

    func testAxisTicksAreRoundNumbersInsideTheRange() {
        XCTAssertEqual([-10.0, -5.0, 0.0, 5.0, 10.0], ChartMaths.axisTicks(-10.0, 10.0, maxTicks: 5))
        let t = ChartMaths.axisTicks(-6.283, 6.283)
        XCTAssertTrue(t.allSatisfy { $0 >= -6.283 && $0 <= 6.283 } && t.contains(0.0) && (4...9).contains(t.count))
        XCTAssertEqual([3.0], ChartMaths.axisTicks(3.0, 3.0))
        XCTAssertTrue(ChartMaths.axisTicks(0.001, 0.005).allSatisfy { $0 >= 0.001 && $0 <= 0.005 })
    }

    func testAFunctionIsSampledAcrossItsRangeAndTheYRangeFitsTheCurve() {
        let c = with(chart(.function, [], ChartSeries("f", 0, [], expr: "x^2"))) { $0.xMin = -3000; $0.xMax = 3000 }
        let smp = ChartMaths.functionSamples(c, n: 6)[0]
        XCTAssertEqual(7, smp.count); XCTAssertEqual(-3.0, smp[0].0, accuracy: 1e-9); XCTAssertEqual(9.0, smp[0].1, accuracy: 1e-9); XCTAssertEqual(0.0, smp[3].1, accuracy: 1e-9)
        let (lo, hi) = ChartMaths.functionY(c)
        XCTAssertTrue(lo <= 0.0 && hi >= 8.0 && hi < 15.0) // about 0 to 9 with a margin
        XCTAssertTrue(ChartMaths.functionX(with(c) { $0.xMin = 0; $0.xMax = 0 }) == (-10.0, 10.0)) // no range: -10 to 10
        XCTAssertTrue(ChartMaths.functionY(with(c) { $0.yMin = -2000; $0.yMax = 5000 }) == (-2.0, 5.0)) // a set range is kept
        XCTAssertTrue(ChartMaths.functionY(chart(.function, [], ChartSeries("f", 0, [], expr: "1/0"))) == (-1.0, 1.0))
        XCTAssertTrue(ChartMaths.functionSamples(chart(.function, [], ChartSeries("f", 0, [], expr: "((")))[0].allSatisfy { $0.1.isNaN }) // unreadable: nothing drawn
    }

    func testACurveIsBrokenWhereTheFormulaHasNoValueOrJumpsAcrossThePicture() {
        let p = Box(0.0, 0.0, 400.0, 100.0)
        let sqrt = with(chart(.function, [], ChartSeries("f", 0, [], expr: "sqrt(x)"))) { $0.xMin = -4000; $0.xMax = 4000; $0.yMin = -1000; $0.yMax = 3000 }
        let pieces = ChartMaths.curves(sqrt, p)[0]
        XCTAssertEqual(1, pieces.count) // only the right half exists
        XCTAssertTrue(pieces[0].allSatisfy { $0.0 >= 200.0 - 1e-6 })
        let tan = with(chart(.function, [], ChartSeries("f", 0, [], expr: "tan(x)"))) { $0.xMin = -7000; $0.xMax = 7000; $0.yMin = -5000; $0.yMax = 5000 }
        XCTAssertTrue(ChartMaths.curves(tan, p)[0].count >= 3) // pieces between the asymptotes, none joined across them
        for piece in ChartMaths.curves(tan, p)[0] { for i in stride(from: 0, to: piece.count - 1, by: 1) { XCTAssertTrue(abs(piece[i + 1].1 - piece[i].1) < 100.0 * 4) } }
        let line = with(chart(.function, [], ChartSeries("f", 0, [], expr: "2x+1"))) { $0.xMin = -10000; $0.xMax = 10000; $0.yMin = -10000; $0.yMax = 10000 }
        let all = ChartMaths.curves(line, p)[0]
        XCTAssertEqual(1, all.count) // Kotlin's single()
        let pts = all[0]
        XCTAssertEqual(0.0, pts.first!.0, accuracy: 1e-9); XCTAssertEqual(400.0, pts.last!.0, accuracy: 1e-9)
        XCTAssertEqual(45.0, pts.first { abs($0.0 - 200.0) < 1e-6 }!.1, accuracy: 1e-6) // 2*0+1 = 1 on a -10 to 10 axis: just above the middle
    }

    func testTheLayoutFitsTheNewKinds() {
        for k in [ChartKind.sankey, .sunburst, .timeline, .calendar, .function] { for d3 in [false, true] {
            let l = ChartMaths.layout(with(chart(k, ["a"], ChartSeries("A", 0, th(1.0)))) { $0.title = "T"; $0.threeD = d3 }).plot
            XCTAssertTrue(l.l >= 0 && l.t >= 0 && l.r <= 6000.0 && l.b <= 4000.0 && l.r > l.l && l.b > l.t, "\(k)")
        } }
        XCTAssertTrue(ChartMaths.legendNames(chart(.sankey, ["a"], ChartSeries("A", 0, th(1.0)))).isEmpty)
        XCTAssertEqual(["A"], ChartMaths.legendNames(chart(.function, [], ChartSeries("A", 0, [], expr: "x"))))
        XCTAssertFalse(ChartMaths.hasAxes(.sankey) || ChartMaths.hasAxes(.sunburst) || ChartMaths.hasAxes(.calendar))
        XCTAssertTrue(ChartMaths.hasAxes(.timeline) && ChartMaths.hasAxes(.function))
    }
}
