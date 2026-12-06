// Tests for grpcwire.js: node --test tools/test-grpcwire.js
// Node alone, any system. The byte strings are written out by hand from the protobuf
// encoding guide and docs/research/gamelink/protocol.md, sections 3 and 4.
"use strict";
const test = require("node:test");
const assert = require("node:assert/strict");
const wire = require("../grpcwire");

const hex = (text) => Buffer.from(text.replace(/\s+/g, ""), "hex");
const big = (lo, hi) => (BigInt(hi) << 32n) | BigInt(lo);

test("a varint at each length up to 10 bytes", () => {
  for (let bytes = 1; bytes <= 10; bytes++) {
    // The smallest value that needs this many bytes, and the largest that fits.
    const low = bytes === 1 ? 0n : 1n << BigInt(7 * (bytes - 1));
    const high = bytes === 10 ? (1n << 64n) - 1n : (1n << BigInt(7 * bytes)) - 1n;
    for (const value of [low, high]) {
      const out = [];
      for (let v = value; ; v >>= 7n) {
        if (v < 0x80n) { out.push(Number(v)); break; }
        out.push(Number(v & 0x7fn) | 0x80);
      }
      assert.equal(out.length, bytes);
      const [f] = wire.fields(Buffer.from([0x08, ...out]));
      assert.deepEqual({ no: f.no, wire: f.wire, pos: f.pos, len: f.len }, { no: 1, wire: 0, pos: 1, len: bytes });
      assert.equal(big(f.lo, f.hi), value);
    }
  }
});

test("a varint that never ends, and one cut short", () => {
  assert.throws(() => wire.fields(hex("08 ff ff ff ff ff ff ff ff ff ff 01")), wire.WireError);
  assert.throws(() => wire.fields(hex("08 ff ff")), wire.WireError);
  assert.throws(() => wire.fields(hex("ff ff ff ff ff 01 00")), wire.WireError);    // a field number past 29 bits
  assert.throws(() => wire.fields(hex("00 01")), wire.WireError);                   // field number 0
});

test("negative int32 and int64, and the largest uint64", () => {
  const minus1 = wire.fields(hex("08 ff ff ff ff ff ff ff ff ff 01"))[0];
  assert.equal(wire.i64(minus1.lo, minus1.hi), -1);
  assert.equal(wire.u64(minus1.lo, minus1.hi), "18446744073709551615");
  const minus2 = wire.fields(hex("10 fe ff ff ff ff ff ff ff ff 01"))[0];
  assert.equal(wire.i64(minus2.lo, minus2.hi), -2);
  // int32's lowest value, sign-extended to 64 bits as protobuf sends it.
  const low = wire.fields(hex("08 80 80 80 80 f8 ff ff ff ff 01"))[0];
  assert.equal(wire.i64(low.lo, low.hi), -2147483648);
  assert.equal(wire.i64(0, 0x80000000), "-9223372036854775808");
  assert.equal(wire.i64(0xffffffff, 0x7fffffff), "9223372036854775807");
});

test("u64 and i64 are numbers exactly while they are safe integers", () => {
  const edge = [0, 1, 2, 0x7fffffff, 0x80000000, 0xfffffffe, 0xffffffff];
  const highs = [...edge, 0x1ffffe, 0x1fffff, 0x200000, 0x200001, 0xffdfffff, 0xffe00000, 0xffe00001];
  for (const hi of highs) {
    for (const lo of edge) {
      const u = big(lo, hi);
      const i = BigInt.asIntN(64, u);
      const want = (v) => (v >= -9007199254740991n && v <= 9007199254740991n ? Number(v) : v.toString());
      assert.equal(wire.u64(lo, hi), want(u), `u64 ${hi.toString(16)}:${lo.toString(16)}`);
      assert.equal(wire.i64(lo, hi), want(i), `i64 ${hi.toString(16)}:${lo.toString(16)}`);
    }
  }
});

test("floats, packed and one by one", () => {
  // Field 2 packed: 1.0, 0.25. Then field 2 again as single 4-byte values.
  const packed = hex("12 08 0000803f 0000803e");
  const [p] = wire.fields(packed);
  assert.deepEqual({ no: p.no, wire: p.wire, pos: p.pos, len: p.len }, { no: 2, wire: 2, pos: 2, len: 8 });
  assert.equal(packed.readFloatLE(p.pos + 4), 0.25);
  const single = hex("15 0000803f 15 0000803e");
  const got = wire.fields(single);
  assert.deepEqual(got.map((f) => [f.no, f.wire, f.len, single.readFloatLE(f.pos)]), [[2, 5, 4, 1], [2, 5, 4, 0.25]]);
  // A double: field 3, 8 bytes.
  const double = hex("19 000000000000f03f");
  const [d] = wire.fields(double);
  assert.deepEqual([d.no, d.wire, d.len, double.readDoubleLE(d.pos)], [3, 1, 8, 1]);
});

