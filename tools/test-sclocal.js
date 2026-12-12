// Tests for sclocal.js, the game link's connection: each row of its "what an outcome
// proves" table, against a made-up HTTP/2 peer on 127.0.0.1. Nothing here talks to the
// game, and nothing needs a package:
//   node --test tools/test-sclocal.js
"use strict";
const http2 = require("http2");
const http = require("http");
const net = require("net");
const fs = require("fs");
const path = require("path");
const assert = require("assert");
const { test } = require("node:test");
const FILE = path.join(__dirname, "..", "sclocal.js");
const sclocal = require(FILE);
const frame = (b) => { const h = Buffer.alloc(5); h.writeUInt32BE(b.length, 1); return Buffer.concat([h, b]); };
const GRPC = { ":status": 200, "content-type": "application/grpc" };
function fake(handler) {
  return new Promise((resolve) => {
    const seen = [];
    const server = http2.createServer();
    const sessions = new Set();
    server.on("session", (s) => { sessions.add(s); s.on("close", () => sessions.delete(s)); });
    server.on("stream", (stream, headers) => {
      const chunks = [];
      stream.on("error", () => {});
      stream.on("data", (c) => chunks.push(c));
      stream.on("end", () => { const body = Buffer.concat(chunks); seen.push({ path: headers[":path"], headers, body }); handler(stream, headers, body, { server, sessions }); });
    });
    server.listen(0, "127.0.0.1", () => resolve({ port: server.address().port, seen, server, sessions,
      stop: () => new Promise((r) => { for (const s of sessions) s.destroy(); server.close(() => r()); }) }));
  });
}
const ok = (stream, messages) => {
  stream.respond(GRPC, { waitForTrailers: true });
  stream.on("wantTrailers", () => stream.sendTrailers({ "grpc-status": "0" }));
  for (const m of messages) stream.write(frame(m));
  stream.end();
};
const P = "/sc.game.telemetry.v1.GameTelemetryService/TriggerGameAction";

test("port must be a whole number in range, and there is no way to name a host", () => {
  for (const bad of [0, 80, 1023, 65536, 2942.5, "2942", null, undefined, NaN]) assert.throws(() => sclocal.open({ port: bad }), RangeError);
  const src = fs.readFileSync(FILE, "utf8");
  assert.ok(!/listen\(|createServer\(/.test(src));
  assert.ok(!/\bhost\b|hostname|authority|localhost/i.test(src.replace(/^\s*\/\/.*$/gm, "")), "no host option in code");
  assert.equal((src.match(/http2\.connect\(/g) || []).length, 1);
  assert.ok(src.includes("http2.connect(`http://${GAME}:${port}`, "));
});

test("status 0 and one message: yes; the request is sent once with the right headers", async () => {
  const f = await fake((s) => ok(s, [Buffer.from([8, 1])]));
  const link = sclocal.open({ port: f.port });
  await link.ready;
  const out = await link.unary(P, Buffer.from("0a08765f6c6967687473", "hex"), { timeoutMs: 1500 });
  assert.deepEqual({ ...out, body: out.body.toString("hex") }, { handled: "yes", grpc: 0, body: "0801", why: "ok" });
  assert.equal(f.seen.length, 1);
  const h = f.seen[0].headers;
  assert.equal(h[":method"], "POST"); assert.equal(h[":path"], P); assert.equal(h["content-type"], "application/grpc");
  assert.equal(h.te, "trailers"); assert.equal(h["grpc-accept-encoding"], "identity"); assert.equal(h["grpc-timeout"], "1500m");
  assert.equal(h[":authority"], `127.0.0.1:${f.port}`);
  assert.equal(f.seen[0].body.toString("hex"), "000000000a0a08765f6c6967687473");
  assert.equal(link.grpc(), true);
  link.close(); await f.stop();
});

test("a body that already has its prefix is sent as it is; an empty body is five zero bytes", async () => {
  const f = await fake((s) => ok(s, [Buffer.alloc(0)]));
  const link = sclocal.open({ port: f.port });
  await link.unary(P, frame(Buffer.from([0x0a, 1, 0x41])));
  const out = await link.unary(P, Buffer.alloc(0));
  assert.equal(f.seen[0].body.toString("hex"), "00000000030a0141");
  assert.equal(f.seen[1].body.toString("hex"), "0000000000");
  assert.equal(out.handled, "yes"); assert.equal(out.body.length, 0);
  link.close(); await f.stop();
});

test("status 0 with no message or two: unknown", async () => {
  let n = 0;
  const f = await fake((s) => ok(s, n++ ? [Buffer.from([8, 1]), Buffer.from([8, 1])] : []));
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0));
  const b = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.why, a.body], ["unknown", "no-message", null]);
  assert.deepEqual([b.handled, b.why, b.body], ["unknown", "two-messages", null]);
  link.close(); await f.stop();
});

