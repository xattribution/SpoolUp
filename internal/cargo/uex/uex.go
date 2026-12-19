// Package uex reads community trade data from UEX (uexcorp.space, API 2.0):
// terminals, commodity prices and vehicles' cargo capacity. It is optional
// and off by default; SpoolUp makes no call to it unless the player turns
// it on.
//
// UNVERIFIED: written against the API 2.0 as documented when this was
// written (the "status/http_code/data" envelope, the endpoint and field
// names below), and tested only against a local fake. It has not been run
// against the live service; field names that differ there leave values
// empty rather than failing.
package uex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultBase is the API's address.
const DefaultBase = "https://api.uexcorp.space/2.0/"

// Vehicle is a ship with its cargo capacity.
type Vehicle struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	NameFull string `json:"name_full"`
	Slug     string `json:"slug"`
	Company  string `json:"company_name"`
	SCU      int    `json:"scu"`
}

// Terminal is a trade terminal at a place.
type Terminal struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Nickname string `json:"nickname"`
	Code     string `json:"code"`
	Type     string `json:"type"`
	System   string `json:"star_system_name"`
	Planet   string `json:"planet_name"`
	Moon     string `json:"moon_name"`
	Station  string `json:"space_station_name"`
	Outpost  string `json:"outpost_name"`
	City     string `json:"city_name"`
}

// Price is one commodity at one terminal.
type Price struct {
	CommodityID int     `json:"id_commodity"`
	TerminalID  int     `json:"id_terminal"`
	Commodity   string  `json:"commodity_name"`
	Terminal    string  `json:"terminal_name"`
	Buy         float64 `json:"price_buy"`
	Sell        float64 `json:"price_sell"`
	SCUBuy      float64 `json:"scu_buy"`
	SCUSell     float64 `json:"scu_sell_stock"`
	Modified    int64   `json:"date_modified"`
}

// Source is what the rest of SpoolUp uses, so tests and a disabled setting
// can stand in for the service.
type Source interface {
	Vehicles(ctx context.Context) ([]Vehicle, error)
	Terminals(ctx context.Context) ([]Terminal, error)
	Prices(ctx context.Context) ([]Price, error)
}

// Cache keeps fetched bodies (the store's blobs satisfy it).
type Cache interface {
	GetBlob(name string) ([]byte, time.Time, bool)
	PutBlob(name string, data []byte) error
}

// Options configure a Client.
type Options struct {
	Base   string // DefaultBase when ""
	Token  string // the player's own UEX app token, sent as a Bearer token when set
	HTTP   *http.Client
	Cache  Cache
	TTL    time.Duration // how long a fetched list is fresh: 24 h when 0
	MinGap time.Duration // the least time between two calls: 2 s when 0
	Now    func() time.Time
	// Enabled is asked before every call: off, nothing goes out.
	Enabled func() bool
}

var (
	ErrOff     = errors.New("uex: community data is off")
	ErrBackoff = errors.New("uex: waiting after failures")
)

// Client fetches with a cache, a rate limit and back-off after failures. A
// failure with a cached copy returns the copy (stale) and the error.
type Client struct {
	o        Options
	mu       sync.Mutex
	last     time.Time
	fails    int
	nextTry  time.Time
	inflight sync.Mutex // one call at a time
}

// New makes a client.
func New(o Options) *Client {
	if o.Base == "" {
		o.Base = DefaultBase
	}
	if !strings.HasSuffix(o.Base, "/") {
		o.Base += "/"
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 15 * time.Second}
	}
	if o.TTL == 0 {
		o.TTL = 24 * time.Hour
	}
	if o.MinGap == 0 {
		o.MinGap = 2 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Enabled == nil {
		o.Enabled = func() bool { return false }
	}
	return &Client{o: o}
}

func (c *Client) Vehicles(ctx context.Context) ([]Vehicle, error) {
	var out []Vehicle
	err := c.get(ctx, "vehicles", "uex-vehicles.json", &out)
	return out, err
}

func (c *Client) Terminals(ctx context.Context) ([]Terminal, error) {
	var out []Terminal
	err := c.get(ctx, "terminals", "uex-terminals.json", &out)
	return out, err
}

func (c *Client) Prices(ctx context.Context) ([]Price, error) {
	var out []Price
	err := c.get(ctx, "commodities_prices_all", "uex-prices.json", &out)
	return out, err
}

const maxBody = 16 << 20

type envelope struct {
	Status   string          `json:"status"`
	HTTPCode int             `json:"http_code"`
	Message  string          `json:"message"`
	Data     json.RawMessage `json:"data"`
}

// get returns path's data: the cache while it is fresh, else the service,
// else (on failure) the stale cache with the error.
func (c *Client) get(ctx context.Context, path, blob string, out any) error {
	cached, at, have := c.cached(blob)
	now := c.o.Now()
	if have && now.Sub(at) < c.o.TTL {
		return json.Unmarshal(cached, out)
	}
	if !c.o.Enabled() {
		if have {
			_ = json.Unmarshal(cached, out)
		}
		return ErrOff
	}
	c.inflight.Lock()
	defer c.inflight.Unlock()
	c.mu.Lock()
	if now.Before(c.nextTry) {
		c.mu.Unlock()
		if have {
			_ = json.Unmarshal(cached, out)
		}
		return ErrBackoff
	}
	wait := c.o.MinGap - now.Sub(c.last)
	c.mu.Unlock()
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	data, err := c.fetch(ctx, path)
	c.mu.Lock()
	c.last = c.o.Now()
	if err != nil {
		c.fails++
		back := time.Duration(math.Min(3600, 30*math.Pow(2, float64(c.fails-1)))) * time.Second
		c.nextTry = c.last.Add(back)
		c.mu.Unlock()
		if have {
			_ = json.Unmarshal(cached, out)
		}
		return err
	}
	c.fails, c.nextTry = 0, time.Time{}
	c.mu.Unlock()
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("uex %s: %w", path, err)
	}
	if c.o.Cache != nil {
		// The fetch time goes inside: a file's own time is the disk's clock,
		// and freshness is judged by this client's.
		wrapped, _ := json.Marshal(cachedBody{At: c.o.Now().UnixMilli(), Data: data})
		_ = c.o.Cache.PutBlob(blob, wrapped)
	}
	return nil
}

type cachedBody struct {
	At   int64           `json:"at"`
	Data json.RawMessage `json:"data"`
}

func (c *Client) cached(blob string) ([]byte, time.Time, bool) {
	if c.o.Cache == nil {
		return nil, time.Time{}, false
	}
	raw, _, ok := c.o.Cache.GetBlob(blob)
	if !ok {
		return nil, time.Time{}, false
	}
	var cb cachedBody
	if json.Unmarshal(raw, &cb) != nil || len(cb.Data) == 0 {
		return nil, time.Time{}, false
	}
	return cb.Data, time.UnixMilli(cb.At), true
}

func (c *Client) fetch(ctx context.Context, path string) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.o.Base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SpoolUp")
	if c.o.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.o.Token)
	}
	resp, err := c.o.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("uex %s: %w", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("uex %s: %w", path, err)
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("uex %s: answer too large", path)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("uex %s: HTTP %d", path, resp.StatusCode)
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("uex %s: %w", path, err)
	}
	if env.Status != "ok" {
		return nil, fmt.Errorf("uex %s: %s %s", path, env.Status, env.Message)
	}
	if len(env.Data) == 0 {
		return json.RawMessage("[]"), nil
	}
	return env.Data, nil
}
