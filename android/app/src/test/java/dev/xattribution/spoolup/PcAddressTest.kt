package dev.xattribution.spoolup

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PcAddressTest {
    private fun ok(text: String) = (PcAddress.parse(text) as PcAddress.Result.Ok).address
    private fun bad(text: String?) = (PcAddress.parse(text) as PcAddress.Result.Bad).problem

    @Test
    fun readsTypedAddresses() {
        assertEquals(PcAddress("192.168.1.20", 8765), ok("192.168.1.20"))
        assertEquals(PcAddress("192.168.1.20", 8790), ok(" 192.168.1.20:8790 "))
        assertEquals(PcAddress("gaming-pc.local", 8765), ok("Gaming-PC.local."))
        assertEquals(PcAddress("gaming-pc", 8765), ok("gaming-pc"))
        assertEquals(PcAddress("10.0.0.5", 8765), ok("http://10.0.0.5/"))
        assertEquals(PcAddress("10.0.2.2", 8830), ok("HTTP://10.0.2.2:8830"))
    }

    @Test
    fun readsThePairingLink() {
        assertEquals(PcAddress("192.168.1.20", 8765, "k7qdm2xp"), ok("http://192.168.1.20:8765/?pair=k7qdm2xp"))
        assertEquals("K7QD-M2XP", ok("http://192.168.1.20:8765/?x=1&pair=K7QD-M2XP#top").pair)
        // Not a code the core makes: dropped, and the deck asks the PC to approve instead.
        assertNull(ok("http://192.168.1.20:8765/?pair=bad%20code").pair)
        assertNull(ok("http://192.168.1.20:8765/?pair=").pair)
        assertNull(ok("http://192.168.1.20:8765/?t=1a2b3c4d").pair) // SpoolUp 2's code
        assertNull(ok("http://192.168.1.20:8765/?pair=" + "a".repeat(65)).pair)
    }

    @Test
    fun refusesWhatIsntAHomeNetworkPc() {
        assertEquals(PcAddress.Problem.EMPTY, bad(null))
        assertEquals(PcAddress.Problem.EMPTY, bad("  "))
        assertEquals(PcAddress.Problem.NOT_HTTP, bad("https://192.168.1.20:8765/"))
        assertEquals(PcAddress.Problem.NOT_HTTP, bad("javascript://alert(1)"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("8.8.8.8"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("example.com"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("http://spoolup.example.com/?pair=abc"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("http://user@192.168.1.20/"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("localhost"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("999.1.1.1"))
        assertEquals(PcAddress.Problem.NOT_LOCAL, bad("172.32.0.1"))
        assertEquals(PcAddress.Problem.IPV6, bad("[fe80::1]:8765"))
        assertEquals(PcAddress.Problem.IPV6, bad("fe80::1"))
        assertEquals(PcAddress.Problem.BAD_PORT, bad("192.168.1.20:"))
        assertEquals(PcAddress.Problem.BAD_PORT, bad("192.168.1.20:0"))
        assertEquals(PcAddress.Problem.BAD_PORT, bad("192.168.1.20:70000"))
        assertEquals(PcAddress.Problem.BAD_PORT, bad("192.168.1.20:87a"))
    }

    @Test
    fun privateAddressesAreRfc1918LinkLocalAndLoopback() {
        for (ip in listOf("10.0.0.1", "10.255.255.255", "172.16.0.1", "172.31.255.254", "192.168.0.1", "169.254.10.20", "127.0.0.1", "10.0.2.2")) {
            assertTrue(ip, PcAddress.isPrivateIpv4(ip))
        }
        for (ip in listOf("172.15.0.1", "172.32.0.1", "192.169.0.1", "8.8.8.8", "100.64.0.1", "0.0.0.0", "255.255.255.255", "1.2.3", "gaming-pc.local", "")) {
            assertFalse(ip, PcAddress.isPrivateIpv4(ip))
        }
    }

    @Test
    fun namesAreAllowedOnlyWhenTheyCanBeLocal() {
        assertTrue(PcAddress.isAllowedHost("gaming-pc"))
        assertTrue(PcAddress.isAllowedHost("gaming-pc.local"))
        assertFalse(PcAddress.isAllowedHost("gaming-pc.lan.example"))
        assertFalse(PcAddress.isAllowedHost("-pc"))
        assertFalse(PcAddress.isAllowedHost("pc..local"))
        assertFalse(PcAddress.isAllowedHost("pc_1"))
        assertFalse(PcAddress.isAllowedHost("localhost"))
    }

    @Test
    fun sameOriginMatchesSchemeHostAndPortExactly() {
        val o = "http://192.168.1.20:8765"
        assertTrue(PcAddress.sameOrigin("http://192.168.1.20:8765/", o))
        assertTrue(PcAddress.sameOrigin("http://192.168.1.20:8765/?pair=abc", o))
        assertTrue(PcAddress.sameOrigin("http://192.168.1.20:8765", o))
        assertFalse(PcAddress.sameOrigin("http://192.168.1.20:87650/", o))
        assertFalse(PcAddress.sameOrigin("http://192.168.1.20:8765@evil.example/", o))
        assertFalse(PcAddress.sameOrigin("http://192.168.1.2:8765/", o))
        assertFalse(PcAddress.sameOrigin("https://192.168.1.20:8765/", o))
        assertFalse(PcAddress.sameOrigin(null, o))
    }

    @Test
    fun ids() {
        assertTrue(PcAddress.validId("ee33a98f5aca1b93d583ccb3"))
        assertFalse(PcAddress.validId(""))
        assertFalse(PcAddress.validId(null))
        assertFalse(PcAddress.validId("a/b"))
        assertFalse(PcAddress.validId("x".repeat(65)))
    }

    @Test
    fun pcNamesAreCleaned() {
        assertEquals("GAMING-PC", Pc.cleanName("  GAMING-PC\n"))
        assertEquals("x".repeat(Pc.MAX_NAME), Pc.cleanName("x".repeat(100)))
        assertEquals("", Pc.cleanName(null))
    }
}
