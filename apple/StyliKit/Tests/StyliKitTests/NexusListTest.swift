import XCTest
@testable import StyliKit

final class NexusListTest: XCTestCase {
    // The three notes of NexusMapTest: 0 is linked to 1 (strong) and 2 (weak).
    private let m = NexusMap(
        ["a", "b", "c"], ["A", "B", "C"], [".", "Ideas", "Ideas"], [false, false, false],
        [-100.0, 0.0, 100.0], [0.0, 0.0, 50.0], [0, 0, -1],
        [0, 2], [1, 0], [0.9, 0.3], ["same idea", "loosely"],
        ["Sample topic"], [0.0]
    )

    func testRelatedShownKeepsTheOrderAndCountsTheRest() {
        func eq(_ a: ([Int], Int), _ b: ([Int], Int), line: UInt = #line) { XCTAssertTrue(a.0 == b.0 && a.1 == b.1, "\(a) != \(b)", line: line) }
        eq(([1, 2], 0), relatedShown(m, 0))
        eq(([1], 1), relatedShown(m, 0, max: 1))
        eq(([0], 0), relatedShown(m, 1))
    }

    func testGroupsPutTheBiggestTopicFirstAndTheLooseNotesLast() {
        let g = NexusMap(["a", "b", "c", "d", "e"], ["A", "B", "C", "D", "E"], Array(repeating: ".", count: 5), Array(repeating: false, count: 5),
                         Array(repeating: 0.0, count: 5), Array(repeating: 0.0, count: 5), [0, 1, -1, 1, 0],
                         [], [], [], [], ["One", "Two", "Three"], [0.0, 0.5, 1.0]).groups()
        XCTAssertEqual([0, 1, -1], g.map(\.topic)) // a tie keeps topic order; topic 2 has no notes and is left out
        XCTAssertEqual([[0, 4], [1, 3], [2]], g.map(\.notes))
    }

    func testTheTopicIconIsReadAndAnOlderAtriumHasNone() throws {
        XCTAssertEqual([""], m.topicIcon)
        let json = #"{"nodes":[{"id":"a","x":0,"y":0,"topic":0}],"edges":[],"topics":[{"name":"Cells","tone":0,"icon":"M9 3h6"}]}"#
        XCTAssertEqual(["M9 3h6"], try NexusMap.parse(json).topicIcon)
    }
}
