// Ported from TextBoxTest.kt.

import XCTest
@testable import StyliKit

fileprivate func isTransformed(_ e: Ev) -> Bool { if case .transformed = e { return true } else { return false } }
fileprivate func transformedIds(_ e: Ev) -> [String]? { if case .transformed(let ids, _) = e { return ids } else { return nil } }
fileprivate func textSetBox(_ e: Ev) -> TextBox? { if case .textSet(let b) = e { return b } else { return nil } }

final class TextBoxTest: XCTestCase {
    private func model() -> PageModel { let m = PageModel(); _ = m.addText(100, 100, 600, 40, "hello"); return m }

    private func stroke() -> [Pt] { [Pt(0, 0, 0, 1), Pt(100, 0, 10, 1)] }

    /// The boxes a reader of the log would end up with (in the order first set, as Kotlin's LinkedHashMap).
    private func replay(_ log: [Ev]) -> (keys: [String], boxes: [String: TextBox]) {
        var keys: [String] = [], out: [String: TextBox] = [:]
        for e in log {
            switch e {
            case .textSet(let b): if out[b.id] == nil { keys.append(b.id) }; out[b.id] = b
            case .textRemoved(let id): out[id] = nil; keys.removeAll { $0 == id }
            default: break
            }
        }
        return (keys, out)
    }

    func testANewBoxIsOneUndoableStepAndAnEventThatIsWholeBox() {
        let m = model()
        XCTAssertEqual(1, m.texts.count)
        let box = m.texts[0]
        XCTAssertEqual("hello", box.text)
        XCTAssertEqual(0, box.color) // no colour and no highlight until chosen
        XCTAssertEqual(0, box.highlight)
        XCTAssertEqual([Ev.textSet(box)], m.log)
        XCTAssertTrue(m.undo())
        XCTAssertTrue(m.texts.isEmpty)
        XCTAssertEqual(Ev.textRemoved(box.id), m.log.last)
        XCTAssertTrue(m.redo())
        XCTAssertEqual(1, m.texts.count)
        XCTAssertEqual(box.id, m.texts[0].id) // it comes back under its old ID
        XCTAssertEqual(box.id, textSetBox(m.log.last!)!.id)
    }

    func testTextColourAndHighlightEachChangeInOneStepAndUndoOneAtATime() {
        let m = model()
        let id = m.texts[0].id
        XCTAssertTrue(m.setText(m.texts[0].copy(text: "hello world")))
        XCTAssertTrue(m.setText(m.texts[0].copy(color: 0xFFC62828)))
        XCTAssertTrue(m.setText(m.texts[0].copy(highlight: 0x99FFEB3B)))
        do { let b = m.texts[0]; XCTAssertEqual("hello world", b.text); XCTAssertEqual(0xFFC62828, b.color); XCTAssertEqual(0x99FFEB3B, b.highlight) }
        m.undo()
        do { let b = m.texts[0]; XCTAssertEqual(0xFFC62828, b.color); XCTAssertEqual(0, b.highlight); XCTAssertEqual("hello world", b.text) }
        m.undo()
        m.undo()
        XCTAssertEqual("hello", m.texts[0].text)
        XCTAssertEqual(id, m.texts[0].id)
        XCTAssertFalse(m.setText(TextBox(String(repeating: "0", count: 32), 0, 0, 1, 1, "ghost"))) // no such box
    }

    func testMovingAndResizingScaleWidthAndFontSizeButNotTheTextOrColours() {
        let m = model()
        m.setText(m.texts[0].copy(color: 5, highlight: 6))
        XCTAssertTrue(m.transform([m.texts[0].id], Affine(2.0, 0.0, 0.0, 2.0, 10.0, 20.0)))
        do {
            let b = m.texts[0]
            XCTAssertEqual([210, 220, 1200, 80], [b.x, b.y, b.width, b.fontSize])
            XCTAssertEqual("hello", b.text); XCTAssertEqual(5, b.color); XCTAssertEqual(6, b.highlight)
        }
        XCTAssertFalse(m.log.contains(where: isTransformed), "only a box: no Transformed event, the box is written whole")
        m.undo()
        let b = m.texts[0]
        XCTAssertEqual([100, 100, 600, 40], [b.x, b.y, b.width, b.fontSize])
    }

