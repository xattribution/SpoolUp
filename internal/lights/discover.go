package lights

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"
)

const discoverBudget = 2500 * time.Millisecond

// Where the PC-local services listen; tests point them at fakes.
var (
	chromaLocal  = Config{Host: "localhost", Port: 54235}
	openrgbLocal = Config{Host: "localhost", Port: 6742}
)

func defaultSources() []func(context.Context) ([]Found, error) {
	return []func(context.Context) ([]Found, error){
		discoverWLED, discoverHue, discoverGovee, discoverChroma, discoverOpenRGB,
	}
}

func discoverWLED(ctx context.Context) ([]Found, error) {
	hits, err := mdnsBrowse(ctx, "_wled._tcp.local", 1500*time.Millisecond)
	if err != nil {
		return nil, err
	}
	c := newHTTPClient(800 * time.Millisecond)
	defer closeIdle(c)
	out := make([]Found, len(hits))
	var wg sync.WaitGroup
	for i, h := range hits {
		port := h.port
		if port == 0 {
			port = 80
		}
		out[i] = Found{Kind: "wled", Name: h.instance, Host: h.ip.String(), Port: port}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if name, ok := wledName(ctx, c, hostPort(out[i].Host, out[i].Port, 80)); ok && name != "" {
				out[i].Name = name
			}
		}(i)
	}
	wg.Wait()
	return out, nil
}

func discoverHue(ctx context.Context) ([]Found, error) {
	hits, err := mdnsBrowse(ctx, "_hue._tcp.local", 1800*time.Millisecond)
	if err != nil {
		return nil, err
	}
	var out []Found
	for _, h := range hits {
		port := h.port
		if port == 0 {
			port = 443
		}
		out = append(out, Found{Kind: "hue", Name: h.instance, Host: h.ip.String(), Port: port})
	}
	return out, nil
}

func discoverGovee(ctx context.Context) ([]Found, error) {
	return goveeScan(ctx, 1800*time.Millisecond)
}

func discoverChroma(ctx context.Context) ([]Found, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ch := newChroma(chromaLocal)
	defer ch.Close()
	if err := ch.Probe(ctx); err != nil {
		return nil, nil // no Synapse is the usual case, not an error
	}
	return []Found{{Kind: "chroma", Name: "Razer Chroma", Host: chromaLocal.Host, Port: chromaLocal.Port}}, nil
}

func discoverOpenRGB(ctx context.Context) ([]Found, error) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	o := newOpenRGB(openrgbLocal)
	c, br, _, err := o.dial(ctx)
	if err != nil {
		return nil, nil
	}
	defer c.Close()
	name := "OpenRGB"
	if n, err := o.count(c, br); err == nil {
		name += " (" + strconv.Itoa(int(n)) + " devices)"
	} else if !errors.Is(err, errOpenRGBDown) {
		return nil, nil
	}
	return []Found{{Kind: "openrgb", Name: name, Host: openrgbLocal.Host, Port: openrgbLocal.Port}}, nil
}
