import XCTest
@testable import StyliKit

// From AtriumMoveTest.kt.
final class AtriumMoveTest: XCTestCase {
    func testSaysTheAtriumIsMovingAndAsksNothing() {
        let m = AtriumMove.parse(#"{"paired":true,"handover":{"phase":"copying","to":"b2","to_name":"Study PC","since":"2026-12-11T10:00:00Z"},"waiting":[]}"#)
        XCTAssertTrue(m.moving)
        XCTAssertEqual("Your atrium is moving to Study PC. What you change here waits, and syncs once it has.", m.line())
        XCTAssertFalse(m.asks)
    }

    func testAMoveThatIsSignedIsFollowedWithoutAsking() {
        let m = AtriumMove.parse(#"{"paired":true,"handover":{"phase":"moved","to_name":"Study PC"},"moved":{"name":"styli-b2b2","by":"Old atrium","at":"2026-12-11T10:00:00Z","handover":true}}"#)
        XCTAssertFalse(m.moving)
        XCTAssertFalse(m.asks)
        XCTAssertEqual("", m.line())
    }

    func testAsksToFollowAReplacementAtrium() {
        let m = AtriumMove.parse(#"{"paired":true,"moved":{"atrium":"c3","name":"styli-c3c3","addr":"192.168.2.20:7879","by":"Phone","at":"0001-01-01T00:00:00Z"}}"#)
        XCTAssertTrue(m.asks)
        XCTAssertEqual("Your atrium moved to styli-c3c3, confirmed by Phone. Follow it?", m.line())
        var o = m.offer!
        o.by = ""
        XCTAssertEqual("Your atrium moved to styli-c3c3, confirmed by another of your devices. Follow it?", AtriumMove.followText(o))
    }

    func testReadsTheCoresAnswerToLookingNow() {
        XCTAssertNil(AtriumMove.parseOffer(#"{"moved":null}"#))
        XCTAssertEqual("styli-c3c3", AtriumMove.parseOffer(#"{"moved":{"name":"styli-c3c3","by":"Phone"}}"#)?.name)
        XCTAssertEqual(AtriumMove.NONE, AtriumMove.parse(#"{"paired":false,"waiting":[]}"#))
    }
}
