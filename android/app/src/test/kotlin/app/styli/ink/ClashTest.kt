package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ClashTest {
    private fun of(page: String = "v", deleted: Boolean = false, cover: Boolean = false, merge: Boolean = true) =
        Clash("conflict-page-001-x.stylog", "c", "page-001.stylog", page, deleted, cover, merge)
    private fun names(c: Clash) = c.choices().map { it.first }

    @Test fun readsWhatTheCoreSends() {
        val got = Clashes.parse("""{"id":"abc","flagged":true,"clashes":[{"copy":"conflict-page-001-x.stylog","copy_version":"c","page":"page-001.stylog","page_version":"v","deleted":false,"cover":false,"can_merge":true}]}""")
        assertEquals("abc", got.id); assertTrue(got.flagged)
        assertEquals(listOf(of()), got.list)
        assertTrue(Clashes.parse("""{"id":"abc","flagged":false,"clashes":[]}""").list.isEmpty())
    }

    @Test fun offersOnlyWhatTheCoreAllows() {
        assertEquals(listOf("atrium", "device", "both", "merge"), names(of()))
        assertEquals(listOf("atrium", "device", "both"), names(of(merge = false)))
        assertEquals(listOf("atrium", "device"), names(of(cover = true, merge = false)))
        assertEquals(listOf("device", "atrium"), names(of(page = "", merge = false)))
        assertEquals(listOf("keep", "delete"), names(of(deleted = true, merge = false)))
        assertEquals(listOf("delete"), names(of(page = "", deleted = true, merge = false)))
    }
}
