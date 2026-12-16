import XCTest
@testable import StyliKit

/// isoDate, hourMinute, fillTemplate and dailyText (the same cases as Kotlin's TemplatesTest).
final class TemplatesTest: XCTestCase {
    private let utc = TimeZone(identifier: "UTC")!
    private let at = 1_767_604_020_000 // 2026-01-05T09:07:00Z

    func testTheDateIsYearMonthDay() { XCTAssertEqual(isoDate(at, utc), "2026-01-05") }
    func testTheTimeIsTwentyFourHour() { XCTAssertEqual(hourMinute(at, utc), "09:07") }
    func testOnlyTheThreeFieldsAreFilledIn() {
        XCTAssertEqual(fillTemplate("# {{title}}\n{{date}} {{time}} {{other}}", title: "Week 1", date: "2026-01-05", time: "09:07"), "# Week 1\n2026-01-05 09:07 {{other}}")
    }
    func testWithoutATemplateTheNoteIsJustItsDate() { XCTAssertEqual(dailyText(nil, at, utc), "# 2026-01-05\n\n") }
    func testATemplateIsFilledInWithTheDateAndTime() { XCTAssertEqual(dailyText("# {{title}} at {{time}}\n", at, utc), "# 2026-01-05 at 09:07\n") }
}
