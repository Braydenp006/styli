import XCTest
@testable import StyliKit

final class InkRibbonTest: XCTestCase {
    /// A circle's arc sampled closely with the sensor's shake.
    private func shaky(_ grid: Float) -> [Pt] {
        var seed: UInt64 = 7
        func shake() -> Float { seed = seed &* 6364136223846793005 &+ 1442695040888963407; return Float(seed >> 40) / Float(1 << 24) - 0.5 }
        return (0...240).map { i in
            let a = Float(i) / 240 * .pi
            let x = 1000 * cos(a) + shake() * 4, y = 1000 * sin(a) + shake() * 4
            return grid > 0 ? Pt((x / grid).rounded() * grid, (y / grid).rounded() * grid, i, 0.5) : Pt(x, y, i, 0.5)
        }
    }

    func testTheEdgeOfASlowStrokeIsSmooth() {
        let r = InkRibbon.pressureWidth(40, 0.5) / 2
        for (grid, slack) in [(Float(0), 1.5), (18, 6)] { // the Pencil, and a finger, whose places come in whole pixels
            for p in InkRibbon.outlines(shaky(grid), width: 40)[0].dropFirst(8).prefix(60) {
                XCTAssertEqual(r, abs(Double(hypot(p.x, p.y)) - 1000), accuracy: slack, "grid \(grid)")
            }
        }
    }

    func testEveryShapeTurnsTheSameWay() { // or the parts that overlap would cut holes in each other
        let zigzag = (0...60).map { i -> Pt in let k = i / 10, f = Float(i % 10) / 10; return Pt(Float(i) * 8, 300 * (k % 2 == 0 ? f : 1 - f), i, 0.5) }
        let shapes = InkRibbon.outlines(zigzag, width: 40)
        XCTAssertGreaterThan(shapes.count, 1)
        for s in shapes {
            var area = 0.0
            for i in s.indices { let a = s[i], b = s[(i + 1) % s.count]; area += Double(a.x * b.y - b.x * a.y) }
            XCTAssertLessThan(area, 0)
        }
    }

    func testDotsAndShortStrokes() {
        XCTAssertEqual([], InkRibbon.outlines([], width: 40))
        XCTAssertEqual(1, InkRibbon.outlines([Pt(5, 5, 0, 1)], width: 40).count)
        XCTAssertEqual(1, InkRibbon.outlines([Pt(5, 5, 0, 1), Pt(5, 5, 1, 1)], width: 40).count) // held still
        XCTAssertEqual(1, InkRibbon.outlines([Pt(0, 0, 0, 1), Pt(100, 0, 1, 1)], width: 40).count)
    }
}
