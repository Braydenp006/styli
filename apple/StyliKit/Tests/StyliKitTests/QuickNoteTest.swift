import XCTest
@testable import StyliKit

/// Quick notes (DESIGN.md, "Quick notes"): named by the time, made in the top-level Quick notes folder.
final class QuickNoteTest: XCTestCase {
    private let toronto = TimeZone(identifier: "America/Toronto")!

    /// ZonedDateTime.of(...).toInstant().toEpochMilli().
    private func millis(_ y: Int, _ mo: Int, _ d: Int, _ h: Int, _ mi: Int, _ s: Int) -> Int {
        var c = Calendar(identifier: .gregorian); c.timeZone = toronto
        return Int(c.date(from: DateComponents(year: y, month: mo, day: d, hour: h, minute: mi, second: s))!.timeIntervalSince1970 * 1000)
    }

    private lazy var at = millis(2026, 12, 11, 14, 32, 59)

    func testNameIsTheMinuteWithADot() {
        XCTAssertEqual("Dec 11 14.32", quickNoteName(at, toronto))
        XCTAssertEqual("Jan 3 09.05", quickNoteName(millis(2027, 1, 3, 9, 5, 0), toronto))
    }

    func testMadeInQuickNotesWhichIsMadeOnce() throws {
        let t = at
        let lib = Library { t }
        let a = try lib.quickNote(NewFileLook(template: .lined))
        let b = try lib.quickNote()
        let folder = try lib.root.folders.filter { $0.name == QUICK_NOTES_FOLDER }.single
        XCTAssertEqual(2, folder.files.count)
        XCTAssertTrue(folder.files[0] === a && folder.files[1] === b)
        XCTAssertEqual(FileKind.ink, a.kind)
        XCTAssertEqual(Template.lined, a.notebook!.current.page.template)
        XCTAssertEqual(quickNoteName(at) + " 2", b.name) // two in one minute: the second gets the next free name
        XCTAssertTrue(folder === (try lib.folderAtPath(QUICK_NOTES_FOLDER)))
    }

    func testPhoneQuickNoteIsMarkdownBesideTheInkOnes() throws {
        let t = at
        let lib = Library { t }
        let ink = try lib.quickNote()
        let md = try lib.quickMarkdown()
        let folder = try lib.folderAtPath(QUICK_NOTES_FOLDER)
        XCTAssertEqual(FileKind.markdown, md.kind)
        XCTAssertTrue(folder.files.contains { $0 === md } && folder.files.contains { $0 === ink })
        XCTAssertEqual(quickNoteName(at), ink.name)
        XCTAssertEqual(quickNoteName(at) + " 2", md.name) // one name per minute, whatever the kind
    }
}
