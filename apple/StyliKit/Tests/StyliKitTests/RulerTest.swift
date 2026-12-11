import XCTest
@testable import StyliKit

final class RulerTest: XCTestCase {
    // Flat ruler centred at (500, 300), 400 long, 100 thick: its top edge is y=250, from x=300 to x=700.
    private func flat() -> Ruler { Ruler(500, 300, 0, 400, 100) }

    func testSnapsToTheNearEdgeAndKeepsAlong() {
        let r = flat()
        XCTAssertEqual(-1, r.edgeNear(450, 258, 20)) // just inside the top edge
        XCTAssertEqual(-1, r.edgeNear(450, 240, 20)) // just outside it
        XCTAssertEqual(1, r.edgeNear(450, 345, 20))
        XCTAssertEqual(0, r.edgeNear(450, 300, 20)) // middle of the body
        XCTAssertEqual(0, r.edgeNear(900, 250, 20)) // far past the end
        let (x, y) = r.onEdge(450, 258, -1)
        XCTAssertEqual(450, x, accuracy: 0.01)
        XCTAssertEqual(250, y, accuracy: 0.01)
    }

    func testTheLineStopsAtTheRulersEnd() {
        let (x, y) = flat().onEdge(900, 255, -1)
        XCTAssertEqual(700, x, accuracy: 0.01)
        XCTAssertEqual(250, y, accuracy: 0.01)
    }

    func testATurnedRulerSnapsAlongItsOwnEdge() {
        let r = Ruler(500, 300, Float(Double.pi / 2), 400, 100) // upright: top edge is now the right side (x=550)
        let (x, y) = r.onEdge(540, 400, -1)
        XCTAssertEqual(550, x, accuracy: 0.01)
        XCTAssertEqual(400, y, accuracy: 0.01)
    }

    func testContainsAndMove() {
        let r = flat()
        XCTAssertTrue(r.contains(500, 300))
        XCTAssertFalse(r.contains(500, 400))
        r.move(0, 100)
        XCTAssertTrue(r.contains(500, 400))
    }

    func testTwoFingersTurnItAndKeepTheMiddleUnderThem() {
        let r = Ruler(0, 0, 0, 400, 100)
        // Fingers at (-100,0) and (100,0) turn a quarter turn to (0,-100) and (0,100).
        r.follow(-100, 0, 100, 0, 0, -100, 0, 100)
        XCTAssertEqual(Float(Double.pi / 2), r.angle, accuracy: 0.001)
        XCTAssertEqual(0, r.cx, accuracy: 0.01)
        XCTAssertEqual(0, r.cy, accuracy: 0.01)
    }

    func testMetricTicksFollowTheZoom() {
        // 0.05 px per unit: a cm is 50 px, a mm 5 px, so every mm shows; the cm ticks are numbered.
        let m = RulerScale.marks(false, 520, 0.05)
        XCTAssertEqual(105, m.count)
        XCTAssertEqual(["0", "1", "2"], m.filter { $0.label != nil }.prefix(3).map { $0.label })
        XCTAssertEqual(5, m[1].along, accuracy: 0.001)
        XCTAssertEqual(1, m[5].rank) // 5 mm
        // Zoomed out to 0.02 px per unit: a mm is 2 px, too close, so only the 5 mm and cm ticks stay (10 px, 20 px).
        XCTAssertTrue(!RulerScale.marks(false, 520, 0.02).contains { $0.rank == 2 })
        // Far out, nothing at all.
        XCTAssertTrue(RulerScale.marks(false, 520, 0.001).isEmpty)
    }

    func testInchTicksAreSixteenthsWithNumberedInches() {
        // 0.1 px per unit: an inch is 254 px, a sixteenth 15.9 px.
        let m = RulerScale.marks(true, 600, 0.1)
        XCTAssertEqual(19, m.filter { $0.rank == 4 }.count) // the odd sixteenths in 37 steps
        XCTAssertEqual(["0", "1", "2"], m.filter { $0.label != nil }.map { $0.label })
        XCTAssertEqual(0, m.first { $0.label == "1" }!.rank)
        XCTAssertEqual(254, m.first { $0.label == "1" }!.along, accuracy: 0.01)
    }
}
