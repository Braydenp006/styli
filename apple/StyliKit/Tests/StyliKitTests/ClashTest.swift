import XCTest
@testable import StyliKit

final class ClashTest: XCTestCase {
    private func of(page: String = "v", deleted: Bool = false, cover: Bool = false, merge: Bool = true) -> Clash {
        Clash(copy: "conflict-page-001-x.stylog", copyVersion: "c", page: "page-001.stylog", pageVersion: page, deleted: deleted, cover: cover, canMerge: merge)
    }
    private func names(_ c: Clash) -> [String] { c.choices().map { $0.0 } }

    func testReadsWhatTheCoreSends() throws {
        let got = try Clashes.parse(#"{"id":"abc","flagged":true,"clashes":[{"copy":"conflict-page-001-x.stylog","copy_version":"c","page":"page-001.stylog","page_version":"v","deleted":false,"cover":false,"can_merge":true}]}"#)
        XCTAssertEqual("abc", got.id); XCTAssertTrue(got.flagged)
        XCTAssertEqual([of()], got.list)
        XCTAssertTrue(try Clashes.parse(#"{"id":"abc","flagged":false,"clashes":[]}"#).list.isEmpty)
    }

    func testOffersOnlyWhatTheCoreAllows() {
        XCTAssertEqual(["atrium", "device", "both", "merge"], names(of()))
        XCTAssertEqual(["atrium", "device", "both"], names(of(merge: false)))
        XCTAssertEqual(["atrium", "device"], names(of(cover: true, merge: false)))
        XCTAssertEqual(["device", "atrium"], names(of(page: "", merge: false)))
        XCTAssertEqual(["keep", "delete"], names(of(deleted: true, merge: false)))
        XCTAssertEqual(["delete"], names(of(page: "", deleted: true, merge: false)))
    }
}
