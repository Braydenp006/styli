package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

/** The words Import notes shows for folders found on this tablet (see FolderImport). */
class ImportFoldersTest {
    @Test
    fun sizes() {
        assertEquals("under 1 MB", FolderImport.sizeText(500))
        assertEquals("5 MB", FolderImport.sizeText(5_000_000))
        assertEquals("2.5 GB", FolderImport.sizeText(2_500_000_000))
    }

    @Test
    fun foundLineNamesTheFolderAndItsApp() {
        assertEquals("Uni: Obsidian vault, 120 notes, 5 MB", FolderImport.foundLine("Uni", "obsidian", 120, 5_000_000))
        assertEquals("Old: Markdown folder, 1 note, under 1 MB", FolderImport.foundLine("Old", "markdown", 1, 500))
        assertEquals("Notes: Notes, 2 notes, 1.2 GB", FolderImport.foundLine("Notes", "Notes", 2, 1_200_000_000))
    }

    @Test
    fun summaryOfEverything() {
        assertEquals(
            "Brought in Imported/Uni: 118 notes, 2 notebooks, 40 other files. 3 links named notes that weren't in the folder, so they stay as written." +
                " 1 name changed so every device can hold them. Left out: 1 GoodNotes file.",
            FolderImport.summary("Imported/Uni", 118, 2, 40, 3, 1, listOf("1 GoodNotes file")),
        )
    }

    @Test
    fun summaryOfNotesOnly() {
        assertEquals("Brought in Imported/Old: 1 note.", FolderImport.summary("Imported/Old", 1, 0, 0, 0, 0, emptyList()))
    }

    @Test
    fun summaryOfNothing() {
        assertEquals("Brought in Imported/Empty: nothing. Left out: 2 pictures.", FolderImport.summary("Imported/Empty", 0, 0, 0, 0, 0, listOf("2 pictures")))
        assertEquals("Brought in Imported/Empty: nothing.", FolderImport.summary("Imported/Empty", 0, 0, 0, 0, 0, emptyList()))
    }
}
