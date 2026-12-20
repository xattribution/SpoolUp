package app

import (
	"net/http"
	"testing"

	"spoolup/internal/hangar"
)

// The hangar read's way into the fleet and back out, without the window: a
// read as the window hands it over, the status, the undo route.
func TestHangarReadAndUndo(t *testing.T) {
	c := startCore(t, "")
	if on, n := dig(c.status(), "fleet.on"), dig(c.status(), "fleet.ships"); on != true || n != 0.0 {
		t.Fatalf("fleet at start: on %v, ships %v", on, n)
	}
	if code, _ := c.do(http.MethodPost, "/api/bridge/hangar/undo", nil, nil); code != http.StatusConflict {
		t.Errorf("undo with no read: %d", code)
	}
	// Another site can't open the window.
	if code, _ := c.do(http.MethodPost, "/api/bridge/hangar/open", nil, map[string]string{"Origin": "https://example.com"}); code != http.StatusForbidden {
		t.Errorf("open from another site: %d", code)
	}

	r, raw, err := hangar.ParseRead(`{"v":1,"state":"ok","pages":1,"unsure":0,"ships":[
		{"name":"Cutlass Black","maker":"Drake Interplanetary","custom":""},
		{"name":"C2 Hercules Starlifter","maker":"Crusader Industries","custom":"Iron Duck"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.a.onHangarRead(r, raw) {
		t.Fatal("the window wasn't told to close")
	}
	st := c.waitStatus("two ships", func(m map[string]any) bool { return dig(m, "fleet.ships") == 2.0 })
	if dig(st, "fleet.last.added") != 2.0 || dig(st, "fleet.last.src") == nil {
		t.Fatalf("last read: %v", dig(st, "fleet.last"))
	}

	// A read with no ships leaves the fleet and the undo as they were.
	empty, rawEmpty, _ := hangar.ParseRead(`{"v":1,"state":"ok","ships":[]}`)
	c.a.onHangarRead(empty, rawEmpty)
	st = c.waitStatus("no ships found", func(m map[string]any) bool { return dig(m, "fleet.last.err") == "noships" })
	if dig(st, "fleet.ships") != 2.0 || dig(st, "fleet.last.src") == nil {
		t.Fatalf("after a read with no ships: %v", dig(st, "fleet"))
	}

	if code, m := c.do(http.MethodPost, "/api/bridge/hangar/undo", nil, nil); code != http.StatusOK {
		t.Fatalf("undo: %d %v", code, m)
	}
	c.waitStatus("the read undone", func(m map[string]any) bool {
		return dig(m, "fleet.ships") == 0.0 && dig(m, "fleet.last.src") == nil
	})
}
