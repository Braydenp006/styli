package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// The rules behind paths in the Nexus, with no screen: links, moving stops, finding notes to add, numerals and the route.
class PathRulesTest {
    @Test fun aLinkIsResolvedFromThePathFilesFolder() {
        assertEquals("ideas/a.md", pathTarget("Paths/Walk.md", "../ideas/a.md"))
        assertEquals("a.md", pathTarget("Walk.md", "a.md"))
        assertEquals("x/b/c.md", pathTarget("x/Walk.md", "./b/c.md"))
        assertNull(pathTarget("Walk.md", "../a.md"))
    }

    @Test fun aTargetBecomesALinkRelativeToThePathFile() {
        assertEquals("../ideas/a.md", pathLink("Paths/Walk.md", "ideas/a.md"))
        assertEquals("b.md", pathLink("Paths/Walk.md", "Paths/b.md"))
        assertEquals("x/a.md", pathLink("Walk.md", "x/a.md"))
    }

    @Test fun aStopMovesToAnotherPlace() {
        assertEquals(listOf(2, 3, 1), moved(listOf(1, 2, 3), 0, 2))
        assertEquals(listOf(3, 1, 2), moved(listOf(1, 2, 3), 2, 0))
        assertEquals(listOf(1, 2, 3), moved(listOf(1, 2, 3), 1, 1))
        assertEquals(listOf(1, 2, 3), moved(listOf(1, 2, 3), 1, 7))
    }

    @Test fun aDragLandsOnTheNearestRowWithinTheList() {
        assertEquals(1, dragTarget(1, 0f, 100f, 4))
        assertEquals(3, dragTarget(1, 160f, 100f, 4))
        assertEquals(0, dragTarget(1, -140f, 100f, 4))
        assertEquals(3, dragTarget(2, 900f, 100f, 4))
        assertEquals(0, dragTarget(0, -500f, 100f, 4))
        assertEquals(2, dragTarget(2, 50f, 0f, 4)) // without a height it stays where it is
    }

    private val pathFile = "Paths/Walk.md"
    private val local = mapOf("ideas/Apple.md" to "Apple", "Banana.md" to "banana", "Paths/Walk.md" to "Walk")
    private val atrium = listOf(
        SyncCore.AtriumHit("x", "Apple tart", "food/Apple tart.md", ""),
        SyncCore.AtriumHit("y", "Apple", "ideas/Apple.md", ""),
    )

    @Test fun whatIsHereComesFirstThenTheAtrium() {
        assertEquals(
            listOf(SyncCore.PathEntry("Apple", "../ideas/Apple.md", "", ""), SyncCore.PathEntry("Apple tart", "../food/Apple tart.md", "x", "")),
            addChoices("app", local, atrium, pathFile),
        )
    }

    @Test fun thePathItselfIsNeverAChoiceAndABlankQueryOffersNothing() {
        val found = addChoices("A", local, atrium, pathFile)
        assertTrue(found.any { it.title == "banana" })
        assertFalse(found.any { it.title == "Walk" })
        assertEquals(emptyList<SyncCore.PathEntry>(), addChoices("  ", local, atrium, pathFile))
        assertEquals(listOf(SyncCore.PathEntry("Apple", "../ideas/Apple.md", "", "")), addChoices("app", local, null, pathFile))
    }

    @Test fun aSuggestedStopShowsItsNoteWhenItHasOne() {
        assertEquals("Cells — Start here", suggestedStepText(SyncCore.SuggestedStep("a", "Cells", "Cells.md", "Start here")))
        assertEquals("Cells", suggestedStepText(SyncCore.SuggestedStep("a", "Cells", "Cells.md", "  ")))
    }

