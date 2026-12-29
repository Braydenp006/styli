import XCTest
@testable import StyliKit

final class SettingsScreenTest: XCTestCase {
    func testEveryoneSeesHelpAndAboutButNotComingLaterOrDevelopers() {
        let shown = SettingsSection.shown(developer: false)
        XCTAssertFalse(shown.contains(.developers))
        XCTAssertFalse(shown.contains(.later))
        XCTAssertTrue(shown.contains(.help))
        XCTAssertTrue(shown.contains(.about))
    }

    func testDevelopersSeeForDevelopersButNotComingLater() {
        let shown = SettingsSection.shown(developer: true)
        XCTAssertTrue(shown.contains(.developers))
        XCTAssertFalse(shown.contains(.later))
    }

    func testShownMatchesShownWithoutDevelopers() {
        XCTAssertEqual(SettingsSection.shown, SettingsSection.shown(developer: false))
    }
}
