// Pointer gestures for a control surface.
//
// bindPress(el, opts) turns an element into a control and returns a handle
// {cancel(), unbind()} (also callable as a function: that is cancel(), for older themes).
// Binding an element again replaces its old binding, so a control can change mode.
// Modes:
//   tap    fires on pointer DOWN (no 300 ms wait, no settle delay), once per touch. With
//          `scrollable: true` it fires on pointer UP instead, and only if the pointer stayed
//          within a small slop and the scroll container under it did not scroll: for lists of
//          controls inside a native scroller.
//   hold   onDown at touch, onUp at release/cancel/loss of capture (always exactly once)
//   arm    hold-to-confirm: fires once after `ms` of holding inside the element;
//          lifting or sliding off early cancels. onProgress(0..1) drives the fill.
//          With `release: true` a full fill only makes it ready (onReady): it fires when the
//          finger lifts, and sliding EXIT px any way, before or after the fill, cancels.
//   slide  drag `dist` px in `dir` (right left up down both-x both-y) to confirm, once;
//          onProgress(0..1, dir). Reports the direction it went.
//   flick  a quick stroke along `axis` (sign of `dir`) longer than `dist` px fires once; with
//          `tap: true` a short still touch fires too (reported as {tap: true}).
//   radial press opens (onOpen), moving reports (onMove), releasing chooses (onChoose) or,
//          on any interruption or a release inside `minDist`, cancels (onCancel): exactly one
//          of the two per gesture.
// Every mode's end callback (onUp, onDone, onCancel, onChoose, and onEnd for all of them)
// gets {canceled, x, y, dx, dy, duration, dir?, tap?}. A gesture is canceled by
// pointercancel, losing capture, the window losing focus, the page going to the background
// or handle.cancel(); a hold's onUp still comes, exactly once.
// Every control is marked [data-control]: a swipe that starts on a control is never a swipe,
// so paging can't press anything, and pressing can't page. Several fingers can work several
// controls at once; a second finger on the same control is ignored (no double fire).
// Enter/Space work for keyboards (tap, hold, arm, flick with tap, radial opens latched by the theme).

const SLOP = 28;        // arm: how far off the element a finger may wander before it cancels
const EXIT = 64;        // arm with release: a slide this long is the way out
const TAP_SLOP = 10;    // scrollable tap and flick-tap: a touch that moved more is not a tap
const FLICK_TAP_MS = 550;

// Gestures in progress, so a lost window or a hidden page ends all of them.
const live = new Set();
const endAll = () => { for (const g of [...live]) g(true); };
if (typeof window !== "undefined") {
  window.addEventListener("blur", endAll);
  document.addEventListener("visibilitychange", () => { if (document.hidden) endAll(); });
}

// The sound/feedback context of the gesture firing right now (see deck.js: bind's `sound`).
let firing = null;
export const currentGesture = () => firing;

const DIRS = { right: [1, 0], left: [-1, 0], up: [0, -1], down: [0, 1] };

/** The nearest ancestor that scrolls (for scrollable taps). */
function scroller(el) {
  for (let n = el.parentElement; n; n = n.parentElement) {
    const cs = getComputedStyle(n);
    if (/(auto|scroll)/.test(cs.overflowY + cs.overflowX) && (n.scrollHeight > n.clientHeight + 1 || n.scrollWidth > n.clientWidth + 1)) return n;
  }
  return document.scrollingElement || null;
}

