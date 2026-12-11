import XCTest
@testable import StyliKit

fileprivate extension PageModel {
    func stroke(_ y: Float = 0) -> String { add(.pen, 0xFF000000, 40, [Pt(0, y, 0, 1), Pt(1000, y, 10, 1)]).id }
}

final class LayersTest: XCTestCase {
    func testNewThingsGoOnTopButTablesGoToTheBottom() {
        let m = PageModel()
        let a = m.stroke()
        let t = m.addText(0, 0, 1000, 100, "hi")
        let table = m.addTable(0, 0, 3000, 1000, 2, 2)!
        let b = m.stroke()
        XCTAssertEqual([table.id, a, t.id, b], m.order)
    }

    func testToFrontAndToBackKeepTheOrderAmongThemselves() {
        let m = PageModel()
        let l = (0..<4).map { m.stroke(Float($0) * 100) }
        let (a, b, c, d) = (l[0], l[1], l[2], l[3])
        XCTAssertTrue(m.arrange([a, c], .front))
        XCTAssertEqual([b, d, a, c], m.order)
        XCTAssertTrue(m.arrange([d, c], .back))
        XCTAssertEqual([d, c, b, a], m.order)
        XCTAssertFalse(m.arrange([d], .back)) // already there
    }

    func testOneStepPassesOnlyWhatOverlaps() {
        let m = PageModel()
        let l = (0..<3).map { _ in m.stroke() }
        let (a, b, c) = (l[0], l[1], l[2])
        let away = [a: Box(0.0, 0.0, 10.0, 10.0), b: Box(500.0, 500.0, 510.0, 510.0), c: Box(5.0, 5.0, 20.0, 20.0)]
        XCTAssertTrue(m.arrange([a], .forward) { away[$0] }) // b is elsewhere, so a goes past c
        XCTAssertEqual([b, c, a], m.order)
        XCTAssertTrue(m.arrange([a], .backward) { away[$0] })
        XCTAssertEqual([b, a, c], m.order)
        XCTAssertFalse(m.arrange([c], .forward) { away[$0] }) // nothing above it
    }

    func testUndoAndRedoBringTheOrderBack() {
        let m = PageModel()
        let l = (0..<2).map { _ in m.stroke() }
        let (a, b) = (l[0], l[1])
        m.arrange([a], .front)
        XCTAssertEqual([b, a], m.order)
        m.undo()
        XCTAssertEqual([a, b], m.order)
        m.redo()
        XCTAssertEqual([b, a], m.order)
    }

    func testPartsOfAnErasedStrokeKeepItsLayer() {
        let m = PageModel()
        let a = m.stroke(3000)
        let long = m.add(.pen, 0xFF000000, 40, (0...10).map { Pt(Float($0) * 100, 0, $0 * 10, 1) }).id
        let c = m.stroke(5000)
        m.erase(500, 0, 10, partial: true)
        m.endErase()
        XCTAssertEqual(4, m.order.count)
        XCTAssertEqual(a, m.order[0]) // the pieces sit where the long stroke was, below c
        XCTAssertEqual(c, m.order[3])
        XCTAssertFalse(m.order.contains(long))
        m.undo()
        XCTAssertEqual([a, long, c], m.order)
    }

    func testTheLogCarriesWhatThePlainRulesWouldNotGive() {
        let m = PageModel()
        let l = (0..<2).map { _ in m.stroke() }
        let (a, b) = (l[0], l[1])
        m.log.removeAll()
        m.arrange([a], .front)
        let moves: [(String, String?)] = m.log.compactMap { if case let .zMoved(id, above) = $0 { return (id, above) } else { return nil } }
        XCTAssertEqual([Ev.zMoved(id: b, above: nil), Ev.zMoved(id: a, above: b)].count, max(moves.count, 2))
        // replay: [a, b] with the events applied must give [b, a]
        var replay = [a, b]
        for (id, above) in moves {
            replay.removeAll { $0 == id }
            replay.insert(id, at: above == nil ? 0 : (replay.firstIndex(of: above!) ?? -1) + 1)
        }
        XCTAssertEqual(m.order, replay)
    }

    func testAPlainDrawWritesNoLayerEvent() {
        let m = PageModel()
        _ = m.stroke(); m.addTable(0, 0, 3000, 1000, 2, 2); _ = m.stroke()
        XCTAssertFalse(m.log.contains { if case .zMoved = $0 { return true } else { return false } })
    }
}
