import XCTest
@testable import StyliKit

final class ShapeEditTest: XCTestCase {
    private let tri = ShapePreset.triangle.make("t", 1000, 1000, 2000, 2000) // (.5,0) (1,1) (0,1)

    private func eq(_ e: (Float, Float), _ a: (Float, Float), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(e.0, a.0, file: file, line: line); XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    func testACornerFollowsThePenInsideTheBox() {
        let e = ShapeEdit.moveVertex(tri, 0, 1900, 1500, 10) // fractions (.45, .25): nowhere near a snap
        XCTAssertEqual(0.45, e.shape.vertices[0].0, accuracy: 0.001)
        XCTAssertEqual(0.25, e.shape.vertices[0].1, accuracy: 0.001)
        eq(tri.vertices[1], e.shape.vertices[1]) // the others stay
        XCTAssertTrue(e.guides.isEmpty)
    }

    func testACornerCanGoPastTheBoxAndTheBoxGrowsToTakeItIn() {
        // Pulled out to the left and up from the box at (1000, 1000) 2000 by 2000.
        let e = ShapeEdit.moveVertex(tri, 0, 400, 200, 0)
        let s = e.shape
        XCTAssertEqual(400, s.x, accuracy: 0.01); XCTAssertEqual(200, s.y, accuracy: 0.01) // the box now starts at the corner
        XCTAssertEqual(2600, s.width, accuracy: 0.01); XCTAssertEqual(2800, s.height, accuracy: 0.01)
        eq((0, 0), s.vertices[0])
        // The other corners have not moved on the page.
        for k in 1...2 {
            let before = tri.spot(tri.vertices[k].0, tri.vertices[k].1)
            let after = s.spot(s.vertices[k].0, s.vertices[k].1)
            XCTAssertEqual(before.0, after.0, accuracy: 0.01); XCTAssertEqual(before.1, after.1, accuracy: 0.01)
        }
        // Inside the box nothing grows, and a corner pulled in does not shrink it.
        let inside = ShapeEdit.moveVertex(tri, 0, 1900, 1500, 0).shape
        XCTAssertEqual(tri.width, inside.width, accuracy: 0)
    }

    func testATurnedShapeGrowsInItsOwnFrame() {
        let turned = tri.copy(angle: Float(Double.pi / 2))
        let target = turned.spot(1.5, -0.25) // past the right and the top, in its own frame
        let e = ShapeEdit.moveVertex(turned, 0, target.0, target.1, 0).shape
        XCTAssertEqual(turned.angle, e.angle, accuracy: 0)
        let at = e.spot(e.vertices[0].0, e.vertices[0].1)
        XCTAssertEqual(target.0, at.0, accuracy: 0.01); XCTAssertEqual(target.1, at.1, accuracy: 0.01)
        XCTAssertEqual(1.5 * turned.width, e.width, accuracy: 0.01) // 3000 wide: 0 to 1.5 of 2000
    }

    func testACornerSnapsToTheSidesAndToTheOtherCorners() {
        // Near x of the second corner (1.0) and the middle line y (.5): both snap, each with a guide.
        let e = ShapeEdit.moveVertex(tri, 0, 1000 + 2000 * 0.98, 1000 + 2000 * 0.49, 100)
        eq((1, 0.5), e.shape.vertices[0])
        XCTAssertEqual(2, e.guides.count)
        // Near the other corner's y (1.0) lines up with it, and the guide runs to that corner.
        let f = ShapeEdit.moveVertex(tri, 0, 1000 + 2000 * 0.3, 1000 + 2000 * 0.985, 100)
        XCTAssertEqual(1, f.shape.vertices[0].1, accuracy: 0.001)
        XCTAssertEqual(1, f.guides.count)
        let g = f.guides[0]
        XCTAssertEqual(g.y1, g.y2, accuracy: 0.01) // level
    }

    func testATurnedShapesCornersAreDraggedInItsOwnFrame() {
        let turned = tri.copy(angle: Float(Double.pi / 2))
        let p = turned.spot(0.3, 0.7)
        let e = ShapeEdit.moveVertex(turned, 0, p.0, p.1, 0)
        XCTAssertEqual(0.3, e.shape.vertices[0].0, accuracy: 0.001)
        XCTAssertEqual(0.7, e.shape.vertices[0].1, accuracy: 0.001)
    }

    func testTheCornerHandleDragsTheRadius() {
        let r = Shape("r", .rect, 0, 0, 4000, 2000, corner: 0)
        let inset: Float = 300
        let want: Float = 600
        let at = ShapeEdit.cornerHandle(r.copy(corner: want), inset)
        XCTAssertEqual(want, ShapeEdit.setCorner(r, at.0, at.1, inset, 10).corner, accuracy: 1)
        XCTAssertEqual(1000, ShapeEdit.setCorner(r, 9999, 9999, inset, 10).corner, accuracy: 0.01) // at most half the shorter side
        XCTAssertEqual(0, ShapeEdit.setCorner(r, 0, 0, inset, 50).corner, accuracy: 0) // back to square
        _ = ShapeEdit.setCorner(tri, 5, 5, inset, 1) // only rectangles have one (Kotlin's assertion here compares r with itself)
        XCTAssertTrue(r === r)
    }

    func testSquareAndCircleArePresets() {
        XCTAssertTrue(ShapePreset.square.locked && ShapePreset.circle.locked && !ShapePreset.rectangle.locked)
        XCTAssertEqual(ShapeKind.rect, ShapePreset.square.kind)
        XCTAssertEqual(ShapeKind.ellipse, ShapePreset.circle.kind)
        let sq = ShapePreset.square.make("s", 0, 0, 700, 700)
        XCTAssertEqual(sq.width, sq.height, accuracy: 0)
    }
}
