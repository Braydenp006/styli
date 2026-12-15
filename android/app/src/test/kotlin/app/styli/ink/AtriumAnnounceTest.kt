package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AtriumAnnounceTest {
    @Test fun blankNameFallsBack() {
        assertEquals("Styli", atriumServiceName(""))
        assertEquals("Styli", atriumServiceName("   "))
    }

    @Test fun nameIsTrimmed() {
        assertEquals("Atrium", atriumServiceName("  Atrium  "))
    }

    @Test fun longNamesTruncateToSixtyThreeBytes() {
        val long = atriumServiceName("a".repeat(100))
        assertTrue(long.toByteArray(Charsets.UTF_8).size <= 63)
        assertEquals(63, long.length)
    }

    @Test fun truncationDoesNotSplitMultiByteCharacters() {
        val name = "é".repeat(40)
        val truncated = atriumServiceName(name)
        assertTrue(truncated.toByteArray(Charsets.UTF_8).size <= 63)
        assertEquals(name.substring(0, truncated.length), truncated)
        assertEquals(62, truncated.toByteArray(Charsets.UTF_8).size)
    }

    @Test fun txtRecordsUseIdAndNameKeys() {
        val records = atriumTxtRecords("abc123", "  Atrium  ")
        assertEquals(setOf("id", "name"), records.keys)
        assertEquals("abc123", records["id"])
        assertEquals("Atrium", records["name"])
    }
}
