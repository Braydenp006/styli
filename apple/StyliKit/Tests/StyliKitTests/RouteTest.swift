import XCTest
@testable import StyliKit

fileprivate typealias P = (Float, Float)

final class RouteTest: XCTestCase {
    private let right: P = (1, 0)
    private let left: P = (-1, 0)
    private let down: P = (0, 1)
    private let up: P = (0, -1)

    private func axisAligned(_ p: [P]) -> Bool { (1..<max(1, p.count)).allSatisfy { abs(p[$0].0 - p[$0 - 1].0) < 0.01 || abs(p[$0].1 - p[$0 - 1].1) < 0.01 } }
    private func flat(_ l: [P]) -> [[Float]] { l.map { [$0.0, $0.1] } }
    private func has(_ l: [P], _ p: P) -> Bool { l.contains { $0 == p } }

    private func eq(_ e: P, _ a: P, file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(e.0, a.0, file: file, line: line); XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    func testStraightIsTheTwoEnds() {
        XCTAssertEqual(flat([(0, 0), (100, 50)]), flat(Routes.path(.straight, (0, 0), right, (100, 50), left, 300)))
    }

    func testACurveStartsAndEndsOnTheEndsAndLeavesAtRightAngles() {
        let p = Routes.path(.curve, (0, 0), right, (4000, 2000), left, 0)
        eq((0, 0), p.first!)
        XCTAssertEqual(4000, p.last!.0, accuracy: 0.01); XCTAssertEqual(2000, p.last!.1, accuracy: 0.01)
        XCTAssertTrue(p[1].0 > 0 && abs(p[1].1) < p[1].0 * 0.3) // heads off to the right
        XCTAssertEqual(49, p.count)
    }

    func testBendPushesTheMiddleSidewaysByThatMuch() {
        let flat = Routes.path(.curve, (0, 0), right, (4000, 0), left, 0)[24]
        let bent = Routes.path(.curve, (0, 0), right, (4000, 0), left, 500)[24]
        XCTAssertEqual(flat.0, bent.0, accuracy: 0.5)
        XCTAssertEqual(500, abs(bent.1 - flat.1), accuracy: 1)
    }

    func testDragTheMiddleAndTheBendComesBack() {
        let a: P = (0, 0); let b: P = (4000, 1000)
        let want: Float = 700
        let mid = Routes.path(.curve, a, right, b, left, want)[24]
        XCTAssertEqual(want, Routes.bendFor(.curve, a, right, b, left, mid), accuracy: 1)
        let e = Routes.path(.elbow, a, right, b, left, 300)
        let x = e.first { $0.0 > 1000 }!.0
        XCTAssertEqual(300, Routes.bendFor(.elbow, a, right, b, left, (x, 500)), accuracy: 1)
    }

    func testAnElbowFacingEachOtherIsAZWithRightAngles() {
        let p = Routes.path(.elbow, (0, 0), right, (4000, 1000), left, 0)
        XCTAssertTrue(axisAligned(p))
        eq((0, 0), p.first!)
        eq((4000, 1000), p.last!)
        XCTAssertEqual(4, p.count) // out and over, down, over and in (the stubs run on into the long runs)
        XCTAssertEqual(2000, p.map { $0.0 }.filter { $0 > 500 && $0 < 3500 }.first!, accuracy: 0.01) // the middle is halfway
    }

    func testAnElbowFromSideToTopIsAnL() {
        let p = Routes.path(.elbow, (0, 0), right, (3000, 3000), up, 0)
        XCTAssertTrue(axisAligned(p))
        eq((0, 0), p.first!)
        eq((3000, 3000), p.last!)
    }

    func testBothLeavingTheSameWayGoRoundBeyondBoth() {
        let p = Routes.path(.elbow, (0, 0), right, (0, 2000), right, 0)
        XCTAssertTrue(axisAligned(p))
        XCTAssertTrue(p.map { $0.0 }.max()! >= 299) // out past the stubs, not through the shapes
    }

    func testAFreeEndLeavesTowardsTheOtherOne() {
        let p = Routes.path(.elbow, (0, 0), nil, (3000, 100), nil, 0)
        XCTAssertTrue(axisAligned(p))
        XCTAssertTrue(p[1].0 > 0)
    }

    func testTheMiddleByLength() {
        eq((50, 0), Routes.middle([(0, 0), (100, 0)]))
        eq((100, 50), Routes.middle([(0, 0), (100, 0), (100, 200)]))
    }

    // ---- shapes: spots on the outline ----

    private let box = Shape("a", .rect, 0, 0, 1000, 600)

    func testNearestOutlineOfARectangle() {
        eq((0.5, 0), box.nearestOutline(500, -300)) // above: the top edge
        XCTAssertEqual(1, box.nearestOutline(1500, 300).0, accuracy: 0.001)
        let inside = box.nearestOutline(900, 300) // inside, nearest the right edge
        XCTAssertEqual(1, inside.0, accuracy: 0.001)
        XCTAssertEqual(0.5, inside.1, accuracy: 0.001)
    }

    func testNearestOutlineOfAnEllipseAndAPolygon() {
        let e = Shape("e", .ellipse, 0, 0, 1000, 1000)
        let (fx, fy) = e.nearestOutline(5000, 500)
        XCTAssertEqual(1, fx, accuracy: 0.001); XCTAssertEqual(0.5, fy, accuracy: 0.001)
        let tri = ShapePreset.triangle.make("t", 0, 0, 1000, 1000)
        let s = tri.spot(tri.nearestOutline(500, 5000).0, tri.nearestOutline(500, 5000).1)
        XCTAssertEqual(500, s.0, accuracy: 0.5); XCTAssertEqual(1000, s.1, accuracy: 0.5) // straight down: the base
    }

    func testSnapSpotsAreTheSideMiddles() {
        XCTAssertEqual(4, box.snapSpots().count)
        XCTAssertTrue(has(box.snapSpots(), (1, 0.5)))
        XCTAssertEqual(3, ShapePreset.triangle.make("t", 0, 0, 1000, 1000).snapSpots().count)
        XCTAssertTrue(has(ShapePreset.triangle.make("t", 0, 0, 1000, 1000).snapSpots(), (0.5, 1))) // middle of the base
    }

    func testOutwardPointsAwayFromTheShape() {
        eq((1, 0), box.outwardAt(1000, 300))
        eq((0, -1), box.outwardAt(500, 0))
        let tri = ShapePreset.triangle.make("t", 0, 0, 1000, 1000)
        let d = tri.outwardAt(500, 1000) // the base: straight down
        XCTAssertEqual(0, d.0, accuracy: 0.01); XCTAssertEqual(1, d.1, accuracy: 0.01)
        let turned = box.copy(angle: Float(Double.pi / 2)) // a quarter turn: its right side now faces down
        let t = turned.outwardAt(turned.spot(1, 0.5).0, turned.spot(1, 0.5).1)
        XCTAssertEqual(0, t.0, accuracy: 0.01); XCTAssertEqual(1, t.1, accuracy: 0.01)
    }

    // ---- connectors on those spots ----

    func testAnEndOnASpotKeepsItsPlaceOnTheShapeAsItMoves() {
        let c = Connector("c", End("a", End.SPOT, 0, 0, 1, 0.5), End(nil, 0, 5000, 300))
        let box = self.box
        let here = c.ends { ["a": box][$0] }
        eq((1000, 300), here.a)
        eq((1, 0), here.da!)
        let moved = box.copy(x: 200, y: 100, width: 2000)
        eq((2200, 400), c.ends { ["a": moved][$0] }.a)
    }

    func testTheOldSideAnchorsAndAutoStillWork() {
        let box = self.box
        let side = Connector("c", End("a", 2), End(nil, 0, 5000, 300)).ends { ["a": box][$0] }
        eq((1000, 300), side.a)
        let auto = Connector("c", End("a", 0), End(nil, 0, 5000, 300)).ends { ["a": box][$0] }
        XCTAssertEqual(1000, auto.a.0, accuracy: 0.01)
    }

    func testTheConnectorsPathUsesItsRouteAndShapes() {
        let box = self.box
        let c = Connector("c", End("a", End.SPOT, 0, 0, 1, 0.5), End(nil, 0, 3000, 2000), route: .elbow)
        let p = c.path { ["a": box][$0] }
        XCTAssertTrue(axisAligned(p))
        eq((1000, 300), p.first!)
        XCTAssertFalse(p.count < 3)
    }

    // ---- bend points ----

    private func passesThrough(_ path: [P], _ p: P) -> Bool {
        let it = Routes.nearestOn(path, p)
        return hypot(Double(it.0 - p.0), Double(it.1 - p.1)) < 1.0
    }

    func testAStraightRouteBendsAtItsPoints() {
        let p = Routes.path(.straight, (0, 0), nil, (3000, 0), nil, 0, [(1000, 800), (2000, -800)])
        XCTAssertEqual(flat([(0, 0), (1000, 800), (2000, -800), (3000, 0)]), flat(p))
    }

    func testACurveRunsSmoothlyThroughItsPoints() {
        let via: [P] = [(1000, 800), (2000, -800)]
        let p = Routes.path(.curve, (0, 0), right, (3000, 0), left, 0, via)
        eq((0, 0), p.first!)
        XCTAssertEqual(3000, p.last!.0, accuracy: 0.01)
        for v in via { XCTAssertTrue(passesThrough(p, v), "passes \(v)") }
        // Leaves the first end along its direction.
        XCTAssertTrue(p[1].0 > 0 && abs(p[1].1) < p[1].0)
    }

    func testAnElbowTurnsAtRightAnglesThroughItsPoints() {
        let via: [P] = [(1500, 1200)]
        let p = Routes.path(.elbow, (0, 0), right, (3000, 0), left, 0, via)
        XCTAssertTrue(axisAligned(p))
        XCTAssertTrue(has(p, via[0]), "the bend point is a corner")
        eq((0, 0), p.first!)
        eq((3000, 0), p.last!)
    }

    func testEveryBendPointOfAnElbowIsACornerNoMatterHowManyThereAre() {
        let via: [P] = [(1000, 600), (2000, 1500), (2800, 400)]
        let p = Routes.path(.elbow, (0, 0), right, (4000, 0), left, 0, via)
        XCTAssertTrue(axisAligned(p))
        for v in via { XCTAssertTrue(has(p, v), "corner at \(v)") }
        eq((4000, 0), p.last!)
    }

    func testAddingASecondPointKeepsTheFirstOnARightAngleRoute() {
        let c = connector(.elbow)
        let one = c.withPointAt(shapeOf, (2500, 900)).0
        let two = one.withPointAt(shapeOf, (4200, 2000)).0
        XCTAssertEqual(2, two.via.count)
        eq(one.via[0], two.via[0])
        let path = two.path(shapeOf)
        XCTAssertTrue(axisAligned(path))
        for v in two.via { XCTAssertTrue(has(path, v), "corner at \(v)") }
    }

    private let shapes = ["a": Shape("a", .rect, 0, 0, 1000, 600), "b": Shape("b", .rect, 5000, 2000, 1000, 600)]
    private var shapeOf: (String) -> Shape? { let s = shapes; return { s[$0] } }
    private func connector(_ route: Route) -> Connector { Connector("c", End("a", End.SPOT, 0, 0, 1, 0.5), End("b", End.SPOT, 0, 0, 0, 0.5), route: route) }

    func testAPointGoesWhereYouTapOnTheLine() {
        for route in [Route.straight, .elbow, .curve] {
            let c = connector(route)
            let before = c.path(shapeOf)
            let m = Routes.middle(before)
            let tap: P = (m.0 + 30, m.1 - 20) // a little off the line
            let (n, k) = c.withPointAt(shapeOf, tap)
            XCTAssertEqual(1, n.via.count)
            XCTAssertEqual(0, k)
            XCTAssertTrue(passesThrough(before, n.via[0]), "\(route): on the old line")
            XCTAssertTrue(hypot(Double(n.via[0].0 - tap.0), Double(n.via[0].1 - tap.1)) < 60.0, "\(route): near the tap")
        }
    }

    func testTheNewPointTakesItsPlaceInOrderAlongTheLine() {
        let c = connector(.straight) // from (1000, 300) to (5000, 2300)
        let one = c.withPointAt(shapeOf, (4000, 1800)).0 // near the far end
        let (two, k) = one.withPointAt(shapeOf, (2000, 800)) // nearer the start: goes first
        XCTAssertEqual(0, k)
        XCTAssertEqual(2, two.via.count)
        XCTAssertTrue(two.via[0].0 < two.via[1].0)
        let (three, k3) = two.withPointAt(shapeOf, (3000, 1300)) // between them
        XCTAssertEqual(1, k3)
        XCTAssertTrue(three.via[0].0 < three.via[1].0 && three.via[1].0 < three.via[2].0)
    }

    func testArcAtCountsLengthAlongTheLine() {
        let p: [P] = [(0, 0), (100, 0), (100, 100)]
        XCTAssertEqual(0, Routes.arcAt(p, (0, 0)), accuracy: 0.01)
        XCTAssertEqual(150, Routes.arcAt(p, (100, 50)), accuracy: 0.01)
        XCTAssertEqual(200, Routes.arcAt(p, (100, 100)), accuracy: 0.01)
    }

    func testAPointComesOffAgain() {
        let (two, _) = connector(.curve).withPointAt(shapeOf, (2000, 800)).0.withPointAt(shapeOf, (4000, 1800))
        XCTAssertEqual(2, two.via.count)
        let one = two.withoutPoint(0)
        XCTAssertEqual(flat([two.via[1]]), flat(one.via))
        XCTAssertTrue(one.withoutPoint(0).via.isEmpty)
    }

    // ---- snapping ----

    func testAPointLinesUpWithItsNeighboursWithinReach() {
        let others: [P] = [(0, 0), (3000, 1000)]
        eq((3000, 40), (Routes.snapPoint((2980, 40), others, 50).0, 40)) // x pulled in
        eq((0, 1000), Routes.snapPoint((30, 990), others, 50)) // both
        eq((1500, 500), Routes.snapPoint((1500, 500), others, 50)) // far from both: left alone
    }

    func testAnElbowsBendSnapsToCentreOrToAnEnd() {
        let a: P = (0, 0); let b: P = (4000, 1000)
        XCTAssertEqual(0, Routes.snappedBend(.elbow, a, right, b, left, 20, 40).0, accuracy: 0.01) // back to the middle
        XCTAssertEqual(300, Routes.snappedBend(.elbow, a, right, b, left, 300, 40).0, accuracy: 0.01) // far from a snap: as dragged
        XCTAssertEqual(-2000, Routes.snappedBend(.elbow, a, right, b, left, -1985, 40).0, accuracy: 0.01) // in line with the first end (x = 0)
        XCTAssertEqual(123, Routes.snappedBend(.curve, a, right, b, left, 123, 40).0, accuracy: 0) // other routes untouched
    }

    func testSnapsSayWhatTheyLinedUpWith() {
        let sn = Routes.snapPointWith((2980, 40), [(0, 0), (3000, 1000)], 50)
        eq((3000, 1000), sn.xFrom!)
        eq((0, 0), sn.yFrom!)
        eq((3000, 0), sn.p)
        XCTAssertNil(Routes.snapPointWith((1500, 500), [(0, 0)], 50).xFrom)
        XCTAssertEqual(0, Routes.snappedBend(.elbow, (0, 0), right, (4000, 1000), left, 20, 40).0, accuracy: 0.01)
        XCTAssertEqual(2000, Routes.snappedBend(.elbow, (0, 0), right, (4000, 1000), left, 20, 40).1!, accuracy: 0.01) // the centre line
        XCTAssertNil(Routes.snappedBend(.elbow, (0, 0), right, (4000, 1000), left, 300, 40).1)
    }
}