test("trailers-only status 12: no; trailers-only status 13 and status 4 in trailers: unknown", async () => {
  const answers = [
    (s) => s.respond({ ...GRPC, "grpc-status": "12", "grpc-message": "nope" }, { endStream: true }),
    (s) => s.respond({ ...GRPC, "grpc-status": "13" }, { endStream: true }),
    (s) => { s.respond(GRPC, { waitForTrailers: true }); s.on("wantTrailers", () => s.sendTrailers({ "grpc-status": "4" })); s.end(); },
    (s) => { s.respond(GRPC, { waitForTrailers: true }); s.on("wantTrailers", () => s.sendTrailers({ "grpc-status": "12" })); s.end(); },
  ];
  const f = await fake((s) => answers.shift()(s));
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0));
  const b = await link.unary(P, Buffer.alloc(0));
  const c = await link.unary(P, Buffer.alloc(0));
  const d = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.grpc, a.why], ["no", 12, "unimplemented"]);
  assert.deepEqual([b.handled, b.grpc, b.why], ["unknown", 13, "status 13"]);
  assert.deepEqual([c.handled, c.grpc, c.why], ["unknown", 4, "status 4"]);
  assert.deepEqual([d.handled, d.grpc, d.why], ["unknown", 12, "status 12"], "status 12 after headers isn't trailers-only");
  link.close(); await f.stop();
});

test("REFUSED_STREAM: no; another reset: unknown", async () => {
  const codes = [http2.constants.NGHTTP2_REFUSED_STREAM, http2.constants.NGHTTP2_INTERNAL_ERROR];
  const f = await fake((s) => s.close(codes.shift()));
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0));
  const b = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.why], ["no", "refused-stream"]);
  assert.deepEqual([b.handled, b.why], ["unknown", "reset 2"]);
  link.close(); await f.stop();
});

test("REFUSED_STREAM or a GOAWAY below the request after an answer had begun: unknown", async () => {
  // HTTP/2 says a refused stream wasn't processed, and a GOAWAY names the last stream that
  // was. A peer that says so after it has answered contradicts itself: its answer may
  // have been an OK, so neither proves the game did nothing, and no key may follow.
  let n = 0; let firstId = 0;
  const f = await fake((s) => {
    s.on("error", () => {});
    n++;
    if (n === 1) { s.respond(GRPC); s.write(frame(Buffer.from([8, 1])), () => s.close(http2.constants.NGHTTP2_REFUSED_STREAM)); return; }
    if (n === 2) { firstId = s.id; return; } // left open: its id is the one the GOAWAY names
    s.respond(GRPC); s.write(frame(Buffer.from([8, 1])), () => s.session.goaway(0, firstId));
  });
  const link = sclocal.open({ port: f.port });
  try {
    const a = await link.unary(P, Buffer.alloc(0));
    assert.deepEqual([a.handled, a.body], ["unknown", null], a.why);
    const open = link.unary(P, Buffer.alloc(0), { timeoutMs: 5000 });
    await new Promise((r) => setTimeout(r, 50));
    const b = await link.unary(P, Buffer.alloc(0));
    assert.deepEqual([b.handled, b.body], ["unknown", null], b.why);
    assert.equal(f.seen.length, 3);
    link.close();
    await open;
  } finally { link.close(); await f.stop(); }
});

test("the socket closing after the request arrived: unknown", async () => {
  const f = await fake((s) => s.session.destroy());
  const link = sclocal.open({ port: f.port });
  let closedWhy = null;
  link.onClose((e) => { closedWhy = e.why; });
  const a = await link.unary(P, Buffer.alloc(0));
  assert.equal(a.handled, "unknown");
  await new Promise((r) => setTimeout(r, 50));
  assert.ok(closedWhy !== null, "onClose ran");
  const b = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([b.handled, b.why], ["no", "closed"]);
  assert.equal(f.seen.length, 1);
  await f.stop();
});

