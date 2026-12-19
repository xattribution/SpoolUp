//go:build !nolights

package main

import (
	"context"

	"spoolup/internal/app"
	"spoolup/internal/lights"
)

// The lighting outputs, adapted to app.Lights. The two packages keep their
// own types (neither imports the other); they have the same fields, so the
// adapter only converts. Build with -tags nolights to leave lighting out.

func newLights(dataDir string, logf func(string, ...any)) app.Lights {
	return lightsAdapter{lights.New(lights.Options{Dir: dataDir, Logf: logf})}
}

type lightsAdapter struct{ m *lights.Manager }

func (l lightsAdapter) Status() app.LightsStatus {
	st := l.m.Status()
	out := app.LightsStatus{Mode: st.Mode, Outputs: make([]app.LightOutput, len(st.Outputs))}
	for i, o := range st.Outputs {
		out.Outputs[i] = app.LightOutput(o)
	}
	return out
}

func (l lightsAdapter) Discover(ctx context.Context) ([]app.LightFound, error) {
	found, err := l.m.Discover(ctx)
	out := make([]app.LightFound, len(found))
	for i, f := range found {
		out[i] = app.LightFound(f)
	}
	return out, err
}

func (l lightsAdapter) Save(o app.LightConfig) (string, error)       { return l.m.Save(lights.Config(o)) }
func (l lightsAdapter) Remove(id string) error                       { return l.m.Remove(id) }
func (l lightsAdapter) Test(ctx context.Context, id, s string) error { return l.m.Test(ctx, id, s) }
func (l lightsAdapter) Apply(sig app.LightSignal)                    { l.m.Apply(lights.Signal(sig)) }
func (l lightsAdapter) Close()                                       { l.m.Close() }
