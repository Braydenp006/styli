import XCTest
@testable import StyliKit

// "Bring in a folder": the core finds note folders and takes one in; here, the JSON it answers and how that reads.
final class FolderImportTest: XCTestCase {
    private let found = #"{"found":[{"path":"/x/Uni","name":"Uni","app":"obsidian","notes":120,"bytes":5400000,"can_import":true,"why":""},{"path":"/x/Old","name":"Old","app":"goodnotes","notes":3,"bytes":900,"can_import":false}]}"#
    private let report = #"{"folder":"Imported/Uni","md_notes":118,"notebooks":2,"files":40,"links_kept":3,"renamed":1,"skipped":["1 GoodNotes file"]}"#

    func testParseFound() {
        let got = FolderImport.parseFound(found)
        XCTAssertEqual(2, got.count)
        XCTAssertEqual("/x/Uni", got[0].path)
        XCTAssertEqual("obsidian", got[0].app)
        XCTAssertEqual(120, got[0].notes)
        XCTAssertEqual(5_400_000, got[0].bytes)
        XCTAssertTrue(got[0].canImport)
        XCTAssertEqual("", got[0].why)
        XCTAssertEqual("/x/Uni|obsidian", got[0].id)
        XCTAssertFalse(got[1].canImport)
        XCTAssertNil(got[1].why)
        XCTAssertEqual([], FolderImport.parseFound("nope"))
    }

    func testParseReport() {
        let got = FolderImport.parseReport(report)
        XCTAssertEqual("Imported/Uni", got?.folder)
        XCTAssertEqual(118, got?.mdNotes)
        XCTAssertEqual(2, got?.notebooks)
        XCTAssertEqual(40, got?.files)
        XCTAssertEqual(3, got?.linksKept)
        XCTAssertEqual(1, got?.renamed)
        XCTAssertEqual(["1 GoodNotes file"], got?.skipped)
        XCTAssertNil(FolderImport.parseReport("nope"))
    }

    func testParseReportLeavesOutWhatIsMissing() {
        let got = FolderImport.parseReport(#"{"folder":"Imported/Old","md_notes":1,"notebooks":0,"files":0,"links_kept":0,"renamed":0}"#)
        XCTAssertEqual([], got?.skipped)
        XCTAssertEqual("Imported/Old", got?.folder)
    }

    func testSizeText() {
        XCTAssertEqual("under 1 MB", FolderImport.sizeText(500))
        XCTAssertEqual("5 MB", FolderImport.sizeText(5_000_000))
        XCTAssertEqual("2.5 GB", FolderImport.sizeText(2_500_000_000))
    }

    func testFoundLine() {
        XCTAssertEqual("Uni: Obsidian vault, 120 notes, 5 MB", FolderImport.foundLine(FolderImport.parseFound(found)[0]))
    }

    func testSummary() {
        XCTAssertEqual(
            "Brought in Imported/Uni: 118 notes, 2 notebooks, 40 other files. 3 links named notes that weren't in the folder, so they stay as written. 1 name changed so every device can hold them. Left out: 1 GoodNotes file.",
            FolderImport.summary(FolderImport.parseReport(report)!))
        XCTAssertEqual(
            "Brought in Imported/Notes: 2 notes.",
            FolderImport.summary(FolderImport.parseReport(#"{"folder":"Imported/Notes","md_notes":2,"notebooks":0,"files":0,"links_kept":0,"renamed":0}"#)!))
        XCTAssertEqual(
            "Brought in Imported/Empty: nothing. Left out: 2 audio recordings.",
            FolderImport.summary(FolderImport.parseReport(#"{"folder":"Imported/Empty","md_notes":0,"notebooks":0,"files":0,"links_kept":0,"renamed":0,"skipped":["2 audio recordings"]}"#)!))
    }
}
