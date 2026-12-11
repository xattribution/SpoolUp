// One connection to Star Citizen's own local service, for the game link. The game offers
// it to programs on this PC as gRPC over plain HTTP/2; nothing here reads or changes the
// game's memory. This file is the transport only: a call that streams answers and a call
// with one answer, and for the second, what its outcome proves about whether the game
// handled the request. That is what decides if a key may follow (see OUTCOMES below).
//
// What it leaves to gamelink.js, on purpose:
//   - It never connects again and never sends a request a second time. A request has no
//     id, so a repeat would be a second press.
//   - It sends no HTTP/2 PING and sets no idle time limit: the stream is silent until the
//     character spawns, and pings into a silent stream get the connection closed.
//   - The address is this PC and nothing else. Only a port number comes in.
//
// The server requires this (and the installer build inlines it, scripts/build.js), so it
// uses Node's built-in modules only. That is also why the 5-byte message prefix is cut
// here instead of with grpcwire.js: an inlined module can't require another.
"use strict";
const http2 = require("http2");

const GAME = "127.0.0.1";    // the only address this module can reach
const UNARY_AT_ONCE = 4;     // one-answer calls open at a time; one more is turned away
const TIMER_SLACK_MS = 300;  // our own timer waits this much longer than the game was asked to
const MAX_DEFAULT = 64 << 10;
const LEAVING_MS = 2000;     // after the game says it takes no more requests, the calls it read get this long
const CALL_PATH = /^\/[A-Za-z_][\w.]*\/[A-Za-z_]\w*$/;
const { NGHTTP2_CANCEL, NGHTTP2_REFUSED_STREAM } = http2.constants;

// Why a one-answer call ended, and what that proves. "no": the game didn't handle the
// request, so pressing the keys instead can't double the press. "yes": it answered, read
// the body. "unknown": it may have handled it, so nothing may follow.
const OUTCOMES = {
  "ok": "yes",
  "closed": "no",          // the connection was gone before the request was written
  "busy": "no",            // four calls were already open; this one was never sent
  "bad-request": "no",     // a path or body this module won't send
  "never-written": "no",   // the connection went away while the request still waited to go out
  "refused-stream": "no",  // HTTP/2 promises a refused stream wasn't processed (none of its answer had arrived)
  "goaway": "no",          // the game said it stopped reading before this request (and had answered none of it)
  "unimplemented": "no",   // an answer of status 12 and nothing else: this build has no such call
};

// The message with its prefix: 00, then its length as four bytes, big end first. A body
// that already has one is sent as it is; a message can't start with a zero byte, so the
// two can't be confused.
function prefixed(body) {
  if (body.length >= 5 && body[0] === 0 && body.readUInt32BE(1) === body.length - 5) return body;
  const head = Buffer.alloc(5);
  head.writeUInt32BE(body.length, 1);
  return Buffer.concat([head, body]);
}

// Cuts whole messages out of the chunks as they arrive. A chunk can hold several, and a
// message or its prefix can be split across chunks. The chunks wait in a list and are
// joined once the prefix is there and once more when the whole message is: joining at
// every chunk copied a message sent a byte at a time whole for each byte, which held up
// the key presses for as long.
function cutter(max, onMessage, onBad) {
  let parts = [];   // chunks not cut yet
  let have = 0;     // their bytes
  let need = 5;     // what is waited for: the prefix, then the prefix and its message
  let dead = false;
  const bad = (why) => { dead = true; parts = []; onBad(why); };
  return (chunk) => {
    if (dead) return;
    parts.push(chunk);
    have += chunk.length;
    while (have >= need) {
      let buf = parts.length === 1 ? parts[0] : Buffer.concat(parts, have);
      // Compressed: the request asked for plain messages, so this isn't read.
      if (buf[0] !== 0) { bad("compressed"); return; }
      const n = buf.readUInt32BE(1);
      if (n > max) { bad("too-long"); return; }
      if (buf.length < 5 + n) { parts = [buf]; need = 5 + n; return; }
      const message = Buffer.from(buf.subarray(5, 5 + n));
      buf = buf.subarray(5 + n);
      parts = buf.length ? [buf] : [];
      have = buf.length;
      need = 5;
      onMessage(message);
      if (dead) return;
    }
  };
}

const statusOf = (headers) => {
  const s = headers && headers["grpc-status"];
  return s !== undefined && /^\d{1,3}$/.test(String(s)) ? Number(s) : null;
};
const isGrpc = (headers) => headers[":status"] === 200 && String(headers["content-type"] || "").startsWith("application/grpc");

