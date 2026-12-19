// Shared pieces: buttons that show their own progress and errors, switches, toasts.
import { h, icon } from "./dom.js";
import { t } from "./i18n.js";
import { post } from "./api.js";

/** A button with a label that a spinner covers while busy, so its width never changes. */
export function button(label, { kind = "ghost", ico, size, title, onClick } = {}) {
  const b = h("button", { type: "button", class: `btn btn-${kind}${size ? " btn-" + size : ""}`, title },
    ico ? icon(ico, "btn-ico") : null, h("span", { class: "btn-label", text: label }), h("span", { class: "btn-spin", "aria-hidden": "true" }));
  if (onClick) b.addEventListener("click", () => onClick(b));
  return b;
}

export function setLabel(btn, text) {
  const l = btn.querySelector(".btn-label");
  if (l && l.textContent !== text) l.textContent = text;
}

/** Plain words for a failed POST. */
export function errText(e) {
  if (e?.code === "offline") return t("err.offline");
  if (e?.code === "timeout") return t("err.timeout");
  if (e?.code === "missing") return t("err.missing");
  return e?.message || t("err.offline");
}

/**
 * Runs one POST from a button: busy state while it runs, the error in errEl (or a toast) if it
 * fails. Resolves with the answer, or null after a failure. A busy button ignores clicks.
 */
export async function act(btn, route, body, { errEl, timeout, onError } = {}) {
  if (btn?.getAttribute("aria-busy") === "true") return null;
  if (btn) { btn.setAttribute("aria-busy", "true"); btn.disabled = true; }
  if (errEl) { errEl.textContent = ""; errEl.hidden = true; }
  try {
    return await post(route, body, { timeout });
  } catch (e) {
    const msg = errText(e);
    if (onError) onError(e, msg);
    else if (errEl) { errEl.textContent = msg; errEl.hidden = false; }
    else toast(msg, "bad");
    return null;
  } finally {
    if (btn) { btn.removeAttribute("aria-busy"); btn.disabled = false; }
  }
}

/** "Copy diagnostics": the core's privacy-safe report, onto the clipboard. */
export async function copyDiagnostics(btn) {
  if (btn?.getAttribute("aria-busy") === "true") return;
  btn?.setAttribute("aria-busy", "true");
  try {
    const res = await fetch("/api/bridge/diagnostics", { cache: "no-store" });
    if (!res.ok) throw new Error(String(res.status));
    await navigator.clipboard.writeText(await res.text());
    toast(t("diag.copied"));
  } catch (e) {
    toast(errText({ code: e instanceof TypeError ? "offline" : "failed", message: t("err.offline") }), "bad");
  } finally { btn?.removeAttribute("aria-busy"); }
}

export function toggle(on, { label, onChange } = {}) {
  const sw = h("button", { type: "button", role: "switch", class: "switch", "aria-checked": String(!!on), "aria-label": label }, h("i"));
  sw.addEventListener("click", () => onChange?.(sw.getAttribute("aria-checked") !== "true", sw));
  return sw;
}
export const setToggle = (sw, on) => { const v = String(!!on); if (sw.getAttribute("aria-checked") !== v) sw.setAttribute("aria-checked", v); };

let toastBox = null;
/** A short message bottom-center; errors stay longer. */
export function toast(text, tone = "ok") {
  if (!toastBox) { toastBox = h("div", { class: "toasts", role: "status", "aria-live": "polite" }); document.body.append(toastBox); }
  const el = h("div", { class: "toast", "data-tone": tone }, icon(tone === "bad" ? "alert" : "check", "toast-ico"), h("span", { text }));
  toastBox.append(el);
  requestAnimationFrame(() => el.classList.add("on"));
  setTimeout(() => { el.classList.remove("on"); setTimeout(() => el.remove(), 300); }, tone === "bad" ? 6000 : 2600);
}
