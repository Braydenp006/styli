import XCTest
@testable import StyliKit

/// Page units: 100 is a millimetre. Ordinary handwriting has letters 2.5 to 4 mm high.
final class ScribbleTest: XCTestCase {
    private func path(_ n: Int, _ f: (Float) -> (Float, Float)) -> [Pt] { (0...n).map { let u = Float($0) / Float(n), p = f(u); return Pt(p.0, p.1, $0 * 8, 0.5) } }
    /// [n] joined-up loops ("eeee", "llll"), [step] apart and [high] tall, starting at (x, y).
    private func loops(_ n: Int, _ step: Float, _ high: Float, _ x: Float = 0, _ y: Float = 0) -> [Pt] {
        path(n * 24) { u in let a = u * Float(n) * 2 * .pi; return (x + u * Float(n) * step - step * 0.45 * sin(a), y + high / 2 - high / 2 * cos(a)) }
    }
    /// Back and forth [n] times across the box.
    private func scribble(_ n: Int, _ x: Float, _ y: Float, _ w: Float, _ h: Float) -> [Pt] {
        path(n * 16) { u in let k = u * Float(n), i = Int(k), f = k - Float(i); return (x + w * (i % 2 == 0 ? f : 1 - f), y + h * u) }
    }
    private func item(_ id: String, _ pts: [Pt]) -> Item { Item(id, .pen, 0xFF00_0000, 40, pts) }

    func testJoinedUpWritingIsNotAScribble() {
        XCTAssertNil(ScribbleGeometry.reach(loops(4, 260, 300))) // eeee
        XCTAssertNil(ScribbleGeometry.reach(loops(10, 200, 300))) // a long word of small letters
        XCTAssertNil(ScribbleGeometry.reach(path(80) { u in (u * 1500, 150 * abs(sin(u * 6 * .pi))) })) // mmm
        XCTAssertNil(ScribbleGeometry.reach(path(8) { u in (u * 300, u * 300) }))
    }

    func testWritingOverOrBesideInkLeavesIt() {
        let before = item("word", loops(5, 260, 300)), line = item("underline", path(20) { u in (u * 4000, 320) })
        XCTAssertEqual([], ScribbleGeometry.hits(loops(5, 260, 700, 1250, -400), [before, line])) // "lllll" right after a word, on a line
        XCTAssertEqual([], ScribbleGeometry.hits(loops(6, 260, 300, 100, 20), [before, line]))
    }

    func testAScribbleErasesWhatItCoversAndNothingBeside() {
        let word = item("word", loops(5, 260, 300)), dot = item("dot", [Pt(700, -60, 0, 1)])
        let next = item("next", loops(5, 260, 300, 1700)), below = item("below", loops(5, 260, 300, 0, 800)), line = item("line", path(20) { u in (u * 8000, 150) })
        let all = [word, dot, next, below, line]
        XCTAssertEqual(["word", "dot"], ScribbleGeometry.hits(scribble(9, -50, -80, 1500, 460), all)) // side to side
        let up = scribble(17, -80, -80, 460, 1500).map { Pt($0.y, $0.x, $0.t, $0.p) } // up and down along the word
        XCTAssertEqual(["word", "dot"], ScribbleGeometry.hits(up, all))
        XCTAssertEqual([], ScribbleGeometry.hits(scribble(9, 0, 5000, 1500, 460), all)) // over nothing: it stays as ink
    }

    func testAScribbleErasesADashAlongIt() {
        XCTAssertEqual(["dash"], ScribbleGeometry.hits(scribble(7, 0, 0, 900, 300), [item("dash", path(10) { u in (100 + u * 700, 150) })]))
    }
}
