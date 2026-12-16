package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class SumUpTest {
    @Test fun summaryNameReplacesTheRefusedCharacters() {
        assertEquals("Summary of Week 1- intro", summaryName("Week 1: intro"))
    }

    @Test fun fileSafeDropsTrailingDotsAndSpaces() {
        assertEquals("Notes", fileSafe("Notes. "))
    }

    @Test fun fileSafeFallsBackToUntitled() {
        assertEquals("Untitled", fileSafe("..."))
    }

    @Test fun summaryMarkdownIsAParagraphASentence() {
        assertEquals(
            "# Summary of Week 1\n\nOne.\n\nTwo.\n\nFrom [Week 1](Week%201.md)\n",
            summaryMarkdown("Week 1", "From [Week 1](Week%201.md)", " One.\n\nTwo. \n"),
        )
    }
}
