package dev.xattribution.spoolup

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MapKeyValue : KeyValue {
    val map = HashMap<String, String>()
    override fun get(key: String): String? = map[key]
    override fun put(key: String, value: String?) { if (value == null) map.remove(key) else map[key] = value }
    override fun keys(): Set<String> = map.keys
}

/** A reversible stand-in for the Keystore: XOR with a byte and a 4-byte tag. */
class FakeSealer : Sealer {
    override fun seal(plain: ByteArray): ByteArray = byteArrayOf(1, 2, 3, 4) + plain.map { (it.toInt() xor 0x5A).toByte() }
    override fun open(sealed: ByteArray): ByteArray? =
        if (sealed.size < 4 || !sealed.copyOfRange(0, 4).contentEquals(byteArrayOf(1, 2, 3, 4))) null
        else sealed.copyOfRange(4, sealed.size).map { (it.toInt() xor 0x5A).toByte() }.toByteArray()
}

class PcStoreTest {
    private val a = Pc("aaaa1111", "GAMING-PC", "192.168.1.20", 8765)
    private val b = Pc("bbbb2222", "STREAM-PC", "192.168.1.30", 8765)

    @Test
    fun remembersByIdAndFollowsANewAddress() {
        val s = PcStore(MapKeyValue())
        s.remember(a, now = 10)
        s.remember(b, now = 20)
        assertEquals(listOf("bbbb2222", "aaaa1111"), s.all().map { it.id })
        assertEquals(b.id, s.last()?.id)
        // The router gave GAMING-PC a new address: still one entry, same id.
        s.remember(a.copy(host = "192.168.1.77"), now = 30)
        assertEquals(2, s.all().size)
        assertEquals("192.168.1.77", s.byId("aaaa1111")?.host)
        assertEquals(a.id, s.last()?.id)
        // Discovery sees it somewhere else again.
        s.update(a.copy(host = "192.168.1.78", name = "GAMING-PC 2"))
        assertEquals("192.168.1.78", s.byId("aaaa1111")?.host)
        assertEquals("GAMING-PC 2", s.byId("aaaa1111")?.name)
        // A PC that was never saved isn't added by discovery.
        s.update(Pc("cccc3333", "OTHER", "192.168.1.40", 8765))
        assertNull(s.byId("cccc3333"))
    }

    @Test
    fun anAddressEntryBecomesThePcOnceItsIdIsKnown() {
        val s = PcStore(MapKeyValue())
        s.remember(Pc("", "192.168.1.20", "192.168.1.20", 8765), now = 1)
        assertEquals("addr:192.168.1.20:8765", s.last()?.key)
        s.remember(a, now = 2)
        assertEquals(listOf(a.id), s.all().map { it.id })
        assertEquals(a.id, s.last()?.id)
    }

    @Test
    fun forgetAndClearLast() {
        val s = PcStore(MapKeyValue())
        s.remember(a, now = 1)
        s.remember(b, now = 2)
        s.forget(b.key)
        assertEquals(listOf(a.id), s.all().map { it.id })
        assertNull(s.last()) // the last one was forgotten
        s.remember(a, now = 3)
        s.clearLast()
        assertNull(s.last())
        assertEquals(1, s.all().size)
    }

    @Test
    fun keepsAtMostTwelveAndDropsBadEntries() {
        val kv = MapKeyValue()
        val s = PcStore(kv)
        for (i in 1..15) s.remember(Pc("id$i", "PC $i", "192.168.1.$i", 8765), now = i.toLong())
        assertEquals(PcStore.LIMIT, s.all().size)
        assertEquals("id15", s.all().first().id)
        kv.map[PcStore.K_PCS] = JSONArray()
            .put(JSONObject().put("id", "ok1").put("name", "A").put("host", "192.168.1.2").put("port", 8765))
            .put(JSONObject().put("id", "web").put("name", "B").put("host", "8.8.8.8").put("port", 80))
            .put(JSONObject().put("id", "../x").put("name", "C").put("host", "10.0.0.3").put("port", 8765))
            .toString()
        assertEquals(listOf("ok1", ""), s.all().map { it.id })
        kv.map[PcStore.K_PCS] = "not json"
        assertEquals(emptyList<Pc>(), s.all())
    }

