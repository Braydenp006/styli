import XCTest
@testable import StyliKit

final class PageTurnTest: XCTestCase {
    private let far = PageTurn.PULL

    private func assertDir(_ e: (Dir, Double), _ a: (Dir, Double)?, file: StaticString = #filePath, line: UInt = #line) {
        guard let a = a else { return XCTFail("nil", file: file, line: line) }
        XCTAssertEqual(e.0, a.0, file: file, line: line)
        XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    private func assertPair(_ e: (Double, Double), _ a: (Double, Double), file: StaticString = #filePath, line: UInt = #line) {
        XCTAssertEqual(e.0, a.0, file: file, line: line)
        XCTAssertEqual(e.1, a.1, file: file, line: line)
    }

    func testAShortPullDoesNothingAndALongOneAdds() {
        XCTAssertEqual(Turn.none, PageTurn.decide(far - 1))
        XCTAssertEqual(Turn.add, PageTurn.decide(far))
        XCTAssertEqual(Turn.add, PageTurn.decide(far * 3))
    }

    func testTheLongerAxisDecidesAndTheFingerDirectionIsTheOppositeOfThePage() {
        assertDir((.down, 30.0), PageTurn.direction(5.0, -30.0)) // finger up: the page below
        assertDir((.up, 30.0), PageTurn.direction(5.0, 30.0))
        assertDir((.right, 40.0), PageTurn.direction(-40.0, 10.0)) // finger left: the page on the right
        assertDir((.left, 40.0), PageTurn.direction(40.0, 10.0))
        assertDir((.down, 20.0), PageTurn.direction(-20.0, -20.0)) // a tie goes to the vertical
        XCTAssertNil(PageTurn.direction(0.0, 0.0))
    }

    func testTheLeftoverAddsToThePullAndMovingBackEasesItOffButNeverPastZero() {
        var p = 0.0
        p = PageTurn.pull(p, -10.0, -10.0) // dragging up at the bottom edge: nothing moved, all of it is pull
        p = PageTurn.pull(p, -15.0, -15.0)
        XCTAssertEqual(-25.0, p, accuracy: 0.0)
        p = PageTurn.pull(p, 10.0, 0.0) // back the other way: the page moves, the pull shrinks
        XCTAssertEqual(-15.0, p, accuracy: 0.0)
        p = PageTurn.pull(p, 40.0, 0.0) // more than the pull: stops at zero
        XCTAssertEqual(0.0, p, accuracy: 0.0)
        XCTAssertEqual(0.0, PageTurn.pull(0.0, 5.0, 0.0), accuracy: 0.0) // an ordinary pan with no pull stays at zero
    }

    func testOnlyTheLongerAxisOfAPullCounts() {
        assertPair((0.0, -40.0), PageTurn.dominant(6.0, -40.0)) // a vertical scroll with sideways drift: the drift is dropped
        assertPair((30.0, 0.0), PageTurn.dominant(30.0, -5.0))
        assertPair((0.0, 12.0), PageTurn.dominant(-12.0, 12.0)) // a tie goes to the vertical, as direction() does
        assertPair((0.0, 0.0), PageTurn.dominant(0.0, 0.0))
    }
}
