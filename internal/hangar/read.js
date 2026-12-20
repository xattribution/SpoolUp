// SpoolUp's hangar read. The hangar window runs this in RSI's pledges page
// once the player is signed in there. It fetches every page of the pledge
// list from the same site, the way the page's own pager does, and returns
// the ships only: model, maker and the name the player gave the ship. Pledge
// names, values, dates, ids, the account and everything else stay in the
// page.
//
// One function expression, called with the page's window (tests call it with
// a stand-in): it uses w.document, w.location, w.fetch, w.DOMParser and
// w.setTimeout, and of the DOM only what a plain parser gives (class and tag
// lookups, children, parents, text, attributes).
//
// Selectors, checked against the stock page as the open-source hangar tools
// read it (HangarXPLOR, FleetYards' RSIHangarParser): pledges are the li rows
// of .list-items (each with a hidden .js-pledge-id and .js-pledge-name); a
// pledge's items are .item blocks, collapsed but in the markup, with .title,
// .kind ("Ship", "Upgrade", "Skin", "Insurance"…), .liner (the maker, "Drake
// Interplanetary (DRAK)") and .custom-name-text (the player's name for the
// ship). An empty list shows .empty-list; past the last page RSI repeats the
// last page.
(async function readHangar(w) {
  const MAX_PAGES = 100;
  const PAGE_SIZE = 100;

  const byClass = (el, c) => Array.from(el.getElementsByClassName(c));
  const first = (el, c) => el.getElementsByClassName(c)[0];
  const hasClass = (el, c) => (" " + (el.getAttribute("class") || "") + " ").includes(" " + c + " ");
  const clean = (s, max) => (s || "").replace(/\s+/g, " ").trim().slice(0, max || 80);

  // The text of el without the parts inside class skip (the custom name sits
  // inside the maker's line).
  const textExcept = (el, skip) => {
    let out = "";
    for (const n of Array.from(el.childNodes)) {
      if (n.nodeType === 3) out += n.textContent;
      else if (n.nodeType === 1 && !hasClass(n, skip)) out += textExcept(n, skip);
    }
    return out;
  };

  const hasList = (doc) => !!(first(doc, "list-items") || first(doc, "empty-list") ||
    first(doc, "empy-list") || first(doc, "js-pledge-id"));

  // The pledge rows: the list's own li children, else any li holding a
  // pledge's hidden id or title column.
  const rowsOf = (doc) => {
    const list = first(doc, "list-items");
    let rows = list ? Array.from(list.children).filter((c) => c.tagName === "LI") : [];
    if (!rows.length) {
      rows = Array.from(doc.getElementsByTagName("li")).filter(
        (li) => first(li, "js-pledge-id") || first(li, "title-col") || first(li, "pledge-title-row"));
    }
    return rows.filter((li) => !first(li, "empty-list") && !first(li, "empy-list"));
  };

  const hidden = (row, c) => {
    const el = first(row, c);
    return el ? el.getAttribute("value") || "" : "";
  };

  // The pledge's own name, used only to tell a ship pledge from the rest.
  const pledgeName = (row) => {
    const name = hidden(row, "js-pledge-name");
    if (name) return name;
    const t = first(row, "pledge-title-row") || first(row, "title-col");
    const h = t && (t.getElementsByTagName("h3")[0] || t);
    return h ? clean(h.textContent, 200) : "";
  };

  // A row's key, to see RSI repeat a page: its pledge id, else its text.
  const rowKey = (row) => hidden(row, "js-pledge-id") || clean(row.textContent, 400);

  // The items of a pledge: .item blocks, and any block holding a .kind
  // (its grandparent, as HangarXPLOR reads it) in markup without .item.
  const itemsOf = (row) => {
    const items = byClass(row, "item");
    for (const k of byClass(row, "kind")) {
      let el = k.parentElement;
      while (el && el !== row && !hasClass(el, "item")) el = el.parentElement;
      if (!el || el === row) {
        const gp = k.parentElement && k.parentElement.parentElement;
        if (gp && gp !== row && !items.includes(gp)) items.push(gp);
      }
    }
    // An .item inside another one is the same thing twice.
    return items.filter((it) => !items.some((o) => o !== it && contains(o, it)));
  };
  const contains = (a, b) => {
    for (let el = b.parentElement; el; el = el.parentElement) if (el === a) return true;
    return false;
  };

  const kindOf = (item) => {
    const k = first(item, "kind");
    return k ? clean(k.textContent).toLowerCase() : null;
  };

  const titleOf = (item) => {
    const t = first(item, "title") || item.getElementsByTagName("h3")[0];
    return clean(t ? t.textContent : "")
      .replace(/\s*-?\s*\b(LTI|Warbond Edition|Warbond|War Bond|Promo WB)\s*$/i, "");
  };

  const makerOf = (item) => {
    for (const l of byClass(item, "liner")) {
      const s = clean(textExcept(l, "custom-name-text"));
      if (!s || /serial/i.test(s)) continue;
      return clean(s.replace(/\([^)]*\)/g, ""), 60);
    }
    return "";
  };

  const customOf = (item) => {
    const c = first(item, "custom-name-text") || first(item, "custom-name");
    return c ? clean(c.textContent, 60) : "";
  };

  const SHIP_PLEDGE = /^\s*(standalone ships?|packages?|combo)\b/i;

  const sleep = (ms) => new Promise((r) => w.setTimeout(r, ms));

  if (!hasList(w.document)) return { v: 1, state: "nolist" };

  const path = w.location.pathname;
  const seen = new Set();
  const ships = [];
  let unsure = 0;
  let pages = 0;
  for (let page = 1; page <= MAX_PAGES; page++) {
    let res;
    for (let tries = 0; ; tries++) {
      res = await w.fetch(path + "?page=" + page + "&pagesize=" + PAGE_SIZE, {
        credentials: "same-origin", headers: { Accept: "text/html" },
      });
      if (res.status !== 429 || tries >= 3) break;
      await sleep(3000 * (tries + 1));
    }
    // A page that didn't load ends the read without an answer: half a hangar
    // would take the rest of the ships out of the fleet.
    if (!res.ok) return { v: 1, state: "error", why: "http " + res.status };
    const doc = new w.DOMParser().parseFromString(await res.text(), "text/html");
    if (!hasList(doc)) {
      return page === 1 ? { v: 1, state: "nolist" } : { v: 1, state: "error", why: "page " + page };
    }
    const rows = rowsOf(doc);
    const fresh = rows.filter((r) => !seen.has(rowKey(r)));
    if (!fresh.length) break; // the empty list, or the last page again
    pages = page;
    for (const row of fresh) {
      seen.add(rowKey(row));
      const shipPledge = SHIP_PLEDGE.test(pledgeName(row));
      for (const item of itemsOf(row)) {
        const kind = kindOf(item);
        if (kind === "ship") {
          const name = titleOf(item);
          if (name) ships.push({ name, maker: makerOf(item), custom: customOf(item) });
        } else if (kind === null && shipPledge && first(item, "liner") && !/^upgrade\b/i.test(titleOf(item))) {
          unsure++; // a maker but no kind in a ship pledge: maybe a ship RSI didn't label
        }
      }
    }
    if (page >= 5) await sleep(300);
  }
  return { v: 1, state: "ok", pages, ships, unsure };
})
