package dev.xattribution.spoolup

import android.annotation.SuppressLint
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.util.Log
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.webkit.ConsoleMessage
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.webkit.WebViewAssetLoader
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayInputStream

/**
 * Two WebViews in one full-screen window:
 *
 * - the launch screen (assets/launch/index.html, with `window.SpoolUpLaunch`): looking for
 *   PCs, the list, help, connecting, waiting for a PC that went away, and the "leave the
 *   deck?" sheet, drawn over the deck;
 * - the deck: the page the selected PC serves (or the bundled demo), with
 *   `window.SpoolUpApp` and nothing loaded from any other origin.
 *
 * The app finds the PC and opens its deck; pairing, the live link, reconnects and the
 * controls are the deck page's, exactly as in a browser.
 */
class MainActivity : ComponentActivity() {
    lateinit var haptics: Haptics
        private set
    lateinit var tokens: TokenStore
        private set
    private lateinit var store: PcStore
    private lateinit var discovery: Discovery
    private lateinit var assets: WebViewAssetLoader

    private val main = Handler(Looper.getMainLooper())
    private lateinit var root: FrameLayout
    private var launchWeb: WebView? = null
    private var deckWeb: WebView? = null
    private var session: DeckSession? = null
    private var launchReady = false

    private enum class Phase { SEARCH, CONNECTING, LOST, DECK }

    private var phase = Phase.SEARCH
    private var leaving = false
    /** The PC being connected to, or waited for. */
    private var target: Pc? = null
    /** A notice on the list: {kind, name, addr}. */
    private var notice: JSONObject? = null

    // Searching (AutoConnect's inputs)
    private var searchStart = 0L
    private var singleSince: Long? = null
    private var userActed = false
    private var autoOff = false
    private var triedLast = false
    private var found: List<Seen> = emptyList()
    /** [found], for the worker threads. */
    @Volatile private var foundNow: List<Seen> = emptyList()
    private var lastPushed = ""
    /** The quiet re-check of the last PC's address ([recheckLast]). */
    private var lastRecheck = 0L
    private var rechecking = false

    /** Bumped to cancel a connect or wait in flight. */
    @Volatile private var attempt = 0