    @Test
    fun takesOverTheSpoolUp2List() {
        val legacy = MapKeyValue()
        legacy.map[PcStore.LEGACY_PCS] = JSONArray()
            .put(JSONObject().put("name", "GAMING-PC").put("host", "192.168.1.20").put("port", 8765)
                .put("service", "SpoolUp on GAMING-PC").put("version", "2.2.1").put("lastUsed", 50))
            .put(JSONObject().put("name", "OLD-PC").put("host", "192.168.1.21").put("port", 8765).put("lastUsed", 10))
            .put(JSONObject().put("name", "INTERNET").put("host", "203.0.113.5").put("port", 8765).put("lastUsed", 99))
            .toString()
        val kv = MapKeyValue()
        val s = PcStore(kv, legacy)
        assertEquals(listOf("GAMING-PC", "OLD-PC"), s.all().map { it.name })
        assertTrue(s.all().all { it.id.isEmpty() })
        assertEquals("addr:192.168.1.20:8765", s.last()?.key)
        assertNull(legacy.map[PcStore.LEGACY_PCS])
        // Once, only: a second start doesn't redo it.
        legacy.map[PcStore.LEGACY_PCS] = "[]"
        PcStore(kv, legacy)
        assertEquals(2, PcStore(kv).all().size)
        // Reaching the PC (now on SpoolUp 3) files it under its id.
        s.remember(Pc("aaaa1111", "GAMING-PC", "192.168.1.20", 8765, "3.0.0"), now = 60)
        assertEquals(listOf("aaaa1111", ""), s.all().map { it.id })
    }

    @Test
    fun aBrokenOldListIsIgnored() {
        val legacy = MapKeyValue().apply { map[PcStore.LEGACY_PCS] = "{broken" }
        val s = PcStore(MapKeyValue(), legacy)
        assertEquals(emptyList<Pc>(), s.all())
    }
}

class TokenStoreTest {
    @Test
    fun keepsOneSealedTokenPerPcId() {
        val kv = MapKeyValue()
        val t = TokenStore(kv, FakeSealer())
        assertEquals("", t.get("aaaa1111"))
        assertTrue(t.set("aaaa1111", "tok-A_123"))
        assertTrue(t.set("bbbb2222", "tok-B"))
        assertEquals("tok-A_123", t.get("aaaa1111"))
        assertEquals("tok-B", t.get("bbbb2222"))
        assertTrue(t.has("aaaa1111"))
        // Stored sealed, never as the token itself.
        assertFalse(kv.map.values.any { it.contains("tok-") })
        t.clear("aaaa1111")
        assertEquals("", t.get("aaaa1111"))
        assertFalse(t.has("aaaa1111"))
        assertEquals("tok-B", t.get("bbbb2222"))
    }

    @Test
    fun refusesBadIdsAndTokens() {
        val kv = MapKeyValue()
        val t = TokenStore(kv, FakeSealer())
        assertFalse(t.set("", "tok"))
        assertFalse(t.set("../../x", "tok"))
        assertFalse(t.set("aaaa1111", ""))
        assertFalse(t.set("aaaa1111", "has space"))
        assertFalse(t.set("aaaa1111", "x".repeat(513)))
        assertTrue(kv.map.isEmpty())
        assertEquals("", t.get("../../x"))
    }

    @Test
    fun aTokenThatCantBeOpenedReadsAsNone() {
        val kv = MapKeyValue()
        val t = TokenStore(kv, FakeSealer())
        t.set("aaaa1111", "tok")
        kv.map["token:aaaa1111"] = "!!not base64!!"
        assertEquals("", t.get("aaaa1111"))
        kv.map["token:aaaa1111"] = java.util.Base64.getEncoder().encodeToString(byteArrayOf(9, 9, 9, 9, 9))
        assertEquals("", t.get("aaaa1111"))
    }

    @Test
    fun fakeSealerRoundTrips() {
        val f = FakeSealer()
        val sealed = f.seal("abc".toByteArray())
        assertNotEquals("abc", String(sealed))
        assertArrayEquals("abc".toByteArray(), f.open(sealed))
    }
}
