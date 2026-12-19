// Command traytest runs SpoolUp's tray on its own, against the Bridge mock
// (node deck/bridge/dev-server.mjs), to try the icon, the menu, notifications,
// the Bridge window and the single-instance hand-off without the core.
//
//	go run ./cmd/traytest [-port 8804] [-background] [-selftest-seconds N]
package main

//go:generate go run ../../internal/winres/mksyso -ico ../../assets/icon/spoolup.ico -version 3.0.0 -name SpoolUp -desc "SpoolUp tray test" -file traytest.exe -o rsrc_windows_amd64.syso

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"time"

	"spoolup/internal/tray"
)

func main() {
	port := flag.Int("port", 8804, "the Bridge's port (the mock's default)")
	background := flag.Bool("background", false, "start without opening the Bridge, as at sign-in")
	selftest := flag.Int("selftest-seconds", 0, "quit by itself after this many seconds, and call OpenBridge again on the way")
	flag.Parse()
	log.SetFlags(log.Ltime | log.Lmicroseconds)

	release, already := tray.AcquireSingleInstance()
	if already {
		err := tray.SignalShow()
		log.Printf("traytest: another instance is running; SignalShow: %v", err)
		return
	}
	defer release()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *selftest > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(*selftest)*time.Second)
		defer cancel()
	}

	start := time.Now()
	go func() {
		time.Sleep(3 * time.Second)
		tray.Notify("SpoolUp", "Pixel 8 wants to connect · 4821")
		log.Printf("traytest: notification sent")
		if *selftest > 0 {
			// A second open should find the window and bring it forward.
			time.Sleep(4 * time.Second)
			log.Printf("traytest: OpenBridge again")
			tray.OpenBridge()
		}
	}()

	auto, err := tray.Autostart()
	log.Printf("traytest: Start with Windows: %v (%v)", auto, err)
	err = tray.Run(ctx, tray.Options{
		Port: *port,
		Tooltip: func() string {
			return fmt.Sprintf("SpoolUp · up %s", time.Since(start).Round(time.Second))
		},
		OnQuit: func() { log.Printf("traytest: Quit chosen") },
		OnOpenDeck: func() {
			url := fmt.Sprintf("http://127.0.0.1:%d/", *port)
			log.Printf("traytest: open deck %s", url)
			exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
		},
		OnAutostart: func(on bool) { log.Printf("traytest: autostart now %v", on) },
		Autostart:   auto,
		Background:  *background,
		Logf:        log.Printf,
	})
	log.Printf("traytest: Run returned: %v", err)
}
