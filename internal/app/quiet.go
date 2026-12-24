package app

import (
	"net"
	"spoolup/internal/config"
	"strconv"
	"strings"
	"time"
)

// A first start must be quiet: Windows asks "allow this app?" by itself when a program
// listens on the network and no firewall rule names it. So unless --listen says where, the
// core listens on the network only when a rule for its executable exists (or the firewall
// is off); otherwise on this PC only (127.0.0.1, which never asks), until the player uses
// the window's Network "Allow devices" (which adds the rule, with elevation) and the core moves to
// every interface.

// fwFacts is what the core knows about the firewall for its executable.
type fwFacts struct {
	Known bool // the check worked
	On    bool // a firewall profile is on
	Rule  bool // an inbound rule (allow or block) names the executable
}

// quietListen decides the listen address at start. listen is --listen ("" for the
// default); windows says whether Windows' firewall applies; cached is true when a rule
// was seen for this executable before; check asks the firewall (only when needed).
// loopback is true when the core holds back to 127.0.0.1 for now; seen is true when the
// check found a rule (to remember it).
func quietListen(listen string, windows, cached bool, check func() fwFacts) (addr string, loopback, seen bool) {
	if listen != "" || !windows || cached {
		return listen, false, false
	}
	f := check()
	if f.Known && f.Rule {
		return "", false, true
	}
	if f.Known && !f.On {
		return "", false, false
	}
	return "127.0.0.1", true, false
}

// listenAll moves the core from 127.0.0.1 to every interface once a firewall rule lets
// decks in: the new listener opens on the same port, the old one closes (its connections,
// all from this PC, stay up), and the server serves on the new one.
func (a *App) listenAll() error {
	a.lnMu.Lock()
	defer a.lnMu.Unlock()
	if !a.loopback {
		return nil
	}
	old := a.ln
	_ = old.Close()
	var ln net.Listener
	var err error
	for i := 0; i < 20; i++ {
		// the port may linger a moment after the close
		if ln, err = net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(a.port))); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		// keep working on this PC
		if back, err2 := net.Listen("tcp", old.Addr().String()); err2 == nil {
			a.ln = back
			go a.serve(back)
		}
		return err
	}
	a.ln, a.loopback = ln, false
	go a.serve(ln)
	a.log.infof("network: listening on the network now (port %d)", a.port)
	if a.cfg.Get().Discoverable && !a.o.NoDiscovery {
		go a.startDiscovery()
	}
	a.bridgeChanged()
	return nil
}

// loopbackOnly reports whether the core still listens on this PC only.
func (a *App) loopbackOnly() bool {
	a.lnMu.Lock()
	defer a.lnMu.Unlock()
	return a.loopback
}

// rememberRule notes that a firewall rule names this executable.
func (a *App) rememberRule(exe string) {
	if exe == "" || strings.EqualFold(a.cfg.Get().FirewallRule, exe) {
		return
	}
	_, _ = a.cfg.Update(func(c *config.Config) { c.FirewallRule = exe })
}
