import XCTest
@testable import StyliKit

final class LineTest: XCTestCase {
    private func end(_ x: Float, _ y: Float) -> (Float, Float) { LineGeometry.end(100, 100, x, y) }

    private func assertPair(_ a: (Float, Float), _ b: (Float, Float), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(a.0, b.0, file: file, line: line)
        XCTAssertEqual(a.1, b.1, file: file, line: line)
    }

    func testNearlyFlatSnapsFlatInBothDirections() {
        assertPair((100, 100), end(100, 100)) // a zero-length line stays put
        assertPair((500, 100), end(500, 110)) // about 1.4 degrees
        assertPair((-300, 100), end(-300, 90)) // pointing left
    }

    func testNearlyUprightSnapsUprightUpAndDown() {
        assertPair((100, 600), end(110, 600))
        assertPair((100, -400), end(90, -400))
    }

    func testAnythingElseIsLeftAlone() {
        assertPair((500, 200), end(500, 200)) // about 14 degrees
        assertPair((300, 300), end(300, 300)) // 45
        assertPair((500, 130), end(500, 130)) // about 4 degrees: outside 3
    }

    func testATapIsNotALine() {
        XCTAssertNil(LineGeometry.points(0, 0, 3, 4, 20))
        let p = LineGeometry.points(0, 0, 300, 400, 120)!
        XCTAssertEqual(2, p.count)
        XCTAssertEqual(500, hypotf(p[1].x - p[0].x, p[1].y - p[0].y), accuracy: 1e-3)
        XCTAssertEqual(120, p[1].t)
        XCTAssertNotNil(p)
    }

    func testAngleIsCounterclockwiseFromRight() {
        XCTAssertEqual(0.0, LineGeometry.angleDeg(0, 0, 100, 0), accuracy: 0.001) // right
        XCTAssertEqual(90.0, LineGeometry.angleDeg(0, 0, 0, -100), accuracy: 0.001) // up (the page's y grows downward)
        XCTAssertEqual(180.0, LineGeometry.angleDeg(0, 0, -100, 0), accuracy: 0.001)
        XCTAssertEqual(270.0, LineGeometry.angleDeg(0, 0, 0, 100), accuracy: 0.001) // down
        XCTAssertEqual(45.0, LineGeometry.angleDeg(10, 10, 110, -90), accuracy: 0.001)
        XCTAssertEqual(315.0, LineGeometry.angleDeg(0, 0, 100, 100), accuracy: 0.001)
        XCTAssertEqual(0.0, LineGeometry.angleDeg(5, 5, 5, 5), accuracy: 0.0) // a point
        XCTAssertEqual("37.5\u{00B0}", LineGeometry.angleLabel(37.54))
    }
}
