import XCTest
@testable import StyliKit

/// A seeded generator, in place of java.util.Random(seed): the tests only need numbers that repeat.
private struct SplitMix: RandomNumberGenerator {
    var state: UInt64
    init(_ seed: UInt64) { state = seed }
    mutating func next() -> UInt64 {
        state &+= 0x9E3779B97F4A7C15
        var z = state
        z = (z ^ (z >> 30)) &* 0xBF58476D1CE4E5B9
        z = (z ^ (z >> 27)) &* 0x94D049BB133111EB
        return z ^ (z >> 31)
    }
    mutating func nextFloat() -> Float { Float(next() >> 40) / Float(1 << 24) } // 0 up to 1, as Random.nextFloat
}

/// The board's rules on the tablet; the same cases as the web's itinlogic tests, so both read a board the same way.
final class ItinBoardTest: XCTestCase {
    private let stops = ["a", "b"]

    func testATiedCardFollowsItsStopWhenThePathIsReordered() {
        let card = BoardCard(id: "c", kind: "sticky", on: "b", x: 5, y: 100)
        XCTAssertEqual(ItinBoard.Place(ItinBoard.STOP_STEP + 5, 100), ItinBoard.cardPlace(card, stops))
        XCTAssertEqual(ItinBoard.Place(5, 100), ItinBoard.cardPlace(card, ["b", "a"]))
    }

    func testMovingACardKeepsItsOffsetFromItsStop() {
        let card = BoardCard(id: "c", kind: "todo", on: "b", x: 0, y: 140)
        let moved = ItinBoard.placeCard(card, ItinBoard.Place(ItinBoard.STOP_STEP + 40, 200), stops)
        XCTAssertEqual("b", moved.on); XCTAssertEqual(40, moved.x); XCTAssertEqual(200, moved.y)
        var elsewhere = card; elsewhere.on = "z"
        let gone = ItinBoard.placeCard(elsewhere, ItinBoard.Place(10, 20), stops) // its stop left the path
        XCTAssertEqual("", gone.on); XCTAssertEqual(10, gone.x)
        let far = ItinBoard.placeCard(BoardCard(id: "f", kind: "sticky"), ItinBoard.Place(5_000_000, -5_000_000), stops)
        XCTAssertEqual(ItinBoard.MAX_PLACE, far.x); XCTAssertEqual(-ItinBoard.MAX_PLACE, far.y)
    }

    func testRetyingACardLeavesItWhereItIs() {
        let card = BoardCard(id: "c", kind: "sticky", on: "a", x: 30, y: 140)
        let tied = ItinBoard.retie(card, "b", stops)
        XCTAssertEqual(ItinBoard.cardPlace(card, stops), ItinBoard.cardPlace(tied, stops))
        XCTAssertEqual(30 - ItinBoard.STOP_STEP, tied.x)
        let untied = ItinBoard.retie(card, "", stops)
        XCTAssertEqual(ItinBoard.Place(30, 140), ItinBoard.Place(untied.x, untied.y))
    }

    func testNewCardIdsLookLikeTheWebsOnes() throws {
        var g = SplitMix(1)
        let id = ItinBoard.newCardId(random: &g)
        XCTAssertNotNil(id.wholeMatch(of: try Regex("c[a-z0-9]{8}")), id)
        XCTAssertNotNil(ItinBoard.newCardId().wholeMatch(of: try Regex("c[a-z0-9]{8}")))
    }

    func testTextThatWouldReadBackAsMarkupIsCaught() {
        XCTAssertTrue(ItinBoard.readsAsMarkup("ok\n- [ ] item"))
        XCTAssertTrue(ItinBoard.readsAsMarkup("- [Notes](a.md)"))
        XCTAssertTrue(ItinBoard.readsAsMarkup("2. [Notes](a.md)"))
        XCTAssertTrue(ItinBoard.readsAsMarkup("<!-- styli:card=x -->"))
        XCTAssertFalse(ItinBoard.readsAsMarkup("Ask about [brackets] in class"))
        XCTAssertFalse(ItinBoard.readsAsMarkup("- plain dash"))
    }

