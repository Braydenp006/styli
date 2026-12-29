package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class NexusMapTest {
    // Three sample notes in a row; 0 is linked to 1 (strong) and 2 (weak).
    private val m = NexusMap(
        arrayOf("a", "b", "c"), arrayOf("A", "B", "C"), arrayOf(".", "Ideas", "Ideas"), BooleanArray(3),
        doubleArrayOf(-100.0, 0.0, 100.0), doubleArrayOf(0.0, 0.0, 50.0), intArrayOf(0, 0, -1),
        intArrayOf(0, 2), intArrayOf(1, 0), doubleArrayOf(0.9, 0.3), arrayOf("same idea", "loosely"),
        arrayOf("Sample topic"), doubleArrayOf(0.0),
    )

    @Test fun relatedNotesStrongestFirstFromEitherEnd() {
        assertEquals(listOf(1 to "same idea", 2 to "loosely"), m.near(0))
        assertEquals(listOf(0 to "loosely"), m.near(2))
    }

    @Test fun fitCentresTheMapAndKeepsTheZoomInBounds() {
        val v = NexusMap.fit(m, 400.0, 300.0, 24.0)
        assertEquals(0.85 * minOf(352.0 / 200, 252.0 / 50), v.scale, 1e-9)
        assertEquals(0.0, v.x, 1e-9) // x runs -100..100: already centred
        assertEquals(-25 * v.scale, v.y, 1e-9)
        assertEquals(6.0, NexusMap.fit(NexusMap(arrayOf("a"), arrayOf("A"), arrayOf("."), BooleanArray(1), doubleArrayOf(0.0), doubleArrayOf(0.0), intArrayOf(-1),
            IntArray(0), IntArray(0), DoubleArray(0), arrayOf(), arrayOf(), DoubleArray(0)), 4000.0, 3000.0, 24.0).scale, 0.0)
    }

    @Test fun aKeptMapSaysHowOldItIs() {
        assertEquals(null, m.savedLine) // a live map from the atrium
        val threeHoursAgo = java.time.OffsetDateTime.now().minusHours(3).minusMinutes(1).toString()
        val kept = NexusMap(arrayOf("a"), arrayOf("A"), arrayOf("."), BooleanArray(1), doubleArrayOf(0.0), doubleArrayOf(0.0), intArrayOf(-1),
            IntArray(0), IntArray(0), DoubleArray(0), arrayOf(), arrayOf(), DoubleArray(0), threeHoursAgo)
        assertEquals("Saved map from 3 h ago. The atrium can't be reached. New links show once it's back, or get the on-device linking model in Settings, On-device AI.", kept.savedLine)
    }

    @Test fun anEmptyMapWhileTheAtriumIsAwaySaysWhy() {
        fun empty(synced: String) = NexusMap(arrayOf(), arrayOf(), arrayOf(), BooleanArray(0), DoubleArray(0), DoubleArray(0), IntArray(0),
            IntArray(0), IntArray(0), DoubleArray(0), arrayOf(), arrayOf(), DoubleArray(0), "", true, synced)
        assertEquals("No map from the atrium yet. It can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here.", empty("").savedLine)
        val twoHoursAgo = java.time.OffsetDateTime.now().minusHours(2).minusMinutes(1).toString()
        assertEquals("Last synced with the atrium 2 h ago. The atrium can't be reached. Get the on-device linking model in Settings, On-device AI to link your notes here.", empty(twoHoursAgo).savedLine)
    }

    @Test fun aMapWithNoLinksSaysHowToGetThem() {
        fun plain(vararg ids: String) = NexusMap(arrayOf(*ids), arrayOf(*ids), Array(ids.size) { "." }, BooleanArray(ids.size), DoubleArray(ids.size), DoubleArray(ids.size), IntArray(ids.size) { -1 },
            IntArray(0), IntArray(0), DoubleArray(0), arrayOf(), arrayOf(), DoubleArray(0), here = true, plain = true)
        assertEquals("These are your notes as they are. To link related ones, get the on-device linking model in Settings, On-device AI, or pair with an atrium.", plain("a").savedLine)
        assertEquals(null, plain().savedLine) // the empty page says it
    }

    @Test fun dotsGrowWithLinksUpToTwelve() {
        assertEquals(6f, NexusMap.dot(0)); assertEquals(12f, NexusMap.dot(12)); assertEquals(12f, NexusMap.dot(40))
    }

    @Test fun readinessStaysLoadingWhileCoreStarts() {
        // A core that has not failed yet and has a folder keeps the skeleton, however long opening takes.
        assertEquals(NexusMap.Readiness.Loading, NexusMap.readiness(false, null, true))
        assertEquals(NexusMap.Readiness.Off("failed", offer = false), NexusMap.readiness(false, "failed", true))
        assertEquals(NexusMap.Readiness.Off(NEXUS_NEEDS, offer = true), NexusMap.readiness(false, null, false))
        assertEquals(NexusMap.Readiness.Fetch, NexusMap.readiness(true, null, true))
    }
}
