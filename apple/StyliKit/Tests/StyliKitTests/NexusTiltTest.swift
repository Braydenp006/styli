import XCTest
@testable import StyliKit

final class NexusTiltTest: XCTestCase {
    // Each component on its own: a Pair of floats compares boxes, and -0f is not 0f.
    private func assertOffset(_ x: Float, _ y: Float, _ gx: Float, _ gy: Float, _ bx: Float, _ by: Float, _ rotation: Int, line: UInt = #line) {
        let (ax, ay) = NexusTilt.offset(gx, gy, bx, by, rotation)
        XCTAssertEqual(x, ax, accuracy: 1e-4, line: line)
        XCTAssertEqual(y, ay, accuracy: 1e-4, line: line)
    }

    func testLevelReadingDoesNotMove() { assertOffset(0, 0, 0, 0, 0, 0, 0) }

    func testAGravityTiltedAlongNaturalXLeansUpToTheCap() { assertOffset(-8, 0, 9.81, 0, 0, 0, 0) }

    func testATenthOfAGravityIsFourDp() { assertOffset(0, 4, 0, 0.981, 0, 0, 0) }

    func testTheScreenRotationSwapsTheAxes() { assertOffset(0, 4, 0.981, 0, 0, 0, 1) }

    func testAQuarterDpIsNotWorthDrawing() { XCTAssertFalse(NexusTilt.moved((0, 0), (0.2, 0))) }

    func testThreeQuartersIs() { XCTAssertTrue(NexusTilt.moved((0, 0), (0.3, 0))) }
}
