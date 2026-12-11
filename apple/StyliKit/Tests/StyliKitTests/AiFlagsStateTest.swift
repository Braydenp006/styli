import XCTest
@testable import StyliKit

final class AiFlagsStateTest: XCTestCase {
    func testEachSwitchSendsItsOwnWord() {
        XCTAssertEqual("lock", AiFlagsState.word(lock: true, on: true))
        XCTAssertEqual("unlock", AiFlagsState.word(lock: true, on: false))
        XCTAssertEqual("pin", AiFlagsState.word(lock: false, on: true))
        XCTAssertEqual("unpin", AiFlagsState.word(lock: false, on: false))
    }

    func testAnAtriumWithoutTheSwitchesHidesThemOtherErrorsAreSaid() {
        XCTAssertTrue(AiFlagsState.errorHides("the atrium is too old for this; update Styli on it"))
        XCTAssertTrue(AiFlagsState.errorHides("no reader is set up on the atrium"))
        XCTAssertFalse(AiFlagsState.errorHides("the atrium couldn't be reached"))
        XCTAssertFalse(AiFlagsState.errorHides(nil))
    }

    func testTheSwitchesWaitForTheAtrium() {
        XCTAssertEqual("Asking the atrium…", AiFlagsState.whyNot(nil, nil))
        XCTAssertEqual("Needs the atrium: the atrium couldn't be reached", AiFlagsState.whyNot(AiFlags(locked: true, pinned: false), "the atrium couldn't be reached"))
        XCTAssertNil(AiFlagsState.whyNot(AiFlags(locked: false, pinned: true), nil))
    }

    func testADismissedRowGoesAtOnce() {
        let a = RelatedRow(id: "a", title: "A", folder: "", reason: "", local: true)
        let b = RelatedRow(id: "b", title: "B", folder: "", reason: "", local: false)
        guard case let .rows(one, _) = RelatedState.without([a, b], waiting: nil, "a") else { return XCTFail("not rows") }
        XCTAssertEqual([b], one)
        XCTAssertEqual(RelatedUi.none, RelatedState.without([a], waiting: nil, "a"))
        let waiting = RelatedState.without([a], waiting: "Looking for related notes: 2 pairs still to check", "a")
        guard case let .waiting(text) = waiting else { return XCTFail("not waiting") }
        XCTAssertEqual("Looking for related notes: 2 pairs still to check", text)
    }
}
