import XCTest
@testable import StyliKit

// The links of a path file, and moving its steps around.
final class ItinPathTest: XCTestCase {
    func testALinkIsResolvedFromThePathFilesFolder() {
        XCTAssertEqual("ideas/a.md", itinTarget("Itineraria/Walk.md", "../ideas/a.md"))
        XCTAssertEqual("a.md", itinTarget("Walk.md", "a.md"))
        XCTAssertEqual("x/b/c.md", itinTarget("x/Walk.md", "./b/c.md"))
        XCTAssertNil(itinTarget("Walk.md", "../a.md"))
    }

    func testATargetBecomesALinkRelativeToThePathFile() {
        XCTAssertEqual("../ideas/a.md", itinLink("Itineraria/Walk.md", "ideas/a.md"))
        XCTAssertEqual("b.md", itinLink("Itineraria/Walk.md", "Itineraria/b.md"))
        XCTAssertEqual("x/a.md", itinLink("Walk.md", "x/a.md"))
    }

    func testAStepMovesToAnotherPlace() {
        XCTAssertEqual([2, 3, 1], moved([1, 2, 3], 0, 2))
        XCTAssertEqual([3, 1, 2], moved([1, 2, 3], 2, 0))
        XCTAssertEqual([1, 2, 3], moved([1, 2, 3], 1, 1))
    }
}
