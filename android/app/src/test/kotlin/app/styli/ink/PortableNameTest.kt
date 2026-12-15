package app.styli.ink

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PortableNameTest {
    @Test fun plainNamesArePortable() {
        assertTrue(isPortableName("Notes.md"))
        assertTrue(isPortableName("COM10.md"))
        assertTrue(isPortableName("Console.md"))
        assertTrue(isPortableName("café.md"))
        assertTrue(isPortableName(".hidden.md"))
    }

    @Test fun emptyIsNotAPortableName() {
        assertFalse(isPortableName(""))
    }

    @Test fun deviceNamesAreNotPortable() {
        assertFalse(isPortableName("CON"))
        assertFalse(isPortableName("CON.md"))
        assertFalse(isPortableName("Con .md"))
        assertFalse(isPortableName("NUL.tar.gz"))
        assertFalse(isPortableName("COM1.md"))
        assertFalse(isPortableName("lpt9.md"))
        assertFalse(isPortableName("COM¹.md"))
    }

    @Test fun trailingDotOrSpaceIsNotPortable() {
        assertFalse(isPortableName("Notes."))
        assertFalse(isPortableName("Notes "))
    }

    @Test fun illegalCharactersAreNotPortable() {
        assertFalse(isPortableName("a<b.md"))
        assertFalse(isPortableName("a?b.md"))
        assertFalse(isPortableName("a/b.md"))
        assertFalse(isPortableName("a\tb.md"))
    }
}
