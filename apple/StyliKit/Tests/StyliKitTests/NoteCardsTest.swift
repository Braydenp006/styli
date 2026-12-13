// Ported from NoteCardsTest.kt.

import XCTest
@testable import StyliKit

// A note's sticky notes and to-dos as the app reads and writes them; the core keeps the same rules (core/internal/notecards).
final class NoteCardsTest: XCTestCase {
    func testCardsAreReadFromTheCoresAnswer() throws {
        let l = try NoteCards.parse(#"{"cards":[{"id":"ABCD2345","kind":"sticky","text":"Hi"},{"id":"EFGH6789","kind":"todo","text":"Shop","items":[{"done":true,"text":"milk"},{"done":false,"text":"eggs"}]}],"version":"v1","readonly":false,"open":1}"#)
        XCTAssertEqual(2, l.cards.count)
        XCTAssertEqual(NoteCard("ABCD2345", NoteCards.STICKY, "Hi"), l.cards[0])
        XCTAssertEqual([CardItem(true, "milk"), CardItem(false, "eggs")], l.cards[1].items)
        XCTAssertEqual("v1", l.version)
        XCTAssertEqual(1, l.open)
        XCTAssertEqual(1, NoteCards.openCount(l.cards))
    }

    func testACardGoesBackAsTheCoreReadsIt() throws {
        let c = NoteCard("ABCD2345", NoteCards.TODO, "Shop", [CardItem(false, "eggs")])
        XCTAssertEqual([c], try NoteCards.parse("{\"cards\":[\(NoteCards.toJson(c))]}").cards)
        let odd = NoteCard("ZZZZ2345", "poll", "?", [], "colour=red")
        XCTAssertEqual([odd], try NoteCards.parse("{\"cards\":[\(NoteCards.toJson(odd))]}").cards) // a kind this version does not know is kept
    }

    func testOpenToDosAreCountedInWords() {
        XCTAssertEqual("", NoteCards.openText(0))
        XCTAssertEqual("1 to-do", NoteCards.openText(1))
        XCTAssertEqual("4 to-dos", NoteCards.openText(4))
    }

    func testANoteSplitsAtItsCardsMarker() {
        let md = "# Title\n\nText.\n\n<!-- styli:cards -->\n- [ ] eggs\n"
        let (body, block) = NoteCards.split(md)
        XCTAssertEqual("# Title\n\nText.\n", body)
        XCTAssertEqual("<!-- styli:cards -->\n- [ ] eggs", block)
        XCTAssertEqual(md, NoteCards.join(body, block))
        XCTAssertTrue(NoteCards.split("plain") == ("plain", ""))
        XCTAssertEqual("plain", NoteCards.join("plain", ""))
    }

    func testAMarkerInsideACodeBlockIsOnlyText() {
        let md = "```\n<!-- styli:cards -->\n```\nafter"
        XCTAssertTrue(NoteCards.split(md) == (md, ""))
        let mixed = "~~~\n```\n<!-- styli:cards -->\n~~~\n<!-- styli:cards -->\nx"
        XCTAssertEqual("<!-- styli:cards -->\nx", NoteCards.split(mixed).1) // backticks do not close a tilde fence
    }

    func testAnEmptyNoteWithCardsIsOnlyTheBlock() {
        XCTAssertTrue(NoteCards.join("", "<!-- styli:cards -->\nx").hasPrefix("<!-- styli:cards -->"))
    }

    func testANewCardsIdIsEightLettersOrDigits() {
        let id = newCardId()
        XCTAssertEqual(8, id.count)
        XCTAssertTrue(id.allSatisfy { ("a"..."z").contains($0) || ("0"..."9").contains($0) })
    }
}
