package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ItinAddTest {
    private val pathFile = "Itineraria/Walk.md"
    private val local = mapOf(
        "ideas/Apple.md" to "Apple",
        "Banana.md" to "banana",
        "Itineraria/Walk.md" to "Walk",
    )
    private val atrium = listOf(
        SyncCore.AtriumHit("x", "Apple tart", "food/Apple tart.md", ""),
        SyncCore.AtriumHit("y", "Apple", "ideas/Apple.md", ""),
    )

    @Test
    fun whatIsHereComesFirstThenTheAtrium() {
        assertEquals(
            listOf(
                SyncCore.PathEntry("Apple", "../ideas/Apple.md", "", ""),
                SyncCore.PathEntry("Apple tart", "../food/Apple tart.md", "x", ""),
            ),
            addChoices("app", local, atrium, pathFile),
        )
    }

    @Test
    fun thePathItselfIsNeverAChoice() {
        val found = addChoices("A", local, atrium, pathFile)
        assertTrue(found.any { it.title == "banana" })
        assertFalse(found.any { it.title == "Walk" })
    }

    @Test
    fun aBlankQueryOffersNothing() {
        assertEquals(emptyList<SyncCore.PathEntry>(), addChoices("  ", local, atrium, pathFile))
    }

    @Test
    fun withoutTheAtriumOnlyWhatIsHere() {
        assertEquals(
            listOf(SyncCore.PathEntry("Apple", "../ideas/Apple.md", "", "")),
            addChoices("app", local, null, pathFile),
        )
    }
}
