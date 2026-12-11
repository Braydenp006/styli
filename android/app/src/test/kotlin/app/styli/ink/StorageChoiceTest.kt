package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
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

    private val history = SyncCore.History(true, 10, 0, 0, 0, "")
    private val fresh = SyncCore.Storage(StorageChoice.DEFAULT.kinds, 0, false, null, null, 30, history)

    @Test fun setupStep() {
        // The default with no limit is what a newly paired device starts on: nothing to save.
        assertNull(setupStorage(fresh, StorageChoice.DEFAULT, 0))
        assertEquals(fresh.copy(cacheLimitMb = 2048), setupStorage(fresh, StorageChoice.DEFAULT, 2048))
        assertEquals(fresh.copy(onlineOnly = setOf("ink", "pdf"), cacheLimitMb = 1536), setupStorage(fresh, StorageChoice.KEEP_TEXT, 1536))
        // Full sync keeps every note, so the room typed is dropped.
        assertEquals(fresh.copy(onlineOnly = emptySet(), cacheLimitMb = 0), setupStorage(fresh, StorageChoice.FULL, 4096))
        // The rest of the settings are kept as they are.
        val own = fresh.copy(maidOff = true, trashDays = 90)
        assertEquals(own.copy(onlineOnly = emptySet()), setupStorage(own, StorageChoice.FULL, 0))
    }
}
