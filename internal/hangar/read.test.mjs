// Tests read.js, the hangar window's page script, against hand-written
// copies of the stock pledges page (testdata/, made-up pledges): two pages,
// a package with two ships and other items, a ship with the player's own
// name, an upgrade, an add-on, an empty page, RSI repeating its last page,
// a signed-out page and a failing page.
//
//   node --no-warnings internal/hangar/read.test.mjs
//
// Node has no DOM, so a small HTML parser below gives the script the part of
// the DOM it uses (class and tag lookups, children, parents, text,
// attributes). The script uses no more than that, so the page's own DOM in
// WebView2 gives it the same answers.

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const fixture = (name) => readFileSync(join(here, "testdata", name), "utf8");
const readHangar = new Function("return (" + readFileSync(join(here, "read.js"), "utf8") + "\n)")();

// ---------- a small DOM ----------

const VOID = new Set(["area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"]);
const RAW = new Set(["script", "style", "textarea", "title"]);
const ENT = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: "\u00a0" };
const decode = (s) => s.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (m, e) => {
  if (e[0] === "#") return String.fromCodePoint(e[1] === "x" || e[1] === "X" ? parseInt(e.slice(2), 16) : parseInt(e.slice(1), 10));
  return ENT[e.toLowerCase()] ?? m;
});

class Node {
  constructor(type) { this.nodeType = type; this.childNodes = []; this.parentNode = null; }
  get parentElement() { return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null; }
  get textContent() { return this.nodeType === 3 ? this.data : this.childNodes.map((c) => c.textContent).join(""); }
  get children() { return this.childNodes.filter((c) => c.nodeType === 1); }
  append(n) { n.parentNode = this; this.childNodes.push(n); }
  *walk() { for (const c of this.children) { yield c; yield* c.walk(); } }
  getElementsByClassName(c) { return [...this.walk()].filter((e) => e.classes.includes(c)); }
  getElementsByTagName(t) { t = t.toUpperCase(); return [...this.walk()].filter((e) => e.tagName === t); }
}
class Text extends Node { constructor(data) { super(3); this.data = data; } }
class Element extends Node {
  constructor(tag, attrs) { super(1); this.tagName = tag.toUpperCase(); this.attrs = attrs; }
  get classes() { return (this.attrs.class || "").split(/\s+/).filter(Boolean); }
  getAttribute(n) { return n in this.attrs ? this.attrs[n] : null; }
}
class Document extends Node {
  constructor() { super(9); }
  get title() { const t = this.getElementsByTagName("title")[0]; return t ? t.textContent.trim() : ""; }
}

