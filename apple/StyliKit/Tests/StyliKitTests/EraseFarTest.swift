import XCTest
@testable import StyliKit

// The eraser skips strokes whose box it cannot reach, and still takes exactly the ones it touches.
final class EraseFarTest: XCTestCase {
    func testABoxIsNearOnlyWithinReach() {
        let box: [Float] = [100, 100, 200, 200]
        XCTAssertTrue(EraseGeometry.near(box, 150, 150, 0))
        XCTAssertTrue(EraseGeometry.near(box, 95, 150, 10))
        XCTAssertFalse(EraseGeometry.near(box, 80, 150, 10))
        XCTAssertFalse(EraseGeometry.near(box, 150, 215, 10))
    }

    func testOnAFullPageOnlyTheTouchedStrokesGo() {
        let m = PageModel()
        // 600 short strokes in a 30 by 20 grid, 500 units apart, as on a written page.
        for row in 0..<20 {
            for col in 0..<30 {
                let x = Float(col) * 500; let y = Float(row) * 500
                m.add(.pen, 0xFF000000, 40, (0...20).map { Pt(x + Float($0) * 10, y, $0, 1) })
            }
        }
        // A stroke whose points are far apart: its middle passes the eraser though none of its points is near.
        let long = m.add(.pen, 0xFF000000, 40, [Pt(-5000, 250, 0, 1), Pt(20000, 250, 1, 1)]).id
        XCTAssertTrue(m.erase(2600, 250, 20, partial: false))
        XCTAssertEqual(600, m.items.count) // only the long one went
        XCTAssertFalse(m.items.contains { $0.id == long })
        XCTAssertTrue(m.erase(1100, 1000, 20, partial: true)) // the middle of the stroke at column 2, row 2
        XCTAssertEqual(601, m.items.count) // cut in two
        m.endErase()
    }
}
