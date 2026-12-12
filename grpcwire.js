// The bytes of the game link: protobuf's wire format and the 5-byte prefix gRPC puts in
// front of each message. Star Citizen's client answers a few local programs over gRPC
// (docs/research/gamelink/protocol.md); this file knows nothing about that service, only
// how its messages are laid out. Field names and types come from scschema.js.
//
// Nothing here trusts what it reads: a length that runs past its parent, a varint that
// never ends or a wire type the format doesn't have is a WireError, and the caller drops
// that message.
//
// The server requires this (and the installer build inlines it, scripts/build.js), so it
// uses Node's built-in modules only: none.
"use strict";

class WireError extends Error {
  constructor(message) { super(message); this.name = "WireError"; }
  // scschema.js reads descriptors with its own copy of fields() (a module the build
  // inlines can't require another), so its errors are told by name, not by class.
  static [Symbol.hasInstance](err) { return Boolean(err) && err.name === "WireError"; }
}

const MAX_SAFE_HI = 0x1fffff;   // a 64-bit value with a high half up to this is a safe integer

// frame(body): one message as it travels: 00 (not compressed), its length, then the body.
function frame(body) {
  const out = Buffer.allocUnsafe(5 + body.length);
  out[0] = 0;
  out.writeUInt32BE(body.length, 1);
  out.set(body, 5);
  return out;
}

// deframer({ max, onMessage, onError }): cuts a call's data back into messages. Chunks
// don't line up with messages: one can hold several, and a message or its prefix can be
// split anywhere. onMessage(Buffer) hears each whole message, in order, as a copy of its
// own. A message marked compressed (the request asked for none) or longer than `max` is
// onError("compressed" | "too-long"): the caller ends the call, and nothing more is told
// until reset().
function deframer({ max = 64 << 10, onMessage, onError = () => {} }) {
  const head = Buffer.alloc(5);
  let headN = 0;
  let body = null;
  let bodyN = 0;
  let dead = false;
  let run = 0;          // reset() during onMessage stops the chunk being cut
  function push(chunk) {
    const mine = run;
    let at = 0;
    while (at < chunk.length && !dead && mine === run) {
      if (!body) {
        const n = Math.min(5 - headN, chunk.length - at);
        chunk.copy(head, headN, at, at + n);
        headN += n;
        at += n;
        if (headN < 5) return;
        const len = head.readUInt32BE(1);
        if (head[0] !== 0) { dead = true; onError("compressed"); return; }
        if (len > max) { dead = true; onError("too-long"); return; }
        headN = 0;
        if (len === 0) { onMessage(Buffer.alloc(0)); continue; }
        body = Buffer.allocUnsafe(len);
        bodyN = 0;
      }
      const n = Math.min(body.length - bodyN, chunk.length - at);
      chunk.copy(body, bodyN, at, at + n);
      bodyN += n;
      at += n;
      if (bodyN === body.length) {
        const whole = body;
        body = null;
        onMessage(whole);
      }
    }
  }
  function reset() {
    run++;
    headN = 0;
    body = null;
    bodyN = 0;
    dead = false;
  }
  // pending(): bytes of a message that hasn't ended yet, so a call that ends in the
  // middle of one can be told from a clean end.
  return { push, reset, pending: () => headN + (body ? 5 + bodyN : 0) };
}