test("the timer: unknown after timeoutMs + 300, the late answer is dropped, the call is canceled", async () => {
  let reset = null;
  const f = await fake((s) => { s.on("close", () => { reset = s.rstCode; }); setTimeout(() => { if (!s.destroyed) ok(s, [Buffer.from([8, 1])]); }, 700); });
  const link = sclocal.open({ port: f.port });
  const t0 = Date.now();
  const a = await link.unary(P, Buffer.alloc(0), { timeoutMs: 200 });
  const took = Date.now() - t0;
  assert.deepEqual([a.handled, a.why, a.body], ["unknown", "timeout", null]);
  assert.ok(took >= 480 && took < 700, `took ${took}`);
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(reset, http2.constants.NGHTTP2_CANCEL);
  assert.equal(f.seen.length, 1);
  link.close(); await f.stop();
});

test("a late answer inside the slack still counts as what it is (status 4 from the game is unknown)", async () => {
  const f = await fake((s) => setTimeout(() => ok(s, [Buffer.from([8, 1])]), 250));
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0), { timeoutMs: 200 });
  assert.equal(a.handled, "yes");
  link.close(); await f.stop();
});

test("a fifth call at once is turned away without being sent", async () => {
  const f = await fake((s) => setTimeout(() => ok(s, [Buffer.from([8, 1])]), 150));
  const link = sclocal.open({ port: f.port });
  await link.ready;
  const all = await Promise.all([1, 2, 3, 4, 5].map(() => link.unary(P, Buffer.alloc(0))));
  assert.deepEqual(all.map((o) => o.handled), ["yes", "yes", "yes", "yes", "no"]);
  assert.equal(all[4].why, "busy");
  assert.equal(f.seen.length, 4);
  const again = await link.unary(P, Buffer.alloc(0));
  assert.equal(again.handled, "yes");
  link.close(); await f.stop();
});

test("a GOAWAY below this request: no", async () => {
  // Node's own server can't name a last stream id below the request, so this peer writes
  // the frames by hand: SETTINGS, an ACK, and after the request's HEADERS a GOAWAY with
  // last stream id 0.
  const h2frame = (type, flags, id, payload = Buffer.alloc(0)) => { const h = Buffer.alloc(9); h.writeUIntBE(payload.length, 0, 3); h[3] = type; h[4] = flags; h.writeUInt32BE(id, 5); return Buffer.concat([h, payload]); };
  let sawHeaders = 0;
  const raw = net.createServer((sock) => {
    sock.on("error", () => {});
    sock.write(h2frame(4, 0, 0));
    let buf = Buffer.alloc(0); let preface = true;
    sock.on("data", (d) => {
      buf = Buffer.concat([buf, d]);
      if (preface) { if (buf.length < 24) return; buf = buf.subarray(24); preface = false; }
      while (buf.length >= 9) {
        const len = buf.readUIntBE(0, 3); if (buf.length < 9 + len) return;
        const type = buf[3]; const flags = buf[4];
        buf = buf.subarray(9 + len);
        if (type === 4 && !(flags & 1)) sock.write(h2frame(4, 1, 0));
        if (type === 1) { sawHeaders++; sock.write(h2frame(7, 0, 0, Buffer.alloc(8))); }
      }
    });
  });
  await new Promise((r) => raw.listen(0, "127.0.0.1", r));
  const link = sclocal.open({ port: raw.address().port });
  let ended = null;
  link.stream("/a.B/Stream", Buffer.alloc(0), { onEnd: (e) => { ended = e; } });
  const a = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.why], ["no", "goaway"]);
  assert.equal(sawHeaders, 2);
  await new Promise((r) => setTimeout(r, 50));
  assert.deepEqual(ended, { grpc: null, why: "goaway" });
  const b = await link.unary(P, Buffer.alloc(0));
  assert.equal(b.handled, "no");
  link.close();
  await new Promise((r) => raw.close(r));
});

