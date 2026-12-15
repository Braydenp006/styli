import XCTest
@testable import StyliKit

/// titleName: a Markdown note made without a name takes the one its title line gives (the same cases as Kotlin's TitleNameTest).
final class TitleNameTest: XCTestCase {
    func testNewNoteTakesItsTitle() {
        XCTAssertEqual(titleName("Untitled", inQuickNotes: false, "# Shopping\nmilk"), "Shopping")
        XCTAssertEqual(titleName("Untitled 3", inQuickNotes: false, "## Plans  "), "Plans")
    }

    func testQuickNoteTakesItsTitleOnlyInQuickNotes() {
        XCTAssertEqual(titleName("Dec 15 09.30", inQuickNotes: true, "# Idea"), "Idea")
        XCTAssertNil(titleName("Dec 15 09.30", inQuickNotes: false, "# Idea"))
    }

    func testHandChosenNamesAndNoHeadingStay() {
        XCTAssertNil(titleName("Groceries", inQuickNotes: false, "# Shopping"))
        XCTAssertNil(titleName("Untitled", inQuickNotes: false, "Shopping"))
        XCTAssertNil(titleName("Untitled", inQuickNotes: false, "# "))
        XCTAssertNil(titleName("Untitled", inQuickNotes: false, ""))
    }
}
