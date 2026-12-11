import XCTest
@testable import StyliKit

final class PairWordsTest: XCTestCase {
    func testReadsTheCoresAnswer() throws {
        let r = try WordReading.parse(#"{"words":["amber","anchor","anvil","apple"],"ready":true,"problem":"","suggest":["apple"]}"#)
        XCTAssertTrue(r.ready)
        XCTAssertEqual(["apple"], r.suggest)
        XCTAssertEqual("Reads as: amber anchor anvil apple", r.readsAs("amb anch anv app"))
        XCTAssertEqual("", r.readsAs("Amber-anchor, anvil apple"))
        let p = try WordReading.parse(#"{"words":["",""],"ready":false,"problem":"“arc” could be arch, archer. Type more of it.","suggest":[]}"#)
        XCTAssertFalse(p.ready)
        XCTAssertEqual("", p.readsAs("arc an"))
        XCTAssertTrue(p.problem.hasPrefix("“arc”"))
    }

    func testCompletesTheWordBeingTyped() {
        XCTAssertEqual("amber ", completeLastWord("amb", "amber"))
        XCTAssertEqual("Copper otter lantern ", completeLastWord("Copper otter lan", "lantern"))
        XCTAssertEqual("copper-otter-lantern ", completeLastWord("copper-otter-lan", "lantern"))
        XCTAssertEqual("copper otter ", completeLastWord("copper ", "otter"))
        XCTAssertEqual("amber ", completeLastWord("", "amber"))
    }

    func testPicksTheOnlyAtriumWhileNothingIsTyped() {
        let one = [("styli-ab12", "192.168.2.178:7879")]
        XCTAssertEqual("192.168.2.178:7879", loneAtrium(one, ""))
        XCTAssertNil(loneAtrium(one, "10.0.0.2:7879"))
        XCTAssertNil(loneAtrium(one + [("styli-cd34", "192.168.2.9:7879")], ""))
        XCTAssertNil(loneAtrium([], ""))
    }
}