    @Test fun stopsAreNumberedInRomanNumerals() {
        assertEquals("I", PathRules.roman(1))
        assertEquals("IV", PathRules.roman(4))
        assertEquals("IX", PathRules.roman(9))
        assertEquals("XIV", PathRules.roman(14))
        assertEquals("XL", PathRules.roman(40))
        assertEquals("MCMXCIX", PathRules.roman(1999))
        assertEquals("0", PathRules.roman(0))
        assertEquals("4000", PathRules.roman(4000))
    }

    @Test fun stopsAreCountedInWords() {
        assertEquals("1 stop", PathRules.stopCount(1))
        assertEquals("0 stops", PathRules.stopCount(0))
        assertEquals("3 stops", PathRules.stopCount(3))
    }

    private fun e(id: String, state: String = "here") = SyncCore.PathEntry(id, "$id.md", id, "", state)

    @Test fun anOverviewIsWrittenFromTheStopsThatCanBeRead() {
        val list = listOf(e("a"), e("b", "trash"), e("c", "not_here"), e("d", "missing"), SyncCore.PathEntry("New", "New.md", "", ""))
        assertEquals(listOf("a", "c"), PathRules.overviewNotes(list))
        assertEquals(listOf("c"), PathRules.skippedTitles(list, listOf("c", "zz")))
    }

    @Test fun aStopOffTheMapSaysWhy() {
        assertEquals("Not on this device", PathRules.stateText("not_here"))
        assertNull(PathRules.stateText("here"))
        assertEquals("Not on the map: this note is in the trash.", PathRules.offMapText("trash"))
        assertEquals("Not on the map yet.", PathRules.offMapText("here"))
    }

    @Test fun theRouteGoesThroughTheStopsOnTheMapSolidWhereLinked() {
        val map = mapOf("a" to 0, "b" to 1, "c" to 2)
        val links = setOf(0 to 1)
        val r = PathRules.route(
            listOf(e("a"), e("b"), e("gone", "missing"), e("x"), e("b"), e("c")),
            { map[it] }, { p, q -> (p to q) in links || (q to p) in links },
        )
        assertEquals(listOf(0, 1, -1, -1, 1, 2), r.at)
        // The same note twice in a row draws no leg; a stop with no spot is passed over.
        assertEquals(listOf(PathRules.Leg(0, 1, true), PathRules.Leg(1, 2, false)), r.legs)
    }

    @Test fun whereThisDeviceIsIsKeptPerPathNewestFirst() {
        assertEquals("", PathHere.at(null, "p"))
        assertEquals("", PathHere.at("not json", "p"))
        var json = PathHere.set(null, "p", "n1")
        json = PathHere.set(json, "q", "n2")
        json = PathHere.set(json, "p", "n3")
        assertEquals("n3", PathHere.at(json, "p"))
        assertEquals("n2", PathHere.at(json, "q"))
        assertTrue(json.indexOf("\"p\"") < json.indexOf("\"q\"")) // newest first
        var many: String? = null
        for (i in 0 until 60) many = PathHere.set(many, "p$i", "n")
        assertEquals("", PathHere.at(many, "p0")) // the oldest go
        assertEquals("n", PathHere.at(many, "p59"))
    }

    @Test fun aPathIsFittedIntoTheRoomBesideThePanel() {
        assertNull(fitPoints(emptyList(), emptyList(), 800.0, 600.0, 48.0))
        val one = fitPoints(listOf(10.0), listOf(20.0), 800.0, 600.0, 48.0)!!
        assertEquals(2.0, one.scale, 1e-9)
        assertEquals(-20.0, one.x, 1e-9); assertEquals(-40.0, one.y, 1e-9) // the point sits in the middle
        val wide = fitPoints(listOf(0.0, 100.0), listOf(0.0, 0.0), 1000.0, 600.0, 50.0, offsetX = -170.0)!!
        // The middle of the two points is 170 right of the stage's middle, in the room the panel leaves.
        assertEquals(170.0 - 50.0 * wide.scale, wide.x, 1e-9)
        assertTrue(wide.scale * 100 <= 1000 - 100 - 340)
    }
}