// fields(buf, start, end): the fields of one message, in the order they were written.
// Each is { no, wire, pos, len, lo, hi }:
//   wire 0 (varint): lo and hi are its low and high 32 bits, unsigned;
//   wire 1 and 5 (8 and 4 bytes, little-endian): pos points at them;
//   wire 2 (a string, a nested message, packed numbers): pos and len are the payload.
// Varints run to 64 bits and JavaScript's bit operators stop at 32, hence the two halves.
function fields(buf, start = 0, end = buf.length) {
  if (!(start >= 0 && end <= buf.length && start <= end)) throw new WireError("a range outside the buffer");
  const out = [];
  let p = start;
  // One varint from p: sets vlo and vhi, moves p.
  let vlo = 0;
  let vhi = 0;
  const varint = () => {
    vlo = 0;
    vhi = 0;
    for (let i = 0; i < 10; i++) {
      if (p >= end) throw new WireError("a varint cut short");
      const b = buf[p++];
      const bits = b & 0x7f;
      if (i < 4) vlo |= bits << (7 * i);
      else if (i === 4) { vlo |= (bits & 0x0f) << 28; vhi |= bits >>> 4; }
      else vhi |= bits << (7 * i - 32);       // the tenth byte's bits past 64 fall off
      if (b < 0x80) { vlo >>>= 0; vhi >>>= 0; return; }
    }
    throw new WireError("a varint over 10 bytes");
  };
  while (p < end) {
    varint();
    if (vhi !== 0) throw new WireError("a field number too large");
    const no = vlo >>> 3;
    const wire = vlo & 7;
    if (no === 0) throw new WireError("field number 0");
    if (wire === 0) {
      const pos = p;
      varint();
      out.push({ no, wire, pos, len: p - pos, lo: vlo, hi: vhi });
    } else if (wire === 2) {
      varint();
      if (vhi !== 0 || vlo > end - p) throw new WireError("a length past the end");
      out.push({ no, wire, pos: p, len: vlo, lo: 0, hi: 0 });
      p += vlo;
    } else if (wire === 1 || wire === 5) {
      const len = wire === 1 ? 8 : 4;
      if (len > end - p) throw new WireError("a number cut short");
      out.push({ no, wire, pos: p, len, lo: 0, hi: 0 });
      p += len;
    } else {
      throw new WireError(`wire type ${wire}`);
    }
  }
  return out;
}

// A 64-bit value from its halves: a number while it is a safe integer, else decimal text
// (as protobuf's JSON form writes them), so nothing is rounded without saying so.
function u64(lo, hi) {
  if (hi <= MAX_SAFE_HI) return hi * 4294967296 + lo;
  return ((BigInt(hi) << 32n) | BigInt(lo)).toString();
}

// The same bits as a signed number (two's complement). A negative int32 arrives
// sign-extended to 64 bits, so it reads right through this too.
function i64(lo, hi) {
  if (hi <= MAX_SAFE_HI) return hi * 4294967296 + lo;
  if (hi < 0x80000000) return ((BigInt(hi) << 32n) | BigInt(lo)).toString();
  // Negative: -(2^64 - value). While the high half is all ones but 21 bits, it's safe.
  if (hi >= 0xffe00000 && !(hi === 0xffe00000 && lo === 0)) return -((0xffffffff - hi) * 4294967296 + (4294967296 - lo));
  return BigInt.asIntN(64, (BigInt(hi) << 32n) | BigInt(lo)).toString();
}

// Writing, for the requests: a field's key and its value. Only what the three requests
// need (a name, a hold time, a flag); scschema.js picks the field numbers.
function key(no, wire) {
  if (!Number.isInteger(no) || no < 1 || no > 0x1fffffff) throw new WireError("a field number out of range");
  return varintBytes(no * 8 + wire);
}
function varintBytes(n) {
  if (!Number.isSafeInteger(n) || n < 0) throw new WireError("not a whole number of 0 or more");
  const bytes = [];
  while (n >= 0x80) {
    bytes.push((n % 0x80) | 0x80);
    n = Math.floor(n / 0x80);
  }
  bytes.push(n);
  return bytes;
}
const put = {
  varint: (no, n) => Buffer.from([...key(no, 0), ...varintBytes(n)]),
  string: (no, text) => {
    const utf8 = Buffer.from(String(text), "utf8");
    return Buffer.concat([Buffer.from([...key(no, 2), ...varintBytes(utf8.length)]), utf8]);
  },
  bool: (no, on) => Buffer.from([...key(no, 0), on ? 1 : 0]),
};

module.exports = { frame, deframer, fields, u64, i64, put, WireError };
