import XCTest
@testable import StyliKit

final class ShapeTest: XCTestCase {
    private func rect(_ angle: Float = 0) -> Shape { Shape("r", .rect, 1000, 1000, 2000, 1000, angle: angle) }
    private func ellipse() -> Shape { Shape("e", .ellipse, 0, 0, 2000, 1000) }
    private func poly(_ p: ShapePreset) -> Shape { p.make("p", 0, 0, 1000, 1000) }

    func testContainsFollowsTheKind() {
        XCTAssertTrue(rect().contains(1500, 1500))
        XCTAssertFalse(rect().contains(500, 1500))
        XCTAssertTrue(ellipse().contains(1000, 500)) // the middle
        XCTAssertFalse(ellipse().contains(50, 50)) // a corner of the box is outside an ellipse
        XCTAssertTrue(poly(.triangle).contains(500, 800))
        XCTAssertFalse(poly(.triangle).contains(50, 100)) // beside the top point
        XCTAssertTrue(poly(.star).contains(500, 520)) // the star's middle is inside
    }

    func testATurnedShapeIsHitWhereItIs() {
        let q = rect(Float(Double.pi / 2)) // a quarter turn clockwise about (1000, 1000): the box now hangs below-left
        XCTAssertTrue(q.contains(500, 2000))
        XCTAssertFalse(q.contains(2000, 1500)) // where it was before the turn
        let (cx, cy) = q.center
        XCTAssertEqual(500, cx, accuracy: 0.01)
        XCTAssertEqual(2000, cy, accuracy: 0.01)
    }

    func testOutlineTowardGivesTheEdgeAlongTheLineFromTheCentre() {
        let r = rect() // centre (2000, 1500), half 1000 by 500
        let right = r.outlineToward(9000, 1500)
        XCTAssertEqual(3000, right.0, accuracy: 0.01); XCTAssertEqual(1500, right.1, accuracy: 0.01)
        let diag = r.outlineToward(2000 + 1000, 1500 + 1000) // steeper than the box: leaves through the bottom
        XCTAssertEqual(2500, diag.0, accuracy: 0.01); XCTAssertEqual(2000, diag.1, accuracy: 0.01)
        let e = ellipse().outlineToward(5000, 500)
        XCTAssertEqual(2000, e.0, accuracy: 0.01)
        let tri = poly(.triangle).outlineToward(500, -5000) // straight up: the top point
        XCTAssertEqual(500, tri.0, accuracy: 0.5); XCTAssertEqual(0, tri.1, accuracy: 0.5)
        XCTAssertTrue(r.center == r.outlineToward(2000, 1500)) // aimed at the centre: stays there
    }

    func testAStarsOutlineIsTheFarthestCrossing() {
        let s = poly(.star)
        let up = s.outlineToward(500, -9000)
        XCTAssertEqual(0, up.1, accuracy: 1) // the tip, not the notch behind it
    }

    func testSidesAndAnchors() {
        let r = rect()
        XCTAssertTrue((2000, 1000) == r.sideMiddle(1))
        XCTAssertTrue((3000, 1500) == r.sideMiddle(2))
        XCTAssertNil(r.anchorPoint(0))
        let a = r.anchorPoint(4)!
        XCTAssertEqual(1000, a.0, accuracy: 0.01); XCTAssertEqual(1500, a.1, accuracy: 0.01)
    }

    func testEveryPresetIsAUsableShape() {
        for p in ShapePreset.allCases {
            let s = p.make("x", 0, 0, 1000, 1000)
            XCTAssertEqual(p.kind, s.kind)
            if p.kind == .polygon {
                XCTAssertTrue(s.vertices.count >= 3, "\(p)")
                XCTAssertTrue(s.vertices.allSatisfy { (0...1).contains($0.0) && (0...1).contains($0.1) }, "\(p)")
                XCTAssertEqual(0, s.vertices.map { $0.0 }.min()!, accuracy: 0.001, "\(p) fills the box")
                XCTAssertEqual(1, s.vertices.map { $0.1 }.max()!, accuracy: 0.001, "\(p) fills the box")
                XCTAssertTrue(s.contains(500, 500) || p == .star, "\(p) centre")
            }
        }
        XCTAssertTrue(ShapePreset.rounded.make("x", 0, 0, 1000, 500).corner > 0)
        XCTAssertEqual(0, ShapePreset.rectangle.make("x", 0, 0, 1000, 500).corner, accuracy: 0)
    }

    func testFillsAreEvenOdd() {
        let outer: [(Float, Float)] = [(0, 0), (100, 0), (100, 100), (0, 100)]
        let hole: [(Float, Float)] = [(40, 40), (60, 40), (60, 60), (40, 60)]
        let f = Fill("f", 0xFF00FF00, [outer, hole])
        XCTAssertTrue(f.contains(10, 10))
        XCTAssertFalse(f.contains(50, 50))
        XCTAssertFalse(f.contains(200, 50))
        XCTAssertNotNil(f.box())
        XCTAssertEqual(100.0, f.box()!.r, accuracy: 0.0)
        let moved = f.map(Affine.translate(10.0, 0.0))
        XCTAssertTrue(moved.contains(105, 10))
        XCTAssertEqual(f.id, moved.id)
    }

    func testTheLassoTakesShapesMoreThanHalfInside() {
        let a = Shape("a", .rect, 0, 0, 1000, 1000)
        let b = Shape("b", .rect, 5000, 0, 1000, 1000)
        let c = Shape("c", .rect, 800, 0, 1000, 1000) // about 20% inside the loop
        let loop: [Float] = [-100, -100, 1000, -100, 1000, 1100, -100, 1100]
        XCTAssertEqual(["a"], LassoGeometry.selectedShapes([a, b, c], loop))
        XCTAssertTrue(LassoGeometry.selectedShapes([a], [0, 0, 10, 10]).isEmpty) // not a loop
    }

    func testTheLassoTakesFillsMoreThanHalfInside() {
        let sq: [(Float, Float)] = [(0, 0), (1000, 0), (1000, 1000), (0, 1000)]
        let a = Fill("a", 1, [sq])
        let b = Fill("b", 1, [sq.map { ($0.0 + 5000, $0.1) }])
        let loop: [Float] = [-100, -100, 1100, -100, 1100, 1100, -100, 1100]
        XCTAssertEqual(["a"], LassoGeometry.selectedFills([a, b], loop))
    }
}
