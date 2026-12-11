package app.styli.ink

import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// "Import notes": the core writes the notebooks (its own tests cover the reading); here, what the person reads afterwards,
// and that a notebook the core wrote into Imported shows in the library once the disk is looked at.
class NoteImportTest {
    private lateinit var dir: File

    @Before fun setUp() { dir = Files.createTempDirectory("import").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    @Test fun theSummarySaysWhatCameInAndWhatWasLeftOut() {
        assertEquals("Brought in \"Lecture 3\" to Imported.", NoteImport.summary(listOf("Lecture 3"), emptyList(), emptyList()))
        assertEquals(
            "Brought in 2 notes to Imported. Left out: 2 audio recordings. old.goodnotes: GoodNotes files can't be imported yet.",
            NoteImport.summary(listOf("A", "B"), listOf("2 audio recordings"), listOf("old.goodnotes: GoodNotes files can't be imported yet.")),
        )
        assertEquals("No notes were brought in.", NoteImport.summary(emptyList(), emptyList(), emptyList()))
    }

    @Test fun theCoresErrorsReadAsSentences() {
        assertEquals("old.goodnotes: GoodNotes files can't be brought in yet.", NoteImport.errorText("old.goodnotes", "goodnotes: GoodNotes files can't be brought in yet."))
        assertEquals("big.zip: That file is too large.", NoteImport.errorText("big.zip", "too_large: That file is too large."))
        assertEquals("a.note could not be read: zip: not a valid zip file", NoteImport.errorText("a.note", "zip: not a valid zip file"))
        assertEquals("a.note could not be read.", NoteImport.errorText("a.note", null))
    }

    @Test fun whatWasLeftOutIsCountedOnceAcrossFiles() {
        assertEquals(
            listOf("3 audio recordings", "2 text boxes", "1 GoodNotes file"),
            NoteImport.mergeSkipped(listOf("2 audio recordings", "1 text box", "1 audio recording", "1 text box", "1 GoodNotes file")),
        )
    }

    @Test fun aNotebookWrittenIntoImportedAppears() {
        val v = Vault(dir).also { it.settleMs = -1 }
        val lib = v.load()
        assertTrue(v.save(lib).isEmpty()); v.mark()
        val nb = File(dir, "${NoteImport.FOLDER}/Lecture 3.ink").apply { mkdirs() }
        File(nb, "note.json").writeText("""{"title":"Lecture 3","kind":"ink","made":1700000000000}""")
        File(nb, "page-001-0123456789abcdef.stylog").writeBytes(ByteArray(0))
        val r = v.rescan(lib, v.look(), null)
        assertTrue(r.changed)
        val folder = lib.root.folders.single { it.name == NoteImport.FOLDER }
        assertEquals("Lecture 3", folder.files.single().name)
    }
}
