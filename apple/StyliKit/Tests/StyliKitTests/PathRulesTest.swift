// Ported from PathRulesTest.kt.

import XCTest
@testable import StyliKit

// The rules behind paths in the Nexus, with no screen: links, moving stops, finding notes to add, numerals and the route.
final class PathRulesTest: XCTestCase {
    func testALinkIsResolvedFromThePathFilesFolder() {
        XCTAssertEqual("ideas/a.md", pathTarget("Paths/Walk.md", "../ideas/a.md"))
        XCTAssertEqual("a.md", pathTarget("Walk.md", "a.md"))
        XCTAssertEqual("x/b/c.md", pathTarget("x/Walk.md", "./b/c.md"))
        XCTAssertNil(pathTarget("Walk.md", "../a.md"))
    }

    func testATargetBecomesALinkRelativeToThePathFile() {
        XCTAssertEqual("../ideas/a.md", pathLink("Paths/Walk.md", "ideas/a.md"))
        XCTAssertEqual("b.md", pathLink("Paths/Walk.md", "Paths/b.md"))
        XCTAssertEqual("x/a.md", pathLink("Walk.md", "x/a.md"))
    }

    func testAStopMovesToAnotherPlace() {
        XCTAssertEqual([2, 3, 1], moved([1, 2, 3], 0, 2))
        XCTAssertEqual([3, 1, 2], moved([1, 2, 3], 2, 0))
        XCTAssertEqual([1, 2, 3], moved([1, 2, 3], 1, 1))
        XCTAssertEqual([1, 2, 3], moved([1, 2, 3], 1, 7))
    }

    func testADragLandsOnTheNearestRowWithinTheList() {
        XCTAssertEqual(1, dragTarget(1, 0, 100, 4))
        XCTAssertEqual(3, dragTarget(1, 160, 100, 4))
        XCTAssertEqual(0, dragTarget(1, -140, 100, 4))
        XCTAssertEqual(3, dragTarget(2, 900, 100, 4))
        XCTAssertEqual(0, dragTarget(0, -500, 100, 4))
        XCTAssertEqual(2, dragTarget(2, 50, 0, 4)) // without a height it stays where it is
    }

    private let pathFile = "Paths/Walk.md"
    private let local = ["ideas/Apple.md": "Apple", "Banana.md": "banana", "Paths/Walk.md": "Walk"]
    private let atrium = [
        SyncCore.AtriumHit(id: "x", title: "Apple tart", path: "food/Apple tart.md", snippet: ""),
        SyncCore.AtriumHit(id: "y", title: "Apple", path: "ideas/Apple.md", snippet: ""),
    ]

    func testWhatIsHereComesFirstThenTheAtrium() {
        XCTAssertEqual(
            [SyncCore.PathEntry(title: "Apple", path: "../ideas/Apple.md", id: "", comment: ""),
             SyncCore.PathEntry(title: "Apple tart", path: "../food/Apple tart.md", id: "x", comment: "")],
            addChoices("app", local, atrium, pathFile))
    }

    func testThePathItselfIsNeverAChoiceAndABlankQueryOffersNothing() {
        let found = addChoices("A", local, atrium, pathFile)
        XCTAssertTrue(found.contains { $0.title == "banana" })
        XCTAssertFalse(found.contains { $0.title == "Walk" })
        XCTAssertEqual([], addChoices("  ", local, atrium, pathFile))
        XCTAssertEqual([SyncCore.PathEntry(title: "Apple", path: "../ideas/Apple.md", id: "", comment: "")], addChoices("app", local, nil, pathFile))
    }

    func testASuggestedStopShowsItsNoteWhenItHasOne() {
        XCTAssertEqual("Cells — Start here", suggestedStepText(SyncCore.SuggestedStep(id: "a", title: "Cells", path: "Cells.md", note: "Start here")))
        XCTAssertEqual("Cells", suggestedStepText(SyncCore.SuggestedStep(id: "a", title: "Cells", path: "Cells.md", note: "  ")))
    }

    func testStopsAreNumberedInRomanNumerals() {
        XCTAssertEqual("I", PathRules.roman(1))
        XCTAssertEqual("IV", PathRules.roman(4))
        XCTAssertEqual("IX", PathRules.roman(9))
        XCTAssertEqual("XIV", PathRules.roman(14))
        XCTAssertEqual("XL", PathRules.roman(40))
        XCTAssertEqual("MCMXCIX", PathRules.roman(1999))
        XCTAssertEqual("0", PathRules.roman(0))
        XCTAssertEqual("4000", PathRules.roman(4000))
    }

