import XCTest
@testable import StyliKit

/// Java's Math.toRadians.
fileprivate func toRadians(_ deg: Double) -> Double { deg * 0.017453292519943295 }

final class LassoTest: XCTestCase {
    private func stroke(_ x: Float, _ y: Float, _ n: Int = 5) -> [Pt] { (0..<n).map { Pt(x + Float($0) * 10, y, $0 * 10, 1) } }
    private let square: [Float] = [0, 0, 100, 0, 100, 100, 0, 100]

    func testPolygonInsideAndOutside() {
        XCTAssertTrue(LassoGeometry.contains(square, 50, 50))
        XCTAssertFalse(LassoGeometry.contains(square, 150, 50))
        XCTAssertFalse(LassoGeometry.contains(square, 50, -1))
        // A concave "C" shape: the notch is outside.
        let c: [Float] = [0, 0, 100, 0, 100, 30, 30, 30, 30, 70, 100, 70, 100, 100, 0, 100]
        XCTAssertTrue(LassoGeometry.contains(c, 10, 50))
        XCTAssertFalse(LassoGeometry.contains(c, 60, 50))
    }

    private func line(_ x0: Float, _ y0: Float, _ x1: Float, _ y1: Float) -> [Pt] { [Pt(x0, y0, 0, 1), Pt(x1, y1, 10, 1)] }

    func testMoreThanHalfOfTheLengthMustBeInside() {
        let m = PageModel()
        let inside = m.add(.pen, 0, 40, stroke(10, 50))       // x 10..50, all inside
        let half = m.add(.pen, 0, 40, line(50, 50, 150, 50)) // exactly half in: not more than half
        let out = m.add(.pen, 0, 40, stroke(200, 50))
        let got = LassoGeometry.selected(m.items, square)
        XCTAssertTrue(got.contains(inside.id))
        XCTAssertFalse(got.contains(half.id), "exactly half is not more than half")
        XCTAssertFalse(got.contains(out.id))
        XCTAssertEqual(Set<String>(), LassoGeometry.selected(m.items, [0, 0, 10, 10])) // under three points
    }

    func testATwoPointLineIsJudgedByLengthNotByItsPoints() {
        let m = PageModel()
        let whole = m.add(.pen, 0, 40, line(10, 50, 90, 50))      // both ends in
        let mostly = m.add(.pen, 0, 40, line(10, 50, 140, 50))    // one end out, 90/130 = 69% in
        let barely = m.add(.pen, 0, 40, line(80, 50, 300, 50))    // one end in, 20/220 = 9% in
        let across = m.add(.pen, 0, 40, line(-1000, 50, 1000, 50)) // both ends out, 5% in
        let got = LassoGeometry.selected(m.items, square)
        XCTAssertTrue(got.contains(whole.id))
        XCTAssertTrue(got.contains(mostly.id))
        XCTAssertFalse(got.contains(barely.id))
        XCTAssertFalse(got.contains(across.id))
    }

    func testALongSparseStrokeWithItsEndsOutsideButMostlyInsideIsSelected() {
        // Three points a long way apart: the middle is in the loop and the path is mostly in it, which a count of points misses.
        let big: [Float] = [0, 0, 1000, 0, 1000, 1000, 0, 1000]
        let m = PageModel()
        let s = m.add(.pen, 0, 40, [Pt(-10, 500, 0, 1), Pt(500, 500, 5, 1), Pt(1010, 500, 9, 1)])
        XCTAssertTrue(LassoGeometry.selected(m.items, big).contains(s.id))
        XCTAssertEqual(1.0, LassoGeometry.insideShare([Pt(5, 5, 0, 1)], big), accuracy: 0.0) // a dot inside
        XCTAssertEqual(0.0, LassoGeometry.insideShare([Pt(5, 5, 0, 1)], square.map { $0 + 500 }), accuracy: 0.0)
    }

    func testBoundsAreRoundTheInkIncludingThePen() {
        let m = PageModel()
        m.add(.pen, 0, 40, stroke(10, 50))
        let b = LassoGeometry.bounds(m.items)!
        XCTAssertEqual(-10.0, b.l, accuracy: 1e-9)
        XCTAssertEqual(30.0, b.t, accuracy: 1e-9)
        XCTAssertEqual(70.0, b.r, accuracy: 1e-9)
        XCTAssertEqual(70.0, b.b, accuracy: 1e-9)
        XCTAssertNil(LassoGeometry.bounds([]))
    }

