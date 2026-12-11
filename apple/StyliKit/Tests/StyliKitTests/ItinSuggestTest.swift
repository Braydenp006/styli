import XCTest
@testable import StyliKit

// A suggested step, as the Suggested section of the Itinerarium shows it.
final class ItinSuggestTest: XCTestCase {
    func testAStepWithANoteShowsTheNote() {
        XCTAssertEqual("Cells — Start here", suggestedStepText(SyncCore.SuggestedStep(id: "a", title: "Cells", path: "Cells.md", note: "Start here")))
    }

    func testAStepWithoutANoteShowsOnlyItsTitle() {
        XCTAssertEqual("Cells", suggestedStepText(SyncCore.SuggestedStep(id: "a", title: "Cells", path: "Cells.md", note: "")))
    }

    func testAStepWithABlankNoteShowsOnlyItsTitle() {
        XCTAssertEqual("Cells", suggestedStepText(SyncCore.SuggestedStep(id: "a", title: "Cells", path: "Cells.md", note: "  ")))
    }
}
