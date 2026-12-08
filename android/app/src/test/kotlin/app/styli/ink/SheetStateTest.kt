package app.styli.ink

import org.junit.Assert.assertEquals
import org.junit.Test

class SheetStateTest {
    private val screen = 1000f // dp: tall is 800

    @Test fun theArrowOnlyOpensAndFolds() {
        assertEquals(SheetHeight.HALF, SheetState.next(SheetHeight.CLOSED))
        assertEquals(SheetHeight.CLOSED, SheetState.next(SheetHeight.HALF))
        assertEquals(SheetHeight.CLOSED, SheetState.next(SheetHeight.TALL))
    }

    @Test fun tallIsMostOfTheScreenButNeverBelowHalf() {
        assertEquals(800f, SheetState.dp(SheetHeight.TALL, screen))
        assertEquals(SheetState.HALF_DP, SheetState.dp(SheetHeight.TALL, 100f))
    }

    @Test fun aSlowDragLandsOnTheNearestHeight() {
        assertEquals(SheetHeight.CLOSED, SheetState.settle(100f, 0f, screen))
        assertEquals(SheetHeight.HALF, SheetState.settle(400f, 0f, screen))
        assertEquals(SheetHeight.TALL, SheetState.settle(600f, 0f, screen))
    }

    @Test fun aFlickGoesOnToTheNextHeightThatWay() {
        assertEquals(SheetHeight.TALL, SheetState.settle(230f, 2000f, screen)) // just past half, flicked up
        assertEquals(SheetHeight.HALF, SheetState.settle(60f, 2000f, screen))
        assertEquals(SheetHeight.HALF, SheetState.settle(790f, -2000f, screen)) // just below tall, flicked down
        assertEquals(SheetHeight.CLOSED, SheetState.settle(200f, -2000f, screen))
        assertEquals(SheetHeight.TALL, SheetState.settle(800f, 2000f, screen)) // already at the top
        assertEquals(SheetHeight.CLOSED, SheetState.settle(56f, -2000f, screen))
    }
}
