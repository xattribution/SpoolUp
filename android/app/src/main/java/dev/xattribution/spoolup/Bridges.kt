package dev.xattribution.spoolup

import android.os.Build
import android.provider.Settings
import android.webkit.JavascriptInterface
import org.json.JSONObject

/**
 * One deck shown in one WebView: the PC it belongs to (null for the offline demo) and the
 * only origin `window.SpoolUpApp` answers. [pageUrl] is the WebView's main frame, kept up
 * to date by the WebViewClient; [alive] turns false when the deck is closed.
 */
class DeckSession(val pc: Pc?, val origin: String) {
    @Volatile var pageUrl: String? = null
    @Volatile var alive = true
    val demo: Boolean get() = pc == null

    /** The page asking is this deck's page, and the deck is still open. */
    fun trusted(): Boolean = alive && PcAddress.sameOrigin(pageUrl, origin)
}

/**
 * `window.SpoolUpApp`, for the deck page only: MainActivity adds it to the deck's WebView
 * alone (the launch screen has its own WebView), that WebView loads nothing from any other
 * origin, and every call checks the page is still the selected PC's ([DeckSession.trusted]).
 * Tokens are per PC id and only for the PC this deck belongs to. Nothing here presses a key:
 * the deck still talks only to the PC, through the core's pairing and focus checks.
 *
 * Methods run on the WebView's JavaBridge thread; anything that touches views hops to the
 * UI thread.
 */
class DeckBridge(private val activity: MainActivity, private val session: DeckSession) {
    private fun mine(pcId: String?): Boolean =
        session.trusted() && !session.demo && pcId != null && pcId == session.pc?.id

    /** The device token for [pcId], or "" when there is none (or it isn't this deck's PC). */
    @JavascriptInterface
    fun getToken(pcId: String?): String = if (mine(pcId)) activity.tokens.get(pcId!!) else ""

    @JavascriptInterface
    fun setToken(pcId: String?, token: String?) {
        if (mine(pcId) && token != null) activity.tokens.set(pcId!!, token)
    }

    @JavascriptInterface
    fun clearToken(pcId: String?) {
        if (mine(pcId)) activity.tokens.clear(pcId!!)
    }

    /** The name the player gave the device in Android's settings, else its model ("Pixel 8"). */
    @JavascriptInterface
    fun deviceName(): String {
        if (!session.trusted()) return ""
        val set = try { Settings.Global.getString(activity.contentResolver, Settings.Global.DEVICE_NAME) } catch (_: Exception) { null }
        return Pc.cleanName(set).ifEmpty { Pc.cleanName(Build.MODEL).ifEmpty { "Android" } }
    }

    /** tap, ok, refused, arm, armed, nav, info, caution, warning, critical; others are ignored. */
    @JavascriptInterface
    fun haptic(kind: String?) {
        if (session.trusted()) activity.haptics.perform(kind)
    }

    /** Leaves the deck for the app's list of PCs. */
    @JavascriptInterface
    fun switchPC() {
        if (session.trusted()) activity.runOnUiThread { if (session.alive) activity.switchPC() }
    }

    @JavascriptInterface
    fun appVersion(): String = if (session.trusted()) BuildConfig.VERSION_NAME else ""

    /** The deck's "keep the screen on" setting; the app keeps it on by default. */
    @JavascriptInterface
    fun keepAwake(on: Boolean) {
        if (session.trusted()) activity.runOnUiThread { if (session.alive) activity.keepAwake(on) }
    }

    /**
     * The deck's background (`rgb(…)`, from MainActivity.STRIP_JS when the theme changes), for
     * the strip beside a camera cutout, so a light theme doesn't get a dark band.
     */
    @JavascriptInterface
    fun stripColor(css: String?) {
        val color = parseCssRgb(css) ?: return
        if (session.trusted()) activity.runOnUiThread { if (session.alive) activity.stripColor(color) }
    }

    companion object {
        private val RGB = Regex("""rgba?\(\s*(\d{1,3})\s*,\s*(\d{1,3})\s*,\s*(\d{1,3})\s*(?:,\s*([\d.]+)\s*)?\)""")

        /** `rgb(243, 238, 228)` to an opaque ARGB color; null for anything else or a see-through one. */
        fun parseCssRgb(css: String?): Int? {
            val m = RGB.matchEntire(css?.trim() ?: return null) ?: return null
            val (r, g, b) = m.destructured.toList().take(3).map { it.toInt() }
            if (r > 255 || g > 255 || b > 255) return null
            val a = m.groupValues[4]
            if (a.isNotEmpty() && (a.toDoubleOrNull() ?: 0.0) < 1.0) return null
            return (0xFF shl 24) or (r shl 16) or (g shl 8) or b
        }
    }
}

/**
 * `window.SpoolUpLaunch`, for the app's own launch screen (assets/launch/index.html), which
 * has a WebView to itself. PCs are opened by their key in the lists the app made, never by an
 * address the page hands over, so the page can't point the app anywhere else.
 */
class LaunchBridge(private val activity: MainActivity) {
    /** The whole picture (MainActivity.launchState); also pushed through `spoolUp.update`. */
    @JavascriptInterface
    fun state(): String = activity.launchStateJson()

    /** The screen's text in the device's language (res/values-*). */
    @JavascriptInterface
    fun strings(): String = activity.launchStrings()

    /** Opens a PC from the found or saved list. */
    @JavascriptInterface
    fun open(key: String?) {
        if (key != null) activity.runOnUiThread { activity.openKey(key) }
    }

    /** A typed address: "" when it's being opened, else the problem (empty, notHttp, notLocal, ipv6, badPort). */
    @JavascriptInterface
    fun openAddress(text: String?): String = when (val r = PcAddress.parse(text)) {
        is PcAddress.Result.Ok -> { activity.runOnUiThread { activity.openAddress(r.address) }; "" }
        is PcAddress.Result.Bad -> problemName(r.problem)
    }

    @JavascriptInterface
    fun scan() = activity.runOnUiThread { activity.scan() }

    @JavascriptInterface
    fun demo() = activity.runOnUiThread { activity.openDemo() }

    /** Stops connecting and stays on the list. */
    @JavascriptInterface
    fun cancel() = activity.runOnUiThread { activity.cancelConnect() }

    @JavascriptInterface
    fun forget(key: String?) {
        if (key != null) activity.runOnUiThread { activity.forget(key) }
    }

    /** The "leave the deck?" sheet: "stay", "switch" or "close". */
    @JavascriptInterface
    fun leave(answer: String?) {
        if (answer != null) activity.runOnUiThread { activity.leaveAnswer(answer) }
    }

    /** The player touched the screen: nothing opens by itself any more. */
    @JavascriptInterface
    fun acted() = activity.runOnUiThread { activity.userActed() }

    @JavascriptInterface
    fun haptic(kind: String?) = activity.haptics.perform(kind)

    companion object {
        fun problemName(p: PcAddress.Problem): String = when (p) {
            PcAddress.Problem.EMPTY -> "empty"
            PcAddress.Problem.NOT_HTTP -> "notHttp"
            PcAddress.Problem.NOT_LOCAL -> "notLocal"
            PcAddress.Problem.IPV6 -> "ipv6"
            PcAddress.Problem.BAD_PORT -> "badPort"
        }
    }
}

/** For JSON sent to the launch page. */
internal fun JSONObject.putPc(name: String, pc: Pc?): JSONObject = put(name, pc?.toJson() ?: JSONObject.NULL)
