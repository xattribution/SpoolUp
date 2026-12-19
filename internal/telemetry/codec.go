package telemetry

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"sync"

	"spoolup/internal/pb"
)

// The codec walks the `pb` struct tags of the message types once per type and
// keeps the result as a plan, so the field numbers live in exactly one place
// (next to the fields) and encode and decode can't disagree about them.
//
// Decoding reuses whatever the destination already holds: a sub-message that
// was present last frame keeps its allocation, slices keep their capacity, and
// a string is only replaced when its bytes changed. At 20 frames a second that
// makes a steady stream decode without allocating.

type kind uint8

const (
	kBool kind = iota
	kInt32
	kInt64
	kUint32
	kUint64
	kFloat32
	kFloat64
	kString
	kMessage
)

func (k kind) wire() pb.WireType {
	switch k {
	case kFloat32:
		return pb.Fixed32
	case kFloat64:
		return pb.Fixed64
	case kString, kMessage:
		return pb.Bytes
	}
	return pb.Varint
}

type field struct {
	num   int
	index int
	kind  kind
	ptr   bool         // pointer: a sub-message, or an optional scalar
	rep   bool         // slice: a repeated field
	elem  reflect.Type // what a pointer points to, or a slice holds
	msg   *plan        // for kMessage
}

type plan struct {
	name   string
	fields []field // sorted by number, which is also encoding order
	byNum  []int8  // field number -> index in fields, or -1
}

var plans sync.Map // reflect.Type -> *plan

func planOf(t reflect.Type) *plan {
	if p, ok := plans.Load(t); ok {
		return p.(*plan)
	}
	p := buildPlan(t)
	actual, _ := plans.LoadOrStore(t, p)
	return actual.(*plan)
}

func scalarKind(t reflect.Type) (kind, bool) {
	switch t.Kind() {
	case reflect.Bool:
		return kBool, true
	case reflect.Int32:
		return kInt32, true
	case reflect.Int64:
		return kInt64, true
	case reflect.Uint32:
		return kUint32, true
	case reflect.Uint64:
		return kUint64, true
	case reflect.Float32:
		return kFloat32, true
	case reflect.Float64:
		return kFloat64, true
	case reflect.String:
		return kString, true
	}
	return 0, false
}

// buildPlan panics on a struct it can't encode: that is a mistake in this
// package's types, caught by the tests, never something input can cause.
func buildPlan(t reflect.Type) *plan {
	if t.Kind() != reflect.Struct {
		panic("telemetry: not a message struct: " + t.String())
	}
	p := &plan{name: t.Name()}
	maxNum := 0
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		tag := sf.Tag.Get("pb")
		if tag == "" {
			continue
		}
		num, err := strconv.Atoi(tag)
		if err != nil || num <= 0 || num > 127 {
			panic(fmt.Sprintf("telemetry: %s.%s: bad pb tag %q", t.Name(), sf.Name, tag))
		}
		f := field{num: num, index: i}
		ft := sf.Type
		switch ft.Kind() {
		case reflect.Pointer:
			f.ptr = true
			f.elem = ft.Elem()
		case reflect.Slice:
			f.rep = true
			f.elem = ft.Elem()
		default:
			f.elem = ft
		}
		if k, ok := scalarKind(f.elem); ok {
			if f.rep && k == kString {
				panic("telemetry: repeated strings are not supported: " + t.Name() + "." + sf.Name)
			}
			f.kind = k
		} else if f.elem.Kind() == reflect.Struct && (f.ptr || f.rep) {
			f.kind = kMessage
			f.msg = planOf(f.elem)
		} else {
			panic(fmt.Sprintf("telemetry: %s.%s: unsupported type %s", t.Name(), sf.Name, ft))
		}
		p.fields = append(p.fields, f)
		if num > maxNum {
			maxNum = num
		}
	}
	if len(p.fields) > 64 {
		panic("telemetry: more than 64 fields in " + t.Name())
	}
	sort.Slice(p.fields, func(a, b int) bool { return p.fields[a].num < p.fields[b].num })
	p.byNum = make([]int8, maxNum+1)
	for i := range p.byNum {
		p.byNum[i] = -1
	}
	for i, f := range p.fields {
		if p.byNum[f.num] != -1 {
			panic(fmt.Sprintf("telemetry: %s: field number %d used twice", t.Name(), f.num))
		}
		p.byNum[f.num] = int8(i)
	}
	return p
}

