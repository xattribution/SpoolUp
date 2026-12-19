// Package discovery lets decks find this PC on the home network by
// themselves: a small DNS-SD responder over multicast DNS (RFC 6762 and
// 6763), the way printers and speakers are found. It is a port of the 2.x
// discovery.js.
//
// Records (TTLs as RFC 6762 suggests):
//
//	_spoolup._tcp.local         PTR  <name>._spoolup._tcp.local
//	<name>._spoolup._tcp.local  SRV  0 0 <port> spoolup-<host>.local
//	<name>._spoolup._tcp.local  TXT  "v=3" "id=<pc id>" "name=<name>"
//	spoolup-<host>.local        A    the address on the adapter the question came in on
//
// It answers only on real adapters (not VPNs or virtual ones), and only
// questions from those adapters' own networks. A deck that finds the PC still
// has to pair; discovery hands out no access.
package discovery

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	mdnsPort     = 5353
	responseGap  = time.Second      // at most one multicast answer per question and adapter a second
	perSecond    = 40               // and a cap across everything, so a flood can't make it chatty
	adapterCheck = 30 * time.Second // new Wi-Fi or a cable plugged in: join that network too
)

var (
	mdnsGroup = net.IPv4(224, 0, 0, 251).To4()
	service   = []string{"_spoolup", "_tcp", "local"}
	meta      = []string{"_services", "_dns-sd", "_udp", "local"} // "which services are here?"
)

// Options describe what to advertise.
type Options struct {
	Port    int    // the deck's HTTP port
	ID      string // the PC id decks remember it by
	Name    string // shown in decks' PC lists; "" is the host name
	Version string // protocol version for TXT v=; "" is "3"
	Host    string // host name for the A record; "" is os.Hostname()
	// Accept chooses the adapters to answer on; nil takes those that are not
	// Virtual and can multicast.
	Accept func(Adapter) bool
	Logf   func(format string, args ...any)
}

// Responder answers DNS-SD questions for _spoolup._tcp. Start and Stop may
// be called from any goroutine.
type Responder struct {
	opts     Options
	instance []string
	host     []string
	txt      []byte

	// Overridden by tests to run on loopback without multicast.
	listenAddr string
	groupAddr  *net.UDPAddr
	adapters   func() []Adapter
	noJoin     bool

	mu       sync.Mutex
	conn     *net.UDPConn
	stop     chan struct{}
	wg       sync.WaitGroup
	current  []Adapter
	joined   map[string]bool
	lastSent map[string]time.Time
	budget   struct {
		second int64
		used   int
	}
	announce *time.Timer

	sendMu sync.Mutex // one send at a time: each picks its adapter first
}

// New prepares a responder; Start makes it answer.
func New(opts Options) *Responder {
	if opts.Logf == nil {
		opts.Logf = func(string, ...any) {}
	}
	if opts.Version == "" {
		opts.Version = "3"
	}
	if opts.Host == "" {
		opts.Host, _ = os.Hostname()
	}
	if opts.Name == "" {
		opts.Name = opts.Host
	}
	name := label(opts.Name, "SpoolUp PC")
	accept := opts.Accept
	return &Responder{
		opts:       opts,
		instance:   append([]string{name}, service...),
		host:       []string{hostLabel(opts.Host), "local"},
		txt:        txtData("v="+opts.Version, "id="+opts.ID, "name="+name),
		listenAddr: "0.0.0.0:5353",
		groupAddr:  &net.UDPAddr{IP: mdnsGroup, Port: mdnsPort},
		adapters: func() []Adapter {
			var out []Adapter
			for _, a := range Adapters() {
				if (accept == nil && !a.Virtual && a.Multicast) || (accept != nil && accept(a)) {
					out = append(out, a)
				}
			}
			return out
		},
	}
}

// Running reports whether the responder is listening.
func (r *Responder) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conn != nil
}

// Start listens on UDP 5353 and announces the PC. An error (the port taken
// without address reuse, no network) leaves discovery off; decks can still
// connect by address or QR code.
func (r *Responder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		return nil
	}
	lc := net.ListenConfig{Control: reuseAddr}
	pc, err := lc.ListenPacket(context.Background(), "udp4", r.listenAddr)
	if err != nil {
		return err
	}
	conn := pc.(*net.UDPConn)
	if !r.noJoin {
		r.control(conn, func(fd uintptr) error { return setMulticastTTLLoop(fd, 255, true) })
	}
	r.conn = conn
	r.stop = make(chan struct{})
	r.joined = map[string]bool{}
	r.lastSent = map[string]time.Time{}
	r.current = nil
	r.refreshLocked()
	r.wg.Add(2)
	go r.readLoop(conn, r.stop)
	go r.watchAdapters(r.stop)
	return nil
}