    func testAffineInverseUndoesIt() {
        let m = Affine(2.0, 0.3, -0.1, 1.5, 40.0, -7.0)
        let p = Pt(12, 34, 0, 1)
        let back = m.inverse().apply(m.apply(p))
        XCTAssertEqual(12, back.x, accuracy: 0.001)
        XCTAssertEqual(34, back.y, accuracy: 0.001)
    }

    func testResizingByACornerKeepsTheOppositeCornerAndTheShape() {
        let box = Box(0.0, 0.0, 100.0, 50.0)
        // Pull the bottom right corner (3) to twice the distance along the diagonal.
        let m = LassoGeometry.scaleFromCorner(box, 3, 200.0, 100.0)
        XCTAssertEqual(0, m.x(0, 0), accuracy: 1e-4)
        XCTAssertEqual(0, m.y(0, 0), accuracy: 1e-4)
        XCTAssertEqual(200, m.x(100, 50), accuracy: 1e-3)
        XCTAssertEqual(100, m.y(100, 50), accuracy: 1e-3)
        // Pulling the top left corner (0) keeps the bottom right one fixed.
        let n = LassoGeometry.scaleFromCorner(box, 0, 50.0, 25.0)
        XCTAssertEqual(100, n.x(100, 50), accuracy: 1e-3)
        XCTAssertEqual(50, n.y(100, 50), accuracy: 1e-3)
        XCTAssertEqual(50, n.x(0, 0), accuracy: 1e-3)
    }

    func testResizeStaysInRangeAndSurvivesAFlatBox() {
        let box = Box(0.0, 0.0, 100.0, 50.0)
        XCTAssertEqual(0.05, LassoGeometry.scaleFromCorner(box, 3, -500.0, -500.0).a, accuracy: 1e-9) // never flips or vanishes
        XCTAssertEqual(20.0, LassoGeometry.scaleFromCorner(box, 3, 1e6, 1e6).a, accuracy: 1e-9)
        let flat = Box(0.0, 10.0, 100.0, 10.0) // a straight horizontal line
        XCTAssertEqual(2.0, LassoGeometry.scaleFromCorner(flat, 3, 200.0, 10.0).a, accuracy: 1e-9)
        XCTAssertTrue(LassoGeometry.scaleFromCorner(Box(5.0, 5.0, 5.0, 5.0), 3, 9.0, 9.0).isIdentity) // a dot
    }

