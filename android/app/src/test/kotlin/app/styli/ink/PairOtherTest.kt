package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PairOtherTest {
    @Test fun readsTheWordsWhileWaiting() {
        val p = OtherPairing.parse("""{"phase":"waiting","words":"lamp-thread-hill-farm","expires":"2026-12-11T18:00:00Z","addr":"192.168.2.22"}""")
        assertEquals("lamp thread hill farm", p.words)
        assertTrue(p.underway)
    }

    @Test fun readsTheEmojiAndWhoIsPairing() {
        val p = OtherPairing.parse("""{"phase":"comparing","device_name":"Phone","emoji":[{"char":"🦅","name":"eagle"},{"char":"🐺","name":"wolf"}],"atrium_approved":true,"turned_away":["192.168.2.40"]}""")
        assertEquals(listOf("🦅" to "eagle", "🐺" to "wolf"), p.emoji)
        assertEquals("Phone", p.deviceName)
        assertTrue(p.atriumApproved)
        assertEquals(listOf("192.168.2.40"), p.turnedAway)
    }

    @Test fun anEndedPairingIsNotUnderway() {
        val p = OtherPairing.parse("""{"phase":"cancelled","reason":"Pairing was cancelled on the device."}""")
        assertFalse(p.underway)
        assertEquals("Pairing was cancelled on the device.", p.reason)
        assertFalse(OtherPairing.parse("""{"phase":"idle"}""").underway)
    }
}
