import XCTest
@testable import StyliKit

final class NotHereTest: XCTestCase {
    func testNamesAndFolders() {
        XCTAssertEqual("Algebra", notHereName("Maths/Algebra.ink"))
        XCTAssertEqual("plan", notHereName("plan.md"))
        XCTAssertEqual("Slides", notHereName("A/B/Slides.PDF"))
        XCTAssertEqual(["Maths"], notHereFolder("Maths/Algebra.ink"))
        XCTAssertEqual([String](), notHereFolder("plan.md"))
        let list = [
            SyncCore.NotHere(id: "1", path: "Maths/Algebra.ink", kind: "ink", downloading: false),
            SyncCore.NotHere(id: "2", path: "plan.md", kind: "markdown", downloading: false),
            SyncCore.NotHere(id: "3", path: "Maths/Deep/x.md", kind: "markdown", downloading: true),
        ]
        XCTAssertEqual(["1"], notHereIn(list, ["Maths"]).map { $0.id })
        XCTAssertEqual(["2"], notHereIn(list, []).map { $0.id })
    }
}
