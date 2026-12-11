import XCTest
@testable import StyliKit

// Not from a Kotlin test: SyncCore.kt's itinerarium, search and storage reads, run against CoreAPITest's FakeCore, and
// the core's JSON as they read it.

final class CoreAPIItinTest: XCTestCase {
    func testThePathsAreListedWithTheirTimesInMilliseconds() throws {
        let core = FakeCore()
        core.answers["itinerariaJSON"] = #"[{"id":"p1","title":"Algebra","path":"Itineraria/Algebra.md","modified":"2026-01-02T03:04:05Z"},{"id":"p2","modified":"2026-01-02T04:04:05+01:00"},{"id":"p3","modified":"soon"}]"#
        XCTAssertEqual([
            SyncCore.PathListed(id: "p1", title: "Algebra", path: "Itineraria/Algebra.md", modified: 1_767_323_045_000),
            SyncCore.PathListed(id: "p2", title: "", path: "", modified: 1_767_323_045_000),
            SyncCore.PathListed(id: "p3", title: "", path: "", modified: 0),
        ], try core.itineraria())
        core.answers["itinerariaJSON"] = #"[{"title":"no id"}]"#
        XCTAssertThrowsError(try core.itineraria())
    }

    func testAPathOpensWithItsEntriesBoardAndEnding() throws {
        let core = FakeCore()
        core.answers["itinerariumJSON"] = #"""
            {"id":"p1","path":"Itineraria/A.md","version":"v1","conflict":false,"title":"A","description":"About",
             "entries":[{"title":"One","path":"../One.md","id":"n1","comment":"first","state":"here"}],
             "board":[{"id":"c1","kind":"text","x":10,"y":20,"text":"Hi"}],
             "ending":{"text":"The end.","made":"m","skip":["n2"],"extra":"x","stale":true}}
            """#
        let doc = try core.openPath("p1")
        XCTAssertEqual("p1", doc.id); XCTAssertEqual("Itineraria/A.md", doc.path); XCTAssertEqual("v1", doc.version)
        XCTAssertEqual("About", doc.description); XCTAssertFalse(doc.conflict)
        XCTAssertEqual([SyncCore.PathEntry(title: "One", path: "../One.md", id: "n1", comment: "first", state: "here")], doc.entries)
        XCTAssertEqual(1, doc.board?.count); XCTAssertEqual("c1", doc.board?.first?.id); XCTAssertEqual(20, doc.board?.first?.y)
        XCTAssertEqual(PathEnding("The end.", "m", ["n2"], "x", true), doc.ending)
        XCTAssertEqual(["itinerariumJSON p1"], core.asked)

        core.answers["itinerariumJSON"] = #"{"id":"p2","version":"v2","conflict":true}"#
        let bare = try core.openPath("p2")
        XCTAssertNil(bare.board); XCTAssertNil(bare.ending); XCTAssertEqual([], bare.entries); XCTAssertTrue(bare.conflict)
        core.answers["itinerariumJSON"] = #"{"id":"p3"}"#
        XCTAssertThrowsError(try core.openPath("p3")) // no version
    }

    func testSavingSendsTheWholePathAndOnlyTheBoardAndEndingGiven() throws {
        let core = FakeCore()
        core.answers["saveItinerarium"] = "v2"
        let entries = [SyncCore.PathEntry(title: "One", path: "../One.md", id: "n1", comment: "c", state: "here")]
        XCTAssertEqual("v2", try core.savePath("p1", "A", "About", entries, "v1"))
        let sent = try CoreJson.object(String(core.asked[0].dropFirst("saveItinerarium p1 ".count)))
        XCTAssertEqual(["base", "description", "entries", "title"], sent.keys.sorted())
        XCTAssertEqual("v1", CoreJson.string(sent["base"]))
        let e = try CoreJson.objects(sent["entries"])
        XCTAssertEqual(["comment", "id", "path", "title"], e[0].keys.sorted()) // the state is only shown, never saved
        XCTAssertEqual("../One.md", CoreJson.string(e[0]["path"]))

        let card = BoardCard(id: "c1", kind: "text", on: "", x: 1, y: 2, text: "Hi", items: [], notes: [], made: "", extra: "", stale: false)
        _ = try core.savePath("p1", "A", "", [], "v2", [card], PathEnding("", "m", ["n2"]))
        let both = try CoreJson.object(String(core.asked[1].dropFirst("saveItinerarium p1 ".count)))
        let board = try CoreJson.objects(both["board"])
        XCTAssertEqual("c1", CoreJson.string(board[0]["id"])); XCTAssertEqual(2, CoreJson.int(board[0]["y"]))
        let ending = try XCTUnwrap(both["ending"] as? [String: Any])
        XCTAssertEqual("", CoreJson.string(ending["text"])); XCTAssertEqual(["n2"], try CoreJson.strings(ending["skip"]))
    }

    func testANotesHeadingsSectionAndOverview() throws {
        let core = FakeCore()
        core.answers["noteHeadingsJSON"] = #"{"headings":[{"level":1,"text":"Top"},{"level":2,"text":"Part"}]}"#
        let hs = try core.noteHeadings("n1")
        XCTAssertEqual([1, 2], hs.map(\.0)); XCTAssertEqual(["Top", "Part"], hs.map(\.1))
        core.answers["noteSectionJSON"] = #"{"found":true,"text":"Some text"}"#
        XCTAssertEqual("Some text", try core.noteSection("n1", "Part"))
        core.answers["noteSectionJSON"] = #"{"found":false}"#
        XCTAssertNil(try core.noteSection("n1", "Gone"))
        core.answers["itinOverviewJSON"] = #"{"text":"Both notes.","made":"t"}"#
        let (text, made) = try core.overview(["n1", "n2"])
        XCTAssertEqual("Both notes.", text); XCTAssertEqual("t", made)
        XCTAssertEqual(["noteHeadingsJSON n1", "noteSectionJSON n1 Part", "noteSectionJSON n1 Gone", #"itinOverviewJSON ["n1","n2"]"#], core.asked)
        core.ids = ["A.md": "n9"]
        XCTAssertEqual("n9", try core.noteId("A.md")); XCTAssertEqual("", try core.noteId("B.md"))
    }

    func testSuggestedPathsAreReadAndAreNoneWhenTheyCannotBeAsked() throws {
        let core = FakeCore()
        core.answers["suggestedJSON"] = #"{"suggested":[{"key":"k1","title":"T","about":"A","steps":[{"id":"n1","title":"One","path":"One.md","note":"start"}]}]}"#
        XCTAssertEqual([SyncCore.SuggestedPath(key: "k1", title: "T", about: "A", steps: [SyncCore.SuggestedStep(id: "n1", title: "One", path: "One.md", note: "start")])], core.suggestedPaths())
        core.answers["suggestedJSON"] = #"{"suggested":[{"title":"no key"}]}"#
        XCTAssertEqual([], core.suggestedPaths())
        core.fail["suggestedJSON"] = "offline"
        XCTAssertEqual([], core.suggestedPaths())
        core.isPaired = false; core.fail = [:]; core.asked = []
        XCTAssertEqual([], core.suggestedPaths())
        XCTAssertEqual([], core.asked)
        core.answers["newItinerarium"] = "p9"; core.answers["acceptSuggested"] = "p8"
        XCTAssertEqual("p9", try core.newPath("New"))
        XCTAssertEqual("p8", try core.acceptSuggested("k1"))
        try core.dismissSuggested("k2")
        XCTAssertEqual(["newItinerarium New", "acceptSuggested k1", "dismissSuggested k2"], core.asked)
    }

    func testNotesNotHereDownloadsAndTheAtriumsSearch() throws {
        let core = FakeCore()
        core.answers["notHereJSON"] = #"[{"id":"n1","path":"Maths/Algebra.ink","kind":"ink","downloading":true},{"id":"n2","path":"B.md"}]"#
        XCTAssertEqual([SyncCore.NotHere(id: "n1", path: "Maths/Algebra.ink", kind: "ink", downloading: true),
                        SyncCore.NotHere(id: "n2", path: "B.md", kind: "", downloading: false)], try core.notHere())
        core.answers["download"] = "true"
        XCTAssertTrue(try core.download("n1"))
        core.answers["download"] = "false"
        XCTAssertFalse(try core.download("n1"))
        core.answers["searchAtrium"] = #"{"hits":[{"id":"n1","title":"Algebra","path":"Maths/Algebra.ink","snippet":"\u0001rings\u0002"}]}"# // as Go escapes them
        XCTAssertEqual([SyncCore.AtriumHit(id: "n1", title: "Algebra", path: "Maths/Algebra.ink", snippet: "\u{1}rings\u{2}")], core.searchAtrium("rings"))
        core.fail["searchAtrium"] = "too old"
        XCTAssertNil(core.searchAtrium("rings"))
        core.isPaired = false; core.fail = [:]
        XCTAssertNil(core.searchAtrium("rings"))
        // As the app calls it, through an optional CoreAPI and with no try: the String overload, not the core's own.
        let api: CoreAPI? = core
        XCTAssertNil(api?.searchAtrium("rings"))
        core.answers["nexus"] = "{}"
        XCTAssertEqual("{}", try core.nexus())
    }
}
