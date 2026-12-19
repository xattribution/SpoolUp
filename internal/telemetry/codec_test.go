package telemetry

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"

	"spoolup/internal/pb"
)

// fill sets every field of v, recursively, to a distinct non-zero value, with
// two entries in every list, so a round trip exercises every field number.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n))
	case reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(*n))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	case reflect.String:
		v.SetString("s" + string(rune('A'+*n%26)) + string(rune('a'+*n%7)))
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		fill(v.Index(0), n)
		fill(v.Index(1), n)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).Tag.Get("pb") != "" {
				fill(v.Field(i), n)
			}
		}
	}
}

func fullFrame() *Frame {
	f := new(Frame)
	n := 0
	fill(reflect.ValueOf(f).Elem(), &n)
	return f
}

func TestRoundTripEveryMessage(t *testing.T) {
	for _, m := range []any{
		&Frame{}, &StreamRequest{}, &ListActionsRequest{}, &TriggerRequest{}, &TriggerResponse{},
		&ListActionsResponse{}, &Action{},
	} {
		n := 0
		fill(reflect.ValueOf(m).Elem(), &n)
		b := Marshal(m)
		got := reflect.New(reflect.TypeOf(m).Elem()).Interface()
		if err := Unmarshal(b, got); err != nil {
			t.Fatalf("%T: %v", m, err)
		}
		if !reflect.DeepEqual(m, got) {
			t.Errorf("%T did not survive a round trip", m)
		}
	}
}

func TestDecodeReplacesEverything(t *testing.T) {
	full := fullFrame()
	// A small frame decoded into a full one must leave nothing behind.
	seq := uint64(7)
	small := &Frame{Header: &FrameHeader{Sequence: seq}, Game: &GameFrame{State: InGame}}
	dst := fullFrame()
	if err := dst.Unmarshal(small.Marshal()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dst, small) {
		t.Fatalf("stale fields survived: %+v", dst)
	}
	// And the full one decoded back into it restores everything.
	if err := dst.Unmarshal(full.Marshal()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dst, full) {
		t.Fatal("full frame differs after reuse")
	}
	// Shorter lists after longer ones.
	dst.Weapons.Weapons = append(dst.Weapons.Weapons, WeaponState{Name: "extra"})
	if err := dst.Unmarshal(full.Marshal()); err != nil {
		t.Fatal(err)
	}
	if len(dst.Weapons.Weapons) != 2 {
		t.Fatalf("weapons list has %d entries", len(dst.Weapons.Weapons))
	}
}

func TestPresenceDiffersFromZero(t *testing.T) {
	zero := float32(0)
	gear := Retracted
	f := &Frame{Vehicle: &VehicleFrame{State: &VehicleState{
		Health: &zero,
		Flight: &VehicleFlight{State: &VehicleFlightState{Gear: &gear}, Instruments: &VehicleFlightInstruments{Altitude: &zero}},
	}}}
	var got Frame
	if err := got.Unmarshal(f.Marshal()); err != nil {
		t.Fatal(err)
	}
	vs := got.Vehicle.State
	if vs.Health == nil || *vs.Health != 0 {
		t.Fatal("an optional zero must stay present")
	}
	if vs.Flight.Instruments.Altitude == nil || vs.Flight.Instruments.QuantumFuel != nil {
		t.Fatal("altitude present, quantum fuel absent")
	}
	if vs.Flight.State.VTOL != nil || *vs.Flight.State.Gear != Retracted {
		t.Fatal("gear present, VTOL absent")
	}
	if vs.Shields != nil || got.Actor != nil {
		t.Fatal("absent messages must be nil")
	}
}

func TestKnownWireBytes(t *testing.T) {
	// Hand-assembled from the schema: header{sequence=150} game{state=IN_GAME, game_mode="SC_Default"}.
	b := []byte{
		0x0a, 0x03, 0x08, 0x96, 0x01, // field 1 (header), sequence 150
		0x4a, 0x0e, 0x08, 0x03, 0x1a, 0x0a, 'S', 'C', '_', 'D', 'e', 'f', 'a', 'u', 'l', 't', // field 9 (game)
	}
	var f Frame
	if err := f.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	if f.Header.Sequence != 150 || f.Game.State != InGame || f.Game.GameMode != "SC_Default" {
		t.Fatalf("%+v %+v", f.Header, f.Game)
	}
	if !bytes.Equal(f.Marshal(), b) {
		t.Fatalf("re-encoded as % x", f.Marshal())
	}
}

func TestUnknownFieldsAreSkipped(t *testing.T) {
	var w pb.Writer
	w.Uvarint(2, 5)        // reserved in TelemetryStreamResponse
	w.String(99, "future") // unknown
	w.Float64(100, 1)      // unknown fixed64
	w.Tag(101, pb.StartGroup)
	w.Uvarint(1, 1)
	w.Tag(101, pb.EndGroup)
	m := w.Begin(9)
	w.Uvarint(1, 3)
	w.Uvarint(4, 1) // reserved in GameFrame
	w.End(m)
	w.Float32(1, 1) // header with the wrong wire type: treated as unknown

	var f Frame
	if err := f.Unmarshal(w.Bytes()); err != nil {
		t.Fatal(err)
	}
	if f.Game == nil || f.Game.State != InGame || f.Header != nil {
		t.Fatalf("%+v", f)
	}
}

