import XCTest
@testable import StyliKit

// Not from a Kotlin test: SyncCore.kt's paths, cards, search and storage reads, run against CoreAPITest's FakeCore, and
// the core's JSON as they read it.

final class CoreAPIPathsTest: XCTestCase {
    func testThePathsAreListedWithTheirTimesInMilliseconds() throws {
        let core = FakeCore()
        core.answers["pathsJSON"] = #"[{"id":"p1","title":"Algebra","path":"Paths/Algebra.md","modified":"2026-01-02T03:04:05Z","stops":3,"about":"Rings first"},{"id":"p2","modified":"2026-01-02T04:04:05+01:00"},{"id":"p3","modified":"soon"}]"#
        XCTAssertEqual([
            SyncCore.PathListed(id: "p1", title: "Algebra", path: "Paths/Algebra.md", modified: 1_767_323_045_000, stops: 3, about: "Rings first"),
            SyncCore.PathListed(id: "p2", title: "", path: "", modified: 1_767_323_045_000),
            SyncCore.PathListed(id: "p3", title: "", path: "", modified: 0),
        ], try core.paths())
        core.answers["pathsJSON"] = #"[{"title":"no id"}]"#
        XCTAssertThrowsError(try core.paths())
    }

    func testAPathOpensWithItsEntriesAndOverview() throws {
        let core = FakeCore()
        core.answers["pathJSON"] = #"""
            {"id":"p1","path":"Paths/A.md","version":"v1","conflict":false,"title":"A","description":"About",
             "entries":[{"title":"One","path":"../One.md","id":"n1","comment":"start","state":"here"},{"title":"Two","path":"../Two.md","id":"","comment":"","state":"missing"}],
             "overview":{"text":"The end.","made":"m","skip":["n2"],"extra":"x","stale":true}}
            """#
        let doc = try core.openPath("p1")
        XCTAssertEqual("p1", doc.id); XCTAssertEqual("Paths/A.md", doc.path); XCTAssertEqual("v1", doc.version)
        XCTAssertEqual("A", doc.title); XCTAssertEqual("About", doc.description); XCTAssertFalse(doc.conflict)
        XCTAssertEqual([SyncCore.PathEntry(title: "One", path: "../One.md", id: "n1", comment: "start", state: "here"),
                        SyncCore.PathEntry(title: "Two", path: "../Two.md", id: "", comment: "", state: "missing")], doc.entries)
        XCTAssertEqual(PathOverview("The end.", "m", ["n2"], "x", true), doc.overview)
        XCTAssertEqual(["pathJSON p1"], core.asked)

        core.answers["pathJSON"] = #"{"id":"p2","version":"v2","conflict":true}"#
        let bare = try core.openPath("p2")
        XCTAssertNil(bare.overview); XCTAssertEqual([], bare.entries); XCTAssertTrue(bare.conflict)
        core.answers["pathJSON"] = #"{"id":"p3"}"#
        XCTAssertThrowsError(try core.openPath("p3")) // no version
    }

    func testSavingSendsTheWholePathAndOnlyAnOverviewGiven() throws {
        let core = FakeCore()
        core.answers["savePath"] = "v2"
        let entries = [SyncCore.PathEntry(title: "One", path: "../One.md", id: "n1", comment: "c", state: "here")]
        XCTAssertEqual("v2", try core.savePath("p1", "A", "About", entries, "v1"))
        let sent = try CoreJson.object(String(core.asked[0].dropFirst("savePath p1 ".count)))
        XCTAssertEqual(["base", "description", "entries", "title"], sent.keys.sorted())
        XCTAssertEqual("v1", CoreJson.string(sent["base"]))
        let e = try CoreJson.objects(sent["entries"])
        XCTAssertEqual(["comment", "id", "path", "title"], e[0].keys.sorted()) // the state is only shown, never saved
        XCTAssertEqual("../One.md", CoreJson.string(e[0]["path"]))

        _ = try core.savePath("p1", "A", "", [], "v2", PathOverview("", "m", ["n2"]))
        let both = try CoreJson.object(String(core.asked[1].dropFirst("savePath p1 ".count)))
        let overview = try XCTUnwrap(both["overview"] as? [String: Any])
        XCTAssertEqual("", CoreJson.string(overview["text"])); XCTAssertEqual(["n2"], try CoreJson.strings(overview["skip"]))
        core.ids = ["A.md": "n9"]
        XCTAssertEqual("n9", try core.noteId("A.md")); XCTAssertEqual("", try core.noteId("B.md"))
    }

    func testANotesCardsAreReadPutAndTakenAway() throws {
        let core = FakeCore()
        core.answers["cardsJSON"] = #"{"cards":[{"id":"c1","kind":"todo","text":"Do","items":[{"done":false,"text":"a"},{"done":true,"text":"b"}]}],"version":"v1","readonly":false,"open":1}"#
        let got = try core.cards("n1")
        XCTAssertEqual(NoteCardsLoaded([NoteCard("c1", "todo", "Do", [CardItem(false, "a"), CardItem(true, "b")])], "v1", false, 1), got)
        core.answers["putCard"] = #"{"cards":[],"version":"v2"}"#
        _ = try core.putCard("n1", NoteCard("c2", "sticky", "Hi"), 0)
        core.answers["removeCard"] = #"{"cards":[]}"#
        _ = try core.removeCard("n1", "c2")
        XCTAssertEqual("cardsJSON n1", core.asked[0])
        XCTAssertTrue(core.asked[1].hasPrefix("putCard n1 {"))
        XCTAssertTrue(core.asked[1].hasSuffix(" 0"))
        XCTAssertEqual("removeCard n1 c2", core.asked[2])
        let sent = try CoreJson.object(String(core.asked[1].dropFirst("putCard n1 ".count).dropLast(2)))
        XCTAssertEqual("c2", CoreJson.string(sent["id"])); XCTAssertEqual("sticky", CoreJson.string(sent["kind"])); XCTAssertEqual("Hi", CoreJson.string(sent["text"]))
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
        core.answers["newPath"] = "p9"; core.answers["acceptSuggested"] = "p8"
        XCTAssertEqual("p9", try core.newPath("New"))
        XCTAssertEqual("p8", try core.acceptSuggested("k1"))
        try core.dismissSuggested("k2")
        XCTAssertEqual(["newPath New", "acceptSuggested k1", "dismissSuggested k2"], core.asked)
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
