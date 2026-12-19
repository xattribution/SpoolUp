"use strict";
// Regenerates golden.json from SpoolUp 2's discovery.js, which 3.0 no longer ships. Take it
// from the last 2.x release first:
//   git show v2.2.1:discovery.js > discovery-v2.js
//   node internal/discovery/testdata/gen.js discovery-v2.js
// The packet layout (header, records, legacy answers, TTL rules) is discovery.js's own;
// the record data below is plain DNS encoding of the 3.x records (TXT gains id=).
const fs = require("fs"), path = require("path");
if (!process.argv[2]) { console.error("Usage: node internal/discovery/testdata/gen.js <SpoolUp 2's discovery.js>"); process.exit(1); }
const { packet, parseQuery } = require(path.resolve(process.argv[2]));

const name = (labels) => Buffer.concat([...labels.flatMap((l) => { const b = Buffer.from(l, "utf8"); return [Buffer.from([b.length]), b]; }), Buffer.from([0])]);
const txt = (pairs) => Buffer.concat(pairs.flatMap((p) => { const b = Buffer.from(p, "utf8"); return [Buffer.from([b.length]), b]; }));

const SERVICE = ["_spoolup", "_tcp", "local"];
const instance = ["Gaming PC", ...SERVICE];
const host = ["spoolup-gaming-pc", "local"];
const srv = Buffer.concat([Buffer.from([0, 0, 0, 0, 0x22, 0x3d]), name(host)]); // port 8765
const recs = (scale) => ({
  ptr: { name: SERVICE, type: 12, flush: false, ttl: 4500 * scale, data: name(instance) },
  srv: { name: instance, type: 33, flush: true, ttl: 120 * scale, data: srv },
  txt: { name: instance, type: 16, flush: true, ttl: 4500 * scale, data: txt(["v=3", "id=0123456789abcdef01234567", "name=Gaming PC"]) },
  a: { name: host, type: 1, flush: true, ttl: 120 * scale, data: Buffer.from([192, 168, 1, 20]) },
});
const r = recs(1), bye = recs(0);

// A query: id 0x1234, QU question for the PTR, a plain one for the instance's SRV by
// compression pointer, and a known PTR answer.
const q = Buffer.concat([
  Buffer.from([0x12, 0x34, 0, 0, 0, 2, 0, 1, 0, 0, 0, 0]),
  name(SERVICE), Buffer.from([0, 12, 0x80, 1]),                                   // at 12
  Buffer.from([9]), Buffer.from("Gaming PC"), Buffer.from([0xc0, 12]), Buffer.from([0, 33, 0, 1]),
  Buffer.from([0xc0, 12, 0, 12, 0, 1, 0, 0, 0x11, 0x94]),                       // known PTR, ttl 4500
  Buffer.from([0, 12]), Buffer.from([9]), Buffer.from("Gaming PC"), Buffer.from([0xc0, 12]),
]);
const legacyQuery = parseQuery(q);

const out = {
  announce: packet([r.ptr, r.srv, r.txt, r.a], [], null).toString("hex"),
  goodbye: packet([bye.ptr, bye.srv, bye.txt, bye.a], [], null).toString("hex"),
  legacy: packet([r.ptr], [r.srv, r.txt, r.a], legacyQuery).toString("hex"),
  query: q.toString("hex"),
  parsed: legacyQuery,
};
fs.writeFileSync(path.join(__dirname, "golden.json"), JSON.stringify(out, null, 1) + "\n");
