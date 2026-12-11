// Ported from RegionFillTest.kt.

import XCTest
@testable import StyliKit

final class RegionFillTest: XCTestCase {
    private let page = Box(0.0, 0.0, 10000.0, 10000.0)
    private func line(_ p: Float...) -> RegionFill.Path { RegionFill.Path(stride(from: 0, to: p.count, by: 2).map { (p[$0], p[$0 + 1]) }, 40) }

    // A square from (2000, 2000) to (6000, 6000).
    private lazy var square: [RegionFill.Path] = [
        line(2000, 2000, 6000, 2000), line(6000, 2000, 6000, 6000), line(6000, 6000, 2000, 6000), line(2000, 6000, 2000, 2000),
    ]

    private func inside(_ r: RegionFill.Region, _ x: Float, _ y: Float) -> Bool { Fill("f", 1, r.rings).contains(x, y) }

    func testAClosedSquareIsFilledToItsLines() {
        let r = RegionFill.find(square, 4000, 4000, page, 100)!
        XCTAssertEqual(1, r.rings.count)
        XCTAssertTrue(inside(r, 4000, 4000))
        XCTAssertTrue(inside(r, 2100, 2100)) // reaches the lines
        XCTAssertTrue(inside(r, 2030, 4000), "goes right up to the ink")
        XCTAssertFalse(inside(r, 1975, 4000), "and does not spill over it")
        XCTAssertFalse(inside(r, 6025, 4000))
        XCTAssertFalse(inside(r, 4000, 1975))
        XCTAssertFalse(inside(r, 1500, 4000))
        XCTAssertFalse(inside(r, 6500, 4000))
        XCTAssertEqual(3800.0 * 3800.0, r.area, accuracy: 3800.0 * 3800.0 * 0.08)
    }

    func testAnOpenShapeIsNotFilled() {
        let open = Array(square.dropFirst()) // the top side is missing
        XCTAssertNil(RegionFill.find(open, 4000, 4000, page, 100))
    }

    func testASmallGapIsBridgedAndABigOneIsNot() {
        func withGap(_ g: Float) -> [RegionFill.Path] {
            [line(2000, 2000, 4000 - g / 2, 2000), line(4000 + g / 2, 2000, 6000, 2000)] + square.dropFirst()
        }
        XCTAssertNotNil(RegionFill.find(withGap(60), 4000, 4000, page, 100))
        XCTAssertNil(RegionFill.find(withGap(600), 4000, 4000, page, 100))
    }

    func testATapOnALineFillsNothing() {
        XCTAssertNil(RegionFill.find(square, 4000, 2005, page, 100))
    }

    func testALoopInsideLeavesAHole() {
        let inner = [
            line(3500, 3500, 4500, 3500), line(4500, 3500, 4500, 4500), line(4500, 4500, 3500, 4500), line(3500, 4500, 3500, 3500),
        ]
        let r = RegionFill.find(square + inner, 2500, 2500, page, 100)!
        XCTAssertEqual(2, r.rings.count) // the outside and the hole
        XCTAssertTrue(inside(r, 2500, 2500))
        XCTAssertFalse(inside(r, 4000, 4000)) // inside the inner loop
        // Tapping inside the inner loop fills just that.
        let small = RegionFill.find(square + inner, 4000, 4000, page, 100)!
        XCTAssertTrue(small.area < r.area / 3)
        XCTAssertTrue(inside(small, 4000, 4000))
    }

    func testATapOutsideTheBoundsOrInTheOpenFillsNothing() {
        XCTAssertNil(RegionFill.find(square, 8000, 8000, page, 100)) // outside the square it reaches the edge
        XCTAssertNil(RegionFill.find(square, -5, 100, page, 100))
    }

    func testASlantedClosedShapeWorks() {
        let tri = [line(2000, 6000, 6000, 6000), line(6000, 6000, 4000, 2000), line(4000, 2000, 2000, 6000)]
        let r = RegionFill.find(tri, 4000, 5000, page, 100)!
        XCTAssertTrue(inside(r, 4000, 5000))
        XCTAssertFalse(inside(r, 2500, 2500))
        XCTAssertTrue(r.rings[0].count < 500, "far fewer points than the raw staircase")
    }
}
