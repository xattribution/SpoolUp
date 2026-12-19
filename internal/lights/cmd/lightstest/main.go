// Command lightstest tries SpoolUp's lighting outputs against real devices,
// without the app:
//
//	lightstest -discover
//	lightstest -add wled 192.168.1.20
//	lightstest -add hue 192.168.1.21            (press the bridge's button first)
//	lightstest -add homeassistant -url http://homeassistant.local:8123 -token ... -entities light.desk
//	lightstest -list
//	lightstest -entities-of hue-1a2b3c
//	lightstest -edit hue-1a2b3c -entities grouped_light/<id>
//	lightstest -test hue-1a2b3c -scene identify
//	lightstest -scene critical -for 10s         (every enabled output; restores after)
//	lightstest -remove hue-1a2b3c
//
// Settings (tokens included) go to lights.json in -dir, by default a
// "lightstest" folder in the user's config folder: away from the repository,
// and apart from the app's own lights.json unless pointed there.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"spoolup/internal/lights"
)

func main() {
	defDir := "lightstest-data"
	if cfg, err := os.UserConfigDir(); err == nil {
		defDir = filepath.Join(cfg, "SpoolUp", "lightstest")
	}
	dir := flag.String("dir", defDir, "folder for lights.json")
	discover := flag.Bool("discover", false, "look for devices")
	add := flag.String("add", "", "add an output of this kind (wled, hue, govee, chroma, openrgb, homeassistant); the host follows")
	edit := flag.String("edit", "", "change the output with this id")
	port := flag.Int("port", 0, "port, when not the device's usual one")
	url := flag.String("url", "", "Home Assistant address or webhook URL")
	token := flag.String("token", "", "Home Assistant long-lived access token")
	entities := flag.String("entities", "", "comma-separated entities (Hue: grouped_light/<id> or light/<id>; Home Assistant: light.x)")
	name := flag.String("name", "", "a name for the output")
	bri := flag.Float64("brightness", 1, "0..1")
	disabled := flag.Bool("disabled", false, "save the output switched off")
	list := flag.Bool("list", false, "show outputs and their status")
	entitiesOf := flag.String("entities-of", "", "list what this output can drive")
	test := flag.String("test", "", "show -scene on this output only")
	scene := flag.String("scene", "", "identify, calm, caution, warning, critical; with no -test also idle, armistice, flight, quantum, combat, onfoot, dead, hit")
	dur := flag.Duration("for", 10*time.Second, "how long -scene runs on every output")
	calm := flag.String("calm", "", "on or off: steady colors only")
	remove := flag.String("remove", "", "remove the output with this id")
	flag.Parse()

	m := lights.New(lights.Options{Dir: *dir, Logf: log.Printf})
	defer m.Close()
	ctx := context.Background()

	split := func(s string) []string {
		var out []string
		for _, e := range strings.Split(s, ",") {
			if e = strings.TrimSpace(e); e != "" {
				out = append(out, e)
			}
		}
		return out
	}

	switch {
	case *discover:
		found, err := m.Discover(ctx)
		if err != nil {
			log.Fatal(err)
		}
		if len(found) == 0 {
			fmt.Println("nothing found")
		}
		for _, f := range found {
			fmt.Printf("%-14s %-30s %s:%d\n", f.Kind, f.Name, f.Host, f.Port)
		}
	case *add != "" || *edit != "":
		c := lights.Config{Kind: *add, Name: *name, Host: flag.Arg(0), Port: *port, URL: *url, Token: *token,
			Entities: split(*entities), Enabled: !*disabled, Brightness: *bri}
		if *edit != "" {
			for _, o := range m.Outputs() {
				if o.ID == *edit {
					o.Enabled = !*disabled
					if *name != "" {
						o.Name = *name
					}
					if c.Host != "" {
						o.Host = c.Host
					}
					if *port != 0 {
						o.Port = *port
					}
					if *url != "" {
						o.URL = *url
					}
					o.Token = *token
					if *entities != "" {
						o.Entities = c.Entities
					}
					o.Brightness = *bri
					c = o
				}
			}
			if c.ID == "" {
				log.Fatalf("no output %q", *edit)
			}
		}
		id, err := m.Save(c)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("saved", id)
		time.Sleep(5 * time.Second) // let it probe
		printStatus(m)
	case *list:
		time.Sleep(5 * time.Second)
		for _, o := range m.Outputs() {
			b, _ := json.Marshal(o)
			fmt.Println(string(b))
		}
		printStatus(m)
	case *entitiesOf != "":
		ents, err := m.Entities(ctx, *entitiesOf)
		if err != nil {
			log.Fatal(err)
		}
		for _, e := range ents {
			fmt.Printf("%-50s %-8s %s\n", e.ID, e.Kind, e.Name)
		}
	case *test != "":
		if err := m.Test(ctx, *test, *scene); err != nil {
			log.Fatal(err)
		}
		time.Sleep(4 * time.Second)
	case *scene != "":
		sig := lights.Signal{Context: *scene, Shields: -1}
		switch *scene {
		case "caution", "warning", "critical":
			sig = lights.Signal{Context: "combat", Severity: *scene, Shields: 0.3}
		case "calm":
			sig.Context = "armistice"
		case "hit":
			sig.Context = "combat"
		}
		end := time.Now().Add(*dur)
		for time.Now().Before(end) {
			m.Apply(sig)
			if *scene == "hit" {
				// One hit a second, so the flash limiter isn't what you see.
				m.Apply(lights.Signal{Context: "combat", Shields: -1, Hit: true})
				time.Sleep(200 * time.Millisecond)
				m.Apply(sig)
				time.Sleep(800 * time.Millisecond)
				continue
			}
			printStatus(m)
			time.Sleep(2 * time.Second)
		}
		m.Apply(lights.Signal{Context: "offline", Shields: -1})
		time.Sleep(time.Second)
	case *calm != "":
		if err := m.SetCalm(*calm == "on"); err != nil {
			log.Fatal(err)
		}
	case *remove != "":
		if err := m.Remove(*remove); err != nil {
			log.Fatal(err)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func printStatus(m *lights.Manager) {
	st := m.Status()
	fmt.Println("mode:", st.Mode)
	for _, o := range st.Outputs {
		state := "ok"
		if !o.OK {
			state = "not ok: " + o.Error
			if o.Error == "" {
				state = "checking"
			}
		}
		if !o.Enabled {
			state += " (off)"
		}
		fmt.Printf("  %-22s %-14s %-20s %s\n", o.ID, o.Kind, o.Name, state)
	}
}
