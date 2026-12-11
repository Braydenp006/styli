import XCTest
@testable import StyliKit

/// The core's map files (core/internal/inkdraw/maps): found by walking up from this source file (as in the repository),
/// or in the folder $STYLI_MAPS names. Kotlin reads them as resources. nil when neither has them.
fileprivate func mapsFolder() -> URL? {
    var dir = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
    while dir.path != "/" && !dir.path.isEmpty {
        let f = dir.appendingPathComponent("core/internal/inkdraw/maps")
        if FileManager.default.fileExists(atPath: f.appendingPathComponent("world.map").path) { return f }
        dir = dir.deletingLastPathComponent()
    }
    return ProcessInfo.processInfo.environment["STYLI_MAPS"].map { URL(fileURLWithPath: $0) }
}

/// Legend places, long names, free stretching and map charts. The numbers are the core's own (chart_test.go), so both draw alike.
final class ChartLegendTest: XCTestCase {
    private func at(_ pos: LegendPos, _ cats: String...) -> ChartMaths.Layout {
        ChartMaths.layout(
            Chart("c", .bar, 0, 0, 400, 300, categories: cats, series: [ChartSeries("S", 0, [1000, 2000, 3000, 4000, 5000])], fontSize: 10, legendPos: pos)
        )
    }

    private func same(_ b: Box?, _ l: Double, _ t: Double, _ r: Double, _ bottom: Double, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(l, b!.l, accuracy: 0.5, file: file, line: line); XCTAssertEqual(t, b!.t, accuracy: 0.5, file: file, line: line)
        XCTAssertEqual(r, b!.r, accuracy: 0.5, file: file, line: line); XCTAssertEqual(bottom, b!.b, accuracy: 0.5, file: file, line: line)
    }

    func testTheLegendGoesWhereItIsPut() {
        var l = at(.bottom, "a", "b", "c")
        same(l.legend, 6.0, 278.0, 394.0, 294.0); same(l.plot, 42.0, 6.0, 394.0, 259.0)
        l = at(.top, "a", "b", "c")
        same(l.legend, 6.0, 6.0, 394.0, 22.0); same(l.plot, 42.0, 25.0, 394.0, 278.0)
        l = at(.left, "a", "b", "c") // 31 wide: one letter, a swatch and gaps
        same(l.plot, 79.0, 6.0, 394.0, 278.0); same(l.legend, 6.0, 6.0, 37.0, 278.0)
        XCTAssertTrue(l.legendSide)
        l = at(.right, "a", "b", "c")
        same(l.plot, 42.0, 6.0, 357.0, 278.0); same(l.legend, 363.0, 6.0, 394.0, 278.0)
        XCTAssertEqual(0.0, l.slant, accuracy: 0.0)
    }

    func testLongNamesSlantAndLegendsCutThemToOneLength() {
        let long = "abcdefghijklmnopqrst"
        let l = at(.bottom, long, long, long, long, long)
        XCTAssertEqual(88 * 0.71 + 9, l.slant, accuracy: 0.5)
        XCTAssertEqual(300 - 6 - 19 - (88 * 0.71 + 9), l.plot.b, accuracy: 0.5)
        XCTAssertEqual(30.0, ChartMaths.legendCap([10.0, 50.0, 100.0], 100.0, 10.0, 5.0), accuracy: 1e-9)
        XCTAssertTrue(ChartMaths.legendCap([10.0, 20.0], 100.0, 10.0, 5.0).isInfinite)
    }

