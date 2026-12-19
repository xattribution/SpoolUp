// The screens before the deck: pairing (QR link or approve-on-PC with a PIN), the start-up
// splash, and the "connection lost" overlay. Theme-independent; styled by base.css.
import { h } from "../core/util.js";
import { t } from "../core/i18n.js";
import { icon } from "../core/icons.js";
import { requestApproval, deviceName } from "../core/conn.js";

const mark = () => h("div", { class: "sc-mark", "aria-hidden": "true" }, h("i"), h("i"), h("i"));

export function showSplash(root, text) {
  root.textContent = "";
  root.append(h("div", { class: "screen sc-splash" }, mark(), h("p", { class: "sc-sub", text })));
}

export function showPairing(root, { error = "" } = {}) {
  root.textContent = "";
  let cancel = null;
  const status = h("div", { class: "sc-status" });
  const ask = h("button", { class: "sc-btn sc-primary", type: "button" }, icon("link", "sc-ico"), h("span", { text: t("pair.ask") }));
  const demo = h("a", { class: "sc-link", href: "?demo", text: t("pair.demo") });
  const card = h("div", { class: "sc-card" },
    h("p", { class: "sc-eyebrow", text: "SpoolUp" }),
    h("h1", { text: t("pair.title") }),
    h("p", { class: "sc-sub", text: t("pair.sub") }),
    h("ol", { class: "sc-steps" },
      h("li", {}, h("b", { text: t("pair.qr") }), h("span", { text: t("pair.qrSub") })),
      h("li", {}, h("b", { text: t("pair.approve") }), h("span", { text: t("pair.approveSub") }))),
    error ? h("p", { class: "sc-error", role: "alert", text: error }) : null,
    status, ask, demo);
  root.append(h("div", { class: "screen sc-pair" }, mark(), card));

  ask.addEventListener("click", () => {
    if (cancel) cancel();
    ask.hidden = true;
    status.textContent = "";
    status.append(h("p", { class: "sc-sub", text: t("pair.asking") }));
    cancel = requestApproval((st) => {
      status.textContent = "";
      card.classList.toggle("is-waiting", st.state === "waiting");
      if (st.state === "waiting") {
        status.append(
          h("p", { class: "sc-eyebrow", text: t("pair.waiting") }),
          h("div", { class: "sc-pin", "aria-label": "PIN " + st.pin }, ...String(st.pin).split("").map((d) => h("span", { text: d }))),
          h("p", { class: "sc-sub", text: t("pair.waitingSub", { name: deviceName() }) }),
          h("div", { class: "sc-spinner", "aria-hidden": "true" }));
      } else if (st.state === "ok") {
        status.append(h("p", { class: "sc-ok", text: t("pair.ok") }));
        setTimeout(() => location.replace(location.pathname), 500);
      } else {
        status.append(h("p", { class: "sc-error", role: "alert", text: t("pair." + st.state) }));
        ask.hidden = false;
      }
    });
  });
}

/** A quiet overlay while the link to the PC is down; controls underneath are inert. */
export function showLinkOverlay(el, kind) {
  if (!kind) { if (el) { el.classList.remove("on"); setTimeout(() => el.remove(), 300); } return null; }
  if (el) return el;
  el = h("div", { class: "link-overlay", role: "status" },
    h("div", { class: "lo-card" }, h("div", { class: "sc-spinner" }), h("div", {}, h("b", { text: t("link.lost") }), h("span", { text: t("link.lostSub") }))));
  document.body.append(el);
  requestAnimationFrame(() => el.classList.add("on"));
  return el;
}
