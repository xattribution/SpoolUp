//go:build nolights

package main

import "spoolup/internal/app"

// Built with -tags nolights: no lighting outputs; the Bridge says lighting
// isn't available.
func newLights(string, func(string, ...any)) app.Lights { return nil }
