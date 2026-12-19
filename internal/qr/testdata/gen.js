"use strict";
const fs = require("fs"), path = require("path");
// Regenerates the golden matrices from SpoolUp 2's qr.js, which 3.0 no longer ships. Take it
// from the last 2.x release first:
//   git show v2.2.1:qr.js > qr-v2.js
//   node internal/qr/testdata/gen.js qr-v2.js
if (!process.argv[2]) { console.error("Usage: node internal/qr/testdata/gen.js <SpoolUp 2's qr.js>"); process.exit(1); }
const qr = require(path.resolve(process.argv[2]));

const out = __dirname;
const cases = {
  "short": "http://192.168.1.20:8765/?pair=ab12",
  "v1max": "x".repeat(14),
  "v2min": "x".repeat(15),
  "v2max": "y".repeat(26),
  "v3min": "y".repeat(27),
  "long120": "http://192.168.1.20:8765/?pair=" + "abcdefghij0123456789".repeat(5).slice(0, 89),
  "v9max": "z".repeat(180),
  "v10min": "z".repeat(181),
  "utf8": "Grüße — 星际公民 🚀 http://192.168.1.20:8765/",
  "big": Array.from({ length: 700 }, (_, i) => String.fromCharCode(33 + (i * 7) % 90)).join(""),
};
const index = {};
for (const [name, text] of Object.entries(cases)) {
  const m = qr.matrix(text);
  fs.writeFileSync(path.join(out, name + ".txt"), m.map((r) => r.map((d) => (d ? "1" : "0")).join("")).join("\n") + "\n");
  index[name] = text;
}
fs.writeFileSync(path.join(out, "cases.json"), JSON.stringify(index, null, 1) + "\n");