func messageValue(m any) (reflect.Value, *plan) {
	v := reflect.ValueOf(m)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		panic(fmt.Sprintf("telemetry: need a non-nil pointer to a message, got %T", m))
	}
	return v.Elem(), planOf(v.Elem().Type())
}

// Unmarshal decodes b into the message m points to, replacing every field:
// fields absent from b end up nil, empty or zero. Storage already in m is
// reused, so pointers and slices taken from m before the call may change.
// Unknown fields are skipped; corrupt input returns an error and leaves m
// partly updated.
func Unmarshal(b []byte, m any) error {
	v, p := messageValue(m)
	return decode(p, v, b, false)
}

// Marshal encodes the message m points to.
func Marshal(m any) []byte {
	var w pb.Writer
	MarshalTo(&w, m)
	return w.Bytes()
}

// MarshalTo appends the encoding of the message m points to.
func MarshalTo(w *pb.Writer, m any) {
	v, p := messageValue(m)
	encode(p, v, w)
}

// Unmarshal decodes one TelemetryStreamResponse into f, reusing f's storage.
func (f *Frame) Unmarshal(b []byte) error {
	return decode(planOf(frameType), reflect.ValueOf(f).Elem(), b, false)
}

// Marshal encodes f as a TelemetryStreamResponse.
func (f *Frame) Marshal() []byte { return Marshal(f) }

// Clone returns a deep copy of f that shares nothing with it, for keeping a
// frame past an OnFrame call.
func (f *Frame) Clone() *Frame {
	c := new(Frame)
	if err := c.Unmarshal(f.Marshal()); err != nil {
		panic("telemetry: a frame did not survive its own encoding: " + err.Error())
	}
	return c
}

var frameType = reflect.TypeOf(Frame{})

// decode fills v from b. With merge set, v already holds an earlier occurrence
// of the same field in this message, and protobuf says the two merge: fields
// absent from b keep their values and lists grow.
func decode(p *plan, v reflect.Value, b []byte, merge bool) error {
	var seen uint64
	r := pb.NewReader(b)
	for !r.Done() {
		num, wt, err := r.Next()
		if err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
		if num >= len(p.byNum) || p.byNum[num] < 0 {
			if err := r.Skip(num, wt); err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
			continue
		}
		i := int(p.byNum[num])
		f := &p.fields[i]
		want := f.kind.wire()
		packed := f.rep && f.kind != kMessage && wt == pb.Bytes
		if wt != want && !packed {
			// A field whose type changed in a later schema is treated as
			// unknown instead of failing the whole frame.
			if err := r.Skip(num, wt); err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
			continue
		}
		fv := v.Field(f.index)
		first := seen&(1<<i) == 0
		seen |= 1 << i

		switch {
		case f.kind == kMessage && f.rep:
			body, err := r.Bytes()
			if err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
			if first && !merge {
				fv.SetLen(0)
			}
			n := fv.Len()
			if n < fv.Cap() {
				fv.SetLen(n + 1)
			} else {
				fv.Set(reflect.Append(fv, reflect.Zero(f.elem)))
			}
			if err := decode(f.msg, fv.Index(n), body, false); err != nil {
				return fmt.Errorf("%s.%w", p.name, err)
			}
		case f.kind == kMessage:
			body, err := r.Bytes()
			if err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
			if fv.IsNil() {
				fv.Set(reflect.New(f.elem))
			}
			if err := decode(f.msg, fv.Elem(), body, merge || !first); err != nil {
				return fmt.Errorf("%s.%w", p.name, err)
			}
		case f.rep:
			if first && !merge {
				fv.SetLen(0)
			}
			if packed {
				body, err := r.Bytes()
				if err != nil {
					return fmt.Errorf("%s: field %d: %w", p.name, num, err)
				}
				pr := pb.NewReader(body)
				for !pr.Done() {
					if err := appendScalar(&pr, f, fv); err != nil {
						return fmt.Errorf("%s: field %d: %w", p.name, num, err)
					}
				}
			} else if err := appendScalar(&r, f, fv); err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
		default:
			target := fv
			if f.ptr {
				if fv.IsNil() {
					fv.Set(reflect.New(f.elem))
				}
				target = fv.Elem()
			}
			if err := readScalar(&r, f.kind, target); err != nil {
				return fmt.Errorf("%s: field %d: %w", p.name, num, err)
			}
		}
	}
	if merge {
		return nil
	}
	for i := range p.fields {
		if seen&(1<<i) == 0 {
			clearField(&p.fields[i], v.Field(p.fields[i].index))
		}
	}
	return nil
}