// Stop says goodbye (TTL 0, so decks drop the PC at once) and closes the
// socket.
func (r *Responder) Stop() {
	r.mu.Lock()
	conn := r.conn
	if conn == nil {
		r.mu.Unlock()
		return
	}
	r.conn = nil
	close(r.stop)
	if r.announce != nil {
		r.announce.Stop()
	}
	adapters := r.current
	r.mu.Unlock()
	for _, a := range adapters {
		rec := r.records(a, 0)
		r.multicast(conn, a, packet([]record{rec.ptr, rec.srv, rec.txt, rec.a}, nil, nil))
	}
	conn.Close()
	r.wg.Wait()
}

func (r *Responder) control(conn *net.UDPConn, f func(fd uintptr) error) error {
	rc, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := rc.Control(func(fd uintptr) { ferr = f(fd) }); err != nil {
		return err
	}
	return ferr
}

type recordSet struct{ ptr, meta, srv, txt, a record }

func (r *Responder) records(a Adapter, ttlScale uint32) recordSet {
	return recordSet{
		ptr:  record{name: service, typ: typePTR, ttl: ttlOther * ttlScale, data: appendName(nil, r.instance)},
		meta: record{name: meta, typ: typePTR, ttl: ttlOther * ttlScale, data: appendName(nil, service)},
		srv:  record{name: r.instance, typ: typeSRV, flush: true, ttl: ttlHost * ttlScale, data: srvData(r.opts.Port, r.host)},
		txt:  record{name: r.instance, typ: typeTXT, flush: true, ttl: ttlOther * ttlScale, data: r.txt},
		a:    record{name: r.host, typ: typeA, flush: true, ttl: ttlHost * ttlScale, data: []byte(a.IP.To4())},
	}
}

// ---------- adapters ----------

func (r *Responder) watchAdapters(stop chan struct{}) {
	defer r.wg.Done()
	t := time.NewTicker(adapterCheck)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			r.mu.Lock()
			if r.conn != nil {
				r.refreshLocked()
			}
			r.mu.Unlock()
		}
	}
}

// refreshLocked joins the group on adapters that appeared, leaves it on ones
// that went, and announces on the new ones (twice, a second apart, as RFC
// 6762 §8.3 asks).
func (r *Responder) refreshLocked() {
	conn := r.conn
	list := r.adapters()
	now := map[string]bool{}
	var added []Adapter
	for _, a := range list {
		key := a.IP.String()
		now[key] = true
		if !r.joined[key] {
			added = append(added, a)
		}
	}
	for ip := range r.joined {
		if !now[ip] && !r.noJoin {
			r.control(conn, func(fd uintptr) error { return membership(fd, false, mdnsGroup, net.ParseIP(ip)) })
		}
	}
	for _, a := range added {
		if r.noJoin {
			continue
		}
		if err := r.control(conn, func(fd uintptr) error { return membership(fd, true, mdnsGroup, a.IP) }); err != nil {
			r.opts.Logf("Discovery: can't listen on %s: %v", a.Name, err)
		}
	}
	r.joined = now
	r.current = list
	if len(added) == 0 {
		return
	}
	go r.announceOn(conn, added)
	if r.announce != nil {
		r.announce.Stop()
	}
	r.announce = time.AfterFunc(time.Second, func() {
		r.mu.Lock()
		if r.conn != conn {
			r.mu.Unlock()
			return
		}
		var still []Adapter
		for _, a := range added {
			if r.joined[a.IP.String()] {
				still = append(still, a)
			}
		}
		r.mu.Unlock()
		r.announceOn(conn, still)
	})
}

func (r *Responder) announceOn(conn *net.UDPConn, list []Adapter) {
	for _, a := range list {
		rec := r.records(a, 1)
		r.multicast(conn, a, packet([]record{rec.ptr, rec.srv, rec.txt, rec.a}, nil, nil))
	}
}

