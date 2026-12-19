package dev.xattribution.spoolup

import android.content.Context
import android.content.SharedPreferences
import android.security.keystore.KeyGenParameterSpec
import androidx.core.content.edit
import android.security.keystore.KeyProperties
import org.json.JSONArray
import java.security.KeyStore
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** A few strings on the device: SharedPreferences in the app, a map in the unit tests. */
interface KeyValue {
    fun get(key: String): String?
    fun put(key: String, value: String?)
    fun keys(): Set<String>
}

class PrefsKeyValue(private val sp: SharedPreferences) : KeyValue {
    override fun get(key: String): String? = sp.getString(key, null)
    override fun put(key: String, value: String?) {
        sp.edit { if (value == null) remove(key) else putString(key, value) }
    }
    override fun keys(): Set<String> = sp.all.keys

    companion object {
        /** Kept out of backups and device transfers (res/xml/data_extraction_rules.xml). */
        fun of(context: Context, name: String) = PrefsKeyValue(context.getSharedPreferences(name, Context.MODE_PRIVATE))
    }
}

/**
 * The PCs opened before, filed by PC id, most recent first. The first time it runs it takes
 * over the SpoolUp 2 app's list (prefs "spoolup", key "pcs": name, host, port, service,
 * version, lastUsed, no id): those PCs keep their place, filed by address, until the app
 * reaches them and learns their id.
 */
class PcStore(private val kv: KeyValue, private val legacy: KeyValue? = null) {
    init {
        migrate()
    }

    fun all(): List<Pc> {
        val raw = kv.get(K_PCS) ?: return emptyList()
        return try {
            val a = JSONArray(raw)
            (0 until a.length()).mapNotNull { a.optJSONObject(it)?.let(Pc::fromJson) }
                .distinctBy { it.key }
                .sortedByDescending { it.lastUsed }
        } catch (e: Exception) {
            emptyList()
        }
    }

    /** The PC the deck showed last, which the app goes back to on start. */
    fun last(): Pc? {
        val key = kv.get(K_LAST) ?: return null
        return all().firstOrNull { it.key == key }
    }

    fun byId(id: String): Pc? = if (id.isEmpty()) null else all().firstOrNull { it.id == id }

    /**
     * Saves [pc] as the last one used. An entry for the same id, or an id-less entry for the
     * same address (the SpoolUp 2 list, a typed address), becomes this one.
     */
    fun remember(pc: Pc, now: Long = System.currentTimeMillis()) {
        val rest = all().filterNot { same(it, pc) }
        val old = all().firstOrNull { same(it, pc) }
        val merged = pc.copy(version = pc.version.ifEmpty { old?.version.orEmpty() }, lastUsed = now)
        write(listOf(merged) + rest)
        kv.put(K_LAST, merged.key)
    }

    /** A saved PC seen again (discovery): follows it to a new address or name. */
    fun update(pc: Pc) {
        if (pc.id.isEmpty()) return
        val list = all()
        val i = list.indexOfFirst { it.id == pc.id }
        if (i < 0) return
        val old = list[i]
        val next = old.copy(name = pc.name, host = pc.host, port = pc.port, version = pc.version.ifEmpty { old.version })
        if (next != old) write(list.toMutableList().also { it[i] = next })
    }

    fun forget(key: String) {
        write(all().filterNot { it.key == key })
        if (kv.get(K_LAST) == key) kv.put(K_LAST, null)
    }

    /** Back to the list without a PC to return to (Switch PC). */
    fun clearLast() = kv.put(K_LAST, null)

    private fun same(a: Pc, b: Pc): Boolean =
        (a.id.isNotEmpty() && a.id == b.id) ||
            ((a.id.isEmpty() || b.id.isEmpty()) && a.host.equals(b.host, ignoreCase = true) && a.port == b.port)

    private fun write(list: List<Pc>) = kv.put(K_PCS, Pc.listJson(list.take(LIMIT)).toString())

