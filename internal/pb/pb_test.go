package pb

import (
	"bytes"
	"errors"
	"math"
	"math/rand"
	"testing"
)

func TestVarintRoundTrip(t *testing.T) {
	for _, v := range []uint64{0, 1, 127, 128, 300, 16383, 16384, 1<<32 - 1, 1 << 35, math.MaxInt64, math.MaxUint64} {
		b := AppendVarint(nil, v)
		if len(b) != SizeVarint(v) {
			t.Errorf("SizeVarint(%d) = %d, wrote %d", v, SizeVarint(v), len(b))
		}
		r := NewReader(b)
		got, err := r.Varint()
		if err != nil || got != v || !r.Done() {
			t.Errorf("varint %d: got %d, %v, done %v", v, got, err, r.Done())
		}
	}
}

func TestVarintKnownBytes(t *testing.T) {
	// 300 is the example in the protobuf encoding guide.
	if got := AppendVarint(nil, 300); !bytes.Equal(got, []byte{0xac, 0x02}) {
		t.Fatalf("300 encodes as % x", got)
	}
	var w Writer
	w.Int64(1, -1)
	if w.Len() != 11 {
		t.Fatalf("a negative int takes a 1-byte tag and 10 bytes, got %d", w.Len())
	}
}

func TestReaderErrors(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		read func(r *Reader) error
		want error
	}{
		{"empty varint", nil, func(r *Reader) error { _, err := r.Varint(); return err }, ErrTruncated},
		{"varint cut", []byte{0x80, 0x80}, func(r *Reader) error { _, err := r.Varint(); return err }, ErrTruncated},
		{"varint 11 bytes", bytes.Repeat([]byte{0xff}, 11), func(r *Reader) error { _, err := r.Varint(); return err }, ErrOverflow},
		{"varint tenth byte too big", append(bytes.Repeat([]byte{0xff}, 9), 0x02), func(r *Reader) error { _, err := r.Varint(); return err }, ErrOverflow},
		{"fixed32 cut", []byte{1, 2, 3}, func(r *Reader) error { _, err := r.Fixed32(); return err }, ErrTruncated},
		{"fixed64 cut", []byte{1, 2, 3, 4, 5, 6, 7}, func(r *Reader) error { _, err := r.Fixed64(); return err }, ErrTruncated},
		{"bytes longer than input", []byte{0x05, 1, 2}, func(r *Reader) error { _, err := r.Bytes(); return err }, ErrTruncated},
		{"bytes huge length", []byte{0xff, 0xff, 0xff, 0xff, 0x0f}, func(r *Reader) error { _, err := r.Bytes(); return err }, ErrTruncated},
		{"field 0", []byte{0x00}, func(r *Reader) error { _, _, err := r.Next(); return err }, ErrFieldNumber},
		{"wire type 6", []byte{0x0e}, func(r *Reader) error { _, _, err := r.Next(); return err }, ErrWireType},
		{"wire type 7", []byte{0x0f}, func(r *Reader) error { _, _, err := r.Next(); return err }, ErrWireType},
		{"field number too big", AppendVarint(nil, uint64(MaxFieldNumber+1)<<3), func(r *Reader) error { _, _, err := r.Next(); return err }, ErrFieldNumber},
		{"stray end group", []byte{0x0c}, func(r *Reader) error {
			n, wt, err := r.Next()
			if err != nil {
				return err
			}
			return r.Skip(n, wt)
		}, ErrGroup},
		{"unclosed group", []byte{0x0b, 0x10, 0x01}, func(r *Reader) error {
			n, wt, err := r.Next()
			if err != nil {
				return err
			}
			return r.Skip(n, wt)
		}, ErrTruncated},
		{"group closed by another field", []byte{0x0b, 0x14}, func(r *Reader) error {
			n, wt, err := r.Next()
			if err != nil {
				return err
			}
			return r.Skip(n, wt)
		}, ErrGroup},
		{"groups nested without end", bytes.Repeat([]byte{0x0b}, 1000), func(r *Reader) error {
			n, wt, err := r.Next()
			if err != nil {
				return err
			}
			return r.Skip(n, wt)
		}, ErrTooDeep},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := NewReader(c.in)
			if err := c.read(&r); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestSkipEveryWireType(t *testing.T) {
	var w Writer
	w.Uvarint(1, 1<<40)
	w.Float64(2, 3.5)
	w.String(3, "skip me")
	w.Float32(4, 1.25)
	w.Tag(5, StartGroup)
	w.Uvarint(1, 7)
	w.Tag(2, StartGroup)
	w.Tag(2, EndGroup)
	w.Tag(5, EndGroup)
	w.Uvarint(6, 42)

	r := NewReader(w.Bytes())
	for {
		n, wt, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if n == 6 {
			v, err := r.Varint()
			if err != nil || v != 42 {
				t.Fatalf("field after skips: %d %v", v, err)
			}
			break
		}
		if err := r.Skip(n, wt); err != nil {
			t.Fatalf("skip field %d: %v", n, err)
		}
	}
	if !r.Done() {
		t.Fatal("bytes left over")
	}
}

func TestNestedLengths(t *testing.T) {
	// Bodies of 0, 127, 128 and 20000 bytes cover the one-byte guess in Begin
	// and both ways it can be wrong.
	for _, size := range []int{0, 1, 127, 128, 300, 20000} {
		var w Writer
		w.Uvarint(1, 9)
		m := w.Begin(2)
		w.Raw(bytes.Repeat([]byte{0xab}, size))
		w.End(m)
		w.Uvarint(3, 10)

		r := NewReader(w.Bytes())
		_, _, _ = r.Next()
		_, _ = r.Varint()
		n, wt, err := r.Next()
		if n != 2 || wt != Bytes || err != nil {
			t.Fatalf("size %d: tag %d %d %v", size, n, wt, err)
		}
		b, err := r.Bytes()
		if err != nil || len(b) != size || (size > 0 && b[size-1] != 0xab) {
			t.Fatalf("size %d: body %d bytes, %v", size, len(b), err)
		}
		n, _, _ = r.Next()
		v, _ := r.Varint()
		if n != 3 || v != 10 || !r.Done() {
			t.Fatalf("size %d: trailing field %d=%d", size, n, v)
		}
	}
}

func TestNestedInNested(t *testing.T) {
	var w Writer
	outer := w.Begin(1)
	inner := w.Begin(2)
	w.Raw(bytes.Repeat([]byte{1}, 200))
	w.End(inner)
	w.String(3, "x")
	w.End(outer)

	r := NewReader(w.Bytes())
	if n, _, _ := r.Next(); n != 1 {
		t.Fatal("outer tag")
	}
	body, err := r.Bytes()
	if err != nil || !r.Done() {
		t.Fatal("outer", err)
	}
	in := NewReader(body)
	in.Next()
	b, _ := in.Bytes()
	if len(b) != 200 {
		t.Fatalf("inner body %d", len(b))
	}
	in.Next()
	s, _ := in.Bytes()
	if string(s) != "x" || !in.Done() {
		t.Fatalf("after inner: %q", s)
	}
}

func TestFloats(t *testing.T) {
	var w Writer
	w.Float32(1, -0.5)
	w.Float64(2, math.Inf(1))
	r := NewReader(w.Bytes())
	r.Next()
	f, _ := r.Float32()
	r.Next()
	d, _ := r.Float64()
	if f != -0.5 || !math.IsInf(d, 1) {
		t.Fatalf("%v %v", f, d)
	}
}

// walk reads a message the way a decoder does, recursing into every
// length-delimited value as if it were a message, and stops at the first
// error. The point is that no input makes it panic or loop.
func walk(b []byte, depth int) error {
	r := NewReader(b)
	for !r.Done() {
		n, wt, err := r.Next()
		if err != nil {
			return err
		}
		if wt == Bytes && depth < 20 {
			v, err := r.Bytes()
			if err != nil {
				return err
			}
			_ = walk(v, depth+1)
			continue
		}
		if err := r.Skip(n, wt); err != nil {
			return err
		}
	}
	return nil
}

func TestCorruptInputNeverPanics(t *testing.T) {
	var w Writer
	w.Uvarint(1, 12345)
	m := w.Begin(2)
	w.Float32(1, 1.5)
	w.String(2, "Drake Cutlass Black")
	n := w.Begin(3)
	w.Bool(1, true)
	w.Float64(2, 1e9)
	w.End(n)
	w.End(m)
	w.Int64(3, -7)
	valid := append([]byte(nil), w.Bytes()...)

	if err := walk(valid, 0); err != nil {
		t.Fatalf("valid input: %v", err)
	}
	// Every truncation.
	for i := 0; i < len(valid); i++ {
		_ = walk(valid[:i], 0)
	}
	// Every single-byte corruption, with a few values each.
	for i := range valid {
		for _, x := range []byte{0x00, 0x7f, 0x80, 0xff, valid[i] ^ 0x01} {
			c := append([]byte(nil), valid...)
			c[i] = x
			_ = walk(c, 0)
		}
	}
	// Random bytes.
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		b := make([]byte, rng.Intn(64))
		rng.Read(b)
		_ = walk(b, 0)
	}
}

func FuzzWalk(f *testing.F) {
	f.Add([]byte{0x08, 0x96, 0x01})
	f.Add([]byte{0x12, 0x03, 0x08, 0x01, 0x10})
	f.Add([]byte{0x0b, 0x0b, 0x0c})
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = walk(b, 0)
	})
}

func TestWriterReset(t *testing.T) {
	var w Writer
	w.String(1, "hello")
	before := cap(w.Bytes())
	w.Reset()
	if w.Len() != 0 || cap(w.b) != before {
		t.Fatal("Reset should keep the buffer")
	}
}
