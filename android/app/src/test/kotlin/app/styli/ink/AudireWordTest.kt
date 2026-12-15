package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

/** Where a tap on a transcript word plays from: the word's start, spread over the line's time by its letters. */
class AudireWordTest {
    @Test fun aTapInsideAWordPlaysFromItsStart() {
        // "aa bb": 5 letters over 1000 ms; "bb" starts at letter 3, so 600 ms after the line starts.
        assertEquals(10_600L, wordMs("aa bb", 10_000, 11_000, 4))
        assertEquals(10_000L, wordMs("aa bb", 10_000, 11_000, 1))
    }

    @Test fun aTapPastTheEndStaysInTheLine() {
        assertEquals(10_600L, wordMs("aa bb", 10_000, 11_000, 99))
        assertEquals(5L, wordMs("", 5, 5, 0))
    }
}
