import XCTest
@testable import StyliKit

final class EraseAllTest: XCTestCase {
    private let ink: UInt32 = 0xFF000000

    /// One of everything, each with a line or an edge through the point (500, 500), far from the others.
    private final class Page {
        let m: PageModel
        var stroke = ""; var text = ""; var shape = ""
        var connector = ""; var table = ""; var fill = ""
        init(_ m: PageModel) { self.m = m }
    }

    private func page() -> Page {
        let m = PageModel()
        let p = Page(m)
        p.stroke = m.add(.pen, ink, 40, [Pt(0, 500, 0, 1), Pt(1000, 500, 10, 1)]).id
        p.text = m.addText(400, 400, 600, 300, "hello").id
        p.shape = m.addShape { Shape($0, .rect, 500, 300, 400, 400) }.id // its left edge passes (500, 500)
        p.connector = m.addConnector { Connector($0, End(nil, 0, 0, 500), End(nil, 0, 1000, 500)) }.id
        p.table = m.addTable(0, 0, 1000, 1000, 2, 2)!.id // its middle lines pass through (500, 500)
        p.fill = m.addFill(0x99FFEB3B, [[(400, 400), (600, 400), (600, 600), (400, 600)]])!.id
        return p
    }

    private func ids(_ m: PageModel) -> Set<String> { Set(m.order) }

    func testEverythingGoesWhenTheEraserTouchesEverything() {
        let p = page()
        XCTAssertTrue(p.m.erase(500, 500, 20, partial: false))
        p.m.endErase()
        XCTAssertTrue(p.m.order.isEmpty)
        XCTAssertTrue(p.m.items.isEmpty && p.m.texts.isEmpty && p.m.shapes.isEmpty && p.m.connectors.isEmpty && p.m.tables.isEmpty && p.m.fills.isEmpty)
    }

    func testEachFilterTakesOnlyItsOwnKind() {
        let kinds: [(EraseOnly, (Page) -> String)] = [
            (.ink, { $0.stroke }), (.textBoxes, { $0.text }), (.shapes, { $0.shape }),
            (.connectors, { $0.connector }), (.tables, { $0.table }), (.fills, { $0.fill }),
        ]
        for (only, pick) in kinds {
            let p = page()
            let target = pick(p)
            XCTAssertTrue(p.m.erase(500, 500, 20, partial: false, only: only), "\(only)")
            p.m.endErase()
            let left = ids(p.m)
            XCTAssertFalse(left.contains(target), "\(only): its own kind is gone")
            XCTAssertEqual(5, left.count, "\(only): the rest stay")
        }
    }

    func testPartOfAStrokeStillTakesTheWholeOfAnythingElse() {
        let p = page()
        p.m.erase(500, 500, 20, partial: true, only: .all)
        p.m.endErase()
        XCTAssertNil(p.m.shapeOf(p.shape)); XCTAssertNil(p.m.tableOf(p.table)); XCTAssertNil(p.m.textOf(p.text))
        XCTAssertTrue(p.m.items.count == 2) // the stroke was cut in two, not removed
    }

    func testAnUnfilledShapeIsOnlyTouchedOnItsOutlineButAFilledOneInside() {
        let m = PageModel()
        let hollow = m.addShape { Shape($0, .rect, 0, 0, 2000, 2000) }.id
        let solid = m.addShape { Shape($0, .rect, 3000, 0, 2000, 2000, fill: 0xFF00FF00) }.id
        XCTAssertFalse(m.erase(1000, 1000, 20, partial: false, only: .shapes)) // inside the hollow one: nothing
        XCTAssertTrue(m.erase(4000, 1000, 20, partial: false, only: .shapes)) // inside the filled one
        m.endErase()
        XCTAssertNotNil(m.shapeOf(hollow)); XCTAssertNil(m.shapeOf(solid))
        XCTAssertTrue(m.erase(0, 1000, 20, partial: false, only: .shapes)) // the hollow one's edge
    }

    func testErasingATableLeavesWhatIsWrittenInIt() {
        let m = PageModel()
        let table = m.addTable(0, 0, 2000, 2000, 2, 2)!.id
        let writing = m.add(.pen, ink, 40, [Pt(200, 300, 0, 1), Pt(600, 300, 5, 1)]).id
        XCTAssertTrue(m.erase(0, 1000, 20, partial: false, only: .tables)) // on the table's edge
        m.endErase()
        XCTAssertNil(m.tableOf(table)); XCTAssertNotNil(m.itemOf(writing))
    }

    func testAConnectorLeftBehindKeepsItsEndWhereItWas() {
        let m = PageModel()
        let a = m.addShape { Shape($0, .rect, 0, 0, 1000, 1000) }.id
        let b = m.addShape { Shape($0, .rect, 3000, 0, 1000, 1000) }.id
        let c = m.addConnector { Connector($0, End(a, End.SPOT, 0, 0, 1, 0.5), End(b, End.SPOT, 0, 0, 0, 0.5)) }.id
        XCTAssertTrue(m.erase(0, 500, 20, partial: false, only: .shapes)) // a's left edge
        m.endErase()
        let kept = m.connectorOf(c)!
        XCTAssertNil(kept.from.shape)
        XCTAssertEqual(1000, kept.from.x, accuracy: 0.01); XCTAssertEqual(500, kept.from.y, accuracy: 0.01)
        XCTAssertEqual(b, kept.to.shape)
        XCTAssertEqual([b, c], m.order)
    }

    func testOneDragIsOneUndoStepForEverythingItTook() {
        let p = page()
        let order = p.m.order
        p.m.erase(500, 500, 20, partial: false)
        p.m.erase(800, 500, 20, partial: false) // a second point of the same drag
        p.m.endErase()
        XCTAssertTrue(p.m.order.isEmpty)
        XCTAssertTrue(p.m.undo())
        XCTAssertEqual(order, p.m.order)
        XCTAssertEqual(6, p.m.items.count + p.m.texts.count + p.m.shapes.count + p.m.connectors.count + p.m.tables.count + p.m.fills.count)
        XCTAssertTrue(p.m.redo())
        XCTAssertTrue(p.m.order.isEmpty)
    }

    func testTheLogSaysWhatWasRemoved() {
        let p = page()
        p.m.log.removeAll()
        p.m.erase(500, 500, 20, partial: false)
        p.m.endErase()
        let log = p.m.log
        func any(_ f: (Ev) -> Bool) -> Bool { log.contains(where: f) }
        XCTAssertTrue(any { if case .erased = $0 { return true }; return false } && any { if case .textRemoved = $0 { return true }; return false } && any { if case .shapeRemoved = $0 { return true }; return false })
        XCTAssertTrue(any { if case .connectorRemoved = $0 { return true }; return false } && any { if case .tableRemoved = $0 { return true }; return false } && any { if case .fillRemoved = $0 { return true }; return false })
    }

    func testMissingEverythingChangesNothing() {
        let p = page()
        XCTAssertFalse(p.m.erase(5000, 5000, 20, partial: false))
        p.m.endErase()
        XCTAssertEqual(6, p.m.order.count)
    }
}