    func testTransformMovesOnlyTheChosenStrokesAndKeepsTheirIds() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, stroke(0, 0))
        let b = m.add(.pen, 0, 40, stroke(0, 100))
        XCTAssertTrue(m.transform([a.id], Affine.translate(100.0, 50.0)))
        XCTAssertEqual([a.id, b.id], m.items.map { $0.id })
        XCTAssertEqual(100, m.items[0].pts[0].x, accuracy: 0)
        XCTAssertEqual(50, m.items[0].pts[0].y, accuracy: 0)
        XCTAssertTrue(b === m.items[1])
        XCTAssertEqual(40, m.items[0].width) // the pen does not get wider
        XCTAssertFalse(m.transform([a.id], Affine.IDENTITY))
        XCTAssertFalse(m.transform(["nope"], Affine.translate(1.0, 1.0)))
    }

    func testTransformUndoRedoGivesTheOldPointsBackExactly() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, stroke(0, 0))
        m.transform([a.id], Affine.scaleAbout(1.7, 3.0, 4.0))
        XCTAssertTrue(m.undo())
        XCTAssertTrue(a === m.items[0]) // the very same stroke, so no rounding drift from undo
        XCTAssertTrue(m.redo())
        XCTAssertEqual(a.pts[4].x * 1.7 + Float(3.0 - 1.7 * 3.0), m.items[0].pts[4].x, accuracy: 1e-3)
    }

    func testDeleteIsOneUndoStepAndAnEraseInTheLog() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, stroke(0, 0))
        let b = m.add(.pen, 0, 40, stroke(0, 100))
        m.log.removeAll()
        XCTAssertTrue(m.delete([a.id, b.id]))
        XCTAssertEqual(0, m.items.count)
        XCTAssertEqual(Set([a.id, b.id]), Set(m.log.compactMap { if case let .erased(id) = $0 { return id } else { return nil } }))
        XCTAssertTrue(m.undo())
        XCTAssertEqual([a.id, b.id], m.items.map { $0.id })
        XCTAssertFalse(m.delete(["nope"]))
    }

    /// Plays the log's stroke events back, in order of first appearance (Kotlin's LinkedHashMap).
    private func replay(_ log: [Ev]) -> (keys: [String], map: [String: Item]) {
        var keys: [String] = []
        var map: [String: Item] = [:]
        for e in log {
            switch e {
            case .added(let item):
                if map[item.id] == nil { keys.append(item.id) }
                map[item.id] = item
            case .erased(let id):
                if map.removeValue(forKey: id) != nil { keys.removeAll { $0 == id } }
            case .transformed(let ids, let t):
                for id in ids { if let it = map[id] { map[id] = Item(it.id, it.tool, it.color, it.width, it.pts.map(t.apply)) } }
            default: break
            }
        }
        return (keys, map)
    }

    func testTheLogReplaysToTheSameStrokesAfterMovesDeletesAndUndos() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, stroke(0, 0))
        let b = m.add(.pen, 0, 40, stroke(0, 100))
        m.transform([a.id, b.id], Affine.translate(30.0, 10.0))
        m.transform([a.id], Affine.scaleAbout(2.0, 0.0, 0.0))
        m.undo()
        m.delete([b.id])
        m.undo()
        m.undo()
        m.redo()
        let replay = replay(m.log)
        XCTAssertEqual(m.items.map { $0.id }, replay.keys)
        for it in m.items {
            let r = replay.map[it.id]!
            for k in it.pts.indices {
                XCTAssertEqual(it.pts[k].x, r.pts[k].x, accuracy: 0.01)
                XCTAssertEqual(it.pts[k].y, r.pts[k].y, accuracy: 0.01)
            }
        }
    }

    func testRotatingAQuarterTurnClockwiseOnScreen() {
        // y points down, so a clockwise quarter turn about (10, 10) takes the point to its right to the one below.
        let m = Affine.rotateAbout(Double.pi / 2, 10.0, 10.0)
        XCTAssertEqual(10, m.x(20, 10), accuracy: 1e-4)
        XCTAssertEqual(20, m.y(20, 10), accuracy: 1e-4)
        XCTAssertEqual(10, m.x(10, 10), accuracy: 1e-4) // the centre stays
        XCTAssertEqual(10, m.y(10, 10), accuracy: 1e-4)
        let back = m.inverse().apply(m.apply(Pt(3, 4, 0, 1)))
        XCTAssertEqual(3, back.x, accuracy: 1e-3)
        XCTAssertEqual(4, back.y, accuracy: 1e-3)
    }

    func testTurnIsTheAngleBetweenTwoPointersAndWrapsTheShortWay() {
        XCTAssertEqual(Double.pi / 2, LassoGeometry.turn(0.0, 0.0, 10.0, 0.0, 0.0, 10.0), accuracy: 1e-9)
        // From just above the negative x axis to just below it is a small turn, not almost a full circle.
        let t = LassoGeometry.turn(0.0, 0.0, -10.0, -1.0, -10.0, 1.0)
        XCTAssertTrue(abs(t) < 0.3)
    }

    func testSnapJumpsOntoFifteenDegreeStepsOnlyWhenClose() {
        XCTAssertEqual(0.0, LassoGeometry.snap(toRadians(2.0)), accuracy: 1e-9)
        XCTAssertEqual(toRadians(90.0), LassoGeometry.snap(toRadians(88.0)), accuracy: 1e-9)
        XCTAssertEqual(toRadians(-45.0), LassoGeometry.snap(toRadians(-47.5)), accuracy: 1e-9)
        XCTAssertEqual(toRadians(7.5), LassoGeometry.snap(toRadians(7.5)), accuracy: 1e-9) // halfway between two steps: left alone
    }

    func testRotatedStrokesUndoExactlyAndTheLogReplays() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, stroke(0, 0))
        m.transform([a.id], Affine.rotateAbout(toRadians(30.0), 20.0, 0.0))
        let replay = replay(m.log)
        XCTAssertEqual(m.items[0].pts[4].x, replay.map[a.id]!.pts[4].x, accuracy: 0.01)
        XCTAssertEqual(m.items[0].pts[4].y, replay.map[a.id]!.pts[4].y, accuracy: 0.01)
        XCTAssertTrue(m.undo())
        XCTAssertTrue(a === m.items[0])
    }
}
