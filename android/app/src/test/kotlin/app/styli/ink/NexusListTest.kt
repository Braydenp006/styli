package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class NexusListTest {
    // The three notes of NexusMapTest: 0 is linked to 1 (strong) and 2 (weak).
    private val m = NexusMap(
        arrayOf("a", "b", "c"), arrayOf("A", "B", "C"), arrayOf(".", "Ideas", "Ideas"), BooleanArray(3),
        doubleArrayOf(-100.0, 0.0, 100.0), doubleArrayOf(0.0, 0.0, 50.0), intArrayOf(0, 0, -1),
        intArrayOf(0, 2), intArrayOf(1, 0), doubleArrayOf(0.9, 0.3), arrayOf("same idea", "loosely"),
        arrayOf("Sample topic"), doubleArrayOf(0.0),
    )

    @Test fun relatedShownKeepsTheOrderAndCountsTheRest() {
        assertEquals(listOf(1, 2) to 0, relatedShown(m, 0))
        assertEquals(listOf(1) to 1, relatedShown(m, 0, max = 1))
        assertEquals(listOf(0) to 0, relatedShown(m, 1))
    }
}
