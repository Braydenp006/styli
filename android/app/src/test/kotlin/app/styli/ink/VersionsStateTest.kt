package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class VersionsStateTest {
    @Test fun theSwitchSendsOnOrOff() {
        assertEquals("on", VersionsState.word(true))
        assertEquals("off", VersionsState.word(false))
    }

    @Test fun aVersionIsNamedByWhenItWasSaved() {
        val at = java.time.ZonedDateTime.of(2026, 12, 2, 14, 38, 0, 0, java.time.ZoneId.systemDefault())
        val row = VersionRow("1", at.toOffsetDateTime().toString())
        assertEquals("2 Dec, 14:38", VersionsState.date(row))
        assertTrue(VersionsState.label(row).startsWith("2 Dec, 14:38 · ") && VersionsState.label(row).endsWith(" days ago"))
        assertEquals("The version from 2 Dec, 14:38", VersionsState.title(row))
        assertTrue(VersionsState.restored(row).endsWith("The text it replaced is still in the history."))
        assertEquals("not a time", VersionsState.date(VersionRow("1", "not a time")))
    }
}
