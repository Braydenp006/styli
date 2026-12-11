import XCTest
@testable import StyliKit

final class ItinAddTest: XCTestCase {
    private let pathFile = "Itineraria/Walk.md"
    private let local = [
        "ideas/Apple.md": "Apple",
        "Banana.md": "banana",
        "Itineraria/Walk.md": "Walk",
    ]
    private let atrium = [
        SyncCore.AtriumHit(id: "x", title: "Apple tart", path: "food/Apple tart.md", snippet: ""),
        SyncCore.AtriumHit(id: "y", title: "Apple", path: "ideas/Apple.md", snippet: ""),
    ]

    func testWhatIsHereComesFirstThenTheAtrium() {
        XCTAssertEqual(
            [
                SyncCore.PathEntry(title: "Apple", path: "../ideas/Apple.md", id: "", comment: ""),
                SyncCore.PathEntry(title: "Apple tart", path: "../food/Apple tart.md", id: "x", comment: ""),
            ],
            addChoices("app", local, atrium, pathFile)
        )
    }

    func testThePathItselfIsNeverAChoice() {
        let found = addChoices("A", local, atrium, pathFile)
        XCTAssertTrue(found.contains { $0.title == "banana" })
        XCTAssertFalse(found.contains { $0.title == "Walk" })
    }

    func testABlankQueryOffersNothing() {
        XCTAssertEqual([SyncCore.PathEntry](), addChoices("  ", local, atrium, pathFile))
    }

    func testWithoutTheAtriumOnlyWhatIsHere() {
        XCTAssertEqual(
            [SyncCore.PathEntry(title: "Apple", path: "../ideas/Apple.md", id: "", comment: "")],
            addChoices("app", local, nil, pathFile)
        )
    }
}
