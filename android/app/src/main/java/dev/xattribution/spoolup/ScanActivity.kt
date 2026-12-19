package dev.xattribution.spoolup

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Bundle
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.NotFoundException
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors
import java.util.concurrent.atomic.AtomicBoolean

/**
 * Reads the QR code the SpoolUp window on the PC shows (`http://192.168.1.20:8765/?pair=k7qdm2xp`)
 * with the camera, on the device only (CameraX and ZXing; no image leaves the phone), and
 * hands the text back to MainActivity. A code that isn't a home network SpoolUp address is
 * ignored with a note, and scanning goes on.
 */
class ScanActivity : ComponentActivity() {
    private lateinit var preview: PreviewView
    private lateinit var note: TextView
    private var camera: ProcessCameraProvider? = null
    private val worker: ExecutorService = Executors.newSingleThreadExecutor()
    private val done = AtomicBoolean(false)
    private val reader = MultiFormatReader().apply {
        setHints(mapOf(DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE), DecodeHintType.TRY_HARDER to true))
    }
    private var lastBadText = ""

    private val askCamera = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (granted) startCamera() else note.setText(R.string.scan_no_camera)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val root = FrameLayout(this).apply { setBackgroundColor(GROUND) }
        preview = PreviewView(this).apply { scaleType = PreviewView.ScaleType.FILL_CENTER }
        root.addView(preview, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))

        val panel = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            val pad = dp(16)
            setPadding(pad, pad, pad, pad)
        }
        // A square finder in the house accent, so it's clear where the code goes.
        val finder = View(this).apply {
            background = GradientDrawable().apply { cornerRadius = dp(28).toFloat(); setStroke(dp(3), ACCENT); setColor(Color.TRANSPARENT) }
        }
        root.addView(finder, FrameLayout.LayoutParams(dp(240), dp(240), Gravity.CENTER).apply { bottomMargin = dp(80) })

        val title = TextView(this).apply {
            setText(R.string.scan_title)
            setTextColor(INK)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 20f)
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
            gravity = Gravity.CENTER
        }
        panel.addView(title, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))
        note = TextView(this).apply {
            setText(R.string.scan_hint)
            setTextColor(INK_2)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f)
            gravity = Gravity.CENTER
            setLineSpacing(0f, 1.15f)
        }
        panel.addView(note, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(6) })
        val cancel = Button(this).apply {
            setText(R.string.scan_cancel)
            setTextColor(INK)
            isAllCaps = false
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f)
            minHeight = dp(52)
            stateListAnimator = null
            background = GradientDrawable().apply { cornerRadius = dp(16).toFloat(); setStroke(dp(1), LINE); setColor(PANEL) }
            setOnClickListener { finish() }
        }
        panel.addView(cancel, LinearLayout.LayoutParams(dp(220), ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(16) })
        root.addView(panel, FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT, Gravity.BOTTOM))
        panel.background = GradientDrawable().apply {
            val r = dp(26).toFloat()
            cornerRadii = floatArrayOf(r, r, r, r, 0f, 0f, 0f, 0f)
            setColor(PANEL)
        }
        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            panel.setPadding(dp(20) + bars.left, dp(22), dp(20) + bars.right, dp(20) + bars.bottom)
            insets
        }
        setContentView(root)

        if (ContextCompat.checkSelfPermission(this, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) startCamera()
        else askCamera.launch(Manifest.permission.CAMERA)
    }

    private fun startCamera() {
        val future = ProcessCameraProvider.getInstance(this)
        future.addListener({
            val provider = try { future.get() } catch (e: Exception) { note.setText(R.string.scan_no_camera); return@addListener }
            camera = provider
            val shown = Preview.Builder().build().also { it.surfaceProvider = preview.surfaceProvider }
            val analysis = ImageAnalysis.Builder()
                .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                .build()
                .also { it.setAnalyzer(worker, ::analyze) }
            try {
                provider.unbindAll()
                provider.bindToLifecycle(this, CameraSelector.DEFAULT_BACK_CAMERA, shown, analysis)
            } catch (e: Exception) {
                // No back camera (some tablets): try the front one.
                try {
                    provider.bindToLifecycle(this, CameraSelector.DEFAULT_FRONT_CAMERA, shown, analysis)
                } catch (e2: Exception) {
                    note.setText(R.string.scan_no_camera)
                }
            }
        }, ContextCompat.getMainExecutor(this))
    }

    /** One frame: the luminance plane is all ZXing needs. */
    private fun analyze(image: ImageProxy) {
        try {
            if (done.get()) return
            val plane = image.planes[0]
            val buf = plane.buffer
            // The last row can come without its padding: size the array for full rows.
            val bytes = ByteArray(maxOf(buf.remaining(), plane.rowStride * image.height)).also { buf.get(it, 0, buf.remaining()) }
            val source = PlanarYUVLuminanceSource(bytes, plane.rowStride, image.height, 0, 0, image.width, image.height, false)
            val text = try {
                reader.decodeWithState(BinaryBitmap(HybridBinarizer(source))).text
            } catch (e: NotFoundException) {
                // The PC's window draws the code light on dark: try it inverted too.
                try { reader.decodeWithState(BinaryBitmap(HybridBinarizer(source.invert()))).text } catch (e2: NotFoundException) { null }
            } finally {
                reader.reset()
            } ?: return
            if (PcAddress.parse(text) is PcAddress.Result.Ok) {
                if (done.compareAndSet(false, true)) runOnUiThread {
                    setResult(RESULT_OK, Intent().putExtra(EXTRA_TEXT, text))
                    finish()
                }
            } else if (text != lastBadText) {
                lastBadText = text
                runOnUiThread { note.setText(R.string.scan_not_spoolup) }
            }
        } catch (e: Exception) {
            // A frame that can't be read: wait for the next one.
        } finally {
            image.close()
        }
    }

    override fun onDestroy() {
        camera?.unbindAll()
        worker.shutdown()
        super.onDestroy()
    }

    private fun dp(v: Int): Int = (v * resources.displayMetrics.density).toInt()

    companion object {
        const val EXTRA_TEXT = "text"
        // The deck's tokens (deck/css/base.css).
        private val GROUND = Color.rgb(0x05, 0x08, 0x0F)
        private val PANEL = Color.rgb(0x0E, 0x16, 0x26)
        private val LINE = Color.argb(0x42, 0x96, 0xBE, 0xFF)
        private val INK = Color.rgb(0xF4, 0xF8, 0xFF)
        private val INK_2 = Color.rgb(0xB4, 0xC2, 0xD8)
        private val ACCENT = Color.rgb(0x38, 0xE1, 0xFF)
    }
}
