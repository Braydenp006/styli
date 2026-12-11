import XCTest
@testable import StyliKit

final class QuadTest: XCTestCase {
    private func box(_ x: Float, _ y: Float, _ w: Float, _ angle: Float) -> TextBox { TextBox("b", x, y, w, 40, "t", angle: angle) }

    private func near(_ a: (Double, Double), _ x: Double, _ y: Double, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(x, a.0, accuracy: 0.01, file: file, line: line); XCTAssertEqual(y, a.1, accuracy: 0.01, file: file, line: line)
    }

    func testATurnedBoxGetsAFrameThatIsItsOwnShapeNotAGrowingBox() {
        let angle = Float(Double.pi / 6) // 30 degrees
        let b = box(100, 100, 400, angle)
        let q = LassoGeometry.orientedQuad(b.corners(20), angle)
        for i in 0...3 {
            let own = b.corners(20)[[0, 1, 3, 2][i]] // the box's corners clockwise from the top left: 0 1 2 3
            near(q.corner(i), Double(own.0), Double(own.1))
        }
        // The same box seen level and at 30 degrees has the same frame size; the axis box round it is far bigger.
        let side = hypot(q.corner(1).0 - q.corner(0).0, q.corner(1).1 - q.corner(0).1)
        XCTAssertEqual(400.0, side, accuracy: 0.01)
        let level = LassoGeometry.orientedQuad(box(100, 100, 400, 0).corners(20), 0)
        XCTAssertEqual(400.0, level.corner(1).0 - level.corner(0).0, accuracy: 0.01)
    }

    func testBoxesThatShareAnAngleShareOneTurnedFrame() {
        let a = Float(Double.pi / 2)
        let two = [box(0, 0, 100, a), box(0, 300, 100, a)] // a quarter turn: they run down the page
        let q = LassoGeometry.orientedQuad(two.flatMap { $0.corners(20) }, a)
        XCTAssertEqual(20.0, hypot(q.corner(2).0 - q.corner(0).0, q.corner(2).1 - q.corner(0).1), accuracy: 0.01) // its short side, 20 tall in the box's frame, is now the width on the page
        XCTAssertTrue(LassoGeometry.sameTurn(a, a + 2 * Float(Double.pi)))
        XCTAssertFalse(LassoGeometry.sameTurn(a, 0))
        XCTAssertFalse(LassoGeometry.sameTurn(0, Float(Double.pi))) // upside down is a different angle
    }

    func testTheHandleStandsStraightOutFromTheTopEdgeAndInsideIsTheTurnedShape() {
        let angle = Float(Double.pi / 2) // clockwise: the box's top edge now faces right
        let b = box(100, 100, 400, angle)
        let q = LassoGeometry.orientedQuad(b.corners(20), angle)
        let (hx, hy) = q.handle(50.0)
        let (mx, my) = q.topMiddle
        XCTAssertEqual(50.0, hypot(hx - mx, hy - my), accuracy: 0.01)
        XCTAssertTrue(hx > mx && abs(hy - my) < 0.01, "out to the right of the page, away from the box")
        XCTAssertTrue(q.contains(90.0, 300.0)) // inside the box now standing down the page, x 80..100, y 100..500
        XCTAssertFalse(q.contains(150.0, 300.0))
        XCTAssertFalse(q.contains(90.0, 600.0))
    }

    func testResizingATurnedFrameScalesAboutTheOppositeCorner() {
        let angle = Float(Double.pi / 2)
        let q = LassoGeometry.orientedQuad(box(100, 100, 400, angle).corners(20), angle)
        let (ox, oy) = q.corner(3) // the corner opposite the top left
        let (cx, cy) = q.corner(0)
        // Drag the top-left corner out to twice as far from the opposite corner along the diagonal.
        let m = LassoGeometry.scaleFromCorner(q, 0, ox + 2 * (cx - ox), oy + 2 * (cy - oy))
        XCTAssertEqual(2.0, m.a, accuracy: 1e-6)
        near((Double(m.x(Float(ox), Float(oy))), Double(m.y(Float(ox), Float(oy)))), ox, oy)
    }

    func testAMapMovesAllFourCornersSoATurnPreviewIsTheTurnedOutline() {
        let q = Quad.of(Box(0.0, 0.0, 100.0, 40.0)).map(Affine.rotateAbout(Double.pi / 2, 50.0, 20.0))
        near(q.corner(0), 70.0, -30.0) // top left goes to the top right of the turned box
        near(q.corner(3), 30.0, 70.0)
        near(q.centre, 50.0, 20.0)
    }
}
