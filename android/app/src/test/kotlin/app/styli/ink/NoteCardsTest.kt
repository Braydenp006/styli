package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

// A note's sticky notes and to-dos as the app reads and writes them; the core keeps the same rules (core/internal/notecards).
class NoteCardsTest {
    @Test fun cardsAreReadFromTheCoresAnswer() {
        val l = NoteCards.parse("""{"cards":[{"id":"ABCD2345","kind":"sticky","text":"Hi"},{"id":"EFGH6789","kind":"todo","text":"Shop","items":[{"done":true,"text":"milk"},{"done":false,"text":"eggs"}]}],"version":"v1","readonly":false,"open":1}""")
        assertEquals(2, l.cards.size)
        assertEquals(NoteCard("ABCD2345", NoteCards.STICKY, "Hi"), l.cards[0])
        assertEquals(listOf(CardItem(true, "milk"), CardItem(false, "eggs")), l.cards[1].items)
        assertEquals("v1", l.version)
        assertEquals(1, NoteCards.openCount(l.cards))
    }

    @Test fun aCardGoesBackAsTheCoreReadsIt() {
        val c = NoteCard("ABCD2345", NoteCards.TODO, "Shop", listOf(CardItem(false, "eggs")))
        assertEquals(c, NoteCards.parse("""{"cards":[${NoteCards.toJson(c)}]}""").cards.single())
    }

    @Test fun openToDosAreCountedInWords() {
        assertEquals("", NoteCards.openText(0))
        assertEquals("1 to-do", NoteCards.openText(1))
        assertEquals("4 to-dos", NoteCards.openText(4))
    }

    @Test fun aNoteSplitsAtItsCardsMarker() {
        val md = "# Title\n\nText.\n\n<!-- styli:cards -->\n- [ ] eggs\n"
        val (body, block) = NoteCards.split(md)
        assertEquals("# Title\n\nText.\n", body)
        assertEquals("<!-- styli:cards -->\n- [ ] eggs", block)
        assertEquals(md, NoteCards.join(body, block))
        assertEquals("plain" to "", NoteCards.split("plain"))
        assertEquals("plain", NoteCards.join("plain", ""))
    }

    @Test fun aMarkerInsideACodeBlockIsOnlyText() {
        val md = "```\n<!-- styli:cards -->\n```\nafter"
        assertEquals(md to "", NoteCards.split(md))
    }

    @Test fun anEmptyNoteWithCardsIsOnlyTheBlock() {
        assertTrue(NoteCards.join("", "<!-- styli:cards -->\nx").startsWith("<!-- styli:cards -->"))
    }
}
