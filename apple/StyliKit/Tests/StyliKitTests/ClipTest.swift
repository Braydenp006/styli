import XCTest
@testable import StyliKit

fileprivate extension PageModel {
    func stroke(_ x: Float, _ y: Float) -> String {
        add(.pen, 0xFF000000, 40, [Pt(x, y, 0, 1), Pt(x + 1000, y + 500, 10, 1)]).id
    }

    func rect(_ x: Float, _ y: Float) -> Shape { addShape { Shape($0, .rect, x, y, 2000, 1000) } }

    func boxOf(_ id: String) -> Box? {
        if let i = itemOf(id) {
            return Box(Double(i.pts.map { $0.x }.min()!), Double(i.pts.map { $0.y }.min()!), Double(i.pts.map { $0.x }.max()!), Double(i.pts.map { $0.y }.max()!))
        }
        if let s = shapeOf(id) { return Box(Double(s.x), Double(s.y), Double(s.x + s.width), Double(s.y + s.height)) }
        return nil
    }
}

final class ClipTest: XCTestCase {
    /// Boxes the way the canvas does it, enough for strokes and shapes.
    private func boxIn(_ m: PageModel) -> (String) -> Box? { { id in m.boxOf(id) } }

    func testAClipStartsAtItsTopLeftCornerAndPastesWhereAsked() {
        let m = PageModel()
        let a = m.stroke(5000, 6000)
        let clip = Clip.of("a", m, [a], boxIn(m))!
        XCTAssertEqual(1000, clip.width, accuracy: 0)
        XCTAssertEqual(0, clip.items[0].pts[0].x, accuracy: 0)
        let ids = m.paste(clip, 100, 200)
        XCTAssertEqual(1, ids.count)
        let copies = m.items.filter { ids.contains($0.id) }
        XCTAssertEqual(1, copies.count)
        let copy = copies[0]
        XCTAssertEqual(100, copy.pts[0].x, accuracy: 0)
        XCTAssertEqual(700, copy.pts[1].y, accuracy: 0)
        XCTAssertEqual(2, m.items.count) // the original stays
    }

    func testEveryPasteGetsNewIdsAndIsOneUndoStep() {
        let m = PageModel()
        let clip = Clip.of("a", m, [m.stroke(0, 0), m.rect(0, 0).id], boxIn(m))!
        let first = m.paste(clip, 0, 0)
        let second = m.paste(clip, 0, 0)
        XCTAssertTrue(first.intersection(second).isEmpty)
        XCTAssertEqual(6, m.order.count)
        XCTAssertEqual(6, Set(m.order).count)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(4, m.order.count)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(2, m.order.count)
    }

    func testLayersKeepTheClipsOrder() {
        let m = PageModel()
        let s = m.rect(0, 0).id
        let a = m.stroke(0, 0)
        let clip = Clip.of("a", m, [s, a], boxIn(m))!
        let ids = m.paste(clip, 0, 0)
        let top = Array(m.order.suffix(2))
        XCTAssertEqual(ids, Set(top))
        XCTAssertNotNil(m.shapeOf(top[0])) // the shape was under the stroke
        XCTAssertNotNil(m.itemOf(top[1]))
    }

    func testAConnectorFollowsTheCopiedShapesAndFreesEndsOnShapesLeftOut() {
        let m = PageModel()
        let s1 = m.rect(0, 0)
        let s2 = m.rect(5000, 0)
        let c = m.addConnector { Connector($0, End(s1.id, End.SPOT, 0, 0, 1, 0.5), End(s2.id, End.SPOT, 0, 0, 0, 0.5)) }
        let both = Clip.of("a", m, [s1.id, s2.id, c.id], boxIn(m))!
        let ids = m.paste(both, 0, 3000)
        let copies = m.connectors.filter { ids.contains($0.id) }
        XCTAssertEqual(1, copies.count)
        let copy = copies[0]
        let newShapes = Set(m.shapes.filter { ids.contains($0.id) }.map { $0.id })
        XCTAssertTrue(copy.from.shape.map(newShapes.contains) == true && copy.to.shape.map(newShapes.contains) == true)
        XCTAssertNotEqual(c.from.shape, copy.from.shape)
        // Only one shape in the clip: the other end is free, where it was.
        let one = Clip.of("b", m, [s1.id, c.id], boxIn(m))!
        XCTAssertEqual(1, one.connectors.count)
        let free = one.connectors[0].to
        XCTAssertNil(free.shape)
        XCTAssertEqual(m.connectors[0].resolve(m.shapeOf).1.0 - s1.x, free.x, accuracy: 1)
    }

    func testEmptyOrOffPageSelectionsMakeNoClip() {
        let m = PageModel()
        XCTAssertNil(Clip.of("a", m, ["nothing"], boxIn(m)))
        XCTAssertTrue(m.paste(Clip("a", 0, 0, [], [], [], [], [], [], []), 0, 0).isEmpty)
    }

    func testTheShelfNamesRenamesAndRemoves() {
        let m = PageModel()
        let clip = Clip.of("", m, [m.stroke(0, 0)], boxIn(m))!
        let shelf = ClipShelf()
        let saved = shelf.add(clip)
        XCTAssertEqual("Clip 1", saved.name)
        shelf.rename(saved, "  Arrow  ")
        XCTAssertEqual("Arrow", shelf.clips[0].name)
        shelf.rename(shelf.clips[0], " ") // a blank name is ignored
        XCTAssertEqual("Arrow", shelf.clips[0].name)
        shelf.remove(shelf.clips[0])
        XCTAssertTrue(shelf.clips.isEmpty)
    }

    func testMovingToAnotherPageCopiesFirstThenRemoves() {
        let a = PageModel(); let b = PageModel()
        let s1 = a.rect(1000, 1000)
        let s2 = a.rect(4000, 1000)
        let c = a.addConnector { Connector($0, End(s1.id, End.SPOT, 0, 0, 1, 0.5), End(s2.id, End.SPOT, 0, 0, 0, 0.5)) }
        let sel: Set<String> = [s1.id, c.id]
        let clip = Clip.of("", a, sel, boxIn(a))!
        let ids = b.paste(clip, 200, 300)
        XCTAssertEqual(2, ids.count)
        a.delete(sel)
        XCTAssertEqual([s2.id], a.shapes.map { $0.id })
        XCTAssertEqual(1, b.shapes.count)
        XCTAssertEqual(200, b.shapes[0].x, accuracy: 0)
        XCTAssertEqual(1, b.connectors.count)
        XCTAssertNil(b.connectors[0].to.shape) // the end on the shape left behind is free
        XCTAssertNil(a.connectors.first) // the connector went with the selection
    }
}
