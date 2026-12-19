package telemetry

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// This test reads CIG's .proto files and checks every Go field against them:
// field number, label (optional, repeated) and type, and every enum value's
// name. They live outside the repository, in the SDK checkout; set
// SC_TELEMETRY_PROTO to its proto/sc/game/telemetry/v1 folder, or keep it at
// ~/.spoolup-research/sdk/... The test skips when they aren't there.

func protoDir(t *testing.T) string {
	if d := os.Getenv("SC_TELEMETRY_PROTO"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	return filepath.Join(home, ".spoolup-research", "sdk", "crates", "sc-telemetry-proto", "proto", "sc", "game", "telemetry", "v1")
}

type protoField struct {
	label, typ, name string
	num              int
}

type protoEnum struct {
	values map[int]string
}

type protoSchema struct {
	messages map[string][]protoField
	enums    map[string]*protoEnum
}

var (
	reComment = regexp.MustCompile(`//[^\n]*`)
	reOpen    = regexp.MustCompile(`^(message|enum|service)\s+(\w+)\s*\{$`)
	reField   = regexp.MustCompile(`^(optional\s+|repeated\s+)?([\w.]+)\s+(\w+)\s*=\s*(\d+)\s*;$`)
	reValue   = regexp.MustCompile(`^(\w+)\s*=\s*(-?\d+)\s*;$`)
)

func parseProto(t *testing.T, s *protoSchema, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("schema not available: %v", err)
	}
	text := reComment.ReplaceAllString(string(data), "")
	// One statement per line: split after every ; { and }.
	text = strings.NewReplacer(";", ";\n", "{", "{\n", "}", "\n}\n").Replace(text)
	type scope struct{ kind, name string }
	var stack []scope
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := reOpen.FindStringSubmatch(line); m != nil {
			stack = append(stack, scope{m[1], m[2]})
			if m[1] == "enum" {
				s.enums[m[2]] = &protoEnum{values: map[int]string{}}
			}
			if m[1] == "message" {
				if _, ok := s.messages[m[2]]; !ok {
					s.messages[m[2]] = nil
				}
			}
			continue
		}
		if strings.HasSuffix(line, "{") { // an rpc's empty options block
			stack = append(stack, scope{"other", ""})
			continue
		}
		if line == "}" {
			stack = stack[:len(stack)-1]
			continue
		}
		if len(stack) == 0 || strings.HasPrefix(line, "reserved") || strings.HasPrefix(line, "rpc") {
			continue
		}
		top := stack[len(stack)-1]
		switch top.kind {
		case "message":
			m := reField.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("%s: can't read %q", filepath.Base(path), line)
			}
			num, _ := strconv.Atoi(m[4])
			typ := m[2][strings.LastIndex(m[2], ".")+1:]
			s.messages[top.name] = append(s.messages[top.name], protoField{strings.TrimSpace(m[1]), typ, m[3], num})
		case "enum":
			m := reValue.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("%s: can't read %q", filepath.Base(path), line)
			}
			n, _ := strconv.Atoi(m[2])
			s.enums[top.name].values[n] = m[1]
		}
	}
}

// The Go names of messages and enums that aren't simply the proto names.
var goMessages = map[string]any{
	"TelemetryStreamRequest":         StreamRequest{},
	"TelemetryStreamResponse":        Frame{},
	"TriggerGameActionRequest":       TriggerRequest{},
	"TriggerGameActionResponse":      TriggerResponse{},
	"ListTriggerableActionsRequest":  ListActionsRequest{},
	"TriggerableAction":              Action{},
	"ListTriggerableActionsResponse": ListActionsResponse{},
	"Availability":                   Availability{},
	"Gauge":                          Gauge{},
	"VehicleDoorState":               VehicleDoorState{},
	"VehicleFlightSettings":          VehicleFlightSettings{},
	"VehicleFlightState":             VehicleFlightState{},
	"VehicleFlight":                  VehicleFlight{},
	"VehicleFlightInstruments":       VehicleFlightInstruments{},
	"VehicleThrusterBoost":           VehicleThrusterBoost{},
	"VehiclePowerState":              VehiclePowerState{},
	"VehicleAnnunciator":             VehicleAnnunciator{},
	"VehicleShields":                 VehicleShields{},
	"VehicleMasterModeState":         VehicleMasterModeState{},
	"VehicleState":                   VehicleState{},
	"VehicleFrame":                   VehicleFrame{},
	"WeaponsSettings":                WeaponsSettings{},
	"WeaponState":                    WeaponState{},
	"Countermeasures":                Countermeasures{},
	"WeaponsFrame":                   WeaponsFrame{},
	"GameEvent":                      GameEvent{},
	"EventsFrame":                    EventsFrame{},
	"AxisFeedback":                   AxisFeedback{},
	"FeedbackAxes":                   FeedbackAxes{},
	"ForceFeedbackFrame":             ForceFeedbackFrame{},
	"LocationName":                   LocationName{},
	"ActorLocation":                  ActorLocation{},
	"VehicleQuantumTravel":           VehicleQuantumTravel{},
	"ActorVitals":                    ActorVitals{},
	"ActorEnvironment":               ActorEnvironment{},
	"ContractObjective":              ContractObjective{},
	"ContractDetails":                ContractDetails{},
	"ActorContract":                  ActorContract{},
	"ActorState":                     ActorState{},
	"ActorFrame":                     ActorFrame{},
	"TurretFrame":                    TurretFrame{},
	"FrameHeader":                    FrameHeader{},
	"VideoMemory":                    VideoMemory{},
	"NetworkStats":                   NetworkStats{},
	"ServerPerformance":              ServerPerformance{},
	"GameDebugInfo":                  GameDebugInfo{},
	"GameFrame":                      GameFrame{},
}

