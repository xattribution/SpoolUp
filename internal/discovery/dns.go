package discovery

import (
	"encoding/binary"
	"errors"
	"strings"
)

// DNS message encoding, just what an mDNS responder needs (RFC 1035, 6762).

const (
	typeA   = 1
	typePTR = 12
	typeTXT = 16
	typeSRV = 33
	typeANY = 255

	classIN   = 1
	classANY  = 255
	flushBit  = 0x8000 // cache-flush, on records only this host answers for
	unicastQU = 0x8000 // in a question: "answer me by unicast"

	ttlHost   = 120  // SRV and A, per RFC 6762 §10
	ttlOther  = 4500 // PTR and TXT
	ttlLegacy = 10   // answers to one-shot queries
	maxPacket = 9000
)

type question struct {
	name    []string
	typ     uint16
	class   uint16
	unicast bool
}

// knownPTR is a PTR answer the asker already holds (known-answer suppression).
type knownPTR struct {
	name, target []string
	ttl          uint32
}

type query struct {
	id        uint16
	questions []question
	known     []knownPTR
}

type record struct {
	name  []string
	typ   uint16
	flush bool
	ttl   uint32
	data  []byte
}

var errBadName = errors.New("bad name")

// readName reads a name at off, following compression pointers with a guard
// against loops, and returns the offset after it.
func readName(b []byte, off int) ([]string, int, error) {
	var labels []string
	end, jumps := -1, 0
	for {
		if off >= len(b) {
			return nil, 0, errBadName
		}
		l := int(b[off])
		if l == 0 {
			off++
			break
		}
		if l&0xc0 == 0xc0 {
			jumps++
			if off+1 >= len(b) || jumps > 20 {
				return nil, 0, errBadName
			}
			if end < 0 {
				end = off + 2
			}
			off = (l&0x3f)<<8 | int(b[off+1])
			continue
		}
		if l > 63 || off+1+l > len(b) {
			return nil, 0, errBadName
		}
		labels = append(labels, string(b[off+1:off+1+l]))
		off += 1 + l
		if len(labels) > 128 {
			return nil, 0, errBadName
		}
	}
	if end >= 0 {
		return labels, end, nil
	}
	return labels, off, nil
}

// parseQuery returns the questions and known PTR answers in a query, or nil
// for responses (our own included) and anything malformed.
func parseQuery(b []byte) *query {
	if len(b) < 12 || len(b) > maxPacket {
		return nil
	}
	flags := binary.BigEndian.Uint16(b[2:])
	if flags&0x8000 != 0 || (flags>>11)&0xf != 0 {
		return nil // a response, or an opcode other than QUERY
	}
	qd, an := int(binary.BigEndian.Uint16(b[4:])), int(binary.BigEndian.Uint16(b[6:]))
	if qd == 0 || qd > 64 {
		return nil
	}
	q := &query{id: binary.BigEndian.Uint16(b)}
	off := 12
	for i := 0; i < qd; i++ {
		name, next, err := readName(b, off)
		if err != nil || next+4 > len(b) {
			return nil
		}
		class := binary.BigEndian.Uint16(b[next+2:])
		q.questions = append(q.questions, question{
			name: name, typ: binary.BigEndian.Uint16(b[next:]),
			class: class &^ unicastQU, unicast: class&unicastQU != 0,
		})
		off = next + 4
	}
	for i := 0; i < min(an, 64); i++ {
		name, next, err := readName(b, off)
		if err != nil {
			return nil
		}
		off = next
		if off+10 > len(b) {
			break
		}
		typ := binary.BigEndian.Uint16(b[off:])
		ttl := binary.BigEndian.Uint32(b[off+4:])
		n := int(binary.BigEndian.Uint16(b[off+8:]))
		off += 10
		if off+n > len(b) {
			break
		}
		if typ == typePTR {
			target, _, err := readName(b, off)
			if err != nil {
				return nil
			}
			q.known = append(q.known, knownPTR{name: name, target: target, ttl: ttl})
		}
		off += n
	}
	return q
}

func appendName(b []byte, labels []string) []byte {
	for _, l := range labels {
		b = append(b, byte(len(l)))
		b = append(b, l...)
	}
	return append(b, 0)
}

func appendRecord(b []byte, r record) []byte {
	b = appendName(b, r.name)
	class := uint16(classIN)
	if r.flush {
		class |= flushBit
	}
	b = binary.BigEndian.AppendUint16(b, r.typ)
	b = binary.BigEndian.AppendUint16(b, class)
	b = binary.BigEndian.AppendUint32(b, r.ttl)
	b = binary.BigEndian.AppendUint16(b, uint16(len(r.data)))
	return append(b, r.data...)
}

// packet builds a response. An answer to a legacy (one-shot, not from port
// 5353) query echoes its id and questions and uses short TTLs without
// cache-flush, as RFC 6762 §6.7 asks.
func packet(answers, additionals []record, legacy *query) []byte {
	b := make([]byte, 12, 512)
	binary.BigEndian.PutUint16(b[2:], 0x8400) // response, authoritative
	if legacy != nil {
		binary.BigEndian.PutUint16(b[0:], legacy.id)
		binary.BigEndian.PutUint16(b[4:], uint16(len(legacy.questions)))
		for _, q := range legacy.questions {
			b = appendName(b, q.name)
			b = binary.BigEndian.AppendUint16(b, q.typ)
			b = binary.BigEndian.AppendUint16(b, classIN)
		}
	}
	binary.BigEndian.PutUint16(b[6:], uint16(len(answers)))
	binary.BigEndian.PutUint16(b[10:], uint16(len(additionals)))
	for _, list := range [][]record{answers, additionals} {
		for _, r := range list {
			if legacy != nil {
				r.flush = false
				r.ttl = min(r.ttl, ttlLegacy)
			}
			b = appendRecord(b, r)
		}
	}
	return b
}

func txtData(pairs ...string) []byte {
	var b []byte
	for _, p := range pairs {
		if len(p) > 255 {
			p = p[:255]
		}
		b = append(b, byte(len(p)))
		b = append(b, p...)
	}
	return b
}

func srvData(port int, target []string) []byte {
	b := []byte{0, 0, 0, 0, byte(port >> 8), byte(port)} // priority, weight, port
	return appendName(b, target)
}

func sameName(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}

// label makes text a valid DNS label: no control characters, at most 63
// bytes, cut on a character boundary.
func label(text, fallback string) string {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, text))
	if s == "" {
		s = fallback
	}
	for len(s) > 63 {
		r := []rune(s)
		s = string(r[:len(r)-1])
	}
	return s
}

// hostLabel is "spoolup-<host>": its own label, so it never collides with the
// <host>.local Windows answers for itself.
func hostLabel(host string) string {
	var b strings.Builder
	inRun := false // a run of other characters becomes one dash
	for _, r := range strings.ToLower(host) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
			inRun = false
		} else if !inRun {
			b.WriteByte('-')
			inRun = true
		}
	}
	h := strings.Trim(b.String(), "-")
	return strings.TrimRight(label("spoolup-"+h, "spoolup"), "-")
}
