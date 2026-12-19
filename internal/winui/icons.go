package winui

import (
	"encoding/json"
	"io/fs"
	"sync"

	spoolup "spoolup"
)

// The window's line icons: SpoolUp's own set (data/icons.json, on a 48 grid)
// where it has the picture, and the Bridge page's few extras (on a 24 grid,
// from deck/bridge/js/dom.js) for the rest.

var bridgeIcons = map[string]string{
	"devices":  `<rect x="2.5" y="4.5" width="12" height="15" rx="2"/><rect x="15.5" y="8.5" width="6" height="11" rx="1.5"/><path d="M7.5 16.5h2"/>`,
	"game":     `<circle cx="12" cy="12" r="6.5"/><path d="M3.2 15.8c-1.4-2.4 2.6-6 8.9-8.2 6.3-2.2 11.4-1.9 11.9.8"/><path d="M20.8 8.4c1.3 2.4-2.7 5.9-8.9 8.1-4.9 1.7-9.1 1.9-10.9.8" opacity=".55"/>`,
	"plugin":   `<path d="M9 3.5h6v3a2 2 0 1 0 4 0h.5a1.5 1.5 0 0 1 1.5 1.5v4h-3a2 2 0 1 0 0 4h3v3.5a1.5 1.5 0 0 1-1.5 1.5H15v-3a2 2 0 1 0-4 0v3H4.5A1.5 1.5 0 0 1 3 19.5V8a1.5 1.5 0 0 1 1.5-1.5H9z"/>`,
	"monitor":  `<rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M9 21h6M12 17v4"/>`,
	"info":     `<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.6v.2"/>`,
	"pencil":   `<path d="M4 20l1-4.5L15.5 5a2 2 0 0 1 2.8 0l.7.7a2 2 0 0 1 0 2.8L8.5 19z"/><path d="M13.5 7l3.5 3.5"/>`,
	"trash":    `<path d="M4 6.5h16M9.5 6.5V4h5v2.5M6.5 6.5l1 13.5h9l1-13.5"/>`,
	"refresh":  `<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4.5V11h-6.5"/>`,
	"copy":     `<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5.5A1.5 1.5 0 0 0 14.5 4h-9A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8"/>`,
	"bulb":     `<path d="M9 18h6M10 21h4"/><path d="M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2V16h5v-.1c0-.8.4-1.5 1-2A6 6 0 0 0 12 3z"/>`,
	"gear":     `<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.6 1.6 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.6 1.6 0 0 0-1.8-.3 1.6 1.6 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.6 1.6 0 0 0-1-1.5 1.6 1.6 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.6 1.6 0 0 0 .3-1.8 1.6 1.6 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.6 1.6 0 0 0 1.5-1 1.6 1.6 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.6 1.6 0 0 0 1.8.3H9a1.6 1.6 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.6 1.6 0 0 0 1 1.5 1.6 1.6 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.6 1.6 0 0 0-.3 1.8V9a1.6 1.6 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.6 1.6 0 0 0-1.5 1z"/>`,
	"shield":   `<path d="M12 3l7.5 3v5.5c0 4.6-3.2 8.3-7.5 9.5-4.3-1.2-7.5-4.9-7.5-9.5V6z"/><path d="M8.5 12l2.5 2.5 4.5-5"/>`,
	"wifi":     `<path d="M2.5 9a14 14 0 0 1 19 0M5.5 12.5a9.5 9.5 0 0 1 13 0M8.6 16a5 5 0 0 1 6.8 0"/><path d="M12 19.5v.2"/>`,
	"keyboard": `<rect x="2.5" y="6" width="19" height="12" rx="2"/><path d="M6 10h.1M9.3 10h.1M12.6 10h.1M15.9 10h.1M18 10h.1M6.5 14h11"/>`,
	"pulse":    `<path d="M2.5 12h4l2.5-6 4 12 2.5-6h6"/>`,
	"external": `<path d="M14 4h6v6M20 4l-9 9"/><path d="M18 14v4.5a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>`,
	"plus":     `<path d="M12 5v14M5 12h14"/>`,
	"radar":    `<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="4.5"/><path d="M12 12l6-6"/>`,
	"github":   `<path d="M9 19c-4.3 1.4-4.3-2.5-6-3m12 5v-3.5c0-1 .1-1.4-.5-2 2.8-.3 5.5-1.4 5.5-6a4.6 4.6 0 0 0-1.3-3.2 4.2 4.2 0 0 0-.1-3.2s-1.1-.3-3.5 1.3a12.3 12.3 0 0 0-6.2 0C6.5 2.8 5.4 3.1 5.4 3.1a4.2 4.2 0 0 0-.1 3.2A4.6 4.6 0 0 0 4 9.5c0 4.6 2.7 5.7 5.5 6-.6.6-.6 1.2-.5 2V21"/>`,
	"doc":      `<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 16h6"/>`,
}

var (
	iconsOnce sync.Once
	iconsMu   sync.Mutex
	iconSrc   map[string]string // data/icons.json
	iconCache = map[string]*iconDef{}
)

// icon returns a parsed icon, nil for an unknown name.
func icon(name string) *iconDef {
	iconsOnce.Do(func() {
		raw, err := fs.ReadFile(spoolup.Data(), "icons.json")
		if err == nil {
			_ = json.Unmarshal(raw, &iconSrc)
		}
	})
	iconsMu.Lock()
	defer iconsMu.Unlock()
	if ic, ok := iconCache[name]; ok {
		return ic
	}
	var ic *iconDef
	if m, ok := bridgeIcons[name]; ok {
		if d, err := parseIcon(m, 24); err == nil {
			ic = &d
		}
	} else if m, ok := iconSrc[name]; ok {
		if d, err := parseIcon(m, 48); err == nil {
			ic = &d
		}
	}
	iconCache[name] = ic
	return ic
}
