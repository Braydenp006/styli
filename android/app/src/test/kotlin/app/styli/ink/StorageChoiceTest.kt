package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class StorageChoiceTest {
    @Test fun choices() {
        for (c in StorageChoice.entries) assertEquals(c, storageChoiceOf(c.kinds))
        assertEquals(null, storageChoiceOf(setOf("pdf")))
    }

    @Test fun cacheLimit() {
        assertEquals("No limit", cacheLimitText(0))
        assertEquals("2 GB", cacheLimitText(2048))
        assertEquals("1.5 GB", cacheLimitText(1536))
        assertEquals(0, parseCacheGb(""))
        assertEquals(0, parseCacheGb("0"))
        assertEquals(2048, parseCacheGb("2"))
        assertEquals(1536, parseCacheGb("1.5"))
        assertEquals(3072, parseCacheGb(" 3 "))
        assertEquals(null, parseCacheGb("-1"))
        assertEquals(null, parseCacheGb("abc"))
    }
}