func appendScalar(r *pb.Reader, f *field, fv reflect.Value) error {
	n := fv.Len()
	if n < fv.Cap() {
		fv.SetLen(n + 1)
	} else {
		fv.Set(reflect.Append(fv, reflect.Zero(f.elem)))
	}
	return readScalar(r, f.kind, fv.Index(n))
}

func readScalar(r *pb.Reader, k kind, v reflect.Value) error {
	switch k {
	case kFloat32:
		x, err := r.Fixed32()
		if err != nil {
			return err
		}
		v.SetFloat(float64(math.Float32frombits(x)))
	case kFloat64:
		x, err := r.Fixed64()
		if err != nil {
			return err
		}
		v.SetFloat(math.Float64frombits(x))
	case kString:
		b, err := r.Bytes()
		if err != nil {
			return err
		}
		// Comparing first keeps an unchanged string from allocating.
		if v.String() != string(b) {
			v.SetString(string(b))
		}
	default:
		x, err := r.Varint()
		if err != nil {
			return err
		}
		switch k {
		case kBool:
			v.SetBool(x != 0)
		case kInt32:
			v.SetInt(int64(int32(x)))
		case kInt64:
			v.SetInt(int64(x))
		case kUint32:
			v.SetUint(uint64(uint32(x)))
		case kUint64:
			v.SetUint(x)
		}
	}
	return nil
}

func clearField(f *field, v reflect.Value) {
	switch {
	case f.ptr:
		if !v.IsNil() {
			v.Set(reflect.Zero(v.Type()))
		}
	case f.rep:
		v.SetLen(0)
	default:
		if !v.IsZero() {
			v.Set(reflect.Zero(v.Type()))
		}
	}
}

func encode(p *plan, v reflect.Value, w *pb.Writer) {
	for i := range p.fields {
		f := &p.fields[i]
		fv := v.Field(f.index)
		switch {
		case f.kind == kMessage && f.rep:
			for j := 0; j < fv.Len(); j++ {
				m := w.Begin(f.num)
				encode(f.msg, fv.Index(j), w)
				w.End(m)
			}
		case f.kind == kMessage:
			if !fv.IsNil() {
				m := w.Begin(f.num)
				encode(f.msg, fv.Elem(), w)
				w.End(m)
			}
		case f.rep:
			if fv.Len() == 0 {
				continue
			}
			m := w.Begin(f.num)
			for j := 0; j < fv.Len(); j++ {
				writeRaw(w, f.kind, fv.Index(j))
			}
			w.End(m)
		case f.ptr:
			if !fv.IsNil() {
				w.Tag(f.num, f.kind.wire())
				writeRaw(w, f.kind, fv.Elem())
			}
		default:
			if !fv.IsZero() {
				w.Tag(f.num, f.kind.wire())
				writeRaw(w, f.kind, fv)
			}
		}
	}
}

func writeRaw(w *pb.Writer, k kind, v reflect.Value) {
	switch k {
	case kBool:
		if v.Bool() {
			w.RawVarint(1)
		} else {
			w.RawVarint(0)
		}
	case kInt32, kInt64:
		w.RawVarint(uint64(v.Int()))
	case kUint32, kUint64:
		w.RawVarint(v.Uint())
	case kFloat32:
		w.RawFixed32(math.Float32bits(float32(v.Float())))
	case kFloat64:
		w.RawFixed64(math.Float64bits(v.Float()))
	case kString:
		s := v.String()
		w.RawVarint(uint64(len(s)))
		w.RawString(s)
	}
}
