import XCTest
@testable import StyliKit

final class VersionsStateTest: XCTestCase {
    func testTheSwitchSendsOnOrOff() {
        XCTAssertEqual("on", VersionsState.word(true))
        XCTAssertEqual("off", VersionsState.word(false))
    }

    func testAVersionIsNamedByWhenItWasSaved() {
        var cal = Calendar(identifier: .gregorian); cal.timeZone = .current
        let at = cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 14, minute: 38))!
        let f = ISO8601DateFormatter(); f.timeZone = .current // with this tablet's offset, as toOffsetDateTime() writes it
        let row = VersionRow(id: "1", time: f.string(from: at))
        XCTAssertEqual("2 Dec, 14:38", VersionsState.date(row))
        XCTAssertTrue(VersionsState.label(row).hasPrefix("2 Dec, 14:38 · ") && VersionsState.label(row).hasSuffix(" days ago"))
        XCTAssertEqual("The version from 2 Dec, 14:38", VersionsState.title(row))
        XCTAssertTrue(VersionsState.restored(row).hasSuffix("The text it replaced is still in the history."))
        XCTAssertEqual("not a time", VersionsState.date(VersionRow(id: "1", time: "not a time")))
    }
}