    func testAMoveOfStrokesAndABoxListsOnlyTheStrokesInTransformed() {
        let m = model()
        let s = m.add(.pen, 0, 40, stroke())
        m.transform([s.id, m.texts[0].id], Affine(1.0, 0.0, 0.0, 1.0, 50.0, 0.0))
        let t = m.log.compactMap(transformedIds)
        XCTAssertEqual(1, t.count)
        XCTAssertEqual([s.id], t.first)
        XCTAssertEqual(150, m.texts[0].x, accuracy: 0)
        XCTAssertEqual(50, m.items[0].pts[0].x, accuracy: 0)
        m.undo() // one step undoes both
        XCTAssertEqual(100, m.texts[0].x, accuracy: 0)
        XCTAssertEqual(0, m.items[0].pts[0].x, accuracy: 0)
    }

    func testDeletingStrokesAndBoxesTogetherIsOneStepAndUndoBringsBothBack() {
        let m = model()
        let s = m.add(.pen, 0, 40, stroke())
        let box = m.texts[0]
        XCTAssertTrue(m.delete([s.id, box.id]))
        XCTAssertTrue(m.items.isEmpty && m.texts.isEmpty)
        XCTAssertTrue(m.log.contains(Ev.textRemoved(box.id)))
        m.undo()
        XCTAssertEqual([s.id], m.items.map { $0.id })
        XCTAssertEqual([box.id], m.texts.map { $0.id })
        XCTAssertFalse(m.delete(["nothing"]))
    }

    func testTheLogRebuildsTheSameBoxesAfterEditsMovesDeletesAndUndos() {
        let m = PageModel()
        let a = m.addText(0, 0, 500, 40, "a")
        let b = m.addText(900, 0, 500, 40, "b")
        m.setText(m.texts.first { $0.id == a.id }!.copy(text: "a2", color: 7))
        m.transform([b.id], Affine(1.5, 0.0, 0.0, 1.5, 3.0, 4.0))
        m.delete([a.id])
        m.undo()
        m.setText(m.texts.first { $0.id == b.id }!.copy(highlight: 9))
        m.undo(); m.undo(); m.redo()
        let got = replay(m.log)
        XCTAssertEqual(Set(m.texts.map { $0.id }), Set(got.keys))
        for t in m.texts {
            let r = got.boxes[t.id]!
            XCTAssertEqual([t.x, t.y, t.width, t.fontSize], [r.x, r.y, r.width, r.fontSize])
            XCTAssertEqual(t.text, r.text); XCTAssertEqual(t.color, r.color); XCTAssertEqual(t.highlight, r.highlight)
        }
    }

    private let square: [Float] = [0, 0, 100, 0, 100, 100, 0, 100] // the loop: 0..100 each way

    private func box(_ x: Float, _ y: Float, _ w: Float, _ angle: Float = 0) -> TextBox {
        TextBox("b\(x)\(y)", x, y, w, 40, "t", angle: angle) // "b10.010.0", as Kotlin writes the floats
    }

    func testALoopTakesTheBoxesMoreThanHalfInsideByArea() {
        let boxes: [(TextBox, Float)] = [
            (box(10, 10, 80), 30),
            (box(40, 10, 90), 30), // 60 of 90 wide inside
            (box(50, 10, 100), 30), // exactly half: not more than half
            (box(200, 10, 100), 30),
            (box(10, 50, 30), 200), // a quarter of its height inside
        ]
        let got = LassoGeometry.selectedBoxes(boxes, square)
        XCTAssertEqual([boxes[0].0.id, boxes[1].0.id], got)
        XCTAssertEqual(Set<String>(), LassoGeometry.selectedBoxes(boxes, [0, 0, 10, 10])) // under three points
    }

    func testATurnedBoxIsJudgedWhereItReallyIs() {
        // 90 degrees clockwise about (50, 0): a 80 x 20 box now stands down from there, x 30..50, y 0..80.
        let upright = box(50, 0, 80, Float(Double.pi / 2))
        XCTAssertEqual([upright.id], LassoGeometry.selectedBoxes([(upright, 20)], square))
        // The same box with no turn runs out to x = 130: only 50 of 80 inside is more than half, so shift it.
        let flat = box(50, 0, 160)
        XCTAssertEqual(Set<String>(), LassoGeometry.selectedBoxes([(flat, 20)], square)) // 50 of 160 inside
        XCTAssertTrue(upright.contains(40, 60, 20))
        XCTAssertFalse(upright.contains(60, 60, 20)) // on the other side of the turn's corner
    }

