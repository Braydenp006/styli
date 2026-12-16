package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.ZoneId

class TemplatesTest {
    private val utc: ZoneId = ZoneId.of("UTC")
    private val at = java.time.Instant.parse("2026-01-05T09:07:00Z").toEpochMilli()

    @Test fun theDateIsYearMonthDay() {
        assertEquals("2026-01-05", isoDate(at, utc))
    }

    @Test fun theTimeIsTwentyFourHour() {
        assertEquals("09:07", hourMinute(at, utc))
    }

    @Test fun onlyTheThreeFieldsAreFilledIn() {
        assertEquals(
            "# Week 1\n2026-01-05 09:07 {{other}}",
            fillTemplate("# {{title}}\n{{date}} {{time}} {{other}}", "Week 1", "2026-01-05", "09:07"),
        )
    }

    @Test fun withoutATemplateTheNoteIsJustItsDate() {
        assertEquals("# 2026-01-05\n\n", dailyText(null, at, utc))
    }

    @Test fun aTemplateIsFilledInWithTheDateAndTime() {
        assertEquals("# 2026-01-05 at 09:07\n", dailyText("# {{title}} at {{time}}\n", at, utc))
    }
}