    private fun migrate() {
        val old = legacy ?: return
        if (kv.get(K_MIGRATED) != null) return
        val raw = old.get(LEGACY_PCS)
        if (raw != null && kv.get(K_PCS) == null) {
            try {
                val a = JSONArray(raw)
                val pcs = (0 until a.length()).mapNotNull { i ->
                    val o = a.optJSONObject(i) ?: return@mapNotNull null
                    o.remove("id") // SpoolUp 2 had none; its mDNS service name isn't one
                    Pc.fromJson(o)
                }
                val sorted = pcs.distinctBy { it.key }.sortedByDescending { it.lastUsed }
                write(sorted)
                sorted.firstOrNull()?.let { kv.put(K_LAST, it.key) }
            } catch (e: Exception) {
                // An unreadable old list: start fresh.
            }
        }
        kv.put(K_MIGRATED, "1")
        old.put(LEGACY_PCS, null)
    }

    companion object {
        const val K_PCS = "pcs"
        const val K_LAST = "last"
        const val K_MIGRATED = "migratedFromV2"
        /** The SpoolUp 2 app's key, in prefs "spoolup". */
        const val LEGACY_PCS = "pcs"
        /** Enough for a home with a few gaming PCs; the oldest drop off. */
        const val LIMIT = 12
    }
}

/** Seals small secrets. On the device: an AES-GCM key in the Android Keystore. */
interface Sealer {
    fun seal(plain: ByteArray): ByteArray
    /** Null when the data can't be opened (the key was lost, or it was tampered with). */
    fun open(sealed: ByteArray): ByteArray?
}

/**
 * AES-256-GCM with a key that never leaves the Android Keystore (hardware-backed where the
 * device has it). Sealed data is the 12-byte IV followed by the ciphertext and tag.
 */
class KeystoreSealer(private val alias: String = "spoolup-tokens") : Sealer {
    private fun key(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }
        val gen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        gen.init(
            KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build()
        )
        return gen.generateKey()
    }

    @Synchronized
    override fun seal(plain: ByteArray): ByteArray {
        val c = Cipher.getInstance("AES/GCM/NoPadding")
        c.init(Cipher.ENCRYPT_MODE, key())
        return c.iv + c.doFinal(plain)
    }

    @Synchronized
    override fun open(sealed: ByteArray): ByteArray? = try {
        if (sealed.size <= 12) null else {
            val c = Cipher.getInstance("AES/GCM/NoPadding")
            c.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, sealed, 0, 12))
            c.doFinal(sealed, 12, sealed.size - 12)
        }
    } catch (e: Exception) {
        null
    }
}

/**
 * Device tokens, one per PC id, sealed with [Sealer] before they're written. A PC that moved
 * to a new address keeps its token, since nothing here depends on the address.
 */
class TokenStore(private val kv: KeyValue, private val sealer: Sealer) {
    fun get(pcId: String): String {
        if (!PcAddress.validId(pcId)) return ""
        val raw = kv.get(K + pcId) ?: return ""
        val bytes = try { Base64.getDecoder().decode(raw) } catch (e: IllegalArgumentException) { return "" }
        return sealer.open(bytes)?.toString(Charsets.UTF_8) ?: ""
    }

    /** False for an id or token that doesn't look like one; nothing is written then. */
    fun set(pcId: String, token: String): Boolean {
        if (!PcAddress.validId(pcId) || !validToken(token)) return false
        kv.put(K + pcId, Base64.getEncoder().encodeToString(sealer.seal(token.toByteArray(Charsets.UTF_8))))
        return true
    }

    fun clear(pcId: String) {
        if (PcAddress.validId(pcId)) kv.put(K + pcId, null)
    }

    fun has(pcId: String): Boolean = PcAddress.validId(pcId) && kv.get(K + pcId) != null

    companion object {
        private const val K = "token:"

        /** Printable ASCII, at most 512 characters (the core's are 128-bit, encoded). */
        fun validToken(t: String): Boolean = t.length in 1..512 && t.all { it in '!'..'~' }
    }
}
