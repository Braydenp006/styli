package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

/** The plus button's "Import files" sends each file to the reader its type needs, by its name alone. */
class ImportKindTest {
    @Test fun byType() {
        assertEquals(ImportKind.PDF, importKind("Lecture 3.PDF"))
        assertEquals(ImportKind.MARKDOWN, importKind("todo.md"))
        assertEquals(ImportKind.MARKDOWN, importKind("notes.txt"))
        for (n in listOf("a.goodnotes", "b.note", "c.sdocx", "d.enex", "Notion-Export.zip", "no extension", null)) {
            assertEquals(n, ImportKind.NOTES, importKind(n))
        }
    }
}
