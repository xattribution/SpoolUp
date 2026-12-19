package dev.xattribution.spoolup

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetAddress
import java.net.URL

/**
 * What the launch screen does next on its own, from what it knows. Pure, so the rules are
 * unit tested:
 *
 * - A PC opened before: open it as soon as discovery finds its id (at whatever address). If
 *   it hasn't shown up after [LAST_WAIT_MS], try its last known address once.
 * - First run, exactly one SpoolUp 3 PC on the network: open it after a short beat
 *   ([BEAT_MS]), unless a second one turns up meanwhile.
 * - Once the player has done anything (tapped, typed, Switch PC), nothing opens by itself.
 */
object AutoConnect {
    const val LAST_WAIT_MS = 3000L
    const val BEAT_MS = 1400L
    const val HELP_AFTER_MS = 6000L

    sealed class Step {
        object Wait : Step()
        data class Open(val pc: Pc) : Step()
        data class TryLastAddress(val pc: Pc) : Step()
    }

    /**
     * [elapsedMs] since the search started; [singleSinceMs] when the list last became exactly
     * one PC (null when it isn't one).
     */
    fun decide(
        elapsedMs: Long,
        last: Pc?,
        found: List<Seen>,
        singleSinceMs: Long?,
        userActed: Boolean,
        triedLast: Boolean,
    ): Step {
        if (userActed) return Step.Wait
        val usable = found.filter { !it.old }
        if (last != null) {
            if (last.id.isNotEmpty()) usable.firstOrNull { it.pc.id == last.id }?.let { return Step.Open(it.pc) }
            if (elapsedMs >= LAST_WAIT_MS && !triedLast) return Step.TryLastAddress(last)
            return Step.Wait
        }
        if (usable.size == 1 && singleSinceMs != null && elapsedMs - singleSinceMs >= BEAT_MS) return Step.Open(usable[0].pc)
        return Step.Wait
    }

    /** Milliseconds left in the first-run beat, for the screen's countdown; null when none runs. */
    fun beatLeft(elapsedMs: Long, last: Pc?, found: List<Seen>, singleSinceMs: Long?, userActed: Boolean): Long? {
        if (userActed || last != null || singleSinceMs == null || found.count { !it.old } != 1) return null
        return (BEAT_MS - (elapsedMs - singleSinceMs)).coerceAtLeast(0)
    }

    /** The calm help (is SpoolUp running? same Wi-Fi?) once nothing has turned up for a while. */
    fun showHelp(elapsedMs: Long, found: List<Seen>): Boolean = elapsedMs >= HELP_AFTER_MS && found.none { !it.old }
}

/** What `GET /api/pair?request=probe` says (PROTOCOL.md §8). */
data class CoreInfo(val core: String, val id: String, val name: String)

/**
 * Asks a PC whether a SpoolUp 3 core is there before anything loads, so the app knows the PC's
 * id (typed addresses and QR codes don't carry it) and can say something clear when it isn't.
 * Talks only to the home network address it is given.
 */
object Probe {
    sealed class Result {
        data class Ok(val info: CoreInfo) : Result()
        /** Something answers on the port, but not a SpoolUp 3 core (SpoolUp 2, another server). */
        object NotCore : Result()
        object Unreachable : Result()
    }

    fun parse(body: String?): CoreInfo? = try {
        val o = JSONObject(body ?: "")
        val core = o.optString("core")
        val pc = o.optJSONObject("pc")
        val id = pc?.optString("id").orEmpty()
        val major = core.substringBefore('.').toIntOrNull() ?: 0
        if (major < 3 || !PcAddress.validId(id)) null else CoreInfo(core.take(24), id, Pc.cleanName(pc?.optString("name")))
    } catch (e: Exception) {
        null
    }

    /** Blocking: a worker thread only. [host] must already be a private IPv4 address. */
    fun fetch(host: String, port: Int, timeoutMs: Int = 2500): Result {
        if (!PcAddress.isPrivateIpv4(host)) return Result.Unreachable
        var c: HttpURLConnection? = null
        return try {
            c = URL("http", host, port, "/api/pair?request=probe").openConnection() as HttpURLConnection
            c.connectTimeout = timeoutMs
            c.readTimeout = timeoutMs
            c.instanceFollowRedirects = false
            c.useCaches = false
            c.setRequestProperty("Accept", "application/json")
            val code = c.responseCode
            if (code != 200) return Result.NotCore
            val body = c.inputStream.use { it.readBytes().take(8192).toByteArray().toString(Charsets.UTF_8) }
            parse(body)?.let { Result.Ok(it) } ?: Result.NotCore
        } catch (e: Exception) {
            Result.Unreachable
        } finally {
            c?.disconnect()
        }
    }

    /**
     * Blocking. A typed name (`gaming-pc`, `gaming-pc.local`) to the home network IPv4
     * address it stands for; IPv4 literals come back as they are. Null when it resolves to
     * nothing local.
     */
    fun resolve(host: String): String? {
        if (PcAddress.ipv4Octets(host) != null) return host.takeIf { PcAddress.isPrivateIpv4(it) }
        return try {
            InetAddress.getAllByName(host).filterIsInstance<Inet4Address>()
                .mapNotNull { it.hostAddress }.firstOrNull { PcAddress.isPrivateIpv4(it) }
        } catch (e: Exception) {
            null
        }
    }
}
