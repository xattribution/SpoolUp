package lights

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

// A one-shot mDNS browse (RFC 6762 §5.1): ask for a service's PTR records from
// an ordinary port, and responders answer us directly, usually with the SRV
// and A records in the same packet. This is a small copy of what
// internal/discovery does for SpoolUp's own announcements, kept separate so
// neither package leans on the other's internals.

const (
	dnsA   = 1
	dnsPTR = 12
	dnsSRV = 33
)

var mdnsGroup = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

type mdnsHit struct {
	instance string // the device's own name, the first label of its instance
	ip       net.IP
	port     int
}

func mdnsQuery(service string) []byte {
	b := make([]byte, 12, 64)
	binary.BigEndian.PutUint16(b[4:], 1) // one question
	b = dnsAppendName(b, strings.Split(strings.Trim(service, "."), "."))
	b = binary.BigEndian.AppendUint16(b, dnsPTR)
	return binary.BigEndian.AppendUint16(b, 0x8001) // IN, "answer by unicast"
}

func dnsAppendName(b []byte, labels []string) []byte {
	for _, l := range labels {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

var errDNSName = errors.New("bad name")

// dnsReadName reads a possibly compressed name at off and returns the offset
// after it, refusing pointer loops.
func dnsReadName(b []byte, off int) ([]string, int, error) {
	var labels []string
	end, jumps := -1, 0
	for {
		if off >= len(b) {
			return nil, 0, errDNSName
		}
		l := int(b[off])
		switch {
		case l == 0:
			off++
			if end >= 0 {
				return labels, end, nil
			}
			return labels, off, nil
		case l&0xc0 == 0xc0:
			if off+1 >= len(b) || jumps > 20 {
				return nil, 0, errDNSName
			}
			jumps++
			if end < 0 {
				end = off + 2
			}
			off = (l&0x3f)<<8 | int(b[off+1])
		case l > 63 || off+1+l > len(b) || len(labels) > 127:
			return nil, 0, errDNSName
		default:
			labels = append(labels, string(b[off+1:off+1+l]))
			off += 1 + l
		}
	}
}

type mdnsRecords struct {
	ptr []string // instance names
	srv map[string]struct {
		port   int
		target string
	}
	a map[string]net.IP
}

func nameKey(labels []string) string { return strings.ToLower(strings.Join(labels, ".")) }

// parseMDNS reads the records of a response; anything malformed is skipped.
func parseMDNS(b []byte, service string, rec *mdnsRecords) {
	if len(b) < 12 || binary.BigEndian.Uint16(b[2:])&0x8000 == 0 {
		return // not a response
	}
	qd := int(binary.BigEndian.Uint16(b[4:]))
	n := int(binary.BigEndian.Uint16(b[6:])) + int(binary.BigEndian.Uint16(b[8:])) + int(binary.BigEndian.Uint16(b[10:]))
	off := 12
	for i := 0; i < qd; i++ {
		_, next, err := dnsReadName(b, off)
		if err != nil || next+4 > len(b) {
			return
		}
		off = next + 4
	}
	svc := strings.ToLower(strings.Trim(service, "."))
	for i := 0; i < min(n, 256); i++ {
		name, next, err := dnsReadName(b, off)
		if err != nil || next+10 > len(b) {
			return
		}
		typ := binary.BigEndian.Uint16(b[next:])
		size := int(binary.BigEndian.Uint16(b[next+8:]))
		data := next + 10
		if data+size > len(b) {
			return
		}
		switch typ {
		case dnsPTR:
			if nameKey(name) == svc {
				if target, _, err := dnsReadName(b, data); err == nil && len(target) > 0 {
					rec.ptr = append(rec.ptr, nameKey(target))
				}
			}
		case dnsSRV:
			if size >= 7 {
				if target, _, err := dnsReadName(b, data+6); err == nil {
					rec.srv[nameKey(name)] = struct {
						port   int
						target string
					}{int(binary.BigEndian.Uint16(b[data+4:])), nameKey(target)}
				}
			}
		case dnsA:
			if size == 4 {
				rec.a[nameKey(name)] = net.IPv4(b[data], b[data+1], b[data+2], b[data+3])
			}
		}
		off = data + size
	}
}

// mdnsBrowse asks every interface for service and gathers answers for wait.
func mdnsBrowse(ctx context.Context, service string, wait time.Duration) ([]mdnsHit, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	ips := multicastIPs()
	if len(ips) == 0 {
		ips = []net.IP{nil}
	}
	var mu sync.Mutex
	rec := &mdnsRecords{srv: map[string]struct {
		port   int
		target string
	}{}, a: map[string]net.IP{}}
	from := map[string]net.IP{} // instance → where its answer came from
	q := mdnsQuery(service)
	var wg sync.WaitGroup
	sent := 0
	for _, ip := range ips {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
		if err != nil {
			continue
		}
		if ip != nil {
			_ = setMulticastInterface(c, ip)
		}
		if _, err := c.WriteToUDP(q, mdnsGroup); err != nil {
			c.Close()
			continue
		}
		sent++
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer c.Close()
			go func() { <-ctx.Done(); c.SetReadDeadline(time.Now()) }()
			buf := make([]byte, 9000)
			for {
				n, src, err := c.ReadFromUDP(buf)
				if err != nil {
					return
				}
				mu.Lock()
				before := len(rec.ptr)
				parseMDNS(buf[:n], service, rec)
				for _, p := range rec.ptr[before:] {
					from[p] = src.IP
				}
				mu.Unlock()
			}
		}()
	}
	if sent == 0 {
		return nil, errors.New("couldn't send an mDNS question on any network")
	}
	wg.Wait()
	seen := map[string]bool{}
	var out []mdnsHit
	for _, inst := range rec.ptr {
		if seen[inst] {
			continue
		}
		seen[inst] = true
		h := mdnsHit{instance: inst, ip: from[inst]}
		if i := strings.Index(inst, "."); i > 0 {
			h.instance = inst[:i]
		}
		if s, ok := rec.srv[inst]; ok {
			h.port = s.port
			if ip, ok := rec.a[s.target]; ok {
				h.ip = ip
			}
		}
		if h.ip != nil {
			out = append(out, h)
		}
	}
	return out, nil
}

// multicastIPs are this PC's IPv4 addresses on interfaces that can multicast.
func multicastIPs() []net.IP {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagMulticast == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.To4())
			}
		}
	}
	return out
}

// setMulticastInterface makes c's multicast leave through ip's interface.
func setMulticastInterface(c *net.UDPConn, ip net.IP) error {
	rc, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var serr error
	if err := rc.Control(func(fd uintptr) { serr = setMulticastIF(fd, ip) }); err != nil {
		return err
	}
	return serr
}
