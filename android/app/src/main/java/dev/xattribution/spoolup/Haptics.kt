package dev.xattribution.spoolup

import android.annotation.SuppressLint
import android.content.Context
import android.os.Build
import android.os.VibrationEffect
import android.os.VibrationEffect.Composition as C
import android.os.Vibrator
import android.os.VibratorManager

/**
 * The deck's haptic kinds as distinct vibrations. Where the device has tuned haptic
 * primitives (Android 11+), each kind is a short composition of them; otherwise one of the
 * device's predefined effects (Android 10+), and on older devices a plain waveform. Every
 * effect is built once; [perform] allocates nothing and may be called from any thread (the
 * WebView's JavaBridge thread).
 */
class Haptics(context: Context) {
    private val vibrator: Vibrator? = if (Build.VERSION.SDK_INT >= 31) {
        context.getSystemService(VibratorManager::class.java)?.defaultVibrator
    } else {
        @Suppress("DEPRECATION")
        context.getSystemService(Vibrator::class.java)
    }?.takeIf { it.hasVibrator() }

    private val effects: Map<String, VibrationEffect> = vibrator?.let { v -> KINDS.associateWith { effectFor(v, it) } }.orEmpty()

    /** Unknown kinds are ignored. */
    fun perform(kind: String?) {
        val v = vibrator ?: return
        val e = effects[ALIASES[kind] ?: kind] ?: return
        try { v.vibrate(e) } catch (_: RuntimeException) { /* vibrator busy or gone */ }
    }

    private fun effectFor(v: Vibrator, kind: String): VibrationEffect {
        if (Build.VERSION.SDK_INT >= 30) composed(v, kind)?.let { return it }
        if (Build.VERSION.SDK_INT >= 29 && kind != "critical" && kind != "warning") {
            return VibrationEffect.createPredefined(
                when (kind) {
                    "tap", "info" -> VibrationEffect.EFFECT_CLICK
                    "refused", "caution" -> VibrationEffect.EFFECT_DOUBLE_CLICK
                    "armed" -> VibrationEffect.EFFECT_HEAVY_CLICK
                    else -> VibrationEffect.EFFECT_TICK // ok, arm, nav, tick
                }
            )
        }
        return waveform(v, kind)
    }

    /** Null when the device lacks one of the primitives the kind needs. */
    @SuppressLint("WrongConstant") // the list holds only Composition.PRIMITIVE_* values, which lint can't follow
    private fun composed(v: Vibrator, kind: String): VibrationEffect? {
        if (Build.VERSION.SDK_INT < 30) return null
        val parts: List<Triple<Int, Float, Int>> = when (kind) {
            "tap" -> listOf(Triple(C.PRIMITIVE_CLICK, 0.7f, 0))
            "ok" -> listOf(Triple(C.PRIMITIVE_TICK, 0.45f, 0))
            "refused" -> listOf(Triple(C.PRIMITIVE_CLICK, 0.9f, 0), Triple(C.PRIMITIVE_CLICK, 0.9f, 70))
            "arm" -> listOf(Triple(C.PRIMITIVE_TICK, 0.8f, 0))
            "armed" -> listOf(Triple(C.PRIMITIVE_QUICK_RISE, 0.6f, 0), Triple(C.PRIMITIVE_CLICK, 1f, 10))
            "nav", "tick" -> listOf(Triple(C.PRIMITIVE_TICK, 0.35f, 0))
            "info" -> listOf(Triple(C.PRIMITIVE_CLICK, 0.5f, 0), Triple(C.PRIMITIVE_TICK, 0.5f, 90))
            "caution" -> listOf(Triple(C.PRIMITIVE_SLOW_RISE, 0.5f, 0), Triple(C.PRIMITIVE_CLICK, 0.8f, 20))
            "warning" -> listOf(Triple(C.PRIMITIVE_CLICK, 1f, 0), Triple(C.PRIMITIVE_CLICK, 1f, 90), Triple(C.PRIMITIVE_CLICK, 1f, 90))
            else -> return null // critical: a long buzz, below
        }
        if (!v.areAllPrimitivesSupported(*parts.map { it.first }.distinct().toIntArray())) return null
        val comp = VibrationEffect.startComposition()
        for ((p, scale, delay) in parts) comp.addPrimitive(p, scale, delay)
        return comp.compose()
    }

    private fun waveform(v: Vibrator, kind: String): VibrationEffect {
        val (timings, amps) = when (kind) {
            "tap" -> longArrayOf(0, 14) to intArrayOf(0, 150)
            "ok", "nav", "tick" -> longArrayOf(0, 6) to intArrayOf(0, 80)
            "arm" -> longArrayOf(0, 8) to intArrayOf(0, 120)
            "armed" -> longArrayOf(0, 28) to intArrayOf(0, 255)
            "refused" -> longArrayOf(0, 18, 70, 18) to intArrayOf(0, 220, 0, 220)
            "info" -> longArrayOf(0, 30) to intArrayOf(0, 160)
            "caution" -> longArrayOf(0, 40, 60, 40) to intArrayOf(0, 180, 0, 180)
            "warning" -> longArrayOf(0, 80, 70, 80, 70, 80) to intArrayOf(0, 230, 0, 230, 0, 230)
            else -> longArrayOf(0, 220, 90, 220, 90, 220) to intArrayOf(0, 255, 0, 255, 0, 255) // critical
        }
        return if (v.hasAmplitudeControl()) VibrationEffect.createWaveform(timings, amps, -1)
        else VibrationEffect.createWaveform(timings, -1)
    }

    private companion object {
        val KINDS = listOf("tap", "ok", "refused", "arm", "armed", "nav", "tick", "info", "caution", "warning", "critical")
        /** The SpoolUp 2 deck's kinds, for a deck that still sends them. */
        val ALIASES = mapOf("press" to "tap", "heavy" to "armed", "error" to "refused")
    }
}
