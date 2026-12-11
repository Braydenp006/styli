package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AtriumMoveTest {
    @Test fun saysTheAtriumIsMovingAndAsksNothing() {
        val m = AtriumMove.parse("""{"paired":true,"handover":{"phase":"copying","to":"b2","to_name":"Study PC","since":"2026-12-11T10:00:00Z"},"waiting":[]}""")
        assertTrue(m.moving)
        assertEquals("Your atrium is moving to Study PC. What you change here waits, and syncs once it has.", m.line())
        assertFalse(m.asks)
    }

    @Test fun aMoveThatIsSignedIsFollowedWithoutAsking() {
        val m = AtriumMove.parse("""{"paired":true,"handover":{"phase":"moved","to_name":"Study PC"},"moved":{"name":"styli-b2b2","by":"Old atrium","at":"2026-12-11T10:00:00Z","handover":true}}""")
        assertFalse(m.moving)
        assertFalse(m.asks)
        assertEquals("", m.line())
    }

    @Test fun asksToFollowAReplacementAtrium() {
        val m = AtriumMove.parse("""{"paired":true,"moved":{"atrium":"c3","name":"styli-c3c3","addr":"192.168.2.20:7879","by":"Phone","at":"0001-01-01T00:00:00Z"}}""")
        assertTrue(m.asks)
        assertEquals("Your atrium moved to styli-c3c3, confirmed by Phone. Follow it?", m.line())
        assertEquals("Your atrium moved to styli-c3c3, confirmed by another of your devices. Follow it?", AtriumMove.followText(m.offer!!.copy(by = "")))
    }

    @Test fun readsTheCoresAnswerToLookingNow() {
        assertNull(AtriumMove.parseOffer("""{"moved":null}"""))
        assertEquals("styli-c3c3", AtriumMove.parseOffer("""{"moved":{"name":"styli-c3c3","by":"Phone"}}""")?.name)
        assertEquals(AtriumMove.NONE, AtriumMove.parse("""{"paired":false,"waiting":[]}"""))
    }
}
