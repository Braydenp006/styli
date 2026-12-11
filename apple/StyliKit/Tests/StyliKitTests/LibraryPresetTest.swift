import XCTest
@testable import StyliKit

private func names(_ f: Folder) -> [String] {
    var out: [String] = []; var q: Folder? = f
    while let x = q { if x.parent != nil { out.append(x.name) }; q = x.parent }
    return out.reversed()
}

final class LibraryPresetTest: XCTestCase {
    private var now = 1000
    private lazy var lib = Library { [unowned self] in self.now += 1; return self.now - 1 }

    func testEmptyPathIsTheRoot() throws {
        XCTAssertTrue(lib.root === (try lib.folderAtPath("")))
    }

    func testAPathMakesTheFoldersItNamesAndThenFindsThem() throws {
        let courses = try lib.folderAtPath("Courses/Biology")
        XCTAssertEqual(["Courses", "Biology"], names(courses))
        XCTAssertTrue(courses === (try lib.folderAtPath("Courses/Biology"))) // the same folder, not a second one
        XCTAssertEqual(1, lib.root.folders.count)
        XCTAssertEqual(1, try lib.root.folders.single.folders.count)
    }

    func testAnExistingFolderIsReused() throws {
        let courses = try lib.newFolder("Courses")
        let biology = try lib.folderAtPath("Courses/Biology")
        XCTAssertTrue(courses === biology.parent)
        XCTAssertEqual(1, lib.root.folders.count)
    }

    func testPartsAreTrimmedAndBlankOnesSkipped() throws {
        let f = try lib.folderAtPath(" Labs / 2026 ")
        XCTAssertEqual(["Labs", "2026"], names(f))
        XCTAssertTrue((try lib.root.folders.single) === f.parent)
        XCTAssertTrue(f.folders.isEmpty)
    }
}
