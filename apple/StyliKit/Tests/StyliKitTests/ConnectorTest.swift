import XCTest
@testable import StyliKit

/// Java's Math.toRadians.
fileprivate func toRadians(_ deg: Double) -> Double { deg * 0.017453292519943295 }

final class ConnectorTest: XCTestCase {
    // Two boxes side by side: a at x 0..1000, b at x 3000..4000, both y 0..1000.
    private let a = Shape("a", .rect, 0, 0, 1000, 1000)
    private let b = Shape("b", .rect, 3000, 0, 1000, 1000)
    private var all: [String: Shape] { ["a": a, "b": b] }
    private func c(_ from: End, _ to: End) -> Connector { Connector("c", from, to) }

    private func eq(_ e: (Float, Float), _ a: (Float, Float), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(e.0, a.0, file: file, line: line); XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    func testAutoEndsMeetTheOutlineOnTheLineBetweenTheCentres() {
        let all = self.all
        let (p, q) = c(End("a"), End("b")).resolve { all[$0] }
        eq((1000, 500), p)
        eq((3000, 500), q)
    }

    func testAFixedSideStaysOnThatSide() {
        let all = self.all
        let (p, q) = c(End("a", 3), End("b")).resolve { all[$0] } // a's bottom
        XCTAssertEqual(500, p.0, accuracy: 0.01); XCTAssertEqual(1000, p.1, accuracy: 0.01)
        // b's auto end looks at a's bottom middle, not a's centre
        XCTAssertEqual(3000, q.0, accuracy: 0.01)
    }

    func testAFreeEndIsWhereItWasWritten() {
        let all = self.all
        let (p, q) = c(End("a"), End(nil, 0, 5000, 500)).resolve { all[$0] }
        eq((1000, 500), p)
        eq((5000, 500), q)
    }

    func testFollowsAShapeThatMoved() {
        let moved = ["a": a, "b": b.copy(y: 4000)]
        let (_, q) = c(End("a"), End("b")).resolve { moved[$0] }
        XCTAssertEqual(4000, q.1, accuracy: 1) // the top edge of b, now far below
    }

    func testAnEndWhoseShapeIsGoneStaysPut() {
        let all = self.all
        let (p, _) = c(End("zz", 0, 77, 88), End("b")).resolve { all[$0] }
        eq((77, 88), p)
    }

    func testArrowWingsSitBackFromTheTipOnBothSides() {
        let (l, r) = Arrow.wings((100, 0), (0, 0), 100) // a head at the right end of a level line
        XCTAssertEqual(100 - 100 * Float(cos(toRadians(25.0))), l.0, accuracy: 0.01)
        XCTAssertEqual(l.0, r.0, accuracy: 0.01)
        XCTAssertEqual(-l.1, r.1, accuracy: 0.01) // mirrored
        XCTAssertEqual(abs(100 * Float(sin(toRadians(25.0)))), abs(l.1), accuracy: 0.01)
        XCTAssertEqual(300, Arrow.size(20), accuracy: 0) // never under 3 mm
        XCTAssertEqual(400, Arrow.size(80), accuracy: 0)
    }

    func testMovedShapeScalesAndTurns() {
        let m = a.moved(Affine.scaleAbout(2.0, 0.0, 0.0))
        XCTAssertEqual(2000, m.width, accuracy: 0.01)
        XCTAssertEqual(a.lineWidth, m.lineWidth, accuracy: 0)
        XCTAssertEqual(1.5, a.moved(Affine.rotateAbout(1.5, 0.0, 0.0)).angle, accuracy: 0.001)
    }

    func testNearIsInsideOrWithinReach() {
        XCTAssertEqual(true, a.near(1100, 500, 200))
        XCTAssertEqual(false, a.near(1500, 500, 200))
    }

    func testTheLassoTakesLinesMoreThanHalfInside() {
        let loop: [Float] = [-100, -100, 2000, -100, 2000, 2000, -100, 2000]
        let inside: (String, [(Float, Float)]) = ("in", [(100, 100), (900, 100)])
        let out: (String, [(Float, Float)]) = ("out", [(3000, 100), (4000, 100)])
        XCTAssertEqual(["in"], LassoGeometry.selectedLines([inside, out], loop))
        XCTAssertEqual(50, LassoGeometry.distToSegment(500, 50, (0, 0), (1000, 0)), accuracy: 0.01)
    }
}
