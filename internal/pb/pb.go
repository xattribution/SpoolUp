// Package pb is a small protocol buffers wire codec: just enough to read and
// write the Star Citizen telemetry messages without generated code or external
// modules.
//
// The Reader never panics: every read is bounds-checked, and corrupt input
// comes back as an error. Length-delimited values alias the input buffer, so
// reading allocates nothing.
package pb

import (
	"errors"
	"math"
)

// WireType is the low three bits of a field tag.
type WireType uint8

const (
	Varint     WireType = 0
	Fixed64    WireType = 1
	Bytes      WireType = 2
	StartGroup WireType = 3
	EndGroup   WireType = 4
	Fixed32    WireType = 5
)

// MaxFieldNumber is the largest field number protobuf allows.
const MaxFieldNumber = 1<<29 - 1

// Group nesting is the only recursion in Skip, and corrupt input could nest
// it without end; real messages from this schema never use groups at all.
const maxGroupDepth = 64

var (
	ErrTruncated   = errors.New("pb: truncated input")
	ErrOverflow    = errors.New("pb: varint overflows 64 bits")
	ErrWireType    = errors.New("pb: invalid wire type")
	ErrFieldNumber = errors.New("pb: invalid field number")
	ErrGroup       = errors.New("pb: unbalanced group")
	ErrTooDeep     = errors.New("pb: groups nested too deep")
)

// Reader reads fields from one encoded message. The zero value reads nothing.
type Reader struct {
	b   []byte
	off int
}

// NewReader returns a Reader over b. It is a value so it can live on the stack.
func NewReader(b []byte) Reader { return Reader{b: b} }

// Reset points the reader at b.
func (r *Reader) Reset(b []byte) { r.b, r.off = b, 0 }

// Done reports whether every byte has been read.
func (r *Reader) Done() bool { return r.off >= len(r.b) }

// Offset is the number of bytes read so far.
func (r *Reader) Offset() int { return r.off }

// Next reads a field tag.
func (r *Reader) Next() (num int, wt WireType, err error) {
	v, err := r.Varint()
	if err != nil {
		return 0, 0, err
	}
	wt = WireType(v & 7)
	if wt > Fixed32 {
		return 0, 0, ErrWireType
	}
	n := v >> 3
	if n == 0 || n > MaxFieldNumber {
		return 0, 0, ErrFieldNumber
	}
	return int(n), wt, nil
}

// Varint reads a base-128 varint.
func (r *Reader) Varint() (uint64, error) {
	var v uint64
	for i := 0; i < 10; i++ {
		if r.off >= len(r.b) {
			return 0, ErrTruncated
		}
		c := r.b[r.off]
		r.off++
		if i == 9 && c > 1 {
			return 0, ErrOverflow
		}
		v |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			return v, nil
		}
	}
	return 0, ErrOverflow
}

// Fixed32 reads four little-endian bytes.
func (r *Reader) Fixed32() (uint32, error) {
	if len(r.b)-r.off < 4 {
		r.off = len(r.b)
		return 0, ErrTruncated
	}
	b := r.b[r.off:]
	r.off += 4
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24, nil
}

// Fixed64 reads eight little-endian bytes.
func (r *Reader) Fixed64() (uint64, error) {
	if len(r.b)-r.off < 8 {
		r.off = len(r.b)
		return 0, ErrTruncated
	}
	b := r.b[r.off:]
	r.off += 8
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56, nil
}

// Float32 reads a fixed32 as an IEEE 754 float.
func (r *Reader) Float32() (float32, error) {
	v, err := r.Fixed32()
	return math.Float32frombits(v), err
}

// Float64 reads a fixed64 as an IEEE 754 double.
func (r *Reader) Float64() (float64, error) {
	v, err := r.Fixed64()
	return math.Float64frombits(v), err
}

// Bytes reads a length-delimited value. The result aliases the input.
func (r *Reader) Bytes() ([]byte, error) {
	n, err := r.Varint()
	if err != nil {
		return nil, err
	}
	if n > uint64(len(r.b)-r.off) {
		r.off = len(r.b)
		return nil, ErrTruncated
	}
	b := r.b[r.off : r.off+int(n) : r.off+int(n)]
	r.off += int(n)
	return b, nil
}

// Skip reads past the value of a field whose tag was just read. num is that
// field's number, needed to match the end of a group.
func (r *Reader) Skip(num int, wt WireType) error {
	return r.skip(num, wt, 0)
}