test("a GOAWAY that leaves calls open: they get two seconds, then the connection ends itself, and what was open is unknown", async () => {
  // The game says it takes no more requests, but neither ends the stream nor answers the
  // call it had read. The connection can send nothing new, so it mustn't stay.
  const f = await fake((s, h) => {
    s.on("error", () => {});
    if (h[":path"].endsWith("/Stream")) { s.respond(GRPC, { waitForTrailers: true }); s.write(frame(Buffer.from([1]))); return; }
    s.session.goaway(0, s.id);
  });
  const link = sclocal.open({ port: f.port });
  // A check that fails must still let go of the peer, or the run never ends.
  try {
    await link.ready;
    let ended = null; let closed = null;
    link.onClose((e) => { closed = e; });
    link.stream("/a.B/Stream", Buffer.alloc(0), { onEnd: (e) => { ended = e; } });
    const started = Date.now();
    const read = link.unary(P, Buffer.alloc(0), { timeoutMs: 4000 });
    await new Promise((r) => setTimeout(r, 300));
    const late = await link.unary(P, Buffer.alloc(0));
    assert.deepEqual([late.handled, late.why], ["no", "closed"], "a request after the GOAWAY is never written");
    assert.equal(ended, null, "the stream the game read is left alone at first");
    const a = await read;
    const took = Date.now() - started;
    assert.deepEqual([a.handled, a.why], ["unknown", "going-away"], "the game had read it: no key may follow");
    assert.ok(took >= 1900 && took < 3500, `ended after ${took} ms`);
    assert.deepEqual(ended, { grpc: null, why: "going-away" });
    await new Promise((r) => setTimeout(r, 700));
    assert.ok(closed, "and the connection is gone, so a new one can be made");
    assert.equal(f.seen.length, 2);
  } finally { link.close(); await f.stop(); }
});

test("a one-answer call that gets answers without end stops at the second", async () => {
  let rst = null;
  const f = await fake((s) => {
    s.respond(GRPC);
    s.on("close", () => { rst = s.rstCode; });
    const many = Buffer.concat(Array.from({ length: 5000 }, () => frame(Buffer.alloc(0))));
    const pump = () => { while (!s.destroyed && !s.closed) if (!s.write(many)) { s.once("drain", pump); return; } };
    pump();
  });
  const link = sclocal.open({ port: f.port });
  try {
    await link.ready;
    const heap = process.memoryUsage().heapUsed;
    const started = Date.now();
    const a = await link.unary(P, Buffer.alloc(0), { timeoutMs: 1500 });
    assert.deepEqual([a.handled, a.why, a.body], ["unknown", "two-messages", null]);
    assert.ok(Date.now() - started < 1000, "it doesn't wait for its time limit");
    assert.ok(process.memoryUsage().heapUsed - heap < 64 << 20, "and keeps nothing of the flood");
    await new Promise((r) => setTimeout(r, 100));
    assert.equal(rst, http2.constants.NGHTTP2_CANCEL);
  } finally { link.close(); await f.stop(); }
});

test("a message over max, and one marked compressed: unknown", async () => {
  let n = 0;
  const f = await fake((s) => {
    s.respond(GRPC, { waitForTrailers: true });
    s.on("wantTrailers", () => s.sendTrailers({ "grpc-status": "0" }));
    s.on("error", () => {});
    if (n++ === 0) s.end(frame(Buffer.alloc(2000)));
    else { const m = frame(Buffer.from([8, 1])); m[0] = 1; s.end(m); }
  });
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0), { max: 1000 });
  const b = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.why, a.body], ["unknown", "too-long", null]);
  assert.deepEqual([b.handled, b.why, b.body], ["unknown", "compressed", null]);
  link.close(); await f.stop();
});

test("a closed port: ready rejects with a code, calls answer no, nothing throws", async () => {
  const s = net.createServer(); await new Promise((r) => s.listen(0, "127.0.0.1", r));
  const port = s.address().port; await new Promise((r) => s.close(r));
  const link = sclocal.open({ port });
  let why = null; link.onClose((e) => { why = e.why; });
  // A request made while still connecting was never written.
  const early = link.unary(P, Buffer.alloc(0));
  let ended = null; link.stream(P, Buffer.alloc(0), { onEnd: (e) => { ended = e; } });
  await assert.rejects(link.ready, (e) => e.code === "ECONNREFUSED");
  const a = await early;
  assert.equal(a.handled, "no", a.why);
  await new Promise((r) => setTimeout(r, 30));
  assert.equal(why, "ECONNREFUSED");
  assert.equal(ended.grpc, null);
  const b = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([b.handled, b.why], ["no", "closed"]);
  let lateClose = false; link.onClose(() => { lateClose = true; });
  await new Promise((r) => setTimeout(r, 10));
  assert.ok(lateClose);
  assert.equal(link.grpc(), false);
});

