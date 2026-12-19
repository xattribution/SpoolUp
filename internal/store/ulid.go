package store

import (
	"crypto/rand"
	"sync"
	"time"
)

// crockford is the ULID alphabet: no I, L, O or U, so an id read aloud or
// typed from a screen survives.
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var ulidMu sync.Mutex
var ulidLast struct {
	ms   int64
	rand [10]byte
}

// NewID returns a ULID for time t: 48 bits of milliseconds and 80 random
// bits, 26 characters. Ids made in the same millisecond count up from the
// first one's random part, so ids sort in the order they were made.
func NewID(t time.Time) string {
	ms := t.UnixMilli()
	if ms < 0 {
		ms = 0
	}
	ulidMu.Lock()
	var r [10]byte
	if ms == ulidLast.ms {
		r = ulidLast.rand
		for i := 9; i >= 0; i-- {
			r[i]++
			if r[i] != 0 {
				break
			}
		}
	} else if _, err := rand.Read(r[:]); err != nil {
		panic(err) // crypto/rand doesn't fail on supported systems
	}
	ulidLast.ms, ulidLast.rand = ms, r
	ulidMu.Unlock()

	var b [16]byte
	b[0], b[1], b[2], b[3], b[4], b[5] = byte(ms>>40), byte(ms>>32), byte(ms>>24), byte(ms>>16), byte(ms>>8), byte(ms)
	copy(b[6:], r[:])
	return encodeULID(b)
}

// encodeULID writes 128 bits as 26 base-32 characters (the first carries 3 bits).
func encodeULID(b [16]byte) string {
	var out [26]byte
	// Treat b as a 128-bit big-endian number and peel 5 bits at a time from the end.
	hi := uint64(b[0])<<56 | uint64(b[1])<<48 | uint64(b[2])<<40 | uint64(b[3])<<32 | uint64(b[4])<<24 | uint64(b[5])<<16 | uint64(b[6])<<8 | uint64(b[7])
	lo := uint64(b[8])<<56 | uint64(b[9])<<48 | uint64(b[10])<<40 | uint64(b[11])<<32 | uint64(b[12])<<24 | uint64(b[13])<<16 | uint64(b[14])<<8 | uint64(b[15])
	for i := 25; i >= 0; i-- {
		out[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return string(out[:])
}
