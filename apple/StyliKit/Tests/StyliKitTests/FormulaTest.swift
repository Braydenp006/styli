// Ported from FormulaTest.kt.

import XCTest
@testable import StyliKit

final class FormulaTest: XCTestCase {
    private func v(_ text: String, _ x: Double = 0.0) -> Double { Formula.parse(text)!.at(x) }

    func testArithmeticFollowsTheUsualOrder() {
        XCTAssertEqual(14.0, v("2+3*4"), accuracy: 1e-12)
        XCTAssertEqual(20.0, v("(2+3)*4"), accuracy: 1e-12)
        XCTAssertEqual(1.0, v("10-4-5"), accuracy: 1e-12) // left to right
        XCTAssertEqual(2.0, v("16/4/2"), accuracy: 1e-12)
        XCTAssertEqual(512.0, v("2^3^2"), accuracy: 1e-9) // powers go to the right
        XCTAssertEqual(-4.0, v("-2^2"), accuracy: 1e-12) // the minus is applied last
        XCTAssertEqual(0.5, v("2^-1"), accuracy: 1e-12)
        XCTAssertEqual(3.0, v("--3"), accuracy: 1e-12)
        XCTAssertEqual(7.5, v(" 1.5 * ( 2 + 3 ) "), accuracy: 1e-12)
    }

    func testXAndConstantsAndFunctions() {
        XCTAssertEqual(9.0, v("x^2", 3.0), accuracy: 1e-12)
        XCTAssertEqual(1.0, v("sin(pi/2)"), accuracy: 1e-12)
        XCTAssertEqual(4.0, v("sqrt(16)"), accuracy: 1e-12)
        XCTAssertEqual(1.0, v("ln(e)"), accuracy: 1e-12)
        XCTAssertEqual(3.0, v("log(1000)"), accuracy: 1e-9)
        XCTAssertEqual(3.0, v("log2(8)"), accuracy: 1e-9)
        XCTAssertEqual(3.0, v("ABS(-3)"), accuracy: 1e-12) // case does not matter
        XCTAssertEqual(2.0, v("floor(2.9)"), accuracy: 1e-12)
        XCTAssertEqual(-1.0, v("sign(x)", -5.0), accuracy: 1e-12)
        XCTAssertEqual(2.0, v("cos(0)+1"), accuracy: 1e-12)
        XCTAssertEqual(1e-3 * 5, v("1e-3*x", 5.0), accuracy: 1e-15)
    }

    func testAMissingTimesSignIsUnderstood() {
        XCTAssertEqual(6.0, v("2x", 3.0), accuracy: 1e-12)
        XCTAssertEqual(8.0, v("2(x+1)", 3.0), accuracy: 1e-12)
        XCTAssertEqual(12.0, v("x(x-1)", 4.0), accuracy: 1e-12)
        XCTAssertEqual(15.0, v("(x+1)(x-1)", 4.0), accuracy: 1e-12)
        XCTAssertEqual(2 * Double.pi, v("2pi"), accuracy: 1e-12)
        XCTAssertEqual(3.0 * sin(1.0), v("3sin(x)", 1.0), accuracy: 1e-12)
        XCTAssertEqual(2 * M_E, v("2e"), accuracy: 1e-12)
        XCTAssertEqual(10.0, v("x x", sqrt(10.0)), accuracy: 1e-9)
        XCTAssertEqual(2 * Double.pi, v("xpi*2", 1.0), accuracy: 1e-9) // x times pi times 2
    }

    func testNoValueWhereTheFormulaHasNone() {
        XCTAssertTrue(v("1/x", 0.0).isInfinite)
        XCTAssertTrue(v("sqrt(x)", -1.0).isNaN)
        XCTAssertTrue(v("ln(x)", 0.0).isInfinite)
        XCTAssertTrue(abs(v("tan(pi/2)")) > 1e10)
    }

    func testNotAFormulaIsNull() {
        for bad in ["", "   ", "2+", "(1", "1)", "foo(1)", "sin x", "sin(", "2**3", "x y z!", "3 +* 4", "@", "pi(", "1..2"] { XCTAssertNil(Formula.parse(bad), bad) }
        XCTAssertNotNil(Formula.parse("x"))
    }
}