    func testAChartStretchesByItsCornerWithTheTextKeepingItsSize() {
        let c = Chart("c", .bar, 100, 200, 6000, 4000)
        let wider = c.stretched(3, 100 + 9000, 200 + 4000, 3000, 2000) // the bottom right corner dragged to the right
        XCTAssertEqual(100, wider.x, accuracy: 0.01); XCTAssertEqual(200, wider.y, accuracy: 0.01)
        XCTAssertEqual(9000, wider.width, accuracy: 0.01); XCTAssertEqual(4000, wider.height, accuracy: 0.01)
        XCTAssertEqual(c.textSize, wider.textSize, accuracy: 0.01) // the words do not grow
        let left = c.stretched(0, 1100, 100, 3000, 2000) // the top left corner: the bottom right stays put
        XCTAssertEqual(1100, left.x, accuracy: 0.01); XCTAssertEqual(100, left.y, accuracy: 0.01)
        XCTAssertEqual(5000, left.width, accuracy: 0.01); XCTAssertEqual(4100, left.height, accuracy: 0.01)
        let tiny = c.stretched(3, 101, 201, 3000, 2000) // never smaller than the least
        XCTAssertEqual(3000, tiny.width, accuracy: 0.01); XCTAssertEqual(2000, tiny.height, accuracy: 0.01)
        var t = c; t.angle = Float(Double.pi / 2) // turned a quarter: the far corner follows the turn
        let (fx, fy) = t.toPage(8000, 4000)
        let turned = t.stretched(3, fx, fy, 3000, 2000)
        XCTAssertEqual(8000, turned.width, accuracy: 0.5); XCTAssertEqual(100, turned.x, accuracy: 0.5); XCTAssertEqual(200, turned.y, accuracy: 0.5)
    }

    func testMapsMatchNamesAndCodesLikeTheCore() throws {
        // The map files are the core's (core/internal/inkdraw/maps); a checkout without them cannot run this test.
        guard let folder = mapsFolder() else { throw XCTSkip("no core/internal/inkdraw/maps; set STYLI_MAPS") }
        ChartMaps.folder = folder
        let ca = ChartMaps.named("canada")
        XCTAssertTrue(ca.find("Québec") >= 0)
        XCTAssertEqual(ca.find("QC"), ca.find("quebec"))
        XCTAssertTrue(ca.find("P.E.I.") >= 0)
        XCTAssertEqual(-1, ca.find("Narnia"))
        let w = ChartMaps.named("nowhere")
        XCTAssertTrue(w === ChartMaps.named("world"))
        XCTAssertEqual(w.find("United States of America"), w.find("USA"))
        XCTAssertEqual(51, ChartMaps.named("usa").regions.count)
        XCTAssertEqual(13, ca.regions.count)
        let c = Chart("c", .map, 0, 0, 1, 1, categories: ["Ontario", "ON", "Narnia", "QC", "Yukon"],
                      series: [ChartSeries("S", 0, [1000, 2000, 3000, 4000, 0], missing: [4])], map: "canada")
        let d = ChartMaps.data(c)
        XCTAssertEqual(3.0, d.value[ca.find("ontario")]!, accuracy: 1e-9)
        XCTAssertEqual(4.0, d.value[ca.find("qc")]!, accuracy: 1e-9)
        XCTAssertEqual(2, d.value.count)
        XCTAssertEqual([2], d.unknown)
        XCTAssertEqual(0.0, d.shadeOf(3.0), accuracy: 1e-9); XCTAssertEqual(1.0, d.shadeOf(4.0), accuracy: 1e-9)
        XCTAssertEqual(Set([2]), ChartMaps.unknownNames(c))
        XCTAssertFalse(ChartMaths.hasAxes(.map))
        XCTAssertTrue(ChartMaths.hasLegend(c)) // a colour ramp, though it lists no names
    }

    // Not in the Kotlin: the reader on a two-region map written here, so parse and key are checked without the core's files.
    func testParsesAMapAndMatchesKeys() {
        let text = "styli-map 1 x 100 50\nR\tON\tOntario\tOnt.|Upper Canada\t10\t20\nP\t0 0 10 0 0 10\nR\tQC\tQuébec\tON\t30\t40\nP\t5 5 1 1\n"
        let m = ChartMaps.parse(text)!
        XCTAssertEqual(100, m.w); XCTAssertEqual(50, m.h)
        XCTAssertEqual(2, m.regions.count)
        XCTAssertEqual([[0, 0, 10, 0, 10, 10]], m.regions[0].rings) // relative steps added up
        XCTAssertEqual(0, m.find("on")) // a code wins over the other region's alternative name
        XCTAssertEqual(1, m.find("QUEBEC"))
        XCTAssertEqual(0, m.find("upper canada"))
        XCTAssertEqual("trinidadandtobago", ChartMaps.key("Trinidad & Tobago"))
        XCTAssertNil(ChartMaps.parse("not a map"))
    }
}