test("a server that isn't gRPC (HTTP/2 answering 404 html), and one that isn't HTTP/2", async () => {
  const f = await fake((s) => { s.respond({ ":status": 404, "content-type": "text/html" }); s.end("<h1>no</h1>"); });
  const link = sclocal.open({ port: f.port });
  const a = await link.unary(P, Buffer.alloc(0));
  assert.deepEqual([a.handled, a.grpc, a.why], ["unknown", null, "not-grpc 404"]);
  assert.equal(link.grpc(), false);
  let end = null;
  link.stream(P, Buffer.alloc(0), { onEnd: (e) => { end = e; }, onMessage: () => assert.fail("no message") });
  await new Promise((r) => setTimeout(r, 100));
  assert.deepEqual(end, { grpc: null, why: "not-grpc 404" });
  link.close(); await f.stop();

  const h1 = http.createServer((req, res) => res.end("hello")); await new Promise((r) => h1.listen(0, "127.0.0.1", r));
  const l2 = sclocal.open({ port: h1.address().port });
  let why = null; l2.onClose((e) => { why = e.why; });
  const b = await l2.unary(P, Buffer.alloc(0), { timeoutMs: 300 });
  assert.notEqual(b.handled, "yes");
  await new Promise((r) => setTimeout(r, 700));
  assert.ok(why !== null, "the session closed");
  assert.equal(l2.grpc(), false);
  h1.closeAllConnections && h1.closeAllConnections(); await new Promise((r) => h1.close(r));
});

test("stream: messages split at every byte, several in a chunk, then a clean end", async () => {
  const msgs = [Buffer.from("aa", "hex"), Buffer.alloc(0), Buffer.from("0102030405060708", "hex"), Buffer.alloc(300, 7)];
  const all = Buffer.concat(msgs.map(frame));
  const f = await fake(async (s) => {
    s.respond(GRPC, { waitForTrailers: true });
    s.on("wantTrailers", () => s.sendTrailers({ "grpc-status": "0" }));
    s.write(all);                                         // all in one chunk
    for (const b of all) { s.write(Buffer.from([b])); await new Promise((r) => setImmediate(r)); }  // byte by byte
    s.end();
  });
  const link = sclocal.open({ port: f.port });
  const got = []; let opened = 0;
  const end = await new Promise((resolve) => link.stream(P, Buffer.alloc(0), { onMessage: (m) => got.push(m.toString("hex")), onEnd: resolve, onOpen: () => opened++ }));
  assert.deepEqual(end, { grpc: 0, why: "ok" });
  assert.deepEqual(got, [...msgs, ...msgs].map((m) => m.toString("hex")));
  assert.equal(opened, 1);
  assert.equal(f.seen[0].headers["grpc-timeout"], undefined);
  link.close(); await f.stop();
});

test("stream: silent, then cancel sends RST_STREAM CANCEL and onEnd follows once; unary works beside it", async () => {
  let rst = null;
  const f = await fake((s, h) => {
    if (h[":path"].endsWith("TelemetryStream")) { s.on("close", () => { rst = s.rstCode; }); return; } // silent: no headers at all
    ok(s, [Buffer.from([8, 1])]);
  });
  const link = sclocal.open({ port: f.port });
  let ends = 0; let end = null;
  const st = link.stream("/sc.game.telemetry.v1.GameTelemetryService/TelemetryStream", Buffer.alloc(0), { onEnd: (e) => { ends++; end = e; } });
  const a = await link.unary(P, Buffer.alloc(0));
  assert.equal(a.handled, "yes");
  await new Promise((r) => setTimeout(r, 400));
  assert.equal(ends, 0, "a silent stream stays open");
  st.cancel(); st.cancel();
  await new Promise((r) => setTimeout(r, 100));
  assert.equal(ends, 1); assert.deepEqual(end, { grpc: null, why: "canceled" });
  assert.equal(rst, http2.constants.NGHTTP2_CANCEL);
  link.close(); await f.stop();
});

