import XCTest
@testable import StyliKit

// Where a path file sits, as the list of paths shows it.
final class ItinListTest: XCTestCase {
    func testAPathAtTheTopHasNoPlace() { XCTAssertEqual("", itinPlace("Walk.md")) }

    func testAPathInOneFolderNamesThatFolder() { XCTAssertEqual("Itineraria", itinPlace("Itineraria/Walk.md")) }

    func testAPathInNestedFoldersNamesThemAll() { XCTAssertEqual("a / b", itinPlace("a/b/Walk.md")) }
}
