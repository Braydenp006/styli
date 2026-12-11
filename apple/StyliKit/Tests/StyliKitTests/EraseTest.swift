import XCTest
@testable import StyliKit

final class EraseTest: XCTestCase {
    // A straight line along y=0 from x=0 to x=1000, one point every 100 units.
    private func line() -> [Pt] { (0...10).map { Pt(Float($0) * 100, 0, $0 * 10, 1) } }

    private func count(_ log: [Ev], _ f: (Ev) -> Bool) -> Int { log.filter(f).count }
    private func isErased(_ e: Ev) -> Bool { if case .erased = e { return true } else { return false } }
    private func isAdded(_ e: Ev) -> Bool { if case .added = e { return true } else { return false } }

    func testMissLeavesTheStrokeAlone() {
        XCTAssertNil(EraseGeometry.cut(line(), 500, 300, 50))
        XCTAssertFalse(EraseGeometry.hits(line(), 500, 300, 50))
    }

    func testCutInTheMiddleGivesTwoPiecesWithEdgesOnTheDisc() {
        let r = EraseGeometry.cut(line(), 500, 0, 50)!
        XCTAssertEqual(2, r.count)
        XCTAssertEqual(450, r[0].last!.x, accuracy: 0.01)
        XCTAssertEqual(550, r[1].first!.x, accuracy: 0.01)
        XCTAssertEqual(0, r[0].first!.x, accuracy: 0)
        XCTAssertEqual(1000, r[1].last!.x, accuracy: 0)
    }

    func testCutBetweenTwoPointsStillCuts() {
        // Only two points, far apart: the disc is in the middle of the segment and touches neither.
        let two = [Pt(0, 0, 0, 1), Pt(1000, 0, 100, 1)]
        let r = EraseGeometry.cut(two, 500, 0, 50)!
        XCTAssertEqual(2, r.count)
        XCTAssertEqual(450, r[0].last!.x, accuracy: 0.01)
        XCTAssertEqual(50, (r[0].last!.t + r[1].first!.t) / 2) // times are interpolated too
    }

    func testCutAtTheStartOrEndShortensTheStroke() {
        let start = EraseGeometry.cut(line(), 0, 0, 50)!
        XCTAssertEqual(1, start.count)
        XCTAssertEqual(50, start[0].first!.x, accuracy: 0.01)
        let end = EraseGeometry.cut(line(), 1000, 0, 50)!
        XCTAssertEqual(1, end.count)
        XCTAssertEqual(950, end[0].last!.x, accuracy: 0.01)
    }

    func testCoveringEverythingLeavesNothing() {
        XCTAssertEqual([[Pt]](), EraseGeometry.cut(line(), 500, 0, 2000))
    }

    func testASingleDotIsHitOrNot() {
        let dot = [Pt(10, 10, 0, 1)]
        XCTAssertEqual([[Pt]](), EraseGeometry.cut(dot, 12, 10, 5))
        XCTAssertNil(EraseGeometry.cut(dot, 100, 10, 5))
    }

    func testALeftoverStubOfOnePointIsDropped() {
        // The disc leaves only the very first point outside: no piece of length zero.
        let r = EraseGeometry.cut(line(), 100, 0, 90)
        XCTAssertNotNil(r)
        XCTAssertTrue(!r!.contains { $0.count < 2 })
    }

    func testStrokeEraserTakesWholeStrokesThatAreTouched() {
        let m = PageModel()
        let a = m.add(.pen, 0xFF000000, 40, line())
        let b = m.add(.pen, 0xFF000000, 40, line().map { $0.copy(y: 1000) })
        XCTAssertTrue(m.erase(500, 0, 10, partial: false))
        m.endErase()
        XCTAssertEqual([b.id], m.items.map { $0.id })
        let erased = m.log.compactMap { e -> String? in if case let .erased(id) = e { return id } else { return nil } }
        XCTAssertEqual([a.id], erased)
    }

    func testPartialEraseIsOneEraseAndNewStrokes() {
        let m = PageModel()
        let a = m.add(.highlighter, 0x99FFFF00, 400, line())
        m.log.removeAll()
        m.erase(500, 0, 10, partial: true)
        m.endErase()
        XCTAssertEqual(2, m.items.count)
        XCTAssertTrue(m.items.allSatisfy { $0.tool == .highlighter && $0.width == 400 && $0.id != a.id })
        XCTAssertEqual(1, count(m.log, isErased))
        XCTAssertEqual(2, count(m.log, isAdded))
    }