export function bindPress(el, opts = {}) {
  if (el.__suBind) el.__suBind.unbind();
  const mode = opts.mode || "tap";
  const scrollable = mode === "tap" && !!opts.scrollable;
  el.dataset.control = mode;
  if (scrollable) el.dataset.scrollable = "1"; else delete el.dataset.scrollable;
  if (!el.hasAttribute("tabindex") && el.tagName !== "BUTTON") el.tabIndex = 0;
  let active = null; // pointer id, or "key"
  let t0 = 0, x0 = 0, y0 = 0, lx = 0, ly = 0, raf = 0, fired = false, ready = false, rect = null, moved = 0;
  let sdir = null;           // slide: the direction it locked to
  let sc = null, sx = 0, sy = 0; // scrollable tap: the scroller and where it was
  let ended = null;          // the end function registered in `live`

  const call = (name, ...a) => {
    const fn = opts[name];
    if (!fn) return undefined;
    const prev = firing;
    firing = { el, sound: opts.sound, haptic: opts.haptic };
    try { return fn(...a); } finally { firing = prev; }
  };
  const progress = (p, d) => call("onProgress", p, d);
  const down = (on) => el.classList.toggle("is-down", on);
  const info = (canceled, extra) => ({ canceled, x: lx, y: ly, dx: lx - x0, dy: ly - y0, duration: performance.now() - t0, ...extra });
  const radialInfo = () => {
    const dx = lx - x0, dy = ly - y0;
    return { x: lx, y: ly, dx, dy, dist: Math.hypot(dx, dy), angle: (Math.atan2(dx, -dy) * 180 / Math.PI + 360) % 360 };
  };
  const slideDir = () => {
    const d = opts.dir;
    if (d === "both-x" || d === "both-y") return d;
    if (DIRS[d]) return d;
    return opts.axis === "y" ? "up" : "right"; // the old default: x → right, y → up
  };

  function start(e) {
    fired = ready = false; t0 = performance.now(); moved = 0; sdir = null;
    x0 = lx = e ? e.clientX : 0; y0 = ly = e ? e.clientY : 0;
    rect = el.getBoundingClientRect();
    ended = (c) => end(c);
    live.add(ended);
    if (scrollable) { sc = scroller(el); sx = sc ? sc.scrollLeft : 0; sy = sc ? sc.scrollTop : 0; }
    down(true);
    if (mode === "tap" && !scrollable) { fired = true; call("onFire", e, { tap: true }); }
    else if (mode === "hold") { fired = true; call("onDown", e); }
    else if (mode === "radial") { call("onOpen", { x: x0, y: y0 }); }
    else if (mode === "arm") {
      call("onArmStart");
      const ms = opts.ms || 1200;
      const tick = () => {
        const p = Math.min(1, (performance.now() - t0) / ms);
        progress(p);
        if (p >= 1) {
          raf = 0;
          if (opts.release) { ready = true; call("onReady"); } else { fired = true; call("onFire", e); }
          return;
        }
        raf = requestAnimationFrame(tick);
      };
      raf = requestAnimationFrame(tick);
    }
  }
  function end(cancel) {
    if (active == null) return;
    active = null;
    live.delete(ended); ended = null;
    down(false);
    cancelAnimationFrame(raf); raf = 0;
    if (mode === "tap" && scrollable) {
      const scrolled = sc && (Math.abs(sc.scrollLeft - sx) > 2 || Math.abs(sc.scrollTop - sy) > 2);
      if (!cancel && moved <= TAP_SLOP && !scrolled) { fired = true; call("onFire", null, { tap: true }); }
    } else if (mode === "flick" && !fired && !cancel && opts.tap && moved < TAP_SLOP + 4 && performance.now() - t0 < FLICK_TAP_MS) {
      fired = true; call("onFire", null, { tap: true, dir: null });
    }
    if (mode === "arm" && ready && !fired && !cancel) { fired = true; call("onFire", null); }
    let i;
    if (mode === "radial") {
      const r = radialInfo();
      i = { ...info(!!cancel || r.dist < (opts.minDist || 0)), ...r };
      call(i.canceled ? "onCancel" : "onChoose", i);
    } else if (mode === "hold") {
      i = info(!!cancel);
      if (fired) call("onUp", i);
    } else if (mode === "tap") {
      i = info(!fired);
    } else { // arm, slide, flick: canceled means it never fired
      i = info(!fired, mode === "slide" ? { dir: sdir } : null);
      if (fired) call("onDone", i); else { progress(0, sdir); call("onCancel", i); }
    }
    call("onEnd", i);
  }

  function pd(e) {
    if (e.pointerType === "mouse" && e.button !== 0) return;
    if (active != null || el.disabled || el.getAttribute("aria-disabled") === "true") return;
    active = e.pointerId;
    if (!scrollable) {
      try { el.setPointerCapture(e.pointerId); } catch { /* synthetic events */ }
      e.preventDefault();
    }
    start(e);
  }
  function pm(e) {
    if (e.pointerId !== active) return;
    lx = e.clientX; ly = e.clientY;
    const dx = lx - x0, dy = ly - y0;
    moved = Math.max(moved, Math.hypot(dx, dy));
    if (mode === "arm" && !fired) {
      const out = lx < rect.left - SLOP || lx > rect.right + SLOP || ly < rect.top - SLOP || ly > rect.bottom + SLOP
        || (opts.release && moved > EXIT);
      if (out) end(true);
    } else if (mode === "slide" && !fired) {
      const want = slideDir();
      const dist = Math.abs(opts.dist || 160);
      let d;
      if (want === "both-x" || want === "both-y") {
        const v = want === "both-x" ? dx : dy;
        if (!sdir && Math.abs(v) >= 6) sdir = want === "both-x" ? (v > 0 ? "right" : "left") : (v > 0 ? "down" : "up");
        if (!sdir) return;
        const [ux, uy] = DIRS[sdir];
        d = (dx * ux + dy * uy) / dist;
      } else {
        // older themes steer an x slide left with a negative dist
        const [ux, uy] = DIRS[want];
        const sign = opts.dist < 0 && !opts.dir ? -1 : 1;
        sdir = sign < 0 ? (want === "right" ? "left" : want === "up" ? "down" : want) : want;
        d = sign * (dx * ux + dy * uy) / dist;
      }
      progress(Math.max(0, Math.min(1, d)), sdir);
      if (d >= 1) { fired = true; call("onFire", e, { dir: sdir }); }
    } else if (mode === "flick" && !fired) {
      const sign = typeof opts.dir === "number" ? opts.dir : opts.dir === "down" || opts.dir === "right" ? 1 : -1;
      const d = (opts.axis === "x" ? dx : dy) * sign;
      progress(Math.max(0, Math.min(1, d / (opts.dist || 48))));
      if (d >= (opts.dist || 48) && performance.now() - t0 < 700) {
        fired = true;
        call("onFire", e, { tap: false, dir: opts.axis === "x" ? (sign > 0 ? "right" : "left") : (sign > 0 ? "down" : "up") });
      }
    } else if (mode === "radial") {
      call("onMove", radialInfo());
    }
  }
  const pu = (e) => { if (e.pointerId === active) { lx = e.clientX; ly = e.clientY; end(false); } };
  const pc = (e) => { if (e.pointerId === active) end(true); };
  const cm = (e) => e.preventDefault();
  // A click after a pointer press is the same touch: never a second press.
  const ck = (e) => { e.preventDefault(); e.stopPropagation(); };
  const kd = (e) => {
    if ((e.key !== "Enter" && e.key !== " ") || e.repeat || active != null) return;
    if (mode === "slide" || mode === "radial" || (mode === "flick" && !opts.tap)) return;
    e.preventDefault(); active = "key";
    start(null);
    if (mode === "tap" && scrollable) { fired = true; call("onFire", null, { tap: true }); }
    if (mode === "flick") { fired = true; call("onFire", null, { tap: true, dir: null }); }
  };
  const ku = (e) => { if ((e.key === "Enter" || e.key === " ") && active === "key") end(false); };
  const bl = () => { if (active === "key") end(true); };

  const L = [["pointerdown", pd], ["pointermove", pm], ["pointerup", pu], ["pointercancel", pc], ["lostpointercapture", pc],
    ["contextmenu", cm], ["click", ck], ["keydown", kd], ["keyup", ku], ["blur", bl]];
  for (const [n, f] of L) el.addEventListener(n, f);

  const cancel = () => { if (active != null) end(true); };
  const handle = () => cancel();
  handle.cancel = cancel;
  handle.mode = mode;
  handle.opts = opts; // for checks (.audit coverage), never for pressing
  handle.unbind = () => {
    cancel();
    for (const [n, f] of L) el.removeEventListener(n, f);
    if (el.__suBind === handle) { el.__suBind = null; delete el.dataset.control; delete el.dataset.scrollable; }
  };
  el.__suBind = handle;
  return handle;
}

