import XCTest
@testable import StyliKit

final class PairOtherTest: XCTestCase {
    func testReadsTheWordsWhileWaiting() {
        let p = OtherPairing.parse(#"{"phase":"waiting","words":"lamp-thread-hill-farm","expires":"2026-12-11T18:00:00Z","addr":"192.168.2.22"}"#)
        XCTAssertEqual("lamp thread hill farm", p.words)
        XCTAssertTrue(p.underway)
    }

    func testReadsTheEmojiAndWhoIsPairing() {
        let p = OtherPairing.parse(#"{"phase":"comparing","device_name":"Phone","emoji":[{"char":"🦅","name":"eagle"},{"char":"🐺","name":"wolf"}],"atrium_approved":true,"turned_away":["192.168.2.40"]}"#)
        XCTAssertEqual([OtherPairing.Emoji(char: "🦅", name: "eagle"), OtherPairing.Emoji(char: "🐺", name: "wolf")], p.emoji)
        XCTAssertEqual("Phone", p.deviceName)
        XCTAssertTrue(p.atriumApproved)
        XCTAssertEqual(["192.168.2.40"], p.turnedAway)
    }

    func testAnEndedPairingIsNotUnderway() {
        let p = OtherPairing.parse(#"{"phase":"cancelled","reason":"Pairing was cancelled on the device."}"#)
        XCTAssertFalse(p.underway)
        XCTAssertEqual("Pairing was cancelled on the device.", p.reason)
        XCTAssertFalse(OtherPairing.parse(#"{"phase":"idle"}"#).underway)
        XCTAssertEqual(OtherPairing.IDLE, OtherPairing.parse("not json"))
    }
}
