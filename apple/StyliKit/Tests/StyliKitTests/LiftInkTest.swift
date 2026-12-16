import XCTest
@testable import StyliKit

/// A PDF's handwriting made editable (E3; LiftInkTest.kt): the page moves onto the cleaned PDF and gains the strokes in one undo step.
final class LiftInkTest: XCTestCase {
    func testLiftingIsOneUndoStep() {
        let m = PageModel()
        var pdfPage = m.page
        pdfPage.pdfPage = 1
        pdfPage.pdfSource = 0
        XCTAssertTrue(m.setPage(pdfPage))
        var clean = pdfPage
        clean.pdfSource = 1
        let s = LiftedStroke(.pen, 0xFFFF0000, 35, [Pt(10, 20, 0, 1), Pt(30, 40, 0, 1)])
        XCTAssertTrue(m.liftInk(clean, [s]))
        XCTAssertEqual(m.page.pdfSource, 1)
        XCTAssertEqual(m.items.count, 1)
        XCTAssertTrue(m.undo())
        XCTAssertEqual(m.page.pdfSource, 0)
        XCTAssertEqual(m.items.count, 0)
        XCTAssertFalse(m.liftInk(m.page, []))
    }

    func testCoreAnswerIsRead() {
        let json = #"{"pages":[{"w":7056,"h":10583,"strokes":[{"tool":"highlighter","color":-65536,"width":35,"x":[1,2],"y":[3,4]}]},{"w":0,"h":0,"strokes":[]}]}"#
        let p = LiftedStroke.pages(json)
        XCTAssertEqual(p.count, 2)
        XCTAssertEqual(p[0].size.0, 7056)
        XCTAssertEqual(p[0].strokes.first?.color, 0xFFFF0000)
        XCTAssertEqual(p[0].strokes.first?.tool, .highlighter)
        XCTAssertEqual(p[0].strokes.first?.pts.count, 2)
    }
}
