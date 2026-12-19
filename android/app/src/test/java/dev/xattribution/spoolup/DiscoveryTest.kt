package dev.xattribution.spoolup

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class DiscoveryTest {
    private fun seen(txt: Map<String, String>, ip: String = "192.168.1.20", port: Int = 8765, service: String = "SpoolUp on GAMING-PC") =
        Discovery.fromRecords(service, ip, port, txt)

    @Test
    fun readsASpoolUp3Pc() {
        val s = seen(mapOf("v" to "3", "id" to "ee33a98f5aca1b93d583ccb3", "name" to "GAMING-PC"))!!
        assertFalse(s.old)
        assertEquals(Pc("ee33a98f5aca1b93d583ccb3", "GAMING-PC", "192.168.1.20", 8765, "3"), s.pc)
        assertEquals("ee33a98f5aca1b93d583ccb3", s.pc.key)
        assertFalse(seen(mapOf("v" to "3.1", "id" to "x1"))!!.old)
        assertFalse(seen(mapOf("v" to "4", "id" to "x1"))!!.old)
    }

    @Test
    fun anOlderSpoolUpIsMarkedOld() {
        assertTrue(seen(mapOf("v" to "2.2.1", "name" to "GAMING-PC"))!!.old)
        assertTrue(seen(mapOf("name" to "GAMING-PC"))!!.old)
        assertTrue(seen(mapOf("v" to "beta"))!!.old)
    }

    @Test
    fun nameFallsBackToTheServiceNameAndIsCleaned() {
        assertEquals("SpoolUp on GAMING-PC", seen(mapOf("v" to "3", "id" to "a1"))!!.pc.name)
        assertEquals("GAMING-PC", seen(mapOf("v" to "3", "id" to "a1", "name" to " GAMING-PC\u0007 "))!!.pc.name)
        assertEquals(Pc.MAX_NAME, seen(mapOf("v" to "3", "id" to "a1", "name" to "n".repeat(200)))!!.pc.name.length)
    }

    @Test
    fun aBadIdIsDropped() {
        assertEquals("", seen(mapOf("v" to "3", "id" to "../etc"))!!.pc.id)
        assertEquals("", seen(mapOf("v" to "3"))!!.pc.id)
    }

    @Test
    fun onlyHomeNetworkAddressesAndRealPorts() {
        assertNull(seen(mapOf("v" to "3", "id" to "a1"), ip = "203.0.113.9"))
        assertNull(seen(mapOf("v" to "3", "id" to "a1"), ip = "fe80::1"))
        assertNull(seen(mapOf("v" to "3", "id" to "a1"), port = 0))
        assertNull(seen(mapOf("v" to "3", "id" to "a1"), service = ""))
        assertEquals("10.0.0.8", seen(mapOf("v" to "3", "id" to "a1"), ip = "10.0.0.8")!!.pc.host)
    }
}

class AutoConnectTest {
    private val a = Pc("aaaa1111", "GAMING-PC", "192.168.1.20", 8765)
    private val b = Pc("bbbb2222", "STREAM-PC", "192.168.1.30", 8765)
    private fun s(pc: Pc, old: Boolean = false) = Seen("svc-" + pc.id, pc, old)
    private val wait = AutoConnect.Step.Wait

    @Test
    fun goesStraightToTheLastPcWhereverDiscoveryFindsIt() {
        val moved = a.copy(host = "192.168.1.77")
        assertEquals(AutoConnect.Step.Open(moved), AutoConnect.decide(400, a, listOf(s(b), s(moved)), null, false, false))
        assertEquals(wait, AutoConnect.decide(2900, a, listOf(s(b)), null, false, false))
    }

    @Test
    fun triesTheLastAddressOnceAfterThreeSeconds() {
        assertEquals(AutoConnect.Step.TryLastAddress(a), AutoConnect.decide(3000, a, emptyList(), null, false, false))
        assertEquals(wait, AutoConnect.decide(5000, a, emptyList(), null, false, true))
        // Another PC alone on the network doesn't stand in for the last one.
        assertEquals(wait, AutoConnect.decide(9000, a, listOf(s(b)), 0, false, true))
        // ...but the last one turning up later still opens.
        assertEquals(AutoConnect.Step.Open(a), AutoConnect.decide(9000, a, listOf(s(a)), null, false, true))
    }

    @Test
    fun firstRunOpensTheOnlyPcAfterABeat() {
        assertEquals(wait, AutoConnect.decide(1500, null, listOf(s(a)), 1000, false, false))
        assertEquals(AutoConnect.Step.Open(a), AutoConnect.decide(2400, null, listOf(s(a)), 1000, false, false))
        assertEquals(400L, AutoConnect.beatLeft(2000, null, listOf(s(a)), 1000, false))
        // Two PCs: the player picks.
        assertEquals(wait, AutoConnect.decide(9000, null, listOf(s(a), s(b)), null, false, false))
        assertNull(AutoConnect.beatLeft(9000, null, listOf(s(a), s(b)), null, false))
        // An old PC next to the one SpoolUp 3 PC doesn't count.
        assertEquals(AutoConnect.Step.Open(a), AutoConnect.decide(3000, null, listOf(s(a), s(b, old = true)), 0, false, false))
        // Only an old PC: nothing to open.
        assertEquals(wait, AutoConnect.decide(9000, null, listOf(s(b, old = true)), 0, false, false))
    }

    @Test
    fun nothingOpensOnceThePlayerActed() {
        assertEquals(wait, AutoConnect.decide(5000, a, listOf(s(a)), 0, true, false))
        assertEquals(wait, AutoConnect.decide(5000, null, listOf(s(a)), 0, true, false))
        assertNull(AutoConnect.beatLeft(500, null, listOf(s(a)), 0, true))
    }

    @Test
    fun helpComesAfterSixQuietSeconds() {
        assertFalse(AutoConnect.showHelp(5900, emptyList()))
        assertTrue(AutoConnect.showHelp(6000, emptyList()))
        assertTrue(AutoConnect.showHelp(6000, listOf(s(b, old = true))))
        assertFalse(AutoConnect.showHelp(9000, listOf(s(a))))
    }
}

class ProbeTest {
    @Test
    fun readsTheCoresAnswer() {
        assertEquals(CoreInfo("3.0.0-dev", "ee33a98f5aca1b93d583ccb3", "kdesktop"),
            Probe.parse("""{"core":"3.0.0-dev","pc":{"id":"ee33a98f5aca1b93d583ccb3","name":"kdesktop"}}"""))
    }

    @Test
    fun anythingElseIsNotACore() {
        assertNull(Probe.parse("""{"core":"2.2.1","pc":{"id":"a1","name":"x"}}"""))
        assertNull(Probe.parse("""{"core":"3.0.0","pc":{"name":"x"}}"""))
        assertNull(Probe.parse("""{"core":"3.0.0","pc":{"id":"../x"}}"""))
        assertNull(Probe.parse("<html>"))
        assertNull(Probe.parse(""))
        assertNull(Probe.parse(null))
    }

    @Test
    fun neverContactsAnAddressOutsideTheHomeNetwork() {
        assertEquals(Probe.Result.Unreachable, Probe.fetch("8.8.8.8", 80, 50))
        assertNull(Probe.resolve("8.8.8.8"))
        assertEquals("192.168.1.20", Probe.resolve("192.168.1.20"))
    }
}
