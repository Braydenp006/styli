import XCTest
@testable import StyliKit

final class SheetStateTest: XCTestCase {
    private let screen: Float = 1000 // dp: tall is 800

    func testTheArrowOnlyOpensAndFolds() {
        XCTAssertEqual(.half, SheetState.next(.closed))
        XCTAssertEqual(.closed, SheetState.next(.half))
        XCTAssertEqual(.closed, SheetState.next(.tall))
    }

    func testTallIsMostOfTheScreenButNeverBelowHalf() {
        XCTAssertEqual(800, SheetState.dp(.tall, screen))
        XCTAssertEqual(SheetState.HALF_DP, SheetState.dp(.tall, 100))
    }

    func testASlowDragLandsOnTheNearestHeight() {
        XCTAssertEqual(.closed, SheetState.settle(100, 0, screen))
        XCTAssertEqual(.half, SheetState.settle(400, 0, screen))
        XCTAssertEqual(.tall, SheetState.settle(600, 0, screen))
    }

    func testAFlickGoesOnToTheNextHeightThatWay() {
        XCTAssertEqual(.tall, SheetState.settle(230, 2000, screen)) // just past half, flicked up
        XCTAssertEqual(.half, SheetState.settle(60, 2000, screen))
        XCTAssertEqual(.half, SheetState.settle(790, -2000, screen)) // just below tall, flicked down
        XCTAssertEqual(.closed, SheetState.settle(200, -2000, screen))
        XCTAssertEqual(.tall, SheetState.settle(800, 2000, screen)) // already at the top
        XCTAssertEqual(.closed, SheetState.settle(56, -2000, screen))
    }
}
