package dev.xattribution.spoolup

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import java.net.Inet4Address
import java.net.InetAddress

/** A SpoolUp PC answering on the network. [old] is a PC running SpoolUp 2 (TXT `v` below 3). */
data class Seen(val service: String, val pc: Pc, val old: Boolean)

/**
 * Finds SpoolUp PCs on the home network with Android's DNS-SD browser (NsdManager). The core
 * answers for `_spoolup._tcp` with TXT `v=3`, `id=<pc id>` and `name=<pc name>` (PROTOCOL.md
 * §1), never a pairing code. Browses only while the app is looking for a PC.
 *
 * Found services resolve one at a time, since Android before 14 refuses a second resolve while
 * one is running. Only home network IPv4 addresses are kept ([PcAddress.isPrivateIpv4]).
 */
class Discovery(context: Context, private val onChange: (List<Seen>) -> Unit) {
    private val nsd = context.applicationContext.getSystemService(NsdManager::class.java)
    private val wifi = context.applicationContext.getSystemService(WifiManager::class.java)
    private val main = Handler(Looper.getMainLooper())

    /** Found and resolved, by service name. Main thread only. */
    private val found = LinkedHashMap<String, Seen>()
    private val toResolve = ArrayDeque<NsdServiceInfo>()
    private var resolving = false
    private var listener: NsdManager.DiscoveryListener? = null
    private var lock: WifiManager.MulticastLock? = null
    /** Bumped on every start and stop, so callbacks from an old browse are dropped. */
    private var generation = 0

    val running: Boolean get() = listener != null

    fun start() {
        if (listener != null || nsd == null) return
        val gen = ++generation
        // A fresh browse reports every PC still there; one that left meanwhile drops off.
        found.clear()
        lock = try {
            wifi?.createMulticastLock("spoolup-discovery")?.apply { setReferenceCounted(false); acquire() }
        } catch (e: RuntimeException) {
            null
        }
        val l = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(serviceType: String) {}
            override fun onDiscoveryStopped(serviceType: String) {}
            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                main.post {
                    if (gen != generation) return@post
                    listener = null
                    // Wi-Fi coming up, or the system service busy: try again shortly.
                    main.postDelayed({ if (gen == generation) start() }, RETRY_MS)
                }
            }
            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) {}
            override fun onServiceFound(info: NsdServiceInfo) {
                main.post { if (gen == generation) queue(info) }
            }
            override fun onServiceLost(info: NsdServiceInfo) {
                main.post {
                    if (gen != generation) return@post
                    toResolve.removeAll { it.serviceName == info.serviceName }
                    if (found.remove(info.serviceName) != null) publish()
                }
            }
        }
        listener = l
        try {
            nsd.discoverServices(SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, l)
        } catch (e: RuntimeException) {
            listener = null
        }
    }

    fun stop() {
        generation++
        val l = listener
        listener = null
        if (l != null) try { nsd?.stopServiceDiscovery(l) } catch (e: RuntimeException) { /* never started */ }
        toResolve.clear()
        resolving = false
        try { lock?.release() } catch (e: RuntimeException) { /* already released */ }
        lock = null
    }

    /** What's been found so far, sorted by name. Main thread. */
    fun snapshot(): List<Seen> = found.values.sortedBy { it.pc.name.lowercase() }

    private fun queue(info: NsdServiceInfo) {
        if (toResolve.none { it.serviceName == info.serviceName }) toResolve.addLast(info)
        next()
    }

    @Suppress("DEPRECATION") // resolveService: its replacement (registerServiceInfoCallback) is Android 14+ only.
    private fun next() {
        if (resolving || listener == null) return
        val info = toResolve.removeFirstOrNull() ?: return
        resolving = true
        val gen = generation
        val done = { seen: Seen? ->
            main.post {
                if (gen != generation) return@post
                resolving = false
                if (seen != null && found.put(seen.service, seen) != seen) publish()
                next()
            }
            Unit
        }
        try {
            nsd!!.resolveService(info, object : NsdManager.ResolveListener {
                override fun onResolveFailed(serviceInfo: NsdServiceInfo, errorCode: Int) {
                    // Busy: put it back and try again in a moment.
                    if (errorCode == NsdManager.FAILURE_ALREADY_ACTIVE) main.postDelayed({ if (gen == generation) queue(info) }, 400)
                    done(null)
                }
                override fun onServiceResolved(serviceInfo: NsdServiceInfo) = done(toSeen(serviceInfo))
            })
        } catch (e: RuntimeException) {
            done(null)
        }
    }

    private fun publish() = onChange(snapshot())

    companion object {
        const val SERVICE_TYPE = "_spoolup._tcp"
        private const val RETRY_MS = 3000L

        private fun toSeen(info: NsdServiceInfo): Seen? {
            val ip = addressesOf(info).firstOrNull { it is Inet4Address && PcAddress.isPrivateIpv4(it.hostAddress.orEmpty()) }?.hostAddress
                ?: return null
            return fromRecords(info.serviceName.orEmpty(), ip, info.port, attributesOf(info))
        }

        /**
         * A resolved service's records as a PC. TXT `v` is the protocol (SpoolUp 3 says `3`;
         * SpoolUp 2 said its version, `2.2.1`): below 3, or missing, it's an [Seen.old] PC.
         * The name is TXT `name`, else the service name. Null for anything not usable.
         */
        fun fromRecords(service: String, ip: String, port: Int, txt: Map<String, String>): Seen? {
            if (!PcAddress.isPrivateIpv4(ip) || port !in PcAddress.PORTS) return null
            if (service.isEmpty() || service.length > 63) return null
            val v = txt["v"]?.trim().orEmpty()
            val major = v.substringBefore('.').toIntOrNull() ?: 0
            val id = txt["id"]?.trim().orEmpty()
            val name = Pc.cleanName(txt["name"]).ifEmpty { Pc.cleanName(service) }
            val pc = Pc(id = if (PcAddress.validId(id)) id else "", name = name, host = ip, port = port, version = v.take(24))
            return Seen(service, pc, old = major < 3)
        }

        @Suppress("DEPRECATION")
        private fun addressesOf(info: NsdServiceInfo): List<InetAddress> =
            if (Build.VERSION.SDK_INT >= 34) info.hostAddresses else listOfNotNull(info.host)

        private fun attributesOf(info: NsdServiceInfo): Map<String, String> =
            info.attributes.orEmpty().mapValues { (_, v) -> v?.toString(Charsets.UTF_8).orEmpty() }
    }
}