var goEnums = map[string]any{
	"VehicleComponentDeploymentState": DeploymentState(0),
	"DoorOpenState":                   DoorOpenState(0),
	"DoorLockState":                   DoorLockState(0),
	"VehicleType":                     VehicleType(0),
	"VehicleMasterMode":               MasterMode(0),
	"AnnunciatorState":                AnnunciatorState(0),
	"CountermeasureType":              CountermeasureType(0),
	"GameEventType":                   GameEventType(0),
	"ActorLocomotionState":            LocomotionState(0),
	"ActorCrewRole":                   CrewRole(0),
	"ActorOperatorMode":               OperatorMode(0),
	"QuantumTravelState":              QuantumState(0),
	"GameState":                       GameState(0),
	"TriggerGameActionStatus":         TriggerStatus(0),
}

var protoScalars = map[string]reflect.Kind{
	"float": reflect.Float32, "double": reflect.Float64, "bool": reflect.Bool, "string": reflect.String,
	"int32": reflect.Int32, "int64": reflect.Int64, "uint32": reflect.Uint32, "uint64": reflect.Uint64,
}

func TestSchemaMatchesProto(t *testing.T) {
	dir := protoDir(t)
	s := &protoSchema{messages: map[string][]protoField{}, enums: map[string]*protoEnum{}}
	parseProto(t, s, filepath.Join(dir, "types.proto"))
	parseProto(t, s, filepath.Join(dir, "api.proto"))
	if len(s.messages) < 40 || len(s.enums) < 10 {
		t.Fatalf("read only %d messages and %d enums; is the parser still right?", len(s.messages), len(s.enums))
	}

	for name := range s.messages {
		if _, ok := goMessages[name]; !ok {
			t.Errorf("message %s has no Go type", name)
		}
	}
	for name := range s.enums {
		if _, ok := goEnums[name]; !ok {
			t.Errorf("enum %s has no Go type", name)
		}
	}

	for name, fields := range s.messages {
		goType := reflect.TypeOf(goMessages[name])
		if goType == nil {
			continue
		}
		byNum := map[int]reflect.StructField{}
		for i := 0; i < goType.NumField(); i++ {
			sf := goType.Field(i)
			if tag := sf.Tag.Get("pb"); tag != "" {
				n, _ := strconv.Atoi(tag)
				byNum[n] = sf
			}
		}
		for _, pf := range fields {
			where := fmt.Sprintf("%s.%s (%d)", name, pf.name, pf.num)
			sf, ok := byNum[pf.num]
			if !ok {
				t.Errorf("%s: no Go field", where)
				continue
			}
			delete(byNum, pf.num)
			ft := sf.Type
			_, isEnum := s.enums[pf.typ]
			_, isScalar := protoScalars[pf.typ]
			isMessage := !isEnum && !isScalar
			switch {
			case pf.label == "repeated":
				if ft.Kind() != reflect.Slice {
					t.Errorf("%s: repeated, Go %s is not a slice", where, ft)
					continue
				}
				ft = ft.Elem()
			case pf.label == "optional" || isMessage:
				if ft.Kind() != reflect.Pointer {
					t.Errorf("%s: has presence, Go %s is not a pointer", where, ft)
					continue
				}
				ft = ft.Elem()
			default:
				if ft.Kind() == reflect.Pointer || ft.Kind() == reflect.Slice {
					t.Errorf("%s: plain field, Go %s", where, ft)
					continue
				}
			}
			switch {
			case isScalar:
				if ft.Kind() != protoScalars[pf.typ] || ft.PkgPath() != "" {
					t.Errorf("%s: proto %s, Go %s", where, pf.typ, ft)
				}
			case isEnum:
				if ft != reflect.TypeOf(goEnums[pf.typ]) {
					t.Errorf("%s: proto enum %s, Go %s", where, pf.typ, ft)
				}
			default:
				if ft != reflect.TypeOf(goMessages[pf.typ]) {
					t.Errorf("%s: proto message %s, Go %s", where, pf.typ, ft)
				}
			}
		}
		for n, sf := range byNum {
			t.Errorf("%s.%s: Go field number %d is not in the proto", name, sf.Name, n)
		}
	}

	for name, e := range s.enums {
		goVal, ok := goEnums[name]
		if !ok {
			continue
		}
		for n, protoName := range e.values {
			v := reflect.New(reflect.TypeOf(goVal)).Elem()
			v.SetInt(int64(n))
			str := v.Interface().(fmt.Stringer).String()
			if !strings.HasSuffix(protoName, "_"+str) {
				t.Errorf("%s value %d is %s in the proto, %s in Go", name, n, protoName, str)
			}
		}
	}
}
