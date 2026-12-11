import XCTest
@testable import StyliKit

final class PalmGuardTest: XCTestCase {
    private let px = PalmGuard.palmPx(254) // 10 pixels a millimetre: a palm is over 150 px
    private func guard_() -> PalmGuard { PalmGuard(px) }

    func testAFingerWithNoPenAroundMovesThePage() {
        let g = guard_()
        XCTAssertFalse(g.isPalm(60, 1_000))
        XCTAssertFalse(g.isPalm(0, 1_000)) // a screen that reports no size
    }

    func testATouchAsWideAsAPalmIsAPalmEvenWithNoPen() {
        let g = guard_()
        XCTAssertEqual(150, px, accuracy: 0.01)
        XCTAssertTrue(g.isPalm(151, 1_000))
        XCTAssertFalse(g.isPalm(150, 1_000))
        XCTAssertTrue(g.tooBig(400))
    }

    func testAFingerLandingWhileThePenHoversIsThePalm() {
        let g = guard_()
        g.penHover(true, 1_000)
        XCTAssertTrue(g.isPalm(40, 1_100))
        XCTAssertTrue(g.isPalm(40, 60_000)) // however long it hovers
    }

    func testTheHandIsStillSettlingJustAfterThePenGoes() {
        let g = guard_()
        g.penHover(true, 1_000)
        g.penHover(false, 2_000)
        XCTAssertTrue(g.isPalm(40, 2_000))
        XCTAssertTrue(g.isPalm(40, 2_000 + PalmGuard.GRACE_MS - 1))
        XCTAssertFalse(g.isPalm(40, 2_000 + PalmGuard.GRACE_MS))
    }

    func testWhileThePenTouchesFingersAreThePalmAndTheGraceStartsWhenItLifts() {
        let g = guard_()
        // Android ends the hover just before the pen touches, and starts it again after it lifts if the pen stays near.
        g.penHover(true, 1_000)
        g.penHover(false, 1_500)
        _ = g.penDown(1_501)
        XCTAssertTrue(g.isPalm(40, 5_000)) // still writing
        g.penUp(5_000)
        XCTAssertTrue(g.isPalm(40, 5_200))
        XCTAssertFalse(g.isPalm(40, 5_000 + PalmGuard.GRACE_MS))
        _ = g.penDown(6_000)
        g.penUp(6_100)
        g.penHover(true, 6_110) // lifted but still in range
        XCTAssertTrue(g.isPalm(40, 9_000))
    }

    func testAPenLandingSoonAfterAFingerUndoesWhatTheFingerMoved() {
        let g = guard_()
        g.fingerDown(1_000)
        XCTAssertTrue(g.penDown(1_000 + PalmGuard.UNDO_MS))
        g.penUp(3_000)
        XCTAssertFalse(g.penDown(3_100)) // only once: the finger was already dealt with
    }

    func testAPenLandingLongAfterAFingerUndoesNothing() {
        let g = guard_()
        g.fingerDown(1_000)
        XCTAssertFalse(g.penDown(1_000 + PalmGuard.UNDO_MS + 1))
    }

    func testAFingerThatLiftedBeforeThePenLandsWasAScrollAndStays() {
        let g = guard_()
        g.fingerDown(1_000)
        g.fingersUp()
        XCTAssertFalse(g.penDown(1_200))
    }

    func testAPenWithNoFingerBeforeItUndoesNothing() {
        XCTAssertFalse(guard_().penDown(1_000))
    }
}
