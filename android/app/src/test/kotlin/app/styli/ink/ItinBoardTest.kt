package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The board's rules on the tablet; the same cases as the web's itinlogic tests, so both read a board the same way. */
class ItinBoardTest {
    private val stops = listOf("a", "b")

    @Test fun aTiedCardFollowsItsStopWhenThePathIsReordered() {
        val card = BoardCard("c", "sticky", on = "b", x = 5, y = 100)
        assertEquals(ItinBoard.Place(ItinBoard.STOP_STEP + 5, 100), ItinBoard.cardPlace(card, stops))
        assertEquals(ItinBoard.Place(5, 100), ItinBoard.cardPlace(card, listOf("b", "a")))
    }

    @Test fun movingACardKeepsItsOffsetFromItsStop() {
        val card = BoardCard("c", "todo", on = "b", x = 0, y = 140)
        val moved = ItinBoard.placeCard(card, ItinBoard.Place(ItinBoard.STOP_STEP + 40, 200), stops)
        assertEquals("b", moved.on); assertEquals(40, moved.x); assertEquals(200, moved.y)
        val gone = ItinBoard.placeCard(card.copy(on = "z"), ItinBoard.Place(10, 20), stops) // its stop left the path
        assertEquals("", gone.on); assertEquals(10, gone.x)
        val far = ItinBoard.placeCard(BoardCard("f", "sticky"), ItinBoard.Place(5_000_000, -5_000_000), stops)
        assertEquals(ItinBoard.MAX_PLACE, far.x); assertEquals(-ItinBoard.MAX_PLACE, far.y)
    }

    @Test fun retyingACardLeavesItWhereItIs() {
        val card = BoardCard("c", "sticky", on = "a", x = 30, y = 140)
        val tied = ItinBoard.retie(card, "b", stops)
        assertEquals(ItinBoard.cardPlace(card, stops), ItinBoard.cardPlace(tied, stops))
        assertEquals(30 - ItinBoard.STOP_STEP, tied.x)
        val untied = ItinBoard.retie(card, "", stops)
        assertEquals(ItinBoard.Place(30, 140), ItinBoard.Place(untied.x, untied.y))
    }

    @Test fun newCardIdsLookLikeTheWebsOnes() {
        val id = ItinBoard.newCardId(java.util.Random(1))
        assertTrue(id, Regex("c[a-z0-9]{8}").matches(id))
    }

    @Test fun textThatWouldReadBackAsMarkupIsCaught() {
        assertTrue(ItinBoard.readsAsMarkup("ok\n- [ ] item"))
        assertTrue(ItinBoard.readsAsMarkup("- [Notes](a.md)"))
        assertTrue(ItinBoard.readsAsMarkup("2. [Notes](a.md)"))
        assertTrue(ItinBoard.readsAsMarkup("<!-- styli:card=x -->"))
        assertFalse(ItinBoard.readsAsMarkup("Ask about [brackets] in class"))
        assertFalse(ItinBoard.readsAsMarkup("- plain dash"))
    }

    @Test fun piecePartReadsWhatAPieceShows() {
        assertEquals("heading" to "Ratio: 2:1", ItinBoard.piecePart("heading:Ratio: 2:1"))
        assertEquals("page" to "page-0002.stylog", ItinBoard.piecePart("page:page-0002.stylog"))
        assertEquals("" to "", ItinBoard.piecePart(""))
        assertEquals("" to "", ItinBoard.piecePart("chapter:3"))
    }

    @Test fun anAreaIsOnlyABoxOnThePage() {
        assertEquals(ItinBoard.Area(0.1f, 0.2f, 0.5f, 0.3f), ItinBoard.parseArea("0.1,0.2,0.5,0.3"))
        assertNull(ItinBoard.parseArea(""))
        assertNull(ItinBoard.parseArea("0.1,0.2,0.5"))
        assertNull(ItinBoard.parseArea("0.6,0,0.5,0.3"))
        assertNull(ItinBoard.parseArea("0.1,0.2,0,0.3"))
        assertNull(ItinBoard.parseArea("a,b,c,d"))
    }

    @Test fun aDragBecomesABoxInsideThePage() {
        assertEquals("0.1,0.2,0.5,0.3", ItinBoard.areaText(0.6f, 0.5f, 0.1f, 0.2f))
        assertEquals("0,0.5,0.3,0.5", ItinBoard.areaText(-0.2f, 0.5f, 0.3f, 1.4f))
        assertNull(ItinBoard.areaText(0.2f, 0.2f, 0.21f, 0.6f)) // too thin to read
        val r = java.util.Random(7)
        repeat(2000) {
            val t = ItinBoard.areaText(r.nextFloat(), r.nextFloat(), r.nextFloat(), r.nextFloat()) ?: return@repeat
            assertNotNull(t, ItinBoard.parseArea(t))
        }
    }