// open({ port, log }) -> Link. Throws when the port isn't a whole number from 1024 to
// 65535. The Link:
//   ready            resolves once connected; rejects with { code } ("ECONNREFUSED", ...)
//   stream(path, body, { max, onMessage, onEnd, onOpen }) -> { cancel() }
//                    onMessage(Buffer) per whole message. onEnd({ grpc, why }) exactly once;
//                    grpc is the status number or null. onOpen() when the answer's headers
//                    arrive, if the game sends them before its first message.
//   unary(path, body, { timeoutMs, max }) -> Promise<{ handled, grpc, body, why }>
//                    never rejects; handled is "yes", "no" or "unknown"
//   grpc()           true once an answer here had status 200 and a gRPC content type:
//                    until then something else may own the port
//   close()          cancels what is open and ends the connection
//   onClose(fn)      fn({ why }) once, when the connection is gone for any reason
function open({ port, log = () => {} } = {}) {
  if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new RangeError("sclocal: the port must be a whole number from 1024 to 65535");
  // No gRPC server pushes a stream, and nothing here wants one. A peer that pushes anyway
  // (before it has read the setting, or in spite of it) has each one refused, and its
  // error heard: an error on a stream nobody listens to would end the whole server.
  const session = http2.connect(`http://${GAME}:${port}`, { settings: { enablePush: false } });
  session.on("stream", (pushed) => {
    pushed.on("error", () => {});
    pushed.close(NGHTTP2_REFUSED_STREAM);
  });
  const calls = new Map();      // every open call's request -> its stop(why)
  const closers = [];
  let unaries = 0;
  let closed = false;
  let closeWhy = "";
  let spokeGrpc = false;
  let goawayBelow = null;       // the last stream id the game says it read, after a GOAWAY
  let leaving = null;           // the timer that ends the connection after a GOAWAY

  const ready = new Promise((resolve, reject) => {
    session.once("connect", () => resolve());
    session.once("error", (err) => reject({ code: (err && err.code) || "ERROR" }));
    session.once("close", () => reject({ code: closeWhy || "CLOSED" }));
  });
  ready.catch(() => {}); // a caller that only listens to onClose isn't an unhandled rejection

  session.on("error", (err) => { closeWhy = closeWhy || (err && err.code) || "error"; });
  session.on("goaway", (code, lastStreamID) => {
    goawayBelow = lastStreamID;
    closeWhy = closeWhy || `goaway ${code}`;
    // The game read nothing past lastStreamID, so later requests are settled now: Node
    // would leave them open until the connection closes.
    for (const [req, stop] of [...calls]) if (req.id === undefined || req.id > lastStreamID) stop("goaway");
    // This connection takes no new request now, and the game may leave a stream on it
    // open for as long as it likes. The calls it did read get a moment to finish; then
    // the connection is ended here, so the caller can make a new one. What is still open
    // then may have been handled: "going-away" proves nothing, and no key follows it.
    if (!leaving) {
      leaving = setTimeout(() => end("going-away"), LEAVING_MS);
      if (leaving.unref) leaving.unref();
    }
  });
  session.on("close", () => {
    closed = true;
    clearTimeout(leaving);
    for (const fn of closers.splice(0)) { try { fn({ why: closeWhy || "closed" }); } catch (err) { log(`Game connection: ${err.message}`); } }
  });

  // One request, written once. `done(why, grpc, messages)` is called exactly once, when
  // the call is over; `stop(why)` ends it from this side.
  function call(path, body, extraHeaders, max, onMessage, onOpen, done) {
    let over = false;
    let grpc = null;
    let trailersOnly = false;
    let gotHeaders = false;
    let bad = "";
    let stopped = "";
    const finish = (why) => {
      if (over) return;
      over = true;
      calls.delete(req);
      done(why, grpc);
    };
    let req;
    try {
      req = session.request({
        ":method": "POST",
        ":path": path,
        "content-type": "application/grpc",
        "te": "trailers",
        "grpc-accept-encoding": "identity",
        ...extraHeaders,
      });
    } catch (err) {
      // The session closed between the check and the request: nothing was written.
      over = true;
      done("closed", null);
      return { stop() {} };
    }
    const stop = (why) => {
      if (over) return;
      // A GOAWAY says the game read nothing past a stream id. If this call's answer had
      // already begun, that can't be so: it proves nothing, like "going-away".
      if (why === "goaway" && gotHeaders) why = "going-away";
      stopped = why;
      // A timeout or a GOAWAY settles the call now: whatever arrives later is dropped.
      if (why !== "canceled") finish(why);
      req.close(NGHTTP2_CANCEL);
    };
    calls.set(req, stop);
    const cut = cutter(max, onMessage, (why) => { bad = why; req.close(NGHTTP2_CANCEL); });
    req.on("response", (headers, flags) => {
      gotHeaders = true;
      if (!isGrpc(headers)) { bad = `not-grpc ${Number(headers[":status"]) || 0}`; req.close(NGHTTP2_CANCEL); return; }
      spokeGrpc = true;
      const status = statusOf(headers);
      if (status !== null) { grpc = status; trailersOnly = true; return; }
      if (onOpen) onOpen();
    });
    req.on("data", (chunk) => { if (!over && !bad) cut(chunk); });
    req.on("trailers", (headers) => { if (grpc === null) grpc = statusOf(headers); });
    req.on("error", () => {}); // the reason is read from rstCode when the call closes
    req.on("close", () => {
      if (stopped) return finish(stopped);
      if (bad) return finish(bad);
      // Without a stream id the request never left this side.
      if (req.id === undefined && !gotHeaders) return finish("never-written");
      // "Refused" and "not read" count only for a call that got no answer at all. A peer
      // that says either after its answer began may have answered OK: unknown, below.
      if (!gotHeaders && req.rstCode === NGHTTP2_REFUSED_STREAM) return finish("refused-stream");
      if (!gotHeaders && goawayBelow !== null && req.id > goawayBelow) return finish("goaway");
      if (grpc === 12 && trailersOnly) return finish("unimplemented");
      if (grpc !== null) return finish(grpc === 0 ? "ok" : `status ${grpc}`);
      if (req.rstCode) return finish(`reset ${req.rstCode}`);
      return finish(gotHeaders ? "no-status" : "socket-closed");
    });
    req.end(prefixed(body));
    return { stop };
  }

  const usable = (path, body) => CALL_PATH.test(String(path)) && Buffer.isBuffer(body);

  function stream(path, body, { max = MAX_DEFAULT, onMessage = () => {}, onEnd = () => {}, onOpen } = {}) {
    let ended = false;
    const end = (why, grpc) => { if (!ended) { ended = true; onEnd({ grpc, why }); } };
    if (closed || session.closed || session.destroyed || !usable(path, body)) {
      // Later, so onEnd never runs before stream() has returned.
      setImmediate(() => end(usable(path, body) ? "closed" : "bad-request", null));
      return { cancel() {} };
    }
    const c = call(path, body, {}, max, (m) => { if (!ended) onMessage(m); }, onOpen, end);
    return { cancel() { c.stop("canceled"); } };
  }

  function unary(path, body, { timeoutMs = 1500, max = MAX_DEFAULT } = {}) {
    return new Promise((resolve) => {
      const answer = (why, grpc, message) => resolve({
        handled: OUTCOMES[why] || "unknown", grpc, body: OUTCOMES[why] === "yes" ? message : null, why,
      });
      if (!usable(path, body) || !Number.isInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 99999999) { answer("bad-request", null); return; }
      if (closed || session.closed || session.destroyed) { answer("closed", null); return; }
      if (unaries >= UNARY_AT_ONCE) { answer("busy", null); return; }
      unaries++;
      const messages = [];
      let timer = null;
      // One answer is all such a call has. A second message ends it here, and whatever
      // else arrives is dropped unread: a peer that never stops can't fill the memory.
      const take = (m) => {
        if (messages.length < 2) messages.push(m);
        if (messages.length > 1) c.stop("two-messages");
      };
      const c = call(path, body, { "grpc-timeout": `${timeoutMs}m` }, max, take, null, (why, grpc) => {
        clearTimeout(timer);
        unaries--;
        // Status 0 means the game answered; anything but exactly one message can't be read.
        if (why === "ok" && messages.length !== 1) why = messages.length ? "two-messages" : "no-message";
        answer(why, grpc, messages[0]);
      });
      timer = setTimeout(() => c.stop("timeout"), timeoutMs + TIMER_SLACK_MS);
    });
  }

  // Ends every open call with `why` and then the connection.
  function end(why) {
    if (closed) return;
    clearTimeout(leaving);
    closeWhy = closeWhy || "closed-here";
    for (const stop of [...calls.values()]) stop(why);
    session.close();
    // close() waits for open calls; a peer that never lets go is cut off instead.
    const cutOff = setTimeout(() => session.destroy(), 500);
    if (cutOff.unref) cutOff.unref();
  }
  const close = () => end("canceled");

  return {
    ready,
    stream,
    unary,
    grpc: () => spokeGrpc,
    close,
    onClose(fn) { if (closed) setImmediate(() => fn({ why: closeWhy || "closed" })); else closers.push(fn); },
  };
}

// cutter is here for its test.
module.exports = { open, OUTCOMES, cutter };