    func testPiecePartReadsWhatAPieceShows() {
        func eq(_ a: (String, String), _ b: (String, String), line: UInt = #line) { XCTAssertTrue(a == b, "\(a) != \(b)", line: line) }
        eq(("heading", "Ratio: 2:1"), ItinBoard.piecePart("heading:Ratio: 2:1"))
        eq(("page", "page-0002.stylog"), ItinBoard.piecePart("page:page-0002.stylog"))
        eq(("", ""), ItinBoard.piecePart(""))
        eq(("", ""), ItinBoard.piecePart("chapter:3"))
    }

    func testAnAreaIsOnlyABoxOnThePage() {
        XCTAssertEqual(ItinBoard.Area(0.1, 0.2, 0.5, 0.3), ItinBoard.parseArea("0.1,0.2,0.5,0.3"))
        XCTAssertNil(ItinBoard.parseArea(""))
        XCTAssertNil(ItinBoard.parseArea("0.1,0.2,0.5"))
        XCTAssertNil(ItinBoard.parseArea("0.6,0,0.5,0.3"))
        XCTAssertNil(ItinBoard.parseArea("0.1,0.2,0,0.3"))
        XCTAssertNil(ItinBoard.parseArea("a,b,c,d"))
    }

    func testADragBecomesABoxInsideThePage() {
        XCTAssertEqual("0.1,0.2,0.5,0.3", ItinBoard.areaText(0.6, 0.5, 0.1, 0.2))
        XCTAssertEqual("0,0.5,0.3,0.5", ItinBoard.areaText(-0.2, 0.5, 0.3, 1.4))
        XCTAssertNil(ItinBoard.areaText(0.2, 0.2, 0.21, 0.6)) // too thin to read
        var r = SplitMix(7)
        for _ in 0..<2000 {
            guard let t = ItinBoard.areaText(r.nextFloat(), r.nextFloat(), r.nextFloat(), r.nextFloat()) else { continue }
            XCTAssertNotNil(ItinBoard.parseArea(t), t)
        }
    }

    func testAnOverviewSaysWhetherItStillFitsItsNotes() {
        XCTAssertEqual("empty", ItinBoard.overviewState(BoardCard(id: "o", kind: "overview")))
        XCTAssertEqual("ready", ItinBoard.overviewState(BoardCard(id: "o", kind: "overview", text: "A.", made: "0123456789abcdef")))
        XCTAssertEqual("stale", ItinBoard.overviewState(BoardCard(id: "o", kind: "overview", text: "A.", made: "0123456789abcdef", stale: true)))
    }

    func testTheBoardGoesBackAsTheCoreTakesIt() throws {
        let js = """
        {"board":[
            {"id":"p","kind":"piece","on":"a","x":0,"y":140,"text":"","items":[],"extra":"size=wide",
             "notes":[{"title":"Bio","path":"bio.ink","id":"n1","state":"here","part":"page:page-0002.stylog","area":"0.1,0.2,0.5,0.3"}]},
            {"id":"o","kind":"overview","on":"","x":-40,"y":12,"text":"Short.","items":[],"notes":[],"made":"0123456789abcdef","stale":true},
            {"id":"t","kind":"todo","on":"b","x":0,"y":0,"text":"Do","items":[{"done":true,"text":"Read"}],"notes":[]}]}
        """
        let board = ItinBoard.fromJson(try MiniJson.parse(js)["board"] as? [Any?])!
        XCTAssertEqual("here", board[0].notes[0].state)
        XCTAssertTrue(board[1].stale)
        XCTAssertEqual([BoardItem(done: true, text: "Read")], board[2].items)
        let back = try MiniJson.parse(MiniJson.write(["board": board.map { ItinBoard.toJson($0) } as [Any?]]))
        let cards = (back["board"] as! [Any?]).map { $0 as! JsonMap }
        let note = (cards[0]["notes"] as! [Any?]).map { $0 as! JsonMap }[0]
        // Kotlin compares the two maps; here the same keys, each with the same text.
        let want = ["title": "Bio", "path": "bio.ink", "id": "n1", "part": "page:page-0002.stylog", "area": "0.1,0.2,0.5,0.3"]
        XCTAssertEqual(Set(want.keys), Set(note.keys))
        for (k, v) in want { XCTAssertEqual(v, note[k] as? String) }
        XCTAssertEqual("size=wide", cards[0]["extra"] as? String)
        XCTAssertEqual("0123456789abcdef", cards[1]["made"] as? String)
        XCTAssertEqual(-40, cards[1]["x"] as? Int)
        XCTAssertFalse(cards[1].contains("stale"))
        XCTAssertFalse(cards[2].contains("made"))
        XCTAssertNil(ItinBoard.fromJson(nil))
    }

    func testEachPathRemembersItsOwnStop() {
        var js: String? = nil
        XCTAssertEqual("", ItinHere.at(js, "p1"))
        js = ItinHere.set(js, "p1", "n2")
        js = ItinHere.set(js, "p2", "n9")
        js = ItinHere.set(js, "p1", "n3")
        XCTAssertEqual("n3", ItinHere.at(js, "p1"))
        XCTAssertEqual("n9", ItinHere.at(js, "p2"))
        XCTAssertEqual("", ItinHere.at("{not json", "p1"))
        for i in 0..<60 { js = ItinHere.set(js, "q\(i)", "n") }
        XCTAssertEqual("", ItinHere.at(js, "p1")) // only the 50 most recent paths are kept
        XCTAssertEqual("n", ItinHere.at(js, "q59"))
    }

    func testAPiecesTextIsShownAsPlainLines() {
        let md = "Makes **ATP** in [mitochondria](bio.md).\n\n\n## Steps\n- [ ] Read `one`\n2. Two\n<!-- styli:x -->\n```\n# kept as code\n```\n\n"
        XCTAssertEqual(
            [
                ItinBoard.PieceLine("text", "Makes ATP in mitochondria."), ItinBoard.PieceLine("text", ""),
                ItinBoard.PieceLine("heading", "Steps"), ItinBoard.PieceLine("bullet", "Read one"), ItinBoard.PieceLine("bullet", "Two"),
                ItinBoard.PieceLine("code", "# kept as code"),
            ],
            ItinBoard.pieceLines(md)
        )
    }

    func testStopsAreNumberedInRomanNumeralsAsOnTheWeb() {
        XCTAssertEqual("I", ItinBoard.roman(1))
        XCTAssertEqual("IV", ItinBoard.roman(4))
        XCTAssertEqual("IX", ItinBoard.roman(9))
        XCTAssertEqual("XIV", ItinBoard.roman(14))
        XCTAssertEqual("XL", ItinBoard.roman(40))
        XCTAssertEqual("MCMXCIV", ItinBoard.roman(1994))
        XCTAssertEqual("MMMCMXCIX", ItinBoard.roman(3999))
        XCTAssertEqual("0", ItinBoard.roman(0))
        XCTAssertEqual("4000", ItinBoard.roman(4000))
    }
}
