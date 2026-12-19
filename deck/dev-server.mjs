// A tiny static server for working on the deck without the core: deck/ at /, data/ at /data/.
// Node built-ins only. It has no WebSocket and no /api, so the deck runs its demo there.
//   node deck/dev-server.mjs [port] [--pairing]     (default 8795)
import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const roots = [["/data/", path.join(here, "..", "data")], ["/", here]];
const port = Number(process.argv.find((a) => /^\d+$/.test(a))) || 8795;
// --pairing answers /api/pair like a core that has not paired this device (for the pairing screens)
const pairing = process.argv.includes("--pairing");
const TYPES = {
  ".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8", ".json": "application/json; charset=utf-8", ".svg": "image/svg+xml",
  ".woff2": "font/woff2", ".png": "image/png", ".md": "text/plain; charset=utf-8", ".webmanifest": "application/manifest+json",
};

http.createServer((req, res) => {
  const url = new URL(req.url, "http://x");
  if (pairing && url.pathname === "/api/pair") {
    const json = (code, o) => { res.writeHead(code, { "content-type": "application/json" }); res.end(JSON.stringify(o)); };
    if (req.method === "POST") return json(200, { request: "dev-1", pin: "4821" });
    return json(200, { state: url.searchParams.get("request") === "dev-1" ? "waiting" : "expired" });
  }
  let file = null;
  for (const [prefix, dir] of roots) {
    if (!url.pathname.startsWith(prefix)) continue;
    const rel = decodeURIComponent(url.pathname.slice(prefix.length)) || "index.html";
    const full = path.normalize(path.join(dir, rel));
    if (!full.startsWith(dir)) break; // no climbing out of the served folders
    file = full;
    break;
  }
  if (file && fs.existsSync(file) && fs.statSync(file).isDirectory()) file = path.join(file, "index.html");
  if (!file || !fs.existsSync(file)) { res.writeHead(404, { "content-type": "text/plain" }); res.end("not found"); return; }
  res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "application/octet-stream", "cache-control": "no-store" });
  fs.createReadStream(file).pipe(res);
}).listen(port, "127.0.0.1", () => console.log(`deck dev server: http://localhost:${port}/?demo`));
