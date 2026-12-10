package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

// A suggested step, as the Suggested section of the Itinerarium shows it.
class ItinSuggestTest {
    @Test fun aStepWithANoteShowsTheNote() {
        assertEquals("Cells — Start here", suggestedStepText(SyncCore.SuggestedStep("a", "Cells", "Cells.md", "Start here")))
    }

    @Test fun aStepWithoutANoteShowsOnlyItsTitle() {
        assertEquals("Cells", suggestedStepText(SyncCore.SuggestedStep("a", "Cells", "Cells.md", "")))
    }

    @Test fun aStepWithABlankNoteShowsOnlyItsTitle() {
        assertEquals("Cells", suggestedStepText(SyncCore.SuggestedStep("a", "Cells", "Cells.md", "  ")))
    }
}