/**
 * Horizontal swipe paging on an area. Starts only on non-controls; fires onSwipe(+1 | -1)
 * (+1 = next) for a clear, quick, mostly horizontal stroke. Vertical scrolling stays native.
 * A swipe never presses anything.
 */
export function bindSwipe(el, onSwipe) {
  let id = null, x0 = 0, y0 = 0, t0 = 0;
  const pd = (e) => {
    if (id != null || e.target.closest("[data-control]:not([data-scrollable])")) return;
    id = e.pointerId; x0 = e.clientX; y0 = e.clientY; t0 = performance.now();
  };
  const finish = (e, ok) => {
    if (e.pointerId !== id) return;
    id = null;
    if (!ok) return;
    const dx = e.clientX - x0, dy = e.clientY - y0, dt = performance.now() - t0;
    if (Math.abs(dx) > 70 && Math.abs(dx) > 1.8 * Math.abs(dy) && dt < 650) onSwipe(dx < 0 ? 1 : -1);
  };
  const pu = (e) => finish(e, true), pc = (e) => finish(e, false);
  el.addEventListener("pointerdown", pd);
  el.addEventListener("pointerup", pu);
  el.addEventListener("pointercancel", pc);
  return () => { el.removeEventListener("pointerdown", pd); el.removeEventListener("pointerup", pu); el.removeEventListener("pointercancel", pc); };
}