function parseHTML(html) {
  const doc = new Document();
  const stack = [doc];
  const top = () => stack[stack.length - 1];
  const re = /<!--[\s\S]*?-->|<!doctype[^>]*>|<\/([a-z0-9]+)\s*>|<([a-z0-9]+)((?:\s+[^\s"'>\/=]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*(\/?)>|[^<]+|</gi;
  let m;
  while ((m = re.exec(html))) {
    const [all, close, open, attrs, selfClose] = m;
    if (close) {
      const t = close.toUpperCase();
      const i = stack.findLastIndex((e) => e.tagName === t);
      if (i > 0) stack.length = i;
    } else if (open) {
      const a = {};
      for (const am of (attrs || "").matchAll(/([^\s"'>\/=]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g)) {
        a[am[1].toLowerCase()] = decode(am[2] ?? am[3] ?? am[4] ?? "");
      }
      const el = new Element(open, a);
      top().append(el);
      const tag = open.toLowerCase();
      if (RAW.has(tag)) {
        const end = html.toLowerCase().indexOf("</" + tag, re.lastIndex);
        const stop = end < 0 ? html.length : end;
        el.append(new Text(tag === "title" || tag === "textarea" ? decode(html.slice(re.lastIndex, stop)) : html.slice(re.lastIndex, stop)));
        re.lastIndex = stop;
        stack.push(el);
      } else if (!VOID.has(tag) && !selfClose) {
        stack.push(el);
      }
    } else if (!all.startsWith("<!")) {
      top().append(new Text(decode(all)));
    }
  }
  return doc;
}

class DOMParser { parseFromString(html) { return parseHTML(html); } }

// ---------- the page around the script ----------

// site answers the script's fetches: path → (page number) → HTML or status.
function page(site, startHTML = fixture("page1.html")) {
  const fetched = [];
  const w = {
    document: parseHTML(startHTML),
    location: { pathname: "/en/account/pledges" },
    DOMParser,
    setTimeout: (fn) => fn(),
    async fetch(url, opts) {
      fetched.push(url);
      assert.equal(opts.credentials, "same-origin");
      const u = new URL(url, "https://robertsspaceindustries.com");
      assert.equal(u.origin, "https://robertsspaceindustries.com", "only the page's own site");
      assert.equal(u.pathname, "/en/account/pledges");
      const r = site(Number(u.searchParams.get("page")), Number(u.searchParams.get("pagesize")));
      if (typeof r === "number") return { ok: false, status: r, text: async () => "" };
      return { ok: true, status: 200, text: async () => r };
    },
  };
  return { w, fetched };
}

const twoPages = (n) => (n === 1 ? fixture("page1.html") : n === 2 ? fixture("page2.html") : fixture("empty.html"));

const want = [
  { name: "Cutlass Black", maker: "Drake Interplanetary", custom: "" },
  { name: "Aurora MR", maker: "Roberts Space Industries", custom: "" },
  { name: "C2 Hercules Starlifter", maker: "Crusader Industries", custom: "Iron Duck" },
  { name: "Prospector", maker: "MISC", custom: "" },
];

// Two pages, then the empty page.
{
  const { w, fetched } = page(twoPages);
  const r = await readHangar(w);
  assert.deepEqual(r, { v: 1, state: "ok", pages: 2, ships: want, unsure: 1 });
  assert.deepEqual(fetched, [1, 2, 3].map((n) => `/en/account/pledges?page=${n}&pagesize=100`));
  // Nothing but ships leaves the page: no handle, pledge ids, values, dates
  // or pledge names.
  const out = JSON.stringify(r);
  for (const s of ["TestPilot", "9000", "$", "USD", "2025", "Frontier", "Starter", "Insurance", "Upgrade", "Desk Lamp", "Serial", "TEST-0001", "Mystery"]) {
    assert.ok(!out.includes(s), `${s} left the page`);
  }
}

// RSI repeating its last page past the end ends the read too.
{
  const { w, fetched } = page((n) => (n === 1 ? fixture("page1.html") : fixture("page2.html")));
  const r = await readHangar(w);
  assert.equal(r.state, "ok");
  assert.deepEqual(r.ships, want);
  assert.equal(fetched.length, 3);
}

// Signed out: the page has no list, and nothing is fetched.
{
  const { w, fetched } = page(twoPages, fixture("signin.html"));
  assert.deepEqual(await readHangar(w), { v: 1, state: "nolist" });
  assert.equal(fetched.length, 0);
}

// Signed out between the page and the fetch: no list in the answer.
{
  const { w } = page(() => fixture("signin.html"));
  assert.deepEqual(await readHangar(w), { v: 1, state: "nolist" });
}

// A hangar with nothing in it reads as ok with no ships (the core says "no
// ships found" and changes nothing).
{
  const { w } = page(() => fixture("empty.html"), fixture("empty.html"));
  assert.deepEqual(await readHangar(w), { v: 1, state: "ok", pages: 0, ships: [], unsure: 0 });
}

// A page that fails ends the read with no ships, never half a hangar.
{
  const { w } = page((n) => (n === 1 ? fixture("page1.html") : 500));
  const r = await readHangar(w);
  assert.equal(r.state, "error");
  assert.equal(r.ships, undefined);
}

// Rate limited: waits and asks again.
{
  let tries = 0;
  const { w } = page((n) => (n === 1 && tries++ < 2 ? 429 : twoPages(n)));
  const r = await readHangar(w);
  assert.equal(r.state, "ok");
  assert.equal(r.ships.length, 4);
}

// Markup without .item blocks: a .kind's grandparent is the item.
{
  const bare = fixture("page1.html").replaceAll('class="item"', 'class="entry"');
  const { w } = page((n) => (n === 1 ? bare : fixture("empty.html")));
  const r = await readHangar(w);
  assert.deepEqual(r.ships.map((s) => s.name), ["Cutlass Black", "Aurora MR", "C2 Hercules Starlifter"]);
}

// Rows found without .list-items, by their hidden pledge id.
{
  const loose = fixture("page2.html").replace('class="list-items"', 'class="pledges"');
  const { w } = page((n) => (n === 1 ? loose : fixture("empty.html")), fixture("page1.html"));
  const r = await readHangar(w);
  assert.deepEqual(r.ships.map((s) => s.name), ["Prospector"]);
}

console.log("read.js: ok");
