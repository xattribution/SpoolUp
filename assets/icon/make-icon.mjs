// Renders the SpoolUp icon SVGs to PNGs with headless Edge and packs spoolup.ico (PNG entries).
// Node built-ins only. Run on Windows with Microsoft Edge installed:
//   node assets/icon/make-icon.mjs
// Writes assets/icon/png/spoolup-<n>.png, assets/icon/spoolup.ico and the copy the tray
// embeds (internal/tray/spoolup.ico).
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.join(here, "..", "..");
const SIZES = [16, 20, 24, 32, 48, 64, 128, 256];
const ICO_SIZES = [16, 20, 24, 32, 48, 256];
// The small drawing (heavier ring, solid hub) stays readable at notification-area sizes.
const svgFor = (n) => path.join(here, n <= 24 ? "spoolup-small.svg" : "spoolup.svg");
const PORT = 9362;
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function findEdge() {
  const c = [process.env["ProgramFiles(x86)"], process.env.ProgramFiles, process.env.LOCALAPPDATA]
    .filter(Boolean).map((d) => path.join(d, "Microsoft", "Edge", "Application", "msedge.exe"));
  const f = c.find((p) => fs.existsSync(p));
  if (!f) throw new Error("Microsoft Edge not found");
  return f;
}

async function launch() {
  const profile = fs.mkdtempSync(path.join(os.tmpdir(), "spoolup-icon-"));
  const proc = spawn(findEdge(), ["--headless=new", `--remote-debugging-port=${PORT}`, `--user-data-dir=${profile}`,
    "--no-first-run", "--no-default-browser-check", "--hide-scrollbars", "--force-device-scale-factor=1", "about:blank"], { stdio: "ignore" });
  let page;
  for (let i = 0; i < 75 && !page; i++) {
    try { page = (await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json()).find((t) => t.type === "page"); } catch {}
    if (!page) await sleep(200);
  }
  if (!page) { proc.kill(); throw new Error("Edge did not start"); }
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((r) => ws.addEventListener("open", r, { once: true }));
  let id = 0; const pending = new Map(); const events = [];
  ws.addEventListener("message", (m) => {
    const msg = JSON.parse(m.data);
    if (msg.id && pending.has(msg.id)) { const { res, rej } = pending.get(msg.id); pending.delete(msg.id); msg.error ? rej(new Error(JSON.stringify(msg.error))) : res(msg.result); }
    else events.push(msg);
  });
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pending.set(i, { res, rej }); ws.send(JSON.stringify({ id: i, method, params })); });
  const close = async () => {
    try { await send("Browser.close"); } catch {}
    await sleep(300);
    try { process.kill(proc.pid); } catch {}
    try { fs.rmSync(profile, { recursive: true, force: true }); } catch {}
  };
  return { send, close };
}

async function render(b, n) {
  const svg = fs.readFileSync(svgFor(n));
  const html = `<!doctype html><html><head><style>html,body{margin:0;background:transparent}img{display:block}</style></head>` +
    `<body><img width="${n}" height="${n}" src="data:image/svg+xml;base64,${svg.toString("base64")}"></body></html>`;
  await b.send("Emulation.setDeviceMetricsOverride", { width: n, height: n, deviceScaleFactor: 1, mobile: false });
  await b.send("Emulation.setDefaultBackgroundColorOverride", { color: { r: 0, g: 0, b: 0, a: 0 } });
  await b.send("Page.navigate", { url: "data:text/html;base64," + Buffer.from(html).toString("base64") });
  await sleep(250);
  const r = await b.send("Page.captureScreenshot", { format: "png", clip: { x: 0, y: 0, width: n, height: n, scale: 1 } });
  return Buffer.from(r.data, "base64");
}

// An .ico with PNG entries: ICONDIR, one ICONDIRENTRY per image, then the PNG files.
// Windows Vista and later read PNG entries at any size; a width of 0 means 256.
function packIco(images) {
  const head = Buffer.alloc(6 + 16 * images.length);
  head.writeUInt16LE(0, 0); head.writeUInt16LE(1, 2); head.writeUInt16LE(images.length, 4);
  let offset = head.length;
  images.forEach(({ n, png }, i) => {
    const e = 6 + 16 * i;
    head.writeUInt8(n >= 256 ? 0 : n, e); head.writeUInt8(n >= 256 ? 0 : n, e + 1);
    head.writeUInt8(0, e + 2); head.writeUInt8(0, e + 3);
    head.writeUInt16LE(1, e + 4); head.writeUInt16LE(32, e + 6);
    head.writeUInt32LE(png.length, e + 8); head.writeUInt32LE(offset, e + 12);
    offset += png.length;
  });
  return Buffer.concat([head, ...images.map((x) => x.png)]);
}

const b = await launch();
try {
  await b.send("Page.enable");
  fs.mkdirSync(path.join(here, "png"), { recursive: true });
  const pngs = new Map();
  for (const n of SIZES) {
    const png = await render(b, n);
    pngs.set(n, png);
    fs.writeFileSync(path.join(here, "png", `spoolup-${n}.png`), png);
  }
  const ico = packIco(ICO_SIZES.map((n) => ({ n, png: pngs.get(n) })));
  fs.writeFileSync(path.join(here, "spoolup.ico"), ico);
  fs.writeFileSync(path.join(root, "internal", "tray", "spoolup.ico"), ico);
  console.log(`spoolup.ico: ${ICO_SIZES.join(", ")} px, ${ico.length} bytes`);
} finally {
  await b.close();
}