    func testOneDragIsOneUndoStep() {
        let m = PageModel()
        m.add(.pen, 0xFF000000, 40, line())
        for x: Float in [200, 500, 800] { m.erase(x, 0, 10, partial: true) }
        m.endErase()
        XCTAssertEqual(4, m.items.count)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(1, m.items.count)
        XCTAssertTrue(m.redo())
        XCTAssertEqual(4, m.items.count)
        XCTAssertTrue(m.undo() && m.undo())
        XCTAssertEqual(0, m.items.count)
        XCTAssertFalse(m.undo())
    }

    func testANewActionClearsRedo() {
        let m = PageModel()
        m.add(.pen, 0, 40, line())
        m.undo()
        XCTAssertTrue(m.canRedo)
        m.add(.pen, 0, 40, line())
        XCTAssertFalse(m.canRedo)
    }

    func testUndoComesBackUnderTheOldIdAndTheLogReplaysToTheSameState() {
        let m = PageModel()
        let a = m.add(.pen, 0, 40, line())
        m.erase(500, 0, 10, partial: false)
        m.endErase()
        m.undo()
        XCTAssertEqual([a.id], m.items.map { $0.id })
        // Replaying the log from nothing gives the model's strokes (in order of first appearance, as a LinkedHashMap keeps them).
        var keys: [String] = []
        var replay: [String: Item] = [:]
        for e in m.log {
            switch e {
            case .added(let item):
                if replay[item.id] == nil { keys.append(item.id) }
                replay[item.id] = item
            case .erased(let id):
                if replay.removeValue(forKey: id) != nil { keys.removeAll { $0 == id } }
            default: break
            }
        }
        XCTAssertEqual(m.items.map { $0.id }, keys)
    }

    func testEraserMissChangesNothing() {
        let m = PageModel()
        m.add(.pen, 0, 40, line())
        XCTAssertFalse(m.erase(500, 900, 10, partial: true))
        m.endErase()
        m.undo() // undoes the add, not a phantom erase
        XCTAssertEqual(0, m.items.count)
    }

    func testFilterLeavesOtherKindsAlone() {
        let m = PageModel()
        let ink = m.add(.pen, 0xFF000000, 40, line())
        let hl = m.add(.highlighter, 0x99FFEB3B, 400, line())
        let ruled = m.add(.pen, 0xFF000000, 40, [Pt(0, 0, 0, 1), Pt(1000, 0, 10, 1)])
        // All three lie along y=0 and the eraser touches all of them.
        XCTAssertTrue(m.erase(500, 0, 10, partial: false, only: .highlights))
        m.endErase()
        XCTAssertEqual(Set([ink.id, ruled.id]), Set(m.items.map { $0.id }))
        XCTAssertTrue(m.erase(500, 0, 10, partial: false, only: .lines))
        m.endErase()
        XCTAssertEqual([ink.id], m.items.map { $0.id })
        XCTAssertFalse(m.erase(500, 0, 10, partial: false, only: .highlights))
        XCTAssertTrue(!m.items.map { $0.id }.contains(hl.id))
    }

    func testAnAutoStraightenedLineCountsAsALine() {
        let rough = (0...20).map { (i: Int) -> Pt in let y: Float = i % 2 == 0 ? 8 : -8; return Pt(Float(i) * 50, y, i * 10, 1) }
        let clean = ShapeGeometry.snap(rough)!
        XCTAssertTrue(EraseOnly.lines.matches(Item("a", .pen, 0, 40, clean)))
    }

    func testDottedStrokesAreInkAndKeepTheirStyleWhenCut() {
        let m = PageModel()
        let d = m.add(.dotted, 0xFF000000, 40, line())
        XCTAssertTrue(EraseOnly.ink.matches(d))
        XCTAssertFalse(EraseOnly.highlights.matches(d))
        XCTAssertTrue(m.erase(500, 0, 20, partial: true, only: .ink))
        m.endErase()
        XCTAssertEqual(2, m.items.count)
        XCTAssertTrue(m.items.allSatisfy { $0.tool == .dotted })
        // A dotted straight line is a line, too.
        XCTAssertTrue(EraseOnly.lines.matches(Item("x", .dotted, 0, 40, [Pt(0, 0, 0, 1), Pt(9, 0, 1, 1)])))
    }

    func testDottedSizesAndThinning() {
        XCTAssertEqual(60, Dotted.dot(40), accuracy: 0.001)
        XCTAssertEqual(140, Dotted.spacing(40), accuracy: 0.001)
        let long = (0...100).map { Pt(Float($0) * 2, 0, $0, 1) } // 2 units apart: 200 long
        let thin = Dotted.thinned(long, minGap: 15)
        XCTAssertTrue(thin.count < 30 && thin.first == long.first && thin.last == long.last)
        XCTAssertEqual(2, Dotted.thinned([long[0], long[1]]).count) // short ones are left alone
    }
}