    func testABoxFrameRoundTripsAndItsCornersTurnClockwise() {
        let b = box(100, 50, 40, Float(Double.pi / 2))
        let (px, py) = b.toPage(10, 5)
        XCTAssertEqual(95, px, accuracy: 0.001) // x axis now points down the page, y axis points to -x
        XCTAssertEqual(60, py, accuracy: 0.001)
        let (lx, ly) = b.toLocal(px, py)
        XCTAssertEqual(10, lx, accuracy: 0.001); XCTAssertEqual(5, ly, accuracy: 0.001)
        let c = b.corners(20)
        XCTAssertEqual([100, 50], [c[0].0, c[0].1])
        XCTAssertEqual(80, c[2].0, accuracy: 0.001); XCTAssertEqual(90, c[2].1, accuracy: 0.001)
    }

    func testTheBoxRoundASelectionJoinsStrokesAndTextBoxes() {
        let m = PageModel()
        let s = m.add(.pen, 0, 40, [Pt(0, 0, 0, 1), Pt(100, 0, 10, 1)])
        let both = LassoGeometry.bounds([s], [Box(50.0, 200.0, 400.0, 300.0)])!
        XCTAssertEqual([-20.0, -20.0, 400.0, 300.0], [both.l, both.t, both.r, both.b]) // the stroke's box is padded, the text's is not
        let only = LassoGeometry.bounds([], [Box(50.0, 200.0, 400.0, 300.0)])!
        XCTAssertEqual([50.0, 200.0, 400.0, 300.0], [only.l, only.t, only.r, only.b])
        XCTAssertNil(LassoGeometry.bounds([]))
    }

    func testRecolouringSeveralBoxesIsOneUndoStep() {
        let m = PageModel()
        let a = m.addText(0, 0, 500, 40, "a")
        let b = m.addText(0, 100, 500, 40, "b")
        let c = m.addText(0, 200, 500, 40, "c")
        XCTAssertTrue(m.setTexts([a.copy(color: 5, highlight: 6), b.copy(color: 5, highlight: 6)]))
        XCTAssertEqual([5, 5, 0], m.texts.map { $0.color })
        XCTAssertEqual([a.id, b.id], m.log.compactMap(textSetBox).suffix(2).map { $0.id })
        m.undo()
        XCTAssertEqual([0, 0, 0], m.texts.map { $0.color })
        XCTAssertEqual(c.id, m.texts[2].id)
        XCTAssertFalse(m.setTexts([TextBox(String(repeating: "0", count: 32), 0, 0, 1, 1, "ghost")])) // none match
    }

    func testATurnMovesTheCornerAndAddsToTheAngleAndAUndoRestoresBoth() {
        let m = PageModel()
        let t = m.addText(100, 0, 400, 40, "t")
        let quarter = Affine.rotateAbout(Double.pi / 2, 0.0, 0.0) // a quarter turn clockwise about the origin
        XCTAssertTrue(m.transform([t.id], quarter))
        do {
            let b = m.texts[0]
            XCTAssertEqual(0, b.x, accuracy: 0.001); XCTAssertEqual(100, b.y, accuracy: 0.001) // (100, 0) turned about the origin
            XCTAssertEqual(Float(Double.pi) / 2, b.angle, accuracy: 0.001)
            XCTAssertEqual([400, 40], [b.width, b.fontSize]) // a turn does not scale
        }
        m.transform([m.texts[0].id], quarter)
        XCTAssertEqual(Float(Double.pi), m.texts[0].angle, accuracy: 0.001)
        m.undo(); m.undo()
        let b = m.texts[0]
        XCTAssertEqual([100, 0, 0], [b.x, b.y, b.angle])
        XCTAssertFalse(m.log.contains(where: isTransformed), "no strokes: no Transformed event")
    }

    func testABoxTurnedWithAStrokeKeepsLayingOutTheSameAsTheStrokeMoves() {
        // A stroke and a box turned together by the same map stay where they were relative to each other.
        let m = PageModel()
        let s = m.add(.pen, 0, 40, [Pt(100, 0, 0, 1), Pt(500, 0, 10, 1)]) // along the box's top edge
        let t = m.addText(100, 0, 400, 40, "t")
        m.transform([s.id, t.id], Affine.rotateAbout(0.6, 30.0, 20.0))
        let box = m.texts[0]
        let (ex, ey) = box.toPage(box.width, 0) // the box's top right corner
        let stroke = m.items[0].pts
        XCTAssertEqual(stroke[0].x, box.x, accuracy: 0.01); XCTAssertEqual(stroke[0].y, box.y, accuracy: 0.01)
        XCTAssertEqual(stroke[1].x, ex, accuracy: 0.05); XCTAssertEqual(stroke[1].y, ey, accuracy: 0.05)
    }
}
