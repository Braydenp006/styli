import XCTest
@testable import StyliKit

/// Where a dragged step of a path lands.
final class ItinDragTest: XCTestCase {
    func testAStepThatIsNotMovedStaysWhereItIs() { XCTAssertEqual(1, dragTarget(1, 0, 100, 4)) }

    func testADragDownLandsOnTheNextRows() { XCTAssertEqual(3, dragTarget(1, 160, 100, 4)) }

    func testADragUpLandsOnTheRowsAbove() { XCTAssertEqual(0, dragTarget(1, -140, 100, 4)) }

    func testADragPastTheEndStopsAtTheLastStep() { XCTAssertEqual(3, dragTarget(2, 900, 100, 4)) }

    func testADragPastTheStartStopsAtTheFirstStep() { XCTAssertEqual(0, dragTarget(0, -500, 100, 4)) }

    func testWithoutAHeightTheStepStaysWhereItIs() { XCTAssertEqual(2, dragTarget(2, 50, 0, 4)) }
}
