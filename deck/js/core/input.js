// Pointer gestures for a control surface.
//
// bindPress(el, opts) turns an element into a control. Modes:
//   tap    fires on pointer DOWN (no 300 ms wait, no settle delay), once per touch
//   hold   onDown at touch, onUp at release/cancel/loss of capture (always exactly once)
//   arm    hold-to-confirm: fires once after `ms` of holding inside the element;
//          lifting or sliding off early cancels. onProgress(0..1) drives the fill.
//   slide  drag along `axis` for `dist` px to confirm; onProgress(0..1)
//   flick  a quick stroke along `axis` (sign of `dir`) longer than `dist` px fires once
// Every control is marked [data-control]: a swipe that starts on a control is never a swipe,
// so paging can't press anything, and pressing can't page. Several fingers can work several
// controls at once; a second finger on the same control is ignored (no double fire).
// Enter/Space work for keyboards (tap, hold, arm).

const SLOP = 28;

export function bindPress(el, opts = {}) {
  const mode = opts.mode || "tap";
  el.dataset.control = mode;
  if (!el.hasAttribute("tabindex") && el.tagName !== "BUTTON") el.tabIndex = 0;
  let active = null; // pointer id
  let t0 = 0, x0 = 0, y0 = 0, raf = 0, fired = false, rect = null;

  const progress = (p) => opts.onProgress && opts.onProgress(p);
  const down = (on) => el.classList.toggle("is-down", on);

  function start(e) {
    fired = false; t0 = performance.now();
    x0 = e ? e.clientX : 0; y0 = e ? e.clientY : 0;
    rect = el.getBoundingClientRect();
    down(true);
    if (mode === "tap") { fired = true; opts.onFire && opts.onFire(e); }
    else if (mode === "hold") { fired = true; opts.onDown && opts.onDown(e); }
    else if (mode === "arm") {
      opts.onArmStart && opts.onArmStart();
      const ms = opts.ms || 1200;
      const tick = () => {
        const p = Math.min(1, (performance.now() - t0) / ms);
        progress(p);
        if (p >= 1) { fired = true; raf = 0; opts.onFire && opts.onFire(e); return; }
        raf = requestAnimationFrame(tick);
      };
      raf = requestAnimationFrame(tick);
    }
  }
  function end(cancel) {
    if (active == null) return;
    active = null;
    down(false);
    cancelAnimationFrame(raf); raf = 0;
    if (mode === "hold" && fired) opts.onUp && opts.onUp();
    if ((mode === "arm" || mode === "slide" || mode === "flick") && !fired) { progress(0); opts.onCancel && opts.onCancel(); }
    if (mode === "arm" || mode === "slide") { if (fired) opts.onDone && opts.onDone(); }
  }

  function pd(e) {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    if (active != null || el.disabled || el.getAttribute("aria-disabled") === "true") return;
    active = e.pointerId;
    try { el.setPointerCapture(e.pointerId); } catch { /* synthetic events */ }
    e.preventDefault();
    start(e);
  }
  function pm(e) {
    if (e.pointerId !== active) return;
    const dx = e.clientX - x0, dy = e.clientY - y0;
    if (mode === "arm" && !fired) {
      const out = e.clientX < rect.left - SLOP || e.clientX > rect.right + SLOP || e.clientY < rect.top - SLOP || e.clientY > rect.bottom + SLOP;
      if (out) end(true);
    } else if (mode === "slide" && !fired) {
      const d = (opts.axis === "y" ? -dy : dx) / (opts.dist || 160);
      progress(Math.max(0, Math.min(1, d)));
      if (d >= 1) { fired = true; opts.onFire && opts.onFire(e); }
    } else if (mode === "flick" && !fired) {
      const d = (opts.axis === "x" ? dx : dy) * (opts.dir || -1);
      progress(Math.max(0, Math.min(1, d / (opts.dist || 48))));
      if (d >= (opts.dist || 48) && performance.now() - t0 < 700) { fired = true; opts.onFire && opts.onFire(e); }
    }
  }
  const pu = (e) => { if (e.pointerId === active) end(false); };
  const pc = (e) => { if (e.pointerId === active) end(true); };

  el.addEventListener("pointerdown", pd);
  el.addEventListener("pointermove", pm);
  el.addEventListener("pointerup", pu);
  el.addEventListener("pointercancel", pc);
  el.addEventListener("lostpointercapture", pc);
  el.addEventListener("contextmenu", (e) => e.preventDefault());
  // A click after a pointer press is the same touch: never a second press.
  el.addEventListener("click", (e) => { e.preventDefault(); e.stopPropagation(); });
  el.addEventListener("keydown", (e) => {
    if ((e.key !== "Enter" && e.key !== " ") || e.repeat || active != null) return;
    if (mode === "slide" || mode === "flick") return;
    e.preventDefault(); active = "key"; start(null);
  });
  el.addEventListener("keyup", (e) => { if ((e.key === "Enter" || e.key === " ") && active === "key") end(false); });
  el.addEventListener("blur", () => { if (active === "key") end(true); });

  return () => { if (active != null) end(true); };
}

/**
 * Horizontal swipe paging on an area. Starts only on non-controls; fires onSwipe(+1 | -1)
 * (+1 = next) for a clear, quick, mostly horizontal stroke. Vertical scrolling stays native.
 */
export function bindSwipe(el, onSwipe) {
  let id = null, x0 = 0, y0 = 0, t0 = 0;
  el.addEventListener("pointerdown", (e) => {
    if (id != null || e.target.closest("[data-control]")) return;
    id = e.pointerId; x0 = e.clientX; y0 = e.clientY; t0 = performance.now();
  });
  const finish = (e, ok) => {
    if (e.pointerId !== id) return;
    id = null;
    if (!ok) return;
    const dx = e.clientX - x0, dy = e.clientY - y0, dt = performance.now() - t0;
    if (Math.abs(dx) > 70 && Math.abs(dx) > 1.8 * Math.abs(dy) && dt < 650) onSwipe(dx < 0 ? 1 : -1);
  };
  el.addEventListener("pointerup", (e) => finish(e, true));
  el.addEventListener("pointercancel", (e) => finish(e, false));
}
