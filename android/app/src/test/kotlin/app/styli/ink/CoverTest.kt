package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// A note's own cover: kept beside its pages, read back after a restart, taken off without being deleted, and the saved designs.
class CoverTest {
    private lateinit var dir: File
    private var now = 1_000L
    private fun vault() = Vault(dir, clock = { now++ })
    @Before fun setUp() { dir = Files.createTempDirectory("covers").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }

    private fun drawn(): PageModel = CoverPage.blank().also {
        it.add(Tool.TOOL_PEN, 0xFF2F4FA8.toInt(), 40, listOf(Pt(100f, 100f, 0, 0.5f), Pt(900f, 700f, 10, 0.5f)))
        it.addText(200f, 200f, 4000f, 400f, "Maths")
    }

    @Test fun aCoverIsThreeByFourPortraitAndRoundTrips() {
        val p = drawn()
        assertEquals(CoverPage.WIDTH to CoverPage.HEIGHT, p.page.width to p.page.height)
        val back = CoverPage.decode(CoverPage.encode(p, InkLogWriter("a")))
        assertEquals(1, back.items.size); assertEquals("Maths", back.texts.single().text)
    }

    @Test fun aCopyIsASeparatePage() {
        val p = drawn(); val c = CoverPage.copy(p)
        assertNotSame(p, c); c.add(Tool.TOOL_PEN, 0xFF000000.toInt(), 40, listOf(Pt(1f, 1f, 0, 0.5f), Pt(5f, 5f, 5, 0.5f)))
        assertEquals(1, p.items.size); assertEquals(2, c.items.size)
    }

    @Test fun theCoverSurvivesARestartAndComesBackWithThePages() {
        val v = vault(); val l = v.load(); val f = l.newFile(l.root, "Week 1")
        assertTrue(v.save(l).isEmpty())
        v.writeCover(f, drawn())
        assertTrue(File(f.disk, "cover.stylog").isFile)
        val quick = vault().load(pages = false).root.files.single()
        assertNull(quick.cover) // pages are read in the background, the cover with them
        assertEquals("Maths", vault().readPages(quick.disk!!).cover!!.texts.single().text)
        assertEquals("Maths", vault().load().root.files.single().cover!!.texts.single().text)
    }

    @Test fun anUnreadableCoverIsLeftAloneAndTheFirstPageShows() {
        val v = vault(); val l = v.load(); val f = l.newFile(l.root, "Week 1"); v.save(l)
        File(f.disk, "cover.stylog").writeBytes(byteArrayOf(1, 2, 3))
        assertNull(vault().readPages(f.disk!!).cover)
        assertEquals(3, File(f.disk, "cover.stylog").length())
    }

    @Test fun takingTheCoverOffKeepsTheFile() {
        val v = vault(); val l = v.load(); val f = l.newFile(l.root, "Week 1"); v.save(l)
        v.writeCover(f, drawn()); v.removeCover(f)
        assertNull(f.cover); assertFalse(File(f.disk, "cover.stylog").exists())
        assertTrue(File(f.disk, ".deleted").list()!!.any { it.startsWith("cover-") })
    }

    @Test fun savedDesignsKeepTheirNamesAndOrderAndDeletedOnesGoAway() {
        val v = vault(); val shelf = CoverShelf()
        shelf.add("Maths", drawn()); shelf.add("", drawn()); shelf.add("Art", CoverPage.blank())
        v.saveCovers(shelf)
        val back = vault().loadCovers()
        assertEquals(listOf("Maths", "Cover 2", "Art"), back.templates.map { it.name })
        assertEquals("Maths", back.templates[0].page.texts.single().text)
        back.remove(back.templates[1]); vault().saveCovers(back)
        assertEquals(listOf("Maths", "Art"), vault().loadCovers().templates.map { it.name })
    }
}
