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
}
