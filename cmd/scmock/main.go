// Command scmock runs a fake Star Citizen telemetry service, or with -client
// connects SpoolUp's telemetry client to one (the mock or the real game) and
// prints a line per second of what arrives.
//
//	scmock -addr 127.0.0.1:2942 -passphrase test -scenario tour
//	scmock -client 127.0.0.1:2942 -passphrase <the game's passphrase>
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"spoolup/internal/mockgame"
	"spoolup/internal/telemetry"
)

func main() {
	addr := flag.String("addr", telemetry.DefaultAddr, "address to listen on")
	pass := flag.String("passphrase", "test", "telemetry passphrase (empty: the game has none yet)")
	scenario := flag.String("scenario", "tour", "scenario: "+strings.Join(mockgame.Scenarios(), ", "))
	actions := flag.Bool("actions", true, "accept TriggerGameAction")
	hz := flag.Float64("hz", 20, "frames per second")
	client := flag.String("client", "", "instead of serving, connect to this address and print a summary each second")
	press := flag.String("press", "", "with -client: press this action once when the stream goes live")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	if *client != "" {
		runClient(ctx, *client, *pass, *press)
		return
	}

	srv, err := mockgame.Start(*addr, mockgame.Options{
		Passphrase: *pass, Scenario: *scenario, Actions: *actions, Hz: *hz, Logf: log.Printf,
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("scmock: listening on %s, scenario %s, %g Hz, actions %v, passphrase %q",
		srv.Addr(), *scenario, *hz, *actions, *pass)
	<-ctx.Done()
	_ = srv.Close()
	log.Print("scmock: stopped")
}

func runClient(ctx context.Context, addr, pass, press string) {
	var (
		frames  int
		seq0    uint64
		last    time.Time
		events  []string
		listing = make(chan struct{}, 1)
	)
	var c *telemetry.Client
	c = telemetry.New(telemetry.Options{
		Addr:       addr,
		Passphrase: func() string { return pass },
		OnStatus: func(s telemetry.Status) {
			log.Printf("status %s", s)
			if s == telemetry.Live {
				select {
				case listing <- struct{}{}:
					go listActions(ctx, c, press)
				default:
				}
			}
		},
		OnFrame: func(f *telemetry.Frame) {
			frames++
			if f.Events != nil {
				for _, e := range f.Events.Events {
					events = append(events, e.Type.String())
				}
			}
			now := time.Now()
			if now.Sub(last) < time.Second {
				return
			}
			var seq uint64
			if f.Header != nil {
				seq = f.Header.Sequence
			}
			fmt.Printf("%s %d fr (+%d seq) %s\n", now.Format("15:04:05"), frames, seq-seq0, summary(f, events))
			frames, seq0, last, events = 0, seq, now, nil
		},
		Logf: log.Printf,
	})
	log.Printf("connecting to %s", addr)
	c.Run(ctx)
}

func listActions(ctx context.Context, c *telemetry.Client, press string) {
	list, err := c.ListActions(ctx)
	if err != nil {
		log.Printf("ListTriggerableActions: %v", err)
		return
	}
	cats := map[string]int{}
	holdable := 0
	for _, a := range list {
		cats[a.Category]++
		if a.Holdable {
			holdable++
		}
	}
	log.Printf("ListTriggerableActions: %d actions in %d categories, %d holdable", len(list), len(cats), holdable)
	if press == "" {
		return
	}
	st, msg, err := c.Trigger(ctx, press, 0)
	if err != nil {
		log.Printf("TriggerGameAction %s: %v", press, err)
		return
	}
	log.Printf("TriggerGameAction %s: %s %s", press, st, msg)
}

func pct(v float32) string { return fmt.Sprintf("%.0f%%", 100*v) }

// summary is one line of the most useful fields; "-" marks absent ones.
func summary(f *telemetry.Frame, events []string) string {
	var b strings.Builder
	if g := f.Game; g != nil {
		fmt.Fprintf(&b, "| %s", g.State)
		if g.MenuOpen {
			b.WriteString(" MENU")
		}
		if d := g.Debug; d != nil {
			fmt.Fprintf(&b, " %.0ffps", d.FPS)
			if d.Network != nil {
				fmt.Fprintf(&b, " ping %.0f", d.Network.PingMs)
			}
		}
	}
	if v := f.Vehicle; v != nil && v.State != nil {
		s := v.State
		fmt.Fprintf(&b, " | %s", s.Name)
		if fl := s.Flight; fl != nil {
			if st := fl.State; st != nil {
				if st.Landed {
					b.WriteString(" LANDED")
				}
				if st.Gear != nil {
					fmt.Fprintf(&b, " gear %s", *st.Gear)
				}
			}
			if in := fl.Instruments; in != nil {
				fmt.Fprintf(&b, " %.0fm/s", in.Speed)
				if in.Altitude != nil {
					fmt.Fprintf(&b, " alt %.0f", *in.Altitude)
				}
				fmt.Fprintf(&b, " hdg %.0f fuel %s", in.Heading, pct(in.HydrogenFuel))
				if in.Boost != nil && (in.Boost.Engaged || in.Boost.Critical) {
					fmt.Fprintf(&b, " boost %s", pct(in.Boost.Reserves))
					if in.Boost.Critical {
						b.WriteString(" CRIT")
					}
				}
			}
		}
		if m := s.MasterMode; m != nil {
			fmt.Fprintf(&b, " %s", m.Mode)
			if !m.Spooled {
				b.WriteString("(spooling)")
			}
		}
		if q := s.QuantumTravel; q != nil && q.State != telemetry.QuantumIdle {
			fmt.Fprintf(&b, " QT %s", q.State)
			if q.State == telemetry.QuantumAligning {
				fmt.Fprintf(&b, " spool %s cal %s", pct(q.SpoolRatio), pct(q.CalibrationRatio))
			}
			if q.ETASeconds != nil {
				fmt.Fprintf(&b, " eta %.0fs", *q.ETASeconds)
			}
			if q.Destination != nil {
				fmt.Fprintf(&b, " -> %s", q.Destination.DisplayName)
			}
		}
		if sh := s.Shields; sh != nil {
			fmt.Fprintf(&b, " shld %s", pct(sh.Level))
		}
		if s.Health != nil {
			fmt.Fprintf(&b, " hull %s", pct(*s.Health))
		}
		if a := s.Annunciators; a != nil {
			if a.Hit == telemetry.AnnMajorFlashing {
				b.WriteString(" HIT")
			}
			if a.Misl == telemetry.AnnMajorFlashing {
				b.WriteString(" MISSILE")
			}
		}
	}
	if w := f.Weapons; w != nil {
		for _, cm := range w.Countermeasures {
			fmt.Fprintf(&b, " %s:%d", strings.ToLower(cm.Type.String()), cm.Amount)
		}
	}
	if a := f.Actor; a != nil {
		b.WriteString(" |")
		if st := a.State; st != nil {
			fmt.Fprintf(&b, " %s", st.Locomotion)
			if st.OperatorMode != nil {
				fmt.Fprintf(&b, "/%s", *st.OperatorMode)
			}
			if l := st.Location; l != nil {
				var names []string
				for _, p := range l.Hierarchy {
					names = append(names, p.DisplayName)
				}
				fmt.Fprintf(&b, " @ %s", strings.Join(names, " > "))
				if l.Armistice {
					b.WriteString(" [armistice]")
				}
			}
			if c := st.TrackedContract; c != nil {
				fmt.Fprintf(&b, " contract r%d", c.Revision)
				if d := c.Details; d != nil {
					fmt.Fprintf(&b, " %q %d/%d", d.Title, d.ObjectivesCompleted, d.ObjectivesTotal)
				}
			}
			fmt.Fprintf(&b, " %d aUEC", st.UECBalance)
		}
		if v := a.Vitals; v != nil {
			fmt.Fprintf(&b, " hp %s o2 %s %.0fbpm", pct(v.Health.Ratio()), pct(v.Oxygen.Ratio()), v.HeartRate)
		}
	}
	if len(events) > 0 {
		fmt.Fprintf(&b, " | events %s", strings.Join(events, ","))
	}
	return b.String()
}