    private val scanner = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val text = result.data?.getStringExtra(ScanActivity.EXTRA_TEXT)
        if (result.resultCode == RESULT_OK && text != null) {
            val r = PcAddress.parse(text)
            if (r is PcAddress.Result.Ok) openAddress(r.address)
        }
    }

    private val tick = object : Runnable {
        override fun run() {
            evaluate()
            if (phase == Phase.SEARCH) main.postDelayed(this, TICK_MS)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        val splash = installSplashScreen()
        super.onCreate(savedInstanceState)
        val shownAt = SystemClock.elapsedRealtime()
        splash.setKeepOnScreenCondition { !launchReady && SystemClock.elapsedRealtime() - shownAt < 900 }

        haptics = Haptics(this)
        tokens = TokenStore(PrefsKeyValue.of(this, "tokens"), KeystoreSealer())
        store = PcStore(PrefsKeyValue.of(this, "pcs"), PrefsKeyValue.of(this, "spoolup"))
        discovery = Discovery(this) { onFound(it) }
        assets = WebViewAssetLoader.Builder().addPathHandler("/", WebViewAssetLoader.AssetsPathHandler(this)).build()

        WindowCompat.setDecorFitsSystemWindows(window, false)
        if (Build.VERSION.SDK_INT >= 28) {
            window.attributes = window.attributes.apply {
                layoutInDisplayCutoutMode = if (Build.VERSION.SDK_INT >= 30) WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                else WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }
        root = FrameLayout(this).apply { setBackgroundColor(BG) }
        setContentView(root)
        // Full screen behind the bars, but nothing under a camera cutout (the strip there is
        // the deck's own background), and the keyboard pushes the address field up.
        ViewCompat.setOnApplyWindowInsetsListener(root) { v, insets ->
            val cut = insets.getInsets(WindowInsetsCompat.Type.displayCutout())
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            v.setPadding(cut.left, cut.top, cut.right, maxOf(cut.bottom, ime.bottom))
            WindowInsetsCompat.CONSUMED
        }

        WebView.setWebContentsDebuggingEnabled(BuildConfig.DEBUG)
        newLaunchWeb()
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() = handleBack()
        })

        if (!openLink(intent)) startSearch()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openLink(intent)
    }

    /** A pairing link (`http://192.168.1.20:8765/?pair=CODE`) sent to the app: open it. */
    private fun openLink(intent: Intent?): Boolean {
        if (intent?.action != Intent.ACTION_VIEW) return false
        val data = intent.dataString ?: return false
        val r = PcAddress.parse(data)
        if (r !is PcAddress.Result.Ok) return false
        openAddress(r.address)
        return true
    }

    // ---------- WebViews ----------

    @SuppressLint("SetJavaScriptEnabled")
    private fun configure(w: WebView) {
        w.setBackgroundColor(BG)
        w.overScrollMode = View.OVER_SCROLL_NEVER
        w.isVerticalScrollBarEnabled = false
        w.isHorizontalScrollBarEnabled = false
        w.isHapticFeedbackEnabled = false
        w.isLongClickable = false
        w.setOnLongClickListener { true } // no text-selection or link menus
        w.defaultFocusHighlightEnabled = false
        w.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            cacheMode = WebSettings.LOAD_DEFAULT
            setSupportZoom(false)
            builtInZoomControls = false
            displayZoomControls = false
            textZoom = 100
            useWideViewPort = true
            loadWithOverviewMode = false
            allowFileAccess = false
            allowContentAccess = false
            setGeolocationEnabled(false)
            javaScriptCanOpenWindowsAutomatically = false
            setSupportMultipleWindows(false)
            userAgentString = "$userAgentString SpoolUpAndroid/${BuildConfig.VERSION_NAME}"
        }
        w.webChromeClient = Console
    }

    private fun newLaunchWeb() {
        val w = WebView(this)
        configure(w)
        w.addJavascriptInterface(LaunchBridge(this), "SpoolUpLaunch")
        w.webViewClient = LaunchClient()
        root.addView(w, 0, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        launchWeb = w
        w.loadUrl(LAUNCH_URL)
    }

    private inner class LaunchClient : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean = true

        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
            if (request.url.host == ASSETS_HOST) assets.shouldInterceptRequest(request.url) ?: blocked() else blocked()

        override fun onPageFinished(view: WebView, url: String) {
            launchReady = true
            lastPushed = ""
            push()
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            root.removeView(view)
            if (launchWeb === view) launchWeb = null
            view.destroy()
            newLaunchWeb()
            showLayers()
            return true
        }
    }

    @SuppressLint("JavascriptInterface")
    private fun newDeckWeb(s: DeckSession, url: String) {
        val w = WebView(this)
        configure(w)
        w.setRendererPriorityPolicy(WebView.RENDERER_PRIORITY_IMPORTANT, false)
        w.addJavascriptInterface(DeckBridge(this, s), "SpoolUpApp")
        w.webViewClient = DeckClient(s)
        root.addView(w, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        deckWeb = w
        w.loadUrl(url)
    }

    private inner class DeckClient(private val s: DeckSession) : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val url = request.url.toString()
            if (PcAddress.sameOrigin(url, s.origin)) return false
            // A link to the website or anywhere else: the browser, not the deck's window.
            if (request.hasGesture() && (request.url.scheme == "https" || request.url.scheme == "http")) {
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, request.url).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                } catch (_: ActivityNotFoundException) {
                }
            }
            return true
        }

        /** Nothing from any other origin: the deck talks to its PC and nowhere else. */
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val url = request.url
            if (s.demo) return if (url.host == ASSETS_HOST) assets.shouldInterceptRequest(url) ?: blocked() else blocked()
            if (url.scheme != "http" && url.scheme != "https") return null
            if (PcAddress.sameOrigin(url.toString(), s.origin)) return null
            Log.w(TAG, "Blocked a request to another origin: ${url.scheme}://${url.host}")
            return blocked()
        }

        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            s.pageUrl = url
        }

        override fun doUpdateVisitedHistory(view: WebView, url: String, isReload: Boolean) {
            s.pageUrl = url
        }

        override fun onPageFinished(view: WebView, url: String) {
            if (session === s) view.evaluateJavascript(STRIP_JS, null)
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (!request.isForMainFrame || session !== s || s.demo) return
            Log.w(TAG, "The deck didn't load: ${error.errorCode} ${error.description}")
            main.post { if (session === s) deckFailed(s) }
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            // The renderer crashed or was killed for memory: a new WebView, and the deck again.
            Log.w(TAG, "The deck's renderer went away (crash: ${detail.didCrash()})")
            root.removeView(view)
            if (deckWeb === view) deckWeb = null
            view.destroy()
            if (session === s) {
                newDeckWeb(s, deckHome(s))
                showLayers()
            }
            return true
        }
    }

    private fun deckHome(s: DeckSession): String = if (s.demo) DEMO_URL else s.origin + "/"

    private fun blocked() = WebResourceResponse("text/plain", "utf-8", 403, "Blocked", emptyMap(), ByteArrayInputStream(ByteArray(0)))

    /** Which WebView is in front and touchable. */
    private fun showLayers() {
        val launch = launchWeb ?: return
        val deck = deckWeb
        if (deck != null && phase == Phase.DECK && !leaving) {
            deck.bringToFront()
            deck.visibility = View.VISIBLE
            launch.visibility = View.INVISIBLE
            deck.requestFocus()
        } else {
            launch.bringToFront()
            launch.visibility = View.VISIBLE
            // Over the deck, the "leave?" sheet lets the deck show through.
            launch.setBackgroundColor(if (leaving) Color.TRANSPARENT else BG)
            deck?.visibility = if (leaving) View.VISIBLE else View.INVISIBLE
        }
    }

    // ---------- the launch screen ----------

    private fun startSearch() {
        attempt++
        closeDeck()
        phase = Phase.SEARCH
        target = null
        searchStart = SystemClock.elapsedRealtime()
        singleSince = null
        triedLast = false
        found = emptyList()
        foundNow = found
        discovery.stop()
        discovery.start()
        keepAwake(false)
        main.removeCallbacks(tick)
        main.post(tick)
        showLayers()
        push()
    }

    private fun onFound(seen: List<Seen>) {
        val now = SystemClock.elapsedRealtime()
        val single = seen.count { !it.old } == 1
        if (!single) singleSince = null
        else if (singleSince == null || found.count { !it.old } != 1) singleSince = now - searchStart
        found = seen
        foundNow = seen
        // A saved PC seen again: follow it to its new address or name.
        for (s in seen) if (!s.old) store.update(s.pc)
        if (phase == Phase.SEARCH) evaluate() else push()
    }

    private fun lastForAuto(): Pc? = if (userActed || autoOff) null else store.last()

    private fun evaluate() {
        if (phase != Phase.SEARCH) return
        val elapsed = SystemClock.elapsedRealtime() - searchStart
        when (val step = AutoConnect.decide(elapsed, lastForAuto(), found, singleSince, userActed || autoOff, triedLast)) {
            is AutoConnect.Step.Open -> connect(step.pc, null, step.pc.id.ifEmpty { null }, auto = true)
            is AutoConnect.Step.TryLastAddress -> {
                triedLast = true
                connect(step.pc, null, step.pc.id.ifEmpty { null }, auto = true, fromLast = true)
            }
            AutoConnect.Step.Wait -> { push(); recheckLast() }
        }
    }

    /**
     * Once the last PC's address didn't answer, keeps asking it quietly (no "Connecting" screen
     * each time), so the PC opens by itself when it's back even where discovery doesn't reach
     * (a Windows network set to Public, discovery turned off, multicast blocked by the router).
     */
    private fun recheckLast() {
        val last = lastForAuto() ?: return
        if (!triedLast || rechecking || last.id.isEmpty()) return
        val now = SystemClock.elapsedRealtime()
        if (now - lastRecheck < RECHECK_MS) return
        lastRecheck = now
        rechecking = true
        val my = attempt
        Thread({
            val r = Probe.fetch(last.host, last.port)
            main.post {
                rechecking = false
                if (attempt == my && phase == Phase.SEARCH && lastForAuto()?.id == last.id && r is Probe.Result.Ok && r.info.id == last.id) {
                    loadDeck(last.copy(name = r.info.name.ifEmpty { last.name }, version = r.info.core), null)
                }
            }
        }, "spoolup-recheck").apply { isDaemon = true }.start()
    }

    fun launchStateJson(): String = launchState().toString()

    private fun launchState(): JSONObject {
        val elapsed = SystemClock.elapsedRealtime() - searchStart
        val last = lastForAuto()
        val finding = phase == Phase.SEARCH && last != null && !triedLast
        val usable = found.filter { !it.old }
        val foundIds = usable.map { it.pc.id }.filter { it.isNotEmpty() }.toSet()
        val foundAddrs = found.map { it.pc.address }.toSet()
        val list = JSONArray()
        for (s in found) {
            list.put(s.pc.toJson().put("key", if (s.old) "" else s.pc.key).put("old", s.old)
                .put("paired", s.pc.id.isNotEmpty() && tokens.has(s.pc.id)))
        }
        val saved = JSONArray()
        for (p in store.all()) {
            if (p.id in foundIds || p.address in foundAddrs) continue
            saved.put(p.toJson().put("key", p.key).put("paired", p.id.isNotEmpty() && tokens.has(p.id)))
        }
        val beat = if (phase == Phase.SEARCH) AutoConnect.beatLeft(elapsed, last, found, singleSince, userActed || autoOff) else null
        return JSONObject()
            .put("phase", when {
                leaving -> "leave"
                finding -> "finding"
                else -> phase.name.lowercase()
            })
            .put("version", BuildConfig.VERSION_NAME)
            .put("found", list)
            .put("saved", saved)
            .put("help", phase == Phase.SEARCH && !finding && AutoConnect.showHelp(elapsed, found))
            .put("beat", beat ?: JSONObject.NULL)
            .put("beatKey", if (beat != null) usable.first().pc.key else JSONObject.NULL)
            .putPc("target", if (finding) last else target)
            .put("demo", session?.demo == true)
            .put("notice", notice ?: JSONObject.NULL)
    }

    /** Sends the state to the launch page when it changed. */
    private fun push() {
        val w = launchWeb ?: return
        if (!launchReady) return
        val json = launchStateJson()
        if (json == lastPushed) return
        lastPushed = json
        w.evaluateJavascript("window.spoolUp&&window.spoolUp.update($json)", null)
    }

    fun launchStrings(): String {
        val o = JSONObject()
        for ((k, id) in LAUNCH_STRINGS) o.put(k, getString(id))
        return o.toString()
    }

    fun userActed() {
        if (userActed) return
        userActed = true
        push()
    }

    fun scan() {
        userActed()
        scanner.launch(Intent(this, ScanActivity::class.java))
    }

    fun forget(key: String) {
        store.forget(key)
        push()
    }

    fun openKey(key: String) {
        userActed()
        notice = null
        val pc = found.firstOrNull { !it.old && it.pc.key == key }?.pc ?: store.all().firstOrNull { it.key == key } ?: return
        connect(pc, null, pc.id.ifEmpty { null }, auto = false)
    }

    /** A typed address, a scanned QR code or a pairing link. */
    fun openAddress(a: PcAddress) {
        userActed = true
        notice = null
        if (phase == Phase.DECK) startSearch()
        val saved = store.all().firstOrNull { it.host == a.host && it.port == a.port }
        val pc = saved ?: Pc(id = "", name = a.host, host = a.host, port = a.port)
        // With a fresh pairing code any PC there will do; without one, the saved PC's id must match.
        connect(pc, a.pair, if (a.pair != null) null else saved?.id?.ifEmpty { null }, auto = false)
    }

    fun openDemo() {
        userActed = true
        attempt++
        discovery.stop()
        main.removeCallbacks(tick)
        notice = null
        closeDeck()
        val s = DeckSession(null, "https://$ASSETS_HOST")
        session = s
        phase = Phase.DECK
        newDeckWeb(s, DEMO_URL)
        keepAwake(true)
        showLayers()
        push()
    }

    fun cancelConnect() {
        userActed = true
        if (phase == Phase.CONNECTING || phase == Phase.LOST) {
            attempt++
            phase = Phase.SEARCH
            target = null
            if (!discovery.running) discovery.start()
            main.removeCallbacks(tick)
            main.post(tick)
        }
        push()
    }

    /** From the deck (`SpoolUpApp.switchPC()`) or the leave sheet. */
    fun switchPC() {
        userActed = true
        leaving = false
        notice = null
        startSearch()
    }

    fun keepAwake(on: Boolean) {
        if (on) window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        else window.clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
    }

    // ---------- connecting ----------

    /**
     * Asks the PC whether SpoolUp 3 is there (PROTOCOL §8) before the deck loads, so the app
     * learns its id and a PC that's off gets a clear note instead of a browser error. A name
     * is resolved first, and only a home network address is ever contacted. With [requireId],
     * only that PC will do, and discovery may move it to a new address meanwhile.
     */
    private fun connect(pc: Pc, pair: String?, requireId: String?, auto: Boolean, fromLast: Boolean = false) {
        val my = ++attempt
        main.removeCallbacks(tick)
        phase = Phase.CONNECTING
        target = pc
        if (!discovery.running) discovery.start()
        push()
        Thread({
            val deadline = SystemClock.elapsedRealtime() + if (auto) AUTO_WINDOW_MS else CONNECT_WINDOW_MS
            var p = pc
            var problem = "unreachable"
            while (attempt == my) {
                if (requireId != null) foundNow.firstOrNull { !it.old && it.pc.id == requireId }?.let { p = p.copy(host = it.pc.host, port = it.pc.port) }
                val ip = Probe.resolve(p.host)
                if (ip == null) problem = "notFound"
                else when (val r = Probe.fetch(ip, p.port)) {
                    is Probe.Result.Ok -> if (requireId == null || r.info.id == requireId) {
                        val ready = p.copy(id = r.info.id, name = r.info.name.ifEmpty { p.name }, host = ip, version = r.info.core)
                        main.post { if (attempt == my) loadDeck(ready, pair) }
                        return@Thread
                    }
                    Probe.Result.NotCore -> {
                        main.post { if (attempt == my) connectFailed(p, "notCore", auto, fromLast) }
                        return@Thread
                    }
                    Probe.Result.Unreachable -> problem = "unreachable"
                }
                if (SystemClock.elapsedRealtime() > deadline) {
                    val lost = p
                    val why = problem
                    main.post { if (attempt == my) connectFailed(lost, why, auto, fromLast) }
                    return@Thread
                }
                try { Thread.sleep(PROBE_EVERY_MS) } catch (_: InterruptedException) { return@Thread }
            }
        }, "spoolup-connect").apply { isDaemon = true }.start()
    }

    private fun connectFailed(pc: Pc, why: String, auto: Boolean, fromLast: Boolean) {
        // A PC discovery found that then didn't answer: no more opening by itself.
        if (auto && !fromLast) autoOff = true
        notice = JSONObject().put("kind", if (fromLast && why == "unreachable") "lastAway" else why)
            .put("name", pc.name).put("addr", pc.address)
        phase = Phase.SEARCH
        target = null
        main.removeCallbacks(tick)
        main.post(tick)
        showLayers()
        push()
        if (!auto) haptics.perform("refused")
    }

    private fun loadDeck(pc: Pc, pair: String?) {
        attempt++
        discovery.stop()
        main.removeCallbacks(tick)
        closeDeck()
        store.remember(pc)
        notice = null
        target = pc
        val s = DeckSession(pc, pc.origin)
        session = s
        phase = Phase.DECK
        val url = s.origin + "/" + (pair?.let { "?pair=" + Uri.encode(it) } ?: "")
        newDeckWeb(s, url)
        keepAwake(true)
        showLayers()
        push()
    }

    /**
     * The deck page itself didn't load (the PC went away between the probe and the load, or
     * the renderer came back to a dead PC). Once a deck is up, going offline is the page's to
     * show; this is only for a page that isn't there. Waits for the PC (by id, wherever
     * discovery sees it, or at its last address) and opens the deck again by itself.
     */
    private fun deckFailed(s: DeckSession) {
        val pc = s.pc ?: return
        closeDeck()
        phase = Phase.LOST
        target = pc
        found = emptyList()
        foundNow = found
        discovery.stop()
        discovery.start()
        keepAwake(false)
        showLayers()
        push()
        val my = ++attempt
        Thread({
            while (attempt == my) {
                try { Thread.sleep(LOST_EVERY_MS) } catch (_: InterruptedException) { return@Thread }
                val seen = foundNow.firstOrNull { !it.old && it.pc.id == pc.id }?.pc
                val at = seen ?: pc
                val r = Probe.fetch(at.host, at.port)
                if (r is Probe.Result.Ok && r.info.id == pc.id) {
                    val back = pc.copy(host = at.host, port = at.port, name = r.info.name.ifEmpty { pc.name }, version = r.info.core)
                    main.post { if (attempt == my) loadDeck(back, null) }
                    return@Thread
                }
            }
        }, "spoolup-wait").apply { isDaemon = true }.start()
    }

    /** The strip beside a camera cutout takes the deck theme's background. */
    fun stripColor(color: Int) {
        if (phase == Phase.DECK && deckWeb != null) root.setBackgroundColor(color)
    }

    private fun closeDeck() {
        leaving = false
        root.setBackgroundColor(BG)
        session?.alive = false
        session = null
        deckWeb?.let {
            root.removeView(it)
            it.stopLoading()
            it.removeJavascriptInterface("SpoolUpApp")
            it.destroy()
        }
        deckWeb = null
    }

    // ---------- back, immersive, lifecycle ----------

    private fun handleBack() {
        when {
            leaving -> { leaving = false; showLayers(); push() }
            phase == Phase.DECK -> { leaving = true; haptics.perform("nav"); showLayers(); push() }
            phase == Phase.CONNECTING || phase == Phase.LOST -> cancelConnect()
            else -> launchWeb?.evaluateJavascript(BACK_JS) { r -> if (r != "true") finish() } ?: finish()
        }
    }

    /** The leave sheet's answer: "stay", "switch" or "close". */
    fun leaveAnswer(answer: String) {
        if (!leaving) return
        when (answer) {
            "switch" -> switchPC()
            "close" -> { closeDeck(); finish() }
            else -> { leaving = false; showLayers(); push() }
        }
    }

    private fun hideBars() {
        WindowInsetsControllerCompat(window, window.decorView).apply {
            hide(WindowInsetsCompat.Type.systemBars())
            systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        }
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) hideBars()
    }

    override fun onResume() {
        super.onResume()
        hideBars()
        launchWeb?.onResume()
        deckWeb?.onResume()
        if (phase != Phase.DECK && !discovery.running) discovery.start()
        if (phase == Phase.SEARCH) { main.removeCallbacks(tick); main.post(tick) }
    }

    override fun onPause() {
        launchWeb?.onPause()
        deckWeb?.onPause()
        if (phase == Phase.SEARCH) discovery.stop()
        main.removeCallbacks(tick)
        super.onPause()
    }

    override fun onDestroy() {
        attempt++
        discovery.stop()
        main.removeCallbacksAndMessages(null)
        closeDeck()
        launchWeb?.let { root.removeView(it); it.destroy() }
        launchWeb = null
        super.onDestroy()
    }

    /** The pages' console in logcat (tag SpoolUpWeb), for adb logcat while testing. */
    private object Console : WebChromeClient() {
        override fun onConsoleMessage(m: ConsoleMessage): Boolean {
            val line = "${m.message()} (${m.sourceId().substringAfterLast('/')}:${m.lineNumber()})"
            when (m.messageLevel()) {
                ConsoleMessage.MessageLevel.ERROR -> Log.e("SpoolUpWeb", line)
                ConsoleMessage.MessageLevel.WARNING -> Log.w("SpoolUpWeb", line)
                else -> if (BuildConfig.DEBUG) Log.i("SpoolUpWeb", line)
            }
            return true
        }
    }

    private companion object {
        const val TAG = "SpoolUp"
        const val ASSETS_HOST = "appassets.androidplatform.net"
        const val LAUNCH_URL = "https://$ASSETS_HOST/launch/index.html"
        const val DEMO_URL = "https://$ASSETS_HOST/deck/index.html?demo"
        /** The deck's background (deck/css/base.css --bg): no flash between screens. */
        const val BG = 0xFF05080F.toInt()
        const val TICK_MS = 250L
        const val PROBE_EVERY_MS = 700L
        const val CONNECT_WINDOW_MS = 8000L
        const val AUTO_WINDOW_MS = 2500L
        const val LOST_EVERY_MS = 2000L
        const val RECHECK_MS = 3000L
        const val BACK_JS = "(function(){try{var a=window.spoolUp;return !!(a&&a.back&&a.back())}catch(e){return false}})()"
        /** Tells DeckBridge.stripColor the page's background now and whenever the theme changes it. */
        const val STRIP_JS = "(function(){var a=window.SpoolUpApp,d=document.documentElement;if(!a||!a.stripColor||window.__suStrip)return;window.__suStrip=1;" +
            "var last='';function s(){try{var c=getComputedStyle(d).backgroundColor;if(c&&c!==last){last=c;a.stripColor(c)}}catch(e){}}" +
            "new MutationObserver(s).observe(d,{attributes:true,attributeFilter:['data-theme','style','class']});s()})()"

        val LAUNCH_STRINGS = listOf(
            "tagline" to R.string.l_tagline,
            "searching" to R.string.l_searching,
            "searchingSub" to R.string.l_searching_sub,
            "foundTitle" to R.string.l_found_title,
            "savedTitle" to R.string.l_saved_title,
            "notSeen" to R.string.l_not_seen,
            "paired" to R.string.l_paired,
            "newPc" to R.string.l_new_pc,
            "older" to R.string.l_older,
            "opening" to R.string.l_opening,
            "openingNot" to R.string.l_opening_not,
            "finding" to R.string.l_finding,
            "connecting" to R.string.l_connecting,
            "cancel" to R.string.l_cancel,
            "helpTitle" to R.string.l_help_title,
            "helpRunning" to R.string.l_help_running,
            "helpWifi" to R.string.l_help_wifi,
            "helpQr" to R.string.l_help_qr,
            "scan" to R.string.l_scan,
            "enter" to R.string.l_enter,
            "demo" to R.string.l_demo,
            "demoSub" to R.string.l_demo_sub,
            "addrLabel" to R.string.l_addr_label,
            "addrHint" to R.string.l_addr_hint,
            "addrOpen" to R.string.l_addr_open,
            "pEmpty" to R.string.l_p_empty,
            "pNotHttp" to R.string.l_p_not_http,
            "pNotLocal" to R.string.l_p_not_local,
            "pIpv6" to R.string.l_p_ipv6,
            "pBadPort" to R.string.l_p_bad_port,
            "nUnreachable" to R.string.l_n_unreachable,
            "nNotFound" to R.string.l_n_not_found,
            "nNotCore" to R.string.l_n_not_core,
            "nLastAway" to R.string.l_n_last_away,
            "lostTitle" to R.string.l_lost_title,
            "lostSub" to R.string.l_lost_sub,
            "lostOther" to R.string.l_lost_other,
            "leaveTitle" to R.string.l_leave_title,
            "leaveSub" to R.string.l_leave_sub,
            "leaveStay" to R.string.l_leave_stay,
            "leaveSwitch" to R.string.l_leave_switch,
            "leaveClose" to R.string.l_leave_close,
            "forget" to R.string.l_forget,
            "version" to R.string.l_version,
            "fan" to R.string.l_fan,
        )
    }
}
