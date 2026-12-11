import XCTest
@testable import StyliKit

final class LaserTest: XCTestCase {
    func testDotsFadeAndGo() {
        let t = LaserTrail()
        t.add(1, 1, 0)
        XCTAssertEqual(1, t.alive(0)[0].alpha, accuracy: 0.001)
        XCTAssertEqual(0.5, t.alive(LaserTrail.FADE_MS / 2)[0].alpha, accuracy: 0.001)
        XCTAssertTrue(t.alive(LaserTrail.FADE_MS).isEmpty)
        t.prune(LaserTrail.FADE_MS)
        XCTAssertTrue(t.isEmpty)
    }

    func testANewDragIsNotJoinedToTheLastOne() {
        let t = LaserTrail()
        t.add(0, 0, 0); t.add(1, 1, 1); t.lift(); t.add(5, 5, 2)
        XCTAssertEqual([false, true, false], t.alive(2).map { $0.joined })
        XCTAssertFalse(t.isEmpty)
    }
}
