// Hold-and-release (arm with `release: true`): node deck/js/core/input.test.mjs
import assert from "node:assert/strict";

let frames = [], now = 0;
globalThis.requestAnimationFrame = (f) => frames.push(f);
globalThis.cancelAnimationFrame = () => { frames = []; };
Object.defineProperty(globalThis, "performance", { value: { now: () => now }, configurable: true });
const { bindPress } = await import("./input.js");

function run(opts = {}) {
  const on = {}, log = [];
  const el = {
    dataset: {}, tagName: "BUTTON", classList: { toggle() {} }, hasAttribute: () => true, getAttribute: () => null, setPointerCapture() {},
    getBoundingClientRect: () => ({ left: 0, top: 0, right: 200, bottom: 60 }),
    addEventListener: (n, f) => { on[n] = f; }, removeEventListener() {},
  };
  bindPress(el, { mode: "arm", ms: 700, release: true, ...opts, onReady: () => log.push("ready"), onFire: () => log.push("fire"), onDone: () => log.push("done"), onCancel: () => log.push("cancel") });
  const ev = (n, x = 100, y = 30) => on[n]({ pointerId: 1, pointerType: "touch", clientX: x, clientY: y, preventDefault() {}, stopPropagation() {} });
  const wait = (ms) => { now += ms; const f = frames; frames = []; for (const g of f) g(); };
  return { ev, wait, log };
}
const check = (name, steps, want, opts) => { const c = run(opts); steps(c); assert.deepEqual(c.log, want, name); };

check("full, then release: fires once", (c) => { c.ev("pointerdown"); c.wait(700); c.wait(5000); c.ev("pointerup"); c.ev("lostpointercapture"); }, ["ready", "fire", "done"]);
check("full does nothing by itself", (c) => { c.ev("pointerdown"); c.wait(700); }, ["ready"]);
check("early release", (c) => { c.ev("pointerdown"); c.wait(300); c.ev("pointerup"); }, ["cancel"]);
check("slide off after the fill", (c) => { c.ev("pointerdown"); c.wait(700); c.ev("pointermove", 100, 100); c.ev("pointerup", 100, 100); }, ["ready", "cancel"]);
check("slide off before the fill", (c) => { c.ev("pointerdown"); c.ev("pointermove", 30, 30); c.wait(700); c.ev("pointerup", 30, 30); }, ["cancel"]);
check("a small drift is fine", (c) => { c.ev("pointerdown"); c.wait(700); c.ev("pointermove", 120, 40); c.ev("pointerup", 120, 40); }, ["ready", "fire", "done"]);
check("an interruption never fires", (c) => { c.ev("pointerdown"); c.wait(700); c.ev("pointercancel"); }, ["ready", "cancel"]);
check("without release it fires when full", (c) => { c.ev("pointerdown"); c.wait(700); c.ev("pointerup"); }, ["fire", "done"], { release: false });
console.log("input: 8 checks passed");
