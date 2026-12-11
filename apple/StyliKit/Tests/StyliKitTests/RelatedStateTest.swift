import XCTest
@testable import StyliKit

// The decisions behind the "Related notes" section of the converted-text sheet.
final class RelatedStateTest: XCTestCase {
    private func note(_ id: String, title: String? = nil, folder: String = "", reason: String = "") -> RelatedNote {
        RelatedNote(id: id, title: title ?? "Note \(id)", folder: folder, reason: reason)
    }

    func testRowsKeepTheAtriumsOrderAndAreMutedWhenTheNoteIsNotHere() {
        let rows = RelatedState.rows([note("a"), note("b"), note("c")], local: ["b"])
        XCTAssertEqual(["a", "b", "c"], rows.map { $0.id })
        XCTAssertEqual([false, true, false], rows.map { $0.local })
        XCTAssertEqual("Note b", rows[1].title)
    }

    func testNothingAtAllWhenTheAtriumHasNoRelatedNotesAndNothingWaiting() {
        XCTAssertEqual(RelatedUi.none, RelatedState.section([], 0, nil))
        XCTAssertEqual(RelatedUi.none, RelatedState.section([], -1, nil))
        XCTAssertEqual(RelatedUi.none, RelatedState.section(RelatedState.rows([], local: []), 0, nil))
    }

    func testLookingForRelatedNotesWhilePairsAreStillToCheck() {
        let s = RelatedState.section([], 2, nil)
        guard case let .waiting(text) = s else { return XCTFail("not waiting") }
        XCTAssertEqual("Looking for related notes: 2 pairs still to check", text)
        XCTAssertEqual("Looking for related notes: 1 pair still to check", RelatedState.waitingText(1))
        XCTAssertNil(RelatedState.waitingText(0))
        XCTAssertNil(RelatedState.waitingText(-1))
    }

    func testRowsCarryWhatIsStillBeingLookedAt() {
        guard case let .rows(rows, waiting) = RelatedState.section(RelatedState.rows([note("a")], local: ["a"]), 3, nil) else { return XCTFail("not rows") }
        XCTAssertEqual(1, rows.count)
        XCTAssertTrue(rows[0].local)
        XCTAssertEqual("Looking for related notes: 3 pairs still to check", waiting)
        guard case let .rows(_, none) = RelatedState.section(RelatedState.rows([note("a")], local: []), 0, nil) else { return XCTFail("not rows") }
        XCTAssertNil(none)
    }

    func testAnErrorIsShownInWords() {
        guard case let .failed(message) = RelatedState.section([], 0, "the atrium could not be reached") else { return XCTFail("not failed") }
        XCTAssertEqual("the atrium could not be reached", message)
    }

    func testAskedOnlyWhilePairedSupportedAndOnScreen() {
        XCTAssertTrue(RelatedState.shouldLoad(paired: true, supported: true, onScreen: true))
        XCTAssertFalse(RelatedState.shouldLoad(paired: false, supported: true, onScreen: true))
        XCTAssertFalse(RelatedState.shouldLoad(paired: true, supported: false, onScreen: true))
        XCTAssertFalse(RelatedState.shouldLoad(paired: true, supported: true, onScreen: false))
    }

    func testOnlyATooOldAtriumHidesTheSection() {
        XCTAssertTrue(RelatedState.errorHides("the atrium is too old for this; update Styli on it"))
        XCTAssertFalse(RelatedState.errorHides(nil))
        XCTAssertFalse(RelatedState.errorHides(""))
        XCTAssertFalse(RelatedState.errorHides("the atrium couldn't be reached"))
        XCTAssertFalse(RelatedState.errorHides("This notebook is not synced yet."))
        XCTAssertFalse(RelatedState.errorHides("Sync is not running yet. Try again in a moment."))
    }

    func testTheButtonCountsWhatThereIsToSee() {
        XCTAssertNil(RelatedState.buttonLabel(nil)) // nothing asked yet: nothing shown
        XCTAssertNil(RelatedState.buttonLabel(RelatedUi.none))
        XCTAssertEqual("Related (2)", RelatedState.buttonLabel(.rows(rows: RelatedState.rows([note("a"), note("b")], local: []), waiting: nil)))
        XCTAssertEqual("Related", RelatedState.buttonLabel(.waiting(text: "Looking for related notes")))
        XCTAssertEqual("Related", RelatedState.buttonLabel(.failed(message: "what went wrong")))
    }
}
