// Ported from DarkPageTest.kt.

import XCTest
@testable import StyliKit

// On a dark page only black ink is drawn another way (white); nothing else changes, and light pages change nothing.
final class DarkPageTest: XCTestCase {
    func testBlackBecomesWhiteKeepingAlpha() {
        XCTAssertEqual(0xFFFFFFFF, TextRender.tone(0xFF000000, true))
        XCTAssertEqual(0x99FFFFFF, TextRender.tone(0x99000000, true))
    }
    func testGreysFlipSoDarkerComesOutLighterThanLighter() {
        let dark = TextRender.tone(0xFF202020, true) & 0xFF
        let light = TextRender.tone(0xFFC0C0C0, true) & 0xFF
        XCTAssertEqual(0xDF, dark); XCTAssertEqual(0x3F, light)
        XCTAssertEqual(true, dark > light)
        XCTAssertEqual(0x80FFFFFF & 0x00FFFFFF, TextRender.tone(0x80000000, true) & 0x00FFFFFF)
    }
    func testOtherColoursAndLightPagesAreLeftAlone() {
        XCTAssertEqual(0xFF2F4FA8, TextRender.tone(0xFF2F4FA8, true))
        XCTAssertEqual(0xFF000000, TextRender.tone(0xFF000000, false))
    }
    func testDefaultInkIsBlackOnLightAndWhiteOnDark() {
        XCTAssertEqual(0xFF000000, TextRender.ink(0, false))
        XCTAssertEqual(0xFFFFFFFF, TextRender.ink(0, true))
    }
}
