import XCTest
@testable import StyliKit

final class NexusCameraTest: XCTestCase {
    func testEaseInOutClampsItsEnds() {
        XCTAssertEqual(0.0, NexusCamera.easeInOut(-1.0), accuracy: 1e-12)
        XCTAssertEqual(0.0, NexusCamera.easeInOut(0.0), accuracy: 1e-12)
        XCTAssertEqual(0.5, NexusCamera.easeInOut(0.5), accuracy: 1e-12)
        XCTAssertEqual(1.0, NexusCamera.easeInOut(1.0), accuracy: 1e-12)
        XCTAssertEqual(1.0, NexusCamera.easeInOut(2.0), accuracy: 1e-12)
        XCTAssertEqual(0.0625, NexusCamera.easeInOut(0.25), accuracy: 1e-12)
    }

    func testTweenViewReturnsItsEnds() {
        let from = NexusView(1.0, 20.0, -30.0)
        let to = NexusView(4.0, -80.0, 60.0)
        XCTAssertEqual(from, NexusCamera.tweenView(from, to, 0.0))
        XCTAssertEqual(to, NexusCamera.tweenView(from, to, 1.0))
    }

    func testTweenViewMovesTheScaleGeometrically() {
        let mid = NexusCamera.tweenView(NexusView(1.0, 0.0, 0.0), NexusView(4.0, 0.0, 0.0), 0.5)
        XCTAssertEqual(2.0, mid.scale, accuracy: 1e-12)
    }

    func testFocusViewOffsetsTheCentre() {
        XCTAssertEqual(NexusView(2.0, -50.0, -40.0), NexusCamera.focusView(10.0, 20.0, 2.0, 30.0))
    }

    func testSpeckFieldScattersWithinItsReach() {
        let specks = NexusSky.speckField(7, 5, 100.0)
        XCTAssertEqual(5, specks.count)
        for s in specks {
            XCTAssertTrue((s.x * s.x + s.y * s.y).squareRoot() <= 100.0)
            XCTAssertTrue((0.5...1.6).contains(s.r))
            XCTAssertTrue((0.18...0.55).contains(s.a))
        }
        XCTAssertEqual(specks, NexusSky.speckField(7, 5, 100.0))
        XCTAssertTrue(NexusSky.speckField(7, 0, 100.0).isEmpty)
        XCTAssertTrue(NexusSky.speckField(7, -3, 100.0).isEmpty)
    }
}
