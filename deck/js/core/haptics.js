// Vibration. Inside the SpoolUp iOS/Android apps the native bridge plays real haptics
// (window.SpoolUpApp.haptic(kind)); in a browser navigator.vibrate plays the pattern (Android
// Chrome; Safari has none). A theme may replace any pattern.
const PATTERNS = {
  tap: [8], ok: [], refused: [24, 50, 24], arm: [6], armed: [18], tick: [4],
  info: [30], caution: [40, 60, 40], warning: [80, 70, 80], critical: [220, 90, 220, 90, 220],
};

export function createHaptics(settings) {
  let patterns = { ...PATTERNS };
  return {
    setPalette(p) { patterns = { ...PATTERNS, ...(p || {}) }; },
    play(kind) {
      if (!settings.get("haptics")) return;
      const app = window.SpoolUpApp;
      if (app && typeof app.haptic === "function") { try { app.haptic(kind); } catch { /* old app */ } return; }
      const p = patterns[kind];
      if (p && p.length && navigator.vibrate && (!navigator.userActivation || navigator.userActivation.hasBeenActive)) { try { navigator.vibrate(p); } catch { /* not allowed yet */ } }
    },
  };
}
