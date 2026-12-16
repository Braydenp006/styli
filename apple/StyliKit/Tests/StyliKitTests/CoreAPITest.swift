import XCTest
@testable import StyliKit

// Not from a Kotlin test: the state classes that talk to the core (Kotlin has no tests for them), run against a fake core,
// and the core's JSON as they read it.

/// A fake Go core: answers from what a test sets, and remembers what it was asked.
final class FakeCore: CoreAPI {
    var isPaired = true
    var ids: [String: String] = [:]
    var answers: [String: String] = [:] // by method name
    var fail: [String: String] = [:] // method name to the error it throws
    var asked: [String] = []

    private func answer(_ name: String, _ args: String...) throws -> String {
        asked.append(([name] + args).joined(separator: " "))
        if let e = fail[name] { throw NSError(domain: "go", code: 1, userInfo: [NSLocalizedDescriptionKey: e]) }
        return answers[name] ?? "{}"
    }

    func paired() -> Bool { isPaired }
    func syncNow() throws { _ = try answer("syncNow") }
    func idForPath(_ rel: String?) throws -> String { ids[rel ?? ""] ?? "" }
    func noteIDsJSON() throws -> String { String(data: try JSONSerialization.data(withJSONObject: ids), encoding: .utf8)! }
    func history(_ id: String?) throws -> String { try answer("history", id!) }
    func setHistory(_ id: String?, to: String?) throws -> String { try answer("setHistory", id!, to!) }
    func version(_ id: String?, vid: String?) throws -> String { try answer("version", id!, vid!) }
    func restore(_ id: String?, vid: String?) throws -> String { try answer("restore", id!, vid!) }
    func aiFlags(_ id: String?) throws -> String { try answer("aiFlags", id!) }
    func setAiFlag(_ id: String?, to: String?) throws -> String { try answer("setAiFlag", id!, to!) }
    func related(_ id: String?) throws -> String { try answer("related", id!) }
    func dismissRelated(_ id: String?, other: String?) throws { _ = try answer("dismissRelated", id!, other!) }
    func convertNow(_ id: String?) throws -> String { try answer("convertNow", id!) }
    func conversion(_ id: String?) throws -> String { try answer("conversion", id!) }
    func convertLater(_ id: String?) throws -> String { try answer("convertLater", id!) }
    func pathOverviewJSON(_ idsJSON: String?) throws -> String { try answer("pathOverviewJSON", idsJSON!) }
    func pathsJSON() throws -> String { try answer("pathsJSON") }
    func pathJSON(_ id: String?) throws -> String { try answer("pathJSON", id!) }
    func savePath(_ id: String?, js: String?) throws -> String { try answer("savePath", id!, js!) }
    func newPath(_ title: String?) throws -> String { try answer("newPath", title!) }
    func cardsJSON(_ id: String?) throws -> String { try answer("cardsJSON", id!) }
    func putCard(_ id: String?, cardJSON: String?, at: Int) throws -> String { try answer("putCard", id!, cardJSON!, String(at)) }
    func removeCard(_ id: String?, cardID: String?) throws -> String { try answer("removeCard", id!, cardID!) }
    func suggestedJSON() throws -> String { try answer("suggestedJSON") }
    func dismissSuggested(_ key: String?) throws { _ = try answer("dismissSuggested", key!) }
    func acceptSuggested(_ key: String?) throws -> String { try answer("acceptSuggested", key!) }
    func nexus() throws -> String { try answer("nexus") }
    func notHereJSON() throws -> String { try answer("notHereJSON") }
    func download(_ id: String?, ret0_: UnsafeMutablePointer<ObjCBool>?) throws { ret0_?.pointee = ObjCBool(try answer("download", id!) == "true") }
    func searchAtrium(_ q: String?) throws -> String { try answer("searchAtrium", q!) }
    func searchMeaning(_ q: String?) throws -> String { try answer("searchMeaning", q!) }
    func pdfPresetsJSON() throws -> String { "{\"presets\":[]}" }
}

final class CoreAPITest: XCTestCase {
    private let root = URL(fileURLWithPath: "/notes")
    private let folder = URL(fileURLWithPath: "/notes/Maths/Algebra.ink")