    @Test fun anOverviewSaysWhetherItStillFitsItsNotes() {
        assertEquals("empty", ItinBoard.overviewState(BoardCard("o", "overview")))
        assertEquals("ready", ItinBoard.overviewState(BoardCard("o", "overview", text = "A.", made = "0123456789abcdef")))
        assertEquals("stale", ItinBoard.overviewState(BoardCard("o", "overview", text = "A.", made = "0123456789abcdef", stale = true)))
    }

    @Test fun theBoardGoesBackAsTheCoreTakesIt() {
        val js = """{"board":[
            {"id":"p","kind":"piece","on":"a","x":0,"y":140,"text":"","items":[],"extra":"size=wide",
             "notes":[{"title":"Bio","path":"bio.ink","id":"n1","state":"here","part":"page:page-0002.stylog","area":"0.1,0.2,0.5,0.3"}]},
            {"id":"o","kind":"overview","on":"","x":-40,"y":12,"text":"Short.","items":[],"notes":[],"made":"0123456789abcdef","stale":true},
            {"id":"t","kind":"todo","on":"b","x":0,"y":0,"text":"Do","items":[{"done":true,"text":"Read"}],"notes":[]}]}"""
        @Suppress("UNCHECKED_CAST")
        val board = ItinBoard.fromJson(MiniJson.parse(js)["board"] as List<Any?>)!!
        assertEquals("here", board[0].notes[0].state)
        assertTrue(board[1].stale)
        assertEquals(listOf(BoardItem(true, "Read")), board[2].items)
        val back = MiniJson.parse(MiniJson.write(mapOf("board" to board.map(ItinBoard::toJson))))
        @Suppress("UNCHECKED_CAST")
        val cards = back["board"] as List<Map<String, Any?>>
        @Suppress("UNCHECKED_CAST")
        val note = (cards[0]["notes"] as List<Map<String, Any?>>)[0]
        assertEquals(mapOf("title" to "Bio", "path" to "bio.ink", "id" to "n1", "part" to "page:page-0002.stylog", "area" to "0.1,0.2,0.5,0.3"), note)
        assertEquals("size=wide", cards[0]["extra"])
        assertEquals("0123456789abcdef", cards[1]["made"])
        assertEquals(-40L, cards[1]["x"])
        assertFalse("stale" in cards[1])
        assertFalse("made" in cards[2])
        assertNull(ItinBoard.fromJson(null))
    }

    @Test fun eachPathRemembersItsOwnStop() {
        var js: String? = null
        assertEquals("", ItinHere.at(js, "p1"))
        js = ItinHere.set(js, "p1", "n2")
        js = ItinHere.set(js, "p2", "n9")
        js = ItinHere.set(js, "p1", "n3")
        assertEquals("n3", ItinHere.at(js, "p1"))
        assertEquals("n9", ItinHere.at(js, "p2"))
        assertEquals("", ItinHere.at("{not json", "p1"))
        repeat(60) { js = ItinHere.set(js, "q$it", "n") }
        assertEquals("", ItinHere.at(js, "p1")) // only the 50 most recent paths are kept
        assertEquals("n", ItinHere.at(js, "q59"))
    }

    @Test fun aPiecesTextIsShownAsPlainLines() {
        val md = "Makes **ATP** in [mitochondria](bio.md).\n\n\n## Steps\n- [ ] Read `one`\n2. Two\n<!-- styli:x -->\n```\n# kept as code\n```\n\n"
        assertEquals(
            listOf(
                ItinBoard.PieceLine("text", "Makes ATP in mitochondria."), ItinBoard.PieceLine("text", ""),
                ItinBoard.PieceLine("heading", "Steps"), ItinBoard.PieceLine("bullet", "Read one"), ItinBoard.PieceLine("bullet", "Two"),
                ItinBoard.PieceLine("code", "# kept as code"),
            ),
            ItinBoard.pieceLines(md),
        )
    }

    @Test fun stopsAreNumberedInRomanNumeralsAsOnTheWeb() {
        assertEquals("I", ItinBoard.roman(1))
        assertEquals("IV", ItinBoard.roman(4))
        assertEquals("IX", ItinBoard.roman(9))
        assertEquals("XIV", ItinBoard.roman(14))
        assertEquals("XL", ItinBoard.roman(40))
        assertEquals("MCMXCIV", ItinBoard.roman(1994))
        assertEquals("MMMCMXCIX", ItinBoard.roman(3999))
        assertEquals("0", ItinBoard.roman(0))
        assertEquals("4000", ItinBoard.roman(4000))
    }
}
