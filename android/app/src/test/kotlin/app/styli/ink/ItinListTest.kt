package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

// Where a path file sits, as the list of paths shows it.
class ItinListTest {
    @Test fun aPathAtTheTopHasNoPlace() {
        assertEquals("", itinPlace("Walk.md"))
    }

    @Test fun aPathInOneFolderNamesThatFolder() {
        assertEquals("Itineraria", itinPlace("Itineraria/Walk.md"))
    }

    @Test fun aPathInNestedFoldersNamesThemAll() {
        assertEquals("a / b", itinPlace("a/b/Walk.md"))
    }
}
