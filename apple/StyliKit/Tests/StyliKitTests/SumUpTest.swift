import XCTest
@testable import StyliKit

/// fileSafe, summaryName and summaryMarkdown: the summing up's name and Markdown (the same cases as Kotlin's SumUpTest).
final class SumUpTest: XCTestCase {
    func testNameIsMadeSafe() {
        XCTAssertEqual(summaryName("Week 1: intro"), "Summary of Week 1- intro")
    }

    func testNamesLoseDotsAndSpacesAtTheEnd() {
        XCTAssertEqual(fileSafe("Notes. "), "Notes")
        XCTAssertEqual(fileSafe("..."), "Untitled")
        XCTAssertEqual(fileSafe(""), "Untitled")
    }

    func testMarkdownHasAHeadingParagraphsAndItsSource() {
        XCTAssertEqual(summaryMarkdown("Week 1", "From [Week 1](Week%201.md)", " One.\n\nTwo. \n"),
                       "# Summary of Week 1\n\nOne.\n\nTwo.\n\nFrom [Week 1](Week%201.md)\n")
    }
}
