import XCTest
@testable import StyliKit

// Same cases as PortableNameTest.kt.
final class PortableNameTest: XCTestCase {
    func testPlainNamesArePortable() {
        for n in ["Notes.md", "COM10.md", "Console.md", "café.md", ".hidden.md"] { XCTAssertTrue(isPortableName(n), n) }
    }

    func testNotPortable() {
        for n in ["", "CON", "CON.md", "Con .md", "NUL.tar.gz", "COM1.md", "lpt9.md", "COM¹.md",
                  "Notes.", "Notes ", "a<b.md", "a?b.md", "a/b.md", "a\tb.md"] {
            XCTAssertFalse(isPortableName(n), n)
        }
    }

    func testHint() {
        XCTAssertNil(portableNameHint(""))
        XCTAssertNil(portableNameHint("Notes"))
        XCTAssertNil(portableNameHint("Notes ")) // trimmed, as the dialogs trim before saving
        XCTAssertEqual(portableNameHint("CON"), windowsNameHint)
    }
}
