import XCTest
@testable import StyliKit

final class KotlinCompatTest: XCTestCase {
    func testHalvesRoundUpAsInKotlin() {
        XCTAssertEqual(Float(2.5).roundToInt(), 3)
        XCTAssertEqual(Float(-2.5).roundToInt(), -2)
        XCTAssertEqual(Double(-0.5).roundToInt(), 0)
        XCTAssertEqual(Double(1e12).roundToInt(), Int(Int32.max))
        XCTAssertEqual(Float.nan.roundToInt(), 0)
    }

    func testCoerce() {
        XCTAssertEqual(5.coerceIn(0, 3), 3)
        XCTAssertEqual((-1.0).coerceAtLeast(0), 0)
        XCTAssertEqual(Float(9).coerceAtMost(2), 2)
    }
}
