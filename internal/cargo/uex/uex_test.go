package uex

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"spoolup/internal/store"
)

// A local fake of the service: no test reaches the real one.
func fake(t *testing.T, calls *atomic.Int32, fail *atomic.Bool) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("auth header %q", r.Header.Get("Authorization"))
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/vehicles"):
			w.Write([]byte(`{"status":"ok","http_code":200,"data":[{"id":1,"name":"C2 Hercules","name_full":"Crusader C2 Hercules Starlifter","company_name":"Crusader Industries","scu":696,"unknown_field":true}]}`))
		case strings.HasSuffix(r.URL.Path, "/terminals"):
			w.Write([]byte(`{"status":"ok","http_code":200,"data":[{"id":7,"name":"Admin - Kestrel Point","code":"KPT","star_system_name":"Stanton","planet_name":"Hurston"}]}`))
		case strings.HasSuffix(r.URL.Path, "/commodities_prices_all"):
			w.Write([]byte(`{"status":"ok","http_code":200,"data":[{"id_commodity":3,"id_terminal":7,"commodity_name":"Agricium","price_buy":25.5,"price_sell":27.1}]}`))
		default:
			w.Write([]byte(`{"status":"requested_resource_not_found","http_code":404}`))
		}
	}))
}

func TestClientCachesLimitsAndTolerates(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	srv := fake(t, &calls, &fail)
	defer srv.Close()
	st, _ := store.Open(store.Options{})
	now := time.Unix(1_800_000_000, 0)
	on := atomic.Bool{}
	c := New(Options{Base: srv.URL + "/2.0", Token: "tok", Cache: st, MinGap: time.Millisecond, Now: func() time.Time { return now },
		Enabled: func() bool { return on.Load() }})
	ctx := context.Background()

	if _, err := c.Vehicles(ctx); !errors.Is(err, ErrOff) || calls.Load() != 0 {
		t.Fatalf("off: %v, %d calls", err, calls.Load())
	}
	on.Store(true)
	vs, err := c.Vehicles(ctx)
	if err != nil || len(vs) != 1 || vs[0].SCU != 696 || vs[0].NameFull == "" {
		t.Fatalf("vehicles %+v %v", vs, err)
	}
	if _, err := c.Vehicles(ctx); err != nil || calls.Load() != 1 {
		t.Fatalf("fresh cache should answer: %d calls", calls.Load())
	}
	ts, _ := c.Terminals(ctx)
	ps, _ := c.Prices(ctx)
	if len(ts) != 1 || ts[0].Code != "KPT" || len(ps) != 1 || ps[0].Sell != 27.1 {
		t.Fatalf("terminals %+v prices %+v", ts, ps)
	}
	// A day later the service is down: the stale copy comes back with the error.
	now = now.Add(25 * time.Hour)
	fail.Store(true)
	vs, err = c.Vehicles(ctx)
	if err == nil || len(vs) != 1 {
		t.Fatalf("down: %+v %v", vs, err)
	}
	before := calls.Load()
	if _, err := c.Vehicles(ctx); !errors.Is(err, ErrBackoff) || calls.Load() != before {
		t.Fatalf("back-off: %v, %d calls", err, calls.Load()-before)
	}
	// After the back-off it tries again and recovers.
	now = now.Add(time.Minute)
	fail.Store(false)
	if vs, err := c.Vehicles(ctx); err != nil || len(vs) != 1 {
		t.Fatalf("recovered: %v", err)
	}
}

func TestNotFoundStatusIsAnError(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	srv := fake(t, &calls, &fail)
	defer srv.Close()
	c := New(Options{Base: srv.URL + "/2.0", Token: "tok", MinGap: time.Millisecond, Enabled: func() bool { return true }})
	var out []Vehicle
	if err := c.get(context.Background(), "nope", "uex-nope.json", &out); err == nil {
		t.Fatal("a not-found envelope was accepted")
	}
}