test("stream: too long a message ends the call; the peer going away ends it; close() ends everything", async () => {
  const f = await fake((s, h) => {
    s.respond(GRPC, { waitForTrailers: true }); s.on("error", () => {});
    if (h[":path"].endsWith("/Big")) s.write(frame(Buffer.alloc(70000)));
    else s.write(frame(Buffer.from([1])));
  });
  const link = sclocal.open({ port: f.port });
  const e1 = await new Promise((resolve) => link.stream("/a.B/Big", Buffer.alloc(0), { onEnd: resolve, onMessage: () => assert.fail() }));
  assert.deepEqual(e1, { grpc: null, why: "too-long" });
  let n = 0; let e2 = null; let closed = 0;
  link.onClose(() => closed++);
  link.stream("/a.B/Go", Buffer.alloc(0), { onMessage: () => n++, onEnd: (e) => { e2 = e; } });
  await new Promise((r) => setTimeout(r, 100));
  assert.equal(n, 1);
  link.close(); link.close();
  await new Promise((r) => setTimeout(r, 200));
  assert.equal(e2.grpc, null); assert.equal(closed, 1);
  const after = await link.unary(P, Buffer.alloc(0));
  assert.equal(after.handled, "no");
  await f.stop();

  const g = await fake((s) => { s.respond(GRPC, { waitForTrailers: true }); s.write(frame(Buffer.from([1]))); setTimeout(() => { for (const x of g.sessions) x.destroy(); }, 50); });
  const l2 = sclocal.open({ port: g.port });
  let closedWhy = null; l2.onClose((e) => { closedWhy = e.why; });
  const e3 = await new Promise((resolve) => l2.stream("/a.B/Go", Buffer.alloc(0), { onEnd: resolve }));
  assert.equal(e3.grpc, null);
  await new Promise((r) => setTimeout(r, 50));
  assert.ok(closedWhy);
  await g.stop();
});

test("a peer that pushes a stream and then ends the connection with an error: nothing is thrown, and the connection closes once", async () => {
  // No gRPC server pushes. One that does, and then sends a GOAWAY with an error code,
  // leaves the pushed stream with an error nobody listens for: the whole server ended.
  const thrown = [];
  const onThrown = (err) => thrown.push(err);
  process.on("uncaughtException", onThrown);
  const f = await fake((s) => {
    s.respond(GRPC, { waitForTrailers: true });
    s.on("error", () => {});
    s.write(frame(Buffer.from([1])));
    if (!s.pushAllowed) { s.session.goaway(2); return; }
    s.pushStream({ ":path": "/pushed" }, (err, pushed) => {
      if (!err) { pushed.on("error", () => {}); pushed.respond({ ":status": 200 }); pushed.write("x"); }
      setTimeout(() => s.session.goaway(2), 30);
    });
  });
  const link = sclocal.open({ port: f.port });
  try {
    let closes = 0; let ended = null;
    link.onClose(() => closes++);
    link.stream("/a.B/Stream", Buffer.alloc(0), { onEnd: (e) => { ended = e; } });
    await new Promise((r) => setTimeout(r, 600));
    assert.deepEqual(thrown.map((e) => e.code || e.message), [], "no error went unheard");
    assert.equal(closes, 1);
    assert.ok(ended && ended.grpc === null);
  } finally { process.removeListener("uncaughtException", onThrown); link.close(); await f.stop(); }
});

test("a peer that pushes before it has read this side's settings is refused stream by stream", async () => {
  // Written by hand: SETTINGS, then for the request a PUSH_PROMISE (stream 2), although
  // this side said it takes none. The pushed stream is refused and the call goes on.
  const h2frame = (type, flags, id, payload = Buffer.alloc(0)) => { const h = Buffer.alloc(9); h.writeUIntBE(payload.length, 0, 3); h[3] = type; h[4] = flags; h.writeUInt32BE(id, 5); return Buffer.concat([h, payload]); };
  const thrown = [];
  const onThrown = (err) => thrown.push(err);
  process.on("uncaughtException", onThrown);
  let pushOff = null;
  const raw = net.createServer((sock) => {
    sock.on("error", () => {});
    sock.write(h2frame(4, 0, 0));
    let buf = Buffer.alloc(0); let preface = true;
    sock.on("data", (d) => {
      buf = Buffer.concat([buf, d]);
      if (preface) { if (buf.length < 24) return; buf = buf.subarray(24); preface = false; }
      while (buf.length >= 9) {
        const len = buf.readUIntBE(0, 3); if (buf.length < 9 + len) return;
        const type = buf[3]; const flags = buf[4]; const id = buf.readUInt32BE(5); const payload = buf.subarray(9, 9 + len);
        buf = buf.subarray(9 + len);
        if (type === 4 && !(flags & 1)) {
          for (let i = 0; i + 6 <= payload.length; i += 6) if (payload.readUInt16BE(i) === 2) pushOff = payload.readUInt32BE(i + 2) === 0;
          sock.write(h2frame(4, 1, 0));
        }
        // HPACK: ":method GET", ":scheme http", ":path /" from the static table.
        if (type === 1) { const promise = Buffer.concat([Buffer.from([0, 0, 0, 2]), Buffer.from([0x82, 0x86, 0x84])]); sock.write(h2frame(5, 4, id, promise)); }
      }
    });
  });
  await new Promise((r) => raw.listen(0, "127.0.0.1", r));
  const link = sclocal.open({ port: raw.address().port });
  try {
    await link.ready;
    link.stream("/a.B/Stream", Buffer.alloc(0), {});
    await new Promise((r) => setTimeout(r, 400));
    assert.equal(pushOff, true, "the connection says it takes no pushed streams");
    assert.deepEqual(thrown.map((e) => e.code || e.message), []);
  } finally { process.removeListener("uncaughtException", onThrown); link.close(); await new Promise((r) => { raw.close(r); setTimeout(r, 300); }); }
});

