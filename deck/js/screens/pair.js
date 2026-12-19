// The screens before the deck: pairing (QR link or approve-on-PC with a PIN), the start-up
// splash, and the "connection lost" overlay. Theme-independent; styled by base.css.
import { h } from "../core/util.js";
import { t } from "../core/i18n.js";
import { icon } from "../core/icons.js";
import { requestApproval, deviceName } from "../core/conn.js";

const mark = () => h("div", { class: "su-mark", "aria-hidden": "true" }, h("i"), h("i"), h("i"));

export function showSplash(root, text) {
  root.textContent = "";
  root.append(h("div", { class: "su-screen su-splash" }, mark(), h("p", { class: "su-sub", text })));
}

export function showPairing(root, { error = "" } = {}) {
  root.textContent = "";
  let cancel = null;
  const status = h("div", { class: "su-status" });
  const ask = h("button", { class: "su-bigbtn su-primary", type: "button" }, icon("link", "su-ico"), h("span", { text: t("pair.ask") }));
  const demo = h("a", { class: "su-link", href: "?demo", text: t("pair.demo") });
  const card = h("div", { class: "su-card" },
    h("p", { class: "su-eyebrow", text: "SpoolUp" }),
    h("h1", { text: t("pair.title") }),
    h("p", { class: "su-sub", text: t("pair.sub") }),
    h("ol", { class: "su-steps" },
      h("li", {}, h("b", { text: t("pair.qr") }), h("span", { text: t("pair.qrSub") })),
      h("li", {}, h("b", { text: t("pair.approve") }), h("span", { text: t("pair.approveSub") }))),
    error ? h("p", { class: "su-error", role: "alert", text: error }) : null,
    status, ask, demo);
  root.append(h("div", { class: "su-screen su-pair" }, mark(), card));
  let myName = "";
  deviceName().then((n) => { myName = n; });

  ask.addEventListener("click", () => {
    if (cancel) cancel();
    ask.hidden = true;
    status.textContent = "";
    status.append(h("p", { class: "su-sub", text: t("pair.asking") }));
    cancel = requestApproval((st) => {
      status.textContent = "";
      card.classList.toggle("is-waiting", st.state === "waiting");
      if (st.state === "waiting") {
        status.append(
          h("p", { class: "su-eyebrow", text: t("pair.waiting") }),
          h("div", { class: "su-pin", "aria-label": "PIN " + st.pin }, ...String(st.pin).split("").map((d) => h("span", { text: d }))),
          h("p", { class: "su-sub", text: t("pair.waitingSub", { name: myName }) }),
          h("div", { class: "su-spinner", "aria-hidden": "true" }));
      } else if (st.state === "ok") {
        status.append(h("p", { class: "su-ok", text: t("pair.ok") }));
        setTimeout(() => location.replace(location.pathname), 500);
      } else {
        status.append(h("p", { class: "su-error", role: "alert", text: t("pair." + st.state) }));
        ask.hidden = false;
      }
    });
  });
}

/** A quiet overlay while the link to the PC is down; controls underneath are inert. */
export function showLinkOverlay(el, kind) {
  if (!kind) { if (el) { el.classList.remove("on"); setTimeout(() => el.remove(), 300); } return null; }
  if (el) return el;
  el = h("div", { class: "su-link-overlay", role: "status" },
    h("div", { class: "su-lo-card" }, h("div", { class: "su-spinner" }), h("div", {}, h("b", { text: t("link.lost") }), h("span", { text: t("link.lostSub") }))));
  document.body.append(el);
  requestAnimationFrame(() => el.classList.add("on"));
  return el;
}
