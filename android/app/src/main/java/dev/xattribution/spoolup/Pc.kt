package dev.xattribution.spoolup

import org.json.JSONArray
import org.json.JSONObject

/**
 * A SpoolUp PC: found on the network, typed in, scanned, or opened before. [id] is the PC's
 * own id (TXT `id=` and the core's `/api/pair?request=probe`), so a PC whose address changed is
 * still the same PC. It is empty only for a PC the app hasn't reached yet (a SpoolUp 2 entry
 * carried over from the old app, or an address typed but never opened).
 */
data class Pc(
    val id: String,
    val name: String,
    val host: String,
    val port: Int,
    val version: String = "",
    val lastUsed: Long = 0L,
) {
    /** "192.168.1.20:8765", as the Bridge window shows it. */
    val address: String get() = "$host:$port"

    /** How the store files it: by id, or by address until the id is known. */
    val key: String get() = id.ifEmpty { "addr:$address" }

    /** The deck's origin, which is also the only origin `window.SpoolUpApp` answers. */
    val origin: String get() = "http://$host:$port"

    fun toJson(): JSONObject = JSONObject()
        .put("id", id).put("name", name).put("host", host).put("port", port)
        .put("addr", address).put("version", version).put("lastUsed", lastUsed)

    companion object {
        const val MAX_NAME = 63

        fun fromJson(o: JSONObject): Pc? {
            val host = o.optString("host").trim().lowercase()
            val port = o.optInt("port", 0)
            if (!PcAddress.isAllowedHost(host) || port !in PcAddress.PORTS) return null
            val id = o.optString("id").trim()
            return Pc(
                id = if (PcAddress.validId(id)) id else "",
                name = cleanName(o.optString("name")).ifEmpty { host },
                host = host,
                port = port,
                version = o.optString("version").take(24),
                lastUsed = o.optLong("lastUsed", 0L),
            )
        }

        fun listJson(pcs: Collection<Pc>): JSONArray = JSONArray().apply { for (p in pcs) put(p.toJson()) }

        /** A name as the page may show it: no control characters, at most [MAX_NAME]. */
        fun cleanName(raw: String?): String =
            raw.orEmpty().filter { it >= ' ' && it != '\u007f' }.trim().take(MAX_NAME)
    }
}

/**
 * Where a SpoolUp PC serves its deck, read from what the player typed (`192.168.1.20`,
 * `192.168.1.20:8765`, `gaming-pc.local`) or from the Bridge's QR code
 * (`http://192.168.1.20:8765/?pair=K7QDM2XP`). Only home network addresses: the app never
 * opens a site on the internet as a "PC".
 */
data class PcAddress(val host: String, val port: Int, val pair: String? = null) {
    enum class Problem { EMPTY, NOT_HTTP, NOT_LOCAL, IPV6, BAD_PORT }

    sealed class Result {
        data class Ok(val address: PcAddress) : Result()
        data class Bad(val problem: Problem) : Result()
    }

    companion object {
        /** The core's default port (PROTOCOL.md §1). */
        const val DEFAULT_PORT = 8765
        val PORTS = 1..65535

        fun parse(raw: String?): Result {
            var text = raw?.trim().orEmpty()
            if (text.isEmpty()) return Result.Bad(Problem.EMPTY)
            if ('[' in text) return Result.Bad(Problem.IPV6)
            val scheme = Regex("^([a-zA-Z][a-zA-Z0-9+.-]*)://").find(text)
            if (scheme != null) {
                if (!scheme.groupValues[1].equals("http", ignoreCase = true)) return Result.Bad(Problem.NOT_HTTP)
                text = text.substring(scheme.value.length)
            }
            val query = text.substringAfter('?', "").substringBefore('#')
            text = text.substringBefore('/').substringBefore('?').substringBefore('#')
            if ('@' in text) return Result.Bad(Problem.NOT_LOCAL)
            val colons = text.count { it == ':' }
            if (colons > 1) return Result.Bad(Problem.IPV6)
            var host = text.substringBefore(':').lowercase()
            if (host.endsWith('.')) host = host.dropLast(1)
            if (host.isEmpty()) return Result.Bad(Problem.EMPTY)
            if (!isAllowedHost(host)) return Result.Bad(Problem.NOT_LOCAL)
            val port = if (colons == 1) {
                val p = text.substringAfter(':')
                if (p.isEmpty() || p.length > 5 || !p.all { it in '0'..'9' }) return Result.Bad(Problem.BAD_PORT)
                p.toInt()
            } else DEFAULT_PORT
            if (port !in PORTS) return Result.Bad(Problem.BAD_PORT)
            val pair = query.split('&').firstOrNull { it.startsWith("pair=") }?.substring(5)?.let(::validPairCode)
            return Result.Ok(PcAddress(host, port, pair))
        }

        /** A one-time pairing code as the Bridge shows it (`K7QD-M2XP`) or links it (`k7qdm2xp`). */
        fun validPairCode(raw: String): String? =
            raw.takeIf { it.length in 1..64 && it.all { c -> c.isLetterOrDigit() && c.code < 128 || c == '-' } }

        /** PC ids: what the core sends (hex today); kept to a safe alphabet for storage keys. */
        fun validId(raw: String?): Boolean =
            raw != null && raw.length in 1..64 && raw.all { it in 'a'..'z' || it in 'A'..'Z' || it in '0'..'9' || it == '-' || it == '_' }

        /**
         * What the player may type or scan: a home network IPv4 address ([isPrivateIpv4]), a
         * `.local` name or a single-label name. Names are resolved before anything loads, and
         * the address they resolve to must pass [isPrivateIpv4] too.
         */
        fun isAllowedHost(host: String): Boolean {
            if (ipv4Octets(host) != null) return isPrivateIpv4(host)
            // Something that looks like an IP address but isn't one (999.1.1.1, 1.2.3).
            if (host.isEmpty() || host.all { it in '0'..'9' || it == '.' }) return false
            if (host == "localhost") return false
            val allowed = host.all { it in 'a'..'z' || it in '0'..'9' || it == '-' || it == '.' }
            if (!allowed || host.startsWith('.') || host.startsWith('-') || ".." in host || host.length > 253) return false
            return '.' !in host || host.endsWith(".local")
        }

        /**
         * The only addresses a page ever loads from: RFC 1918 private ranges (10/8, 172.16/12,
         * 192.168/16), link-local (169.254/16) and loopback (127/8). IPv4 literals only.
         */
        fun isPrivateIpv4(host: String): Boolean {
            val (a, b) = ipv4Octets(host) ?: return false
            return a == 10 || (a == 172 && b in 16..31) || (a == 192 && b == 168) || (a == 169 && b == 254) || a == 127
        }

        fun ipv4Octets(host: String): List<Int>? {
            val pieces = host.split('.')
            if (pieces.size != 4) return null
            return pieces.map { p ->
                if (p.isEmpty() || p.length > 3 || !p.all { it in '0'..'9' }) return null
                p.toInt().takeIf { it <= 255 } ?: return null
            }
        }

        /** Is [url] a page of [origin] (`http://ip:port`)? Scheme, host and port must all match. */
        fun sameOrigin(url: String?, origin: String): Boolean {
            if (url == null) return false
            val o = origin.lowercase()
            val u = url.lowercase()
            if (!u.startsWith(o)) return false
            val rest = u.substring(o.length)
            return rest.isEmpty() || rest[0] == '/' || rest[0] == '?' || rest[0] == '#'
        }
    }
}