func TestUnknownEnumValuesSurvive(t *testing.T) {
	f := &Frame{Game: &GameFrame{State: GameState(42)}, Events: &EventsFrame{Events: []GameEvent{{Type: GameEventType(-3)}}}}
	var got Frame
	if err := got.Unmarshal(f.Marshal()); err != nil {
		t.Fatal(err)
	}
	if got.Game.State != 42 || got.Game.State.String() != "GameState(42)" {
		t.Fatal(got.Game.State)
	}
	if got.Events.Events[0].Type != -3 {
		t.Fatal(got.Events.Events[0].Type)
	}
}

func TestShieldFacesPackedOrNot(t *testing.T) {
	var w pb.Writer
	w.Float32(1, 0.5)
	w.Float32(2, 0.25) // unpacked
	n := w.Begin(2)    // packed
	w.RawFixed32(0x3f800000)
	w.RawFixed32(0)
	w.End(n)
	var s VehicleShields
	if err := Unmarshal(w.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s.Faces, []float32{0.25, 1, 0}) {
		t.Fatal(s.Faces)
	}
}

func TestCorruptFramesNeverPanic(t *testing.T) {
	valid := fullFrame().Marshal()
	var f Frame
	for i := 0; i < len(valid); i++ {
		_ = f.Unmarshal(valid[:i])
	}
	for i := range valid {
		for _, x := range []byte{0x00, 0x07, 0x7f, 0x80, 0xff} {
			c := append([]byte(nil), valid...)
			c[i] = x
			_ = f.Unmarshal(c)
		}
	}
	rng := rand.New(rand.NewSource(2))
	for i := 0; i < 5000; i++ {
		c := append([]byte(nil), valid...)
		for j := 0; j < 4; j++ {
			c[rng.Intn(len(c))] = byte(rng.Intn(256))
		}
		_ = f.Unmarshal(c)
		b := make([]byte, rng.Intn(100))
		rng.Read(b)
		_ = f.Unmarshal(b)
	}
	// The frame is still usable after all that.
	if err := f.Unmarshal(valid); err != nil || !reflect.DeepEqual(&f, fullFrame()) {
		t.Fatal("a valid frame after corrupt ones decoded wrong", err)
	}
}

func FuzzFrame(f *testing.F) {
	f.Add(fullFrame().Marshal())
	f.Fuzz(func(t *testing.T, b []byte) {
		var fr Frame
		if fr.Unmarshal(b) == nil {
			// Whatever decodes must re-encode stably (DeepEqual would trip
			// over NaN and nil-versus-empty lists, which mean the same here).
			once := fr.Marshal()
			var again Frame
			if err := again.Unmarshal(once); err != nil || !bytes.Equal(again.Marshal(), once) {
				t.Fatalf("unstable: %v", err)
			}
		}
	})
}

func TestSteadyDecodeDoesNotAllocate(t *testing.T) {
	b := fullFrame().Marshal()
	var f Frame
	if err := f.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
	allocs := testing.AllocsPerRun(200, func() {
		if err := f.Unmarshal(b); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Fatalf("%.1f allocations per frame", allocs)
	}
}

func TestClone(t *testing.T) {
	f := fullFrame()
	c := f.Clone()
	if !reflect.DeepEqual(f, c) {
		t.Fatal("clone differs")
	}
	c.Vehicle.State.Name = "changed"
	c.Vehicle.State.Shields.Faces[0] = -1
	if f.Vehicle.State.Name == "changed" || f.Vehicle.State.Shields.Faces[0] == -1 {
		t.Fatal("clone shares storage")
	}
}

func TestAvailabilityTri(t *testing.T) {
	var none *Availability
	for _, c := range []struct {
		a    *Availability
		want int
	}{{none, -1}, {&Availability{}, -1}, {&Availability{Enabled: true}, 0}, {&Availability{Enabled: true, Active: true}, 1}} {
		if got := c.a.Tri(); got != c.want {
			t.Errorf("%+v: %d", c.a, got)
		}
	}
}

func BenchmarkDecodeFrame(b *testing.B) {
	data := fullFrame().Marshal()
	var f Frame
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := f.Unmarshal(data); err != nil {
			b.Fatal(err)
		}
	}
}

func TestRepeatedSubMessagesMerge(t *testing.T) {
	// Protobuf merges two occurrences of a message field: here the vehicle
	// arrives in two pieces, and the events list in two.
	a := (&Frame{Vehicle: &VehicleFrame{State: &VehicleState{Name: "Cutlass", Lights: true}},
		Events: &EventsFrame{Events: []GameEvent{{Type: EventSpawn}}}}).Marshal()
	b := (&Frame{Vehicle: &VehicleFrame{State: &VehicleState{ClassName: "DRAK_Cutlass_Black"}},
		Events: &EventsFrame{Events: []GameEvent{{Type: EventDead}}}}).Marshal()
	f := fullFrame() // old contents must not leak into the merge
	if err := f.Unmarshal(append(a, b...)); err != nil {
		t.Fatal(err)
	}
	vs := f.Vehicle.State
	if vs.Name != "Cutlass" || !vs.Lights || vs.ClassName != "DRAK_Cutlass_Black" || vs.Shields != nil || f.Actor != nil {
		t.Fatalf("merged vehicle %+v", vs)
	}
	if len(f.Events.Events) != 2 || f.Events.Events[1].Type != EventDead {
		t.Fatalf("merged events %+v", f.Events.Events)
	}
}
