package dev.xattribution.spoolup

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class BridgesTest {
    @Test
    fun readsTheDecksBackground() {
        assertEquals(0xFFF3EEE4.toInt(), DeckBridge.parseCssRgb("rgb(243, 238, 228)"))
        assertEquals(0xFF04070D.toInt(), DeckBridge.parseCssRgb(" rgb(4,7,13) "))
        assertEquals(0xFF04070D.toInt(), DeckBridge.parseCssRgb("rgba(4, 7, 13, 1)"))
    }

    @Test
    fun refusesAnythingElse() {
        assertNull(DeckBridge.parseCssRgb(null))
        assertNull(DeckBridge.parseCssRgb(""))
        assertNull(DeckBridge.parseCssRgb("rgba(0, 0, 0, 0)"))
        assertNull(DeckBridge.parseCssRgb("rgba(4, 7, 13, .5)"))
        assertNull(DeckBridge.parseCssRgb("rgb(300, 0, 0)"))
        assertNull(DeckBridge.parseCssRgb("#f3eee4"))
        assertNull(DeckBridge.parseCssRgb("red"))
    }
}
