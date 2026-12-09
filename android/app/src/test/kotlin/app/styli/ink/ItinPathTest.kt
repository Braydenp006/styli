package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

// The links of a path file, and moving its steps around.
class ItinPathTest {
    @Test fun aLinkIsResolvedFromThePathFilesFolder() {
        assertEquals("ideas/a.md", itinTarget("Itineraria/Walk.md", "../ideas/a.md"))
        assertEquals("a.md", itinTarget("Walk.md", "a.md"))
        assertEquals("x/b/c.md", itinTarget("x/Walk.md", "./b/c.md"))
        assertNull(itinTarget("Walk.md", "../a.md"))
    }

    @Test fun aTargetBecomesALinkRelativeToThePathFile() {
        assertEquals("../ideas/a.md", itinLink("Itineraria/Walk.md", "ideas/a.md"))
        assertEquals("b.md", itinLink("Itineraria/Walk.md", "Itineraria/b.md"))
        assertEquals("x/a.md", itinLink("Walk.md", "x/a.md"))
    }

    @Test fun aStepMovesToAnotherPlace() {
        assertEquals(listOf(2, 3, 1), moved(listOf(1, 2, 3), 0, 2))
        assertEquals(listOf(3, 1, 2), moved(listOf(1, 2, 3), 2, 0))
        assertEquals(listOf(1, 2, 3), moved(listOf(1, 2, 3), 1, 1))
    }
}
