package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class NotHereTest {
    @Test fun namesAndFolders() {
        assertEquals("Algebra", notHereName("Maths/Algebra.ink"))
        assertEquals("plan", notHereName("plan.md"))
        assertEquals("Slides", notHereName("A/B/Slides.PDF"))
        assertEquals(listOf("Maths"), notHereFolder("Maths/Algebra.ink"))
        assertEquals(emptyList<String>(), notHereFolder("plan.md"))
        val list = listOf(SyncCore.NotHere("1", "Maths/Algebra.ink", "ink", false), SyncCore.NotHere("2", "plan.md", "markdown", false), SyncCore.NotHere("3", "Maths/Deep/x.md", "markdown", true))
        assertEquals(listOf("1"), notHereIn(list, listOf("Maths")).map { it.id })
        assertEquals(listOf("2"), notHereIn(list, emptyList()).map { it.id })
    }
}