    func testStopsAreCountedInWords() {
        XCTAssertEqual("1 stop", PathRules.stopCount(1))
        XCTAssertEqual("0 stops", PathRules.stopCount(0))
        XCTAssertEqual("3 stops", PathRules.stopCount(3))
    }

    private func e(_ id: String, _ state: String = "here") -> SyncCore.PathEntry {
        SyncCore.PathEntry(title: id, path: "\(id).md", id: id, comment: "", state: state)
    }

    func testAnOverviewIsWrittenFromTheStopsThatCanBeRead() {
        let list = [e("a"), e("b", "trash"), e("c", "not_here"), e("d", "missing"), SyncCore.PathEntry(title: "New", path: "New.md", id: "", comment: "")]
        XCTAssertEqual(["a", "c"], PathRules.overviewNotes(list))
        XCTAssertEqual(["c"], PathRules.skippedTitles(list, ["c", "zz"]))
    }

    func testAStopOffTheMapSaysWhy() {
        XCTAssertEqual("Not on this device", PathRules.stateText("not_here"))
        XCTAssertNil(PathRules.stateText("here"))
        XCTAssertEqual("Not on the map: this note is in the trash.", PathRules.offMapText("trash"))
        XCTAssertEqual("Not on the map yet.", PathRules.offMapText("here"))
    }

    func testTheRouteGoesThroughTheStopsOnTheMapSolidWhereLinked() {
        let map = ["a": 0, "b": 1, "c": 2]
        let r = PathRules.route([e("a"), e("b"), e("gone", "missing"), e("x"), e("b"), e("c")], { map[$0] }, { p, q in (p == 0 && q == 1) || (p == 1 && q == 0) })
        XCTAssertEqual([0, 1, -1, -1, 1, 2], r.at)
        // The same note twice in a row draws no leg; a stop with no spot is passed over.
        XCTAssertEqual([PathRules.Leg(0, 1, true), PathRules.Leg(1, 2, false)], r.legs)
        XCTAssertEqual([], PathRules.route([e("a")], { map[$0] }, { _, _ in true }).legs)
    }

    func testWhereThisDeviceIsIsKeptPerPathNewestFirst() throws {
        XCTAssertEqual("", PathHere.at(nil, "p"))
        XCTAssertEqual("", PathHere.at("not json", "p"))
        var json = PathHere.set(nil, "p", "n1")
        json = PathHere.set(json, "q", "n2")
        json = PathHere.set(json, "p", "n3")
        XCTAssertEqual("n3", PathHere.at(json, "p"))
        XCTAssertEqual("n2", PathHere.at(json, "q"))
        let p = try XCTUnwrap(json.range(of: "\"p\"")), q = try XCTUnwrap(json.range(of: "\"q\""))
        XCTAssertTrue(p.lowerBound < q.lowerBound) // newest first
        var many: String? = nil
        for i in 0..<60 { many = PathHere.set(many, "p\(i)", "n") }
        XCTAssertEqual("", PathHere.at(many, "p0")) // the oldest go
        XCTAssertEqual("n", PathHere.at(many, "p59"))
    }

    func testAPathIsFittedIntoTheRoomBesideThePanel() throws {
        XCTAssertNil(fitPoints([], [], 800, 600, 48))
        let one = try XCTUnwrap(fitPoints([10], [20], 800, 600, 48))
        XCTAssertEqual(2.0, one.scale, accuracy: 1e-9)
        XCTAssertEqual(-20.0, one.x, accuracy: 1e-9); XCTAssertEqual(-40.0, one.y, accuracy: 1e-9) // the point sits in the middle
        let wide = try XCTUnwrap(fitPoints([0, 100], [0, 0], 1000, 600, 50, offsetX: -170))
        // The middle of the two points is 170 right of the stage's middle, in the room the panel leaves.
        XCTAssertEqual(170.0 - 50.0 * wide.scale, wide.x, accuracy: 1e-9)
        XCTAssertTrue(wide.scale * 100 <= 1000 - 100 - 340)
    }
}