func (r *Reader) skip(num int, wt WireType, depth int) error {
	switch wt {
	case Varint:
		_, err := r.Varint()
		return err
	case Fixed64:
		_, err := r.Fixed64()
		return err
	case Fixed32:
		_, err := r.Fixed32()
		return err
	case Bytes:
		_, err := r.Bytes()
		return err
	case StartGroup:
		if depth >= maxGroupDepth {
			return ErrTooDeep
		}
		for {
			n, w, err := r.Next()
			if err != nil {
				return err
			}
			if w == EndGroup {
				if n != num {
					return ErrGroup
				}
				return nil
			}
			if err := r.skip(n, w, depth+1); err != nil {
				return err
			}
		}
	case EndGroup:
		return ErrGroup
	}
	return ErrWireType
}

// AppendVarint appends v as a base-128 varint.
func AppendVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// SizeVarint is the number of bytes AppendVarint writes for v.
func SizeVarint(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

// Writer builds an encoded message. The zero value is ready to use; Reset
// keeps the buffer so a long-lived Writer stops allocating.
type Writer struct {
	b []byte
}

// Bytes returns the encoded message. It aliases the Writer's buffer.
func (w *Writer) Bytes() []byte { return w.b }

// Len is the number of bytes written.
func (w *Writer) Len() int { return len(w.b) }

// Reset empties the Writer and keeps its buffer.
func (w *Writer) Reset() { w.b = w.b[:0] }

// Tag writes a field tag.
func (w *Writer) Tag(num int, wt WireType) {
	w.b = AppendVarint(w.b, uint64(num)<<3|uint64(wt))
}

// RawVarint writes a varint with no tag.
func (w *Writer) RawVarint(v uint64) { w.b = AppendVarint(w.b, v) }

// RawFixed32 writes four little-endian bytes with no tag.
func (w *Writer) RawFixed32(v uint32) {
	w.b = append(w.b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// RawFixed64 writes eight little-endian bytes with no tag.
func (w *Writer) RawFixed64(v uint64) {
	w.b = append(w.b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24),
		byte(v>>32), byte(v>>40), byte(v>>48), byte(v>>56))
}

// Raw appends bytes as they are, for building deliberately odd input in tests.
func (w *Writer) Raw(b []byte) { w.b = append(w.b, b...) }

// RawString appends a string's bytes with no tag or length.
func (w *Writer) RawString(s string) { w.b = append(w.b, s...) }

// Uvarint writes a varint field.
func (w *Writer) Uvarint(num int, v uint64) {
	w.Tag(num, Varint)
	w.RawVarint(v)
}

// Int64 writes an int32, int64 or enum field; negative values take ten bytes,
// as protobuf requires for int32 too.
func (w *Writer) Int64(num int, v int64) { w.Uvarint(num, uint64(v)) }

// Bool writes a bool field.
func (w *Writer) Bool(num int, v bool) {
	var u uint64
	if v {
		u = 1
	}
	w.Uvarint(num, u)
}

// Float32 writes a float field.
func (w *Writer) Float32(num int, v float32) {
	w.Tag(num, Fixed32)
	w.RawFixed32(math.Float32bits(v))
}

// Float64 writes a double field.
func (w *Writer) Float64(num int, v float64) {
	w.Tag(num, Fixed64)
	w.RawFixed64(math.Float64bits(v))
}

// BytesField writes a length-delimited field.
func (w *Writer) BytesField(num int, v []byte) {
	w.Tag(num, Bytes)
	w.RawVarint(uint64(len(v)))
	w.b = append(w.b, v...)
}

// String writes a string field.
func (w *Writer) String(num int, v string) {
	w.Tag(num, Bytes)
	w.RawVarint(uint64(len(v)))
	w.b = append(w.b, v...)
}

// Begin starts a length-delimited field whose body is written next (a nested
// message or a packed list). Pass the result to End when the body is done.
func (w *Writer) Begin(num int) int {
	w.Tag(num, Bytes)
	// One byte covers bodies under 128 bytes, which is most of them; End moves
	// the body only when the length needs more.
	w.b = append(w.b, 0)
	return len(w.b)
}

// End finishes the field started by Begin.
func (w *Writer) End(mark int) {
	n := len(w.b) - mark
	size := SizeVarint(uint64(n))
	if size > 1 {
		for i := 1; i < size; i++ {
			w.b = append(w.b, 0)
		}
		copy(w.b[mark+size-1:], w.b[mark:mark+n])
	}
	AppendVarint(w.b[:mark-1], uint64(n))
}