func (r *Responder) adapterFor(ip net.IP) (Adapter, bool) {
	ip4 := ip.To4()
	if ip4 == nil {
		return Adapter{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.current {
		if ip4.Mask(a.Mask).Equal(a.IP.Mask(a.Mask)) {
			return a, true
		}
	}
	return Adapter{}, false
}

// ---------- sending ----------

func (r *Responder) multicast(conn *net.UDPConn, a Adapter, msg []byte) {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	if !r.noJoin {
		if err := r.control(conn, func(fd uintptr) error { return setMulticastIF(fd, a.IP) }); err != nil {
			return // the adapter went away
		}
	}
	conn.WriteToUDP(msg, r.groupAddr)
}

func (r *Responder) unicast(conn *net.UDPConn, to *net.UDPAddr, msg []byte) {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	conn.WriteToUDP(msg, to)
}

func (r *Responder) spend(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := now.Unix(); r.budget.second != s {
		r.budget.second, r.budget.used = s, 0
	}
	r.budget.used++
	return r.budget.used <= perSecond
}

// ---------- answering ----------

func (r *Responder) readLoop(conn *net.UDPConn, stop chan struct{}) {
	defer r.wg.Done()
	buf := make([]byte, maxPacket+1)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-stop:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Windows reports an earlier send's ICMP "port unreachable" on
			// the next read; nothing is wrong with the socket.
			if errors.Is(err, syscall.Errno(10054)) { // WSAECONNRESET
				continue
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		r.handle(conn, buf[:n], from)
	}
}

func (r *Responder) handle(conn *net.UDPConn, msg []byte, from *net.UDPAddr) {
	q := parseQuery(msg)
	if q == nil {
		return
	}
	// Only questions from this PC's own networks (RFC 6762 §11).
	a, ok := r.adapterFor(from.IP)
	if !ok {
		return
	}
	answers, extra, keys := r.answer(q, a)
	if len(answers) == 0 {
		return
	}
	now := time.Now()
	// A one-shot ("legacy") query from another port gets a direct,
	// normal-DNS-style answer.
	if from.Port != mdnsPort {
		if r.spend(now) {
			r.unicast(conn, from, packet(answers, extra, q))
		}
		return
	}
	r.mu.Lock()
	fresh := false
	for _, k := range keys {
		if now.Sub(r.lastSent[a.IP.String()+"|"+k]) >= responseGap {
			fresh = true
		}
	}
	r.mu.Unlock()
	if !fresh || !r.spend(now) {
		return
	}
	r.mu.Lock()
	for _, k := range keys {
		r.lastSent[a.IP.String()+"|"+k] = now
	}
	if len(r.lastSent) > 500 {
		for k, t := range r.lastSent {
			if now.Sub(t) > 10*responseGap {
				delete(r.lastSent, k)
			}
		}
	}
	r.mu.Unlock()
	reply := packet(answers, extra, nil)
	allUnicast := true
	for _, qq := range q.questions {
		allUnicast = allUnicast && qq.unicast
	}
	// Questions asking for a unicast reply get one (the first question after
	// joining a network).
	if allUnicast {
		r.unicast(conn, &net.UDPAddr{IP: from.IP, Port: mdnsPort}, reply)
	} else {
		r.multicast(conn, a, reply)
	}
}

// answer returns the records answering q on adapter a, and keys naming the
// questions answered (for the per-question rate limit).
func (r *Responder) answer(q *query, a Adapter) (answers, extra []record, keys []string) {
	rec := r.records(a, 1)
	has := func(list []record, x record) bool {
		for _, y := range list {
			if y.typ == x.typ && sameName(y.name, x.name) {
				return true
			}
		}
		return false
	}
	add := func(list *[]record, x record) {
		if !has(*list, x) {
			*list = append(*list, x)
		}
	}
	for _, qq := range q.questions {
		if qq.class != classIN && qq.class != classANY {
			continue
		}
		anyType := qq.typ == typeANY
		switch {
		case sameName(qq.name, service) && (anyType || qq.typ == typePTR):
			known := false
			for _, k := range q.known {
				if sameName(k.name, service) && sameName(k.target, r.instance) && k.ttl > ttlOther/2 {
					known = true
				}
			}
			if known {
				continue
			}
			add(&answers, rec.ptr)
			add(&extra, rec.srv)
			add(&extra, rec.txt)
			add(&extra, rec.a)
		case sameName(qq.name, meta) && (anyType || qq.typ == typePTR):
			add(&answers, rec.meta)
		case sameName(qq.name, r.instance):
			if anyType || qq.typ == typeSRV {
				add(&answers, rec.srv)
				add(&extra, rec.a)
			}
			if anyType || qq.typ == typeTXT {
				add(&answers, rec.txt)
			}
		case sameName(qq.name, r.host) && (anyType || qq.typ == typeA):
			add(&answers, rec.a)
		default:
			continue
		}
		u := "m"
		if qq.unicast {
			u = "u"
		}
		keys = append(keys, strings.ToLower(strings.Join(qq.name, "."))+"|"+strconv.Itoa(int(qq.typ))+"|"+u)
	}
	// Something given as an answer needn't repeat as an additional record.
	kept := extra[:0]
	for _, x := range extra {
		if !has(answers, x) {
			kept = append(kept, x)
		}
	}
	return answers, kept, keys
}
