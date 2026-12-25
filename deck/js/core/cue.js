// The cue for a hold-and-release control: a small tag over it while a finger is down, since the
// finger hides the legend. It says how to get out, and once full, to let go. Takes no touches.
import { h, setText, setData } from "./util.js";

let tag = null, main = null, sub = null, owner = null;

function show(el, t) {
  if (!tag) {
    main = h("b"); sub = h("span");
    tag = h("div", { class: "su-cue", "aria-hidden": "true" }, main, sub);
  }
  owner = el;
  if (!tag.isConnected) document.body.append(tag);
  setData(tag, "ready", null);
  setText(main, t("cue.hold")); setText(sub, t("cue.exit"));
  const r = el.getBoundingClientRect(), w = tag.offsetWidth, hgt = tag.offsetHeight;
  const x = Math.max(6, Math.min(innerWidth - w - 6, r.left + r.width / 2 - w / 2));
  const y = r.top - hgt - 10 > 6 ? r.top - hgt - 10 : Math.min(innerHeight - hgt - 6, r.bottom + 10);
  tag.style.transform = `translate(${Math.round(x)}px, ${Math.round(y)}px)`;
  setData(tag, "on", "1");
}
function hide(el) { if (tag && owner === el) { owner = null; setData(tag, "on", null); } }

/** opts for bindPress with the cue added; the control's own callbacks still run. */
export function withCue(el, opts, t) {
  return {
    ...opts,
    onArmStart(...a) { show(el, t); return opts.onArmStart && opts.onArmStart(...a); },
    onReady(...a) {
      if (owner === el) { setText(main, t("cue.release")); setData(tag, "ready", "1"); }
      setData(el, "ready", "1");
      return opts.onReady && opts.onReady(...a);
    },
    onEnd(...a) { hide(el); setData(el, "ready", null); return opts.onEnd && opts.onEnd(...a); },
  };
}