test("a long message that arrives a byte at a time is joined twice, not once for every byte", () => {
  // Joining at every chunk copied a 64 KiB message 65000 times over: a quarter of a second
  // in which no key could go down or come up. 256 KiB (the list of actions) took 3 s.
  const body = Buffer.alloc(256 << 10, 7);
  const wire = frame(body);
  const got = [];
  const cut = sclocal.cutter(body.length, (m) => got.push(m), (why) => assert.fail(why));
  const join = Buffer.concat;
  let joins = 0; let copied = 0;
  Buffer.concat = (list, n) => { joins++; const out = join(list, n); copied += out.length; return out; };
  try { for (let i = 0; i < wire.length; i++) cut(wire.subarray(i, i + 1)); } finally { Buffer.concat = join; }
  assert.equal(got.length, 1);
  assert.ok(got[0].equals(body));
  assert.ok(joins <= 2, `${joins} joins`);
  assert.ok(copied <= wire.length + 5, `${copied} bytes copied for a message of ${wire.length}`);
});

test("the cutter gives the same messages however the bytes are split", () => {
  let seed = 7;
  const rand = (n) => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed % n; };
  for (let round = 0; round < 200; round++) {
    const msgs = Array.from({ length: 1 + rand(6) }, () => Buffer.alloc(rand(4) ? rand(40) : rand(3000), rand(256)));
    let wire = Buffer.concat(msgs.map(frame));
    // Sometimes something that can't be read comes last: too long, or marked compressed.
    const ending = rand(4);
    if (ending === 1) wire = Buffer.concat([wire, frame(Buffer.alloc(5000))]);
    if (ending === 2) { const m = frame(Buffer.from([1, 2])); m[0] = 1; wire = Buffer.concat([wire, m]); }
    const run = (step) => {
      const out = [];
      const cut = sclocal.cutter(4000, (m) => out.push(m.toString("hex")), (why) => out.push(`bad ${why}`));
      for (let i = 0; i < wire.length;) { const n = step(); cut(wire.subarray(i, i + n)); i += n; }
      cut(Buffer.from([0, 0, 0, 0, 0])); // nothing is read after a bad message
      return out;
    };
    const whole = run(() => wire.length);
    const expected = [...msgs.map((m) => m.toString("hex")), ...(ending === 1 ? ["bad too-long"] : ending === 2 ? ["bad compressed"] : [""])];
    assert.deepEqual(whole, expected);
    assert.deepEqual(run(() => 1), expected);
    assert.deepEqual(run(() => 1 + rand(9)), expected);
    assert.deepEqual(run(() => 1 + rand(700)), expected);
  }
});

test("bad paths and bodies are never sent", async () => {
  const f = await fake((s) => ok(s, [Buffer.from([8, 1])]));
  const link = sclocal.open({ port: f.port });
  await link.ready;
  for (const p of ["", "x", "/a", "http://example.com/a.B/C", "/a.B/C?x=1", "/a.B/C D", "//evil/x"]) {
    const o = await link.unary(p, Buffer.alloc(0));
    assert.deepEqual([o.handled, o.why], ["no", "bad-request"], p);
  }
  assert.equal((await link.unary(P, "text")).why, "bad-request");
  assert.equal((await link.unary(P, Buffer.alloc(0), { timeoutMs: 0 })).why, "bad-request");
  assert.equal(f.seen.length, 0);
  link.close(); await f.stop();
});
