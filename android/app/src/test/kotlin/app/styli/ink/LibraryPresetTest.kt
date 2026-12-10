package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

private fun names(f: Folder) = generateSequence(f) { it.parent }.filter { it.parent != null }.map { it.name }.toList().reversed()

class LibraryPresetTest {
    private var now = 1000L
    private val lib = Library { now++ }

    @Test fun emptyPathIsTheRoot() {
        assertSame(lib.root, lib.folderAtPath(""))
    }

    @Test fun aPathMakesTheFoldersItNamesAndThenFindsThem() {
        val courses = lib.folderAtPath("Courses/Biology")
        assertEquals(listOf("Courses", "Biology"), names(courses))
        assertSame(courses, lib.folderAtPath("Courses/Biology")) // the same folder, not a second one
        assertEquals(1, lib.root.folders.size)
        assertEquals(1, lib.root.folders.single().folders.size)
    }

    @Test fun anExistingFolderIsReused() {
        val courses = lib.newFolder("Courses")
        val biology = lib.folderAtPath("Courses/Biology")
        assertSame(courses, biology.parent)
        assertEquals(1, lib.root.folders.size)
    }

    @Test fun partsAreTrimmedAndBlankOnesSkipped() {
        val f = lib.folderAtPath(" Labs / 2026 ")
        assertEquals(listOf("Labs", "2026"), names(f))
        assertSame(lib.root.folders.single(), f.parent)
        assertTrue(f.folders.isEmpty())
    }
}