    func testAPathsOverviewIsAskedForByTheStopsIds() throws {
        let core = FakeCore()
        core.answers["pathOverviewJSON"] = #"{"text":"The whole path.","made":"0123456789abcdef","skip":["c"]}"#
        XCTAssertEqual(PathOverview("The whole path.", "0123456789abcdef", ["c"]), try core.pathOverview(["b", "a"]))
        XCTAssertEqual([#"pathOverviewJSON ["b","a"]"#], core.asked)
        core.fail["pathOverviewJSON"] = "pair this device with an atrium to write overviews"
        XCTAssertThrowsError(try core.pathOverview(["a"])) { XCTAssertEqual("pair this device with an atrium to write overviews", IOException.messageOf($0)) }
    }

    func testTheSwitchesAreReadAndFlippedByTheNotesId() {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1"]
        core.answers["aiFlags"] = #"{"locked":true,"pinned":false}"#
        core.answers["setAiFlag"] = #"{"locked":true,"pinned":true}"#
        let c = AiFlagsController(core: { core }, root: root, folder: { self.folder })
        c.load()
        XCTAssertEqual(AiFlags(locked: true, pinned: false), c.flags)
        c.set(lock: false, on: true)
        XCTAssertEqual(AiFlags(locked: true, pinned: true), c.flags)
        XCTAssertEqual(["aiFlags n1", "setAiFlag n1 pin"], core.asked)
        XCTAssertFalse(c.busy)
    }

    func testAnAtriumTooOldForTheSwitchesHidesThemAndOtherErrorsAreSaid() {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1"]
        core.fail["aiFlags"] = "the atrium couldn't be reached"
        let c = AiFlagsController(core: { core }, root: root, folder: { self.folder })
        c.load()
        XCTAssertEqual("the atrium couldn't be reached", c.error); XCTAssertTrue(c.supported)
        core.fail["aiFlags"] = "the atrium is too old for this"
        c.load()
        XCTAssertFalse(c.supported)
        let unsynced = AiFlagsController(core: { core }, root: root, folder: { URL(fileURLWithPath: "/notes/Other.ink") })
        unsynced.set(lock: true, on: true)
        XCTAssertEqual("this notebook is not synced yet", unsynced.error)
    }

    func testVersionsAreListedReadAndRestored() {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1"]
        core.answers["history"] = #"{"versions":[{"id":"v2","time":"2026-12-02T14:38:00Z"},{"id":"v1"}],"enabled":true}"#
        core.answers["version"] = #"{"text":"old words"}"#
        let c = VersionsController(core: { core }, root: root, folder: { self.folder })
        c.load()
        XCTAssertEqual(VersionsInfo(rows: [VersionRow(id: "v2", time: "2026-12-02T14:38:00Z"), VersionRow(id: "v1", time: "")], keep: true), c.info)
        c.read(VersionRow(id: "v2", time: "2026-12-02T14:38:00Z"))
        XCTAssertEqual("old words", c.readText)
        var said: [String] = []
        c.restore { said.append($0) }
        XCTAssertNil(c.reading)
        XCTAssertEqual(1, said.count)
        XCTAssertEqual(["history n1", "version n1 v2", "restore n1 v2", "syncNow", "history n1"], core.asked)
    }

    func testRelatedNotesKnowWhichAreHereAndADismissedOneGoes() {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1", "Bio.md": "n2"]
        core.answers["related"] = #"{"related":[{"id":"n2","title":"Bio"},{"id":"n3","title":"Far"}],"waiting":0}"#
        var opened: [String] = []
        let files = ["/notes/Bio.md", "/elsewhere/x.md"]
        let c = RelatedController(core: { core }, root: root, folder: { self.folder }, files: { files },
                                  disk: { URL(fileURLWithPath: $0) }, open: { opened.append($0) })
        c.load()
        guard case let .rows(rows, _)? = c.ui else { return XCTFail("not rows") }
        XCTAssertEqual([true, false], rows.map { $0.local })
        c.open(rows[0]); c.open(rows[1])
        XCTAssertEqual(["/notes/Bio.md"], opened)
        core.answers["related"] = #"{"related":[{"id":"n3","title":"Far"}],"waiting":2}"#
        c.dismiss(rows[0]) { XCTFail($0) }
        guard case let .rows(left, waiting)? = c.ui else { return XCTFail("not rows") }
        XCTAssertEqual(["n3"], left.map { $0.id })
        XCTAssertEqual("Looking for related notes: 2 pairs still to check", waiting)
    }

    func testConvertNowSavesFirstAndPressesMakeOlderPollsStale() {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1"]
        core.answers["convertNow"] = #"{"reader":true,"converting":true,"done":1,"total":4}"#
        core.answers["convertLater"] = #"{"reader":true,"waiting":true}"#
        var said: [String] = []
        var problems = ["the disk is full"]
        let c = ConvertController(core: { core }, root: root, folder: { self.folder }, save: { problems }, notice: { said.append($0) })
        c.convertNow()
        XCTAssertEqual([ConvertState.saveFailed("the disk is full")], said)
        XCTAssertNil(c.conv)
        problems = []
        c.convertNow()
        XCTAssertEqual(Conversion(reader: true, converting: true, waiting: false, done: 1, total: 4, failed: 0), c.conv)
        c.cancel()
        XCTAssertEqual(true, c.conv?.waiting)
        XCTAssertFalse(c.ended)
        XCTAssertEqual(ConvertState.CANCELLED, said.last)
    }

    func testThePollStopsWhenItsTaskIsCancelled() async throws {
        let core = FakeCore(); core.ids = ["Maths/Algebra.ink": "n1"]
        core.answers["conversion"] = #"{"reader":true,"converting":true,"done":2,"total":4}"#
        let c = ConvertController(core: { core }, root: root, folder: { self.folder }, save: { [] }, notice: { _ in })
        let task = Task { try await c.poll { true } }
        try await Task.sleep(nanoseconds: 200_000_000)
        task.cancel()
        do { try await task.value; XCTFail("the poll ended by itself") } catch is CancellationError {}
        XCTAssertEqual(2, c.conv?.done)
    }

    func testTheNexusMapIsReadFromTheAtriumsJson() throws {
        let m = try NexusMap.parse(#"{"nodes":[{"id":"a","title":"A","x":0,"y":1,"topic":0,"kind":"notebook"},{"id":"b","x":2,"y":3,"topic":5}],"edges":[{"a":0,"b":1,"score":0.5,"reason":"r"}],"topics":[{"name":"T","tone":0.2}]}"#)
        XCTAssertEqual(["a", "b"], m.ids); XCTAssertEqual(["A", ""], m.titles)
        XCTAssertEqual([true, false], m.notebook)
        XCTAssertEqual([0, -1], m.topic)
        XCTAssertEqual([1.0, 3.0], m.y)
        XCTAssertTrue(m.near(1).elementsEqual([(0, "r")], by: ==))
        XCTAssertThrowsError(try NexusMap.parse(#"{"nodes":[],"edges":[{"a":0,"b":1}],"topics":[]}"#))
    }

    func testMiniJsonWritesBackWhatItReadInOrder() throws {
        let text = #"{"z":1,"a":[true,null,"x\n\u00e9"],"n":{"k":-2.50,"big":99999999999999999999},"e":"\u0001"}"#
        let m = try MiniJson.parse(text)
        XCTAssertEqual(["z", "a", "n", "e"], m.keys)
        XCTAssertEqual("{\n  \"z\": 1,\n  \"a\": [true, null, \"x\\né\"],\n  \"n\": {\n    \"k\": -2.5,\n    \"big\": 99999999999999999999\n  },\n  \"e\": \"\\u0001\"\n}\n", MiniJson.write(m))
        XCTAssertThrowsError(try MiniJson.parse("{\"a\":}"))
        XCTAssertThrowsError(try MiniJson.parse("{\"a\":1-}"))
    }

    func testSearchAtriumReadsPageNumber() {
        let core = FakeCore()
        core.answers["searchAtrium"] = #"{"hits":[{"id":"n1","title":"Algebra","path":"Maths/Algebra.ink","snippet":"...","page":3},{"id":"n2","title":"Notes","path":"Notes.md","snippet":"..."}]}"#
        let hits = core.searchAtrium("matrix")
        XCTAssertEqual([
            SyncCore.AtriumHit(id: "n1", title: "Algebra", path: "Maths/Algebra.ink", snippet: "...", page: 3),
            SyncCore.AtriumHit(id: "n2", title: "Notes", path: "Notes.md", snippet: "...", page: 0),
        ], hits)
    }
}