test("a length past the end, and numbers cut short", () => {
  assert.throws(() => wire.fields(hex("0a 05 61 62")), wire.WireError);
  assert.throws(() => wire.fields(hex("0a ff ff ff ff 0f 61")), wire.WireError);
  assert.throws(() => wire.fields(hex("0a 80 80 80 80 80 01 61")), wire.WireError);  // a length over 32 bits
  assert.throws(() => wire.fields(hex("15 00 00 80")), wire.WireError);
  assert.throws(() => wire.fields(hex("19 00 00 00 00 00 00 f0")), wire.WireError);
  // The same bytes are fine as a whole, and broken when `end` stops before them.
  const whole = hex("0a 02 61 62 10 01");
  assert.equal(wire.fields(whole).length, 2);
  assert.throws(() => wire.fields(whole, 0, 3), wire.WireError);
  assert.deepEqual(wire.fields(whole, 4, 6).map((f) => [f.no, f.lo]), [[2, 1]]);
  assert.deepEqual(wire.fields(whole, 4, 4), []);
  assert.throws(() => wire.fields(whole, 0, 99), wire.WireError);
});

test("wire types 3, 4, 6 and 7 are a broken message", () => {
  for (const type of [3, 4, 6, 7]) {
    assert.throws(() => wire.fields(Buffer.from([0x08 | type, 0x00])), (err) => err instanceof wire.WireError && err.name === "WireError");
  }
});

test("fields come back in the order written, repeats included", () => {
  const buf = hex("0a 01 61 10 05 0a 01 62 1a 00");
  assert.deepEqual(wire.fields(buf).map((f) => [f.no, f.wire, f.wire === 2 ? buf.toString("utf8", f.pos, f.pos + f.len) : f.lo]),
    [[1, 2, "a"], [2, 0, 5], [1, 2, "b"], [3, 2, ""]]);
  assert.deepEqual(wire.fields(Buffer.alloc(0)), []);
});

test("frame() and the three requests' bytes", () => {
  assert.deepEqual(wire.frame(Buffer.alloc(0)), hex("00 00 00 00 00"));
  const lights = wire.put.string(1, "v_lights");
  assert.deepEqual(lights, hex("0a 08 76 5f 6c 69 67 68 74 73"));
  assert.deepEqual(wire.frame(lights), hex("00 00 00 00 0a 0a 08 76 5f 6c 69 67 68 74 73"));
  const ping = Buffer.concat([wire.put.string(1, "v_invoke_ping"), wire.put.varint(2, 1500)]);
  assert.deepEqual(wire.frame(ping), hex("00 00 00 00 12 0a 0d 76 5f 69 6e 76 6f 6b 65 5f 70 69 6e 67 10 dc 0b"));
  assert.deepEqual(wire.put.varint(2, 0), hex("10 00"));
  assert.deepEqual(wire.put.bool(3, true), hex("18 01"));
  assert.deepEqual(wire.put.bool(3, false), hex("18 00"));
  assert.deepEqual(wire.put.varint(16, 300), hex("80 01 ac 02"));
  assert.deepEqual(wire.put.string(1, "é"), hex("0a 02 c3 a9"));
  assert.throws(() => wire.put.varint(1, -1), wire.WireError);
  assert.throws(() => wire.put.varint(1, 1.5), wire.WireError);
  assert.throws(() => wire.put.varint(0, 1), wire.WireError);
});

test("what put writes, fields reads", () => {
  for (const n of [0, 1, 127, 128, 16383, 16384, 0xffffffff, 0x100000000, Number.MAX_SAFE_INTEGER]) {
    const [f] = wire.fields(wire.put.varint(5, n));
    assert.equal(wire.u64(f.lo, f.hi), n);
  }
});

const collect = (max) => {
  const got = { messages: [], errors: [] };
  got.d = wire.deframer({ max, onMessage: (m) => got.messages.push(Buffer.from(m)), onError: (why) => got.errors.push(why) });
  return got;
};

test("a message split at every byte position across chunks", () => {
  const a = Buffer.from("first message");
  const b = Buffer.alloc(0);
  const c = Buffer.from([1, 2, 3]);
  const all = Buffer.concat([wire.frame(a), wire.frame(b), wire.frame(c)]);
  for (let cut = 0; cut <= all.length; cut++) {
    const got = collect(1024);
    got.d.push(all.subarray(0, cut));
    got.d.push(all.subarray(cut));
    assert.deepEqual(got.messages, [a, b, c], `cut at ${cut}`);
    assert.deepEqual(got.errors, []);
    assert.equal(got.d.pending(), 0);
  }
  // And a byte at a time.
  const got = collect(1024);
  for (const byte of all) got.d.push(Buffer.from([byte]));
  assert.deepEqual(got.messages, [a, b, c]);
});

test("two messages in one chunk, and a message that owns its bytes", () => {
  const got = collect(1024);
  const chunk = Buffer.concat([wire.frame(Buffer.from("one")), wire.frame(Buffer.from("two"))]);
  const kept = [];
  const d = wire.deframer({ max: 1024, onMessage: (m) => kept.push(m) });
  d.push(chunk);
  got.d.push(chunk);
  assert.deepEqual(got.messages.map(String), ["one", "two"]);
  chunk.fill(0);                       // the chunk is reused; the messages aren't part of it
  assert.deepEqual(kept.map(String), ["one", "two"]);
});

test("the compressed flag ends it", () => {
  const got = collect(1024);
  got.d.push(Buffer.concat([wire.frame(Buffer.from("ok")), Buffer.from([1, 0, 0, 0, 1, 0x78]), wire.frame(Buffer.from("after"))]));
  assert.deepEqual(got.messages.map(String), ["ok"]);
  assert.deepEqual(got.errors, ["compressed"]);
  got.d.push(wire.frame(Buffer.from("more")));
  assert.deepEqual(got.messages.map(String), ["ok"]);
  assert.deepEqual(got.errors, ["compressed"]);
});

test("a message over max ends it, one at max doesn't", () => {
  const fits = collect(16);
  fits.d.push(wire.frame(Buffer.alloc(16, 7)));
  assert.equal(fits.messages.length, 1);
  assert.deepEqual(fits.errors, []);
  const over = collect(16);
  // Only the prefix arrives: the answer is known before a byte of the body is kept.
  over.d.push(wire.frame(Buffer.alloc(17)).subarray(0, 5));
  assert.deepEqual(over.errors, ["too-long"]);
  over.d.push(Buffer.alloc(17));
  over.d.push(wire.frame(Buffer.from("x")));
  assert.deepEqual(over.messages, []);
  assert.deepEqual(over.errors, ["too-long"]);
  const huge = collect(64 << 10);
  huge.d.push(Buffer.from([0, 0xff, 0xff, 0xff, 0xff]));
  assert.deepEqual(huge.errors, ["too-long"]);
});

test("reset() starts over, also from inside onMessage", () => {
  const got = collect(16);
  got.d.push(Buffer.from([1, 0, 0, 0, 0]));
  assert.deepEqual(got.errors, ["compressed"]);
  got.d.reset();
  got.d.push(wire.frame(Buffer.from("again")));
  assert.deepEqual(got.messages.map(String), ["again"]);
  // Half a message, a reset, then a whole one: the half is forgotten.
  got.d.push(wire.frame(Buffer.from("half")).subarray(0, 7));
  assert.equal(got.d.pending(), 7);
  got.d.reset();
  assert.equal(got.d.pending(), 0);
  got.d.push(wire.frame(Buffer.from("whole")));
  assert.deepEqual(got.messages.map(String), ["again", "whole"]);

  const seen = [];
  const d = wire.deframer({ max: 16, onMessage: (m) => { seen.push(String(m)); d.reset(); } });
  d.push(Buffer.concat([wire.frame(Buffer.from("a")), wire.frame(Buffer.from("b"))]));
  assert.deepEqual(seen, ["a"]);       // the caller ended the call: the rest of the chunk isn't its
});

test("the module opens nothing and requires nothing", () => {
  const source = require("fs").readFileSync(require.resolve("../grpcwire"), "utf8");
  assert.equal(/\brequire\(/.test(source), false);
  assert.equal(/listen\(|createServer\(/.test(source), false);
});
