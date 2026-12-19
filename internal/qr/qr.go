// Package qr makes QR codes (byte mode, error correction level M, versions 1-40)
// for the pairing link shown in the Bridge window and on the console.
//
// It is a port of the 2.x qr.js and produces the same matrices, mask choice
// included, so a code drawn by either scans the same; testdata holds golden
// matrices made by qr.js.
package qr

import (
	"errors"
	"math"
)

// ErrTooLong means the text does not fit in a version 40 code.
var ErrTooLong = errors.New("qr: text too long for a QR code")

// Per version (index 1-40), level M: error correction codewords per block and
// block count.
var eccPerBlock = [41]int{0,
	10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26,
	26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28}

var numBlocks = [41]int{0,
	1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16,
	17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49}

const formatECLM = 0 // format-info bits for level M

// Code is a finished QR code without its quiet zone.
type Code struct {
	Size    int // modules per side
	Version int
	Mask    int
	dark    []bool
}

// At reports whether the module at column x, row y is dark. Outside the code
// (the quiet zone) is light.
func (c *Code) At(x, y int) bool {
	if x < 0 || y < 0 || x >= c.Size || y >= c.Size {
		return false
	}
	return c.dark[y*c.Size+x]
}

// Encode makes the QR code for text (its UTF-8 bytes), at the smallest version
// that holds it and with the mask that scores best.
func Encode(text string) (*Code, error) {
	data := []byte(text)
	ver := 1
	for ; ver <= 40; ver++ {
		if 4+lengthBits(ver)+len(data)*8 <= dataCodewords(ver)*8 {
			break
		}
	}
	if ver > 40 {
		return nil, ErrTooLong
	}
	codewords := addECCAndInterleave(encodeData(data, ver), ver)
	var best *Code
	bestScore := math.MaxInt
	for mask := 0; mask < 8; mask++ {
		c := build(ver, codewords, mask)
		if s := penalty(c); s < bestScore {
			best, bestScore = c, s
		}
	}
	return best, nil
}

func lengthBits(ver int) int {
	if ver <= 9 {
		return 8
	}
	return 16
}

// Modules available for data and error correction, after function patterns.
func rawDataModules(ver int) int {
	n := (16*ver+128)*ver + 64
	if ver >= 2 {
		align := ver/7 + 2
		n -= (25*align-10)*align - 55
		if ver >= 7 {
			n -= 36
		}
	}
	return n
}

func dataCodewords(ver int) int {
	return rawDataModules(ver)/8 - eccPerBlock[ver]*numBlocks[ver]
}

// ---------- Reed-Solomon over GF(256), polynomial 0x11D ----------

func gfMul(x, y byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = (z << 1) ^ ((z >> 7) * 0x11d)
		z ^= int((y>>uint(i))&1) * int(x)
	}
	return byte(z)
}

func rsDivisor(degree int) []byte {
	result := make([]byte, degree)
	result[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			result[j] = gfMul(result[j], root)
			if j+1 < degree {
				result[j] ^= result[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return result
}

func rsRemainder(data, divisor []byte) []byte {
	result := make([]byte, len(divisor))
	for _, b := range data {
		factor := b ^ result[0]
		copy(result, result[1:])
		result[len(result)-1] = 0
		for i, d := range divisor {
			result[i] ^= gfMul(d, factor)
		}
	}
	return result
}

// ---------- encoding ----------

// encodeData returns the data codewords for data at ver: mode, length, data,
// terminator and padding.
func encodeData(data []byte, ver int) []byte {
	var bits []byte
	put := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, byte((val>>uint(i))&1))
		}
	}
	put(0b0100, 4)
	put(len(data), lengthBits(ver))
	for _, b := range data {
		put(int(b), 8)
	}
	capacity := dataCodewords(ver) * 8
	put(0, min(4, capacity-len(bits)))
	put(0, (8-len(bits)%8)%8)
	out := make([]byte, 0, capacity/8)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for _, bit := range bits[i : i+8] {
			b = b<<1 | bit
		}
		out = append(out, b)
	}
	for pad := byte(0xec); len(out) < capacity/8; pad ^= 0xec ^ 0x11 {
		out = append(out, pad)
	}
	return out
}

// addECCAndInterleave splits data into blocks, appends error correction to
// each and interleaves them.
func addECCAndInterleave(data []byte, ver int) []byte {
	nb, eccLen := numBlocks[ver], eccPerBlock[ver]
	raw := rawDataModules(ver) / 8
	numShort := nb - raw%nb
	shortLen := raw / nb
	divisor := rsDivisor(eccLen)
	blocks := make([][]byte, 0, nb)
	k := 0
	for i := 0; i < nb; i++ {
		n := shortLen - eccLen
		if i >= numShort {
			n++
		}
		dat := append([]byte(nil), data[k:k+n]...)
		k += n
		ecc := rsRemainder(dat, divisor)
		if i < numShort {
			dat = append(dat, 0) // placeholder so all blocks line up; skipped below
		}
		blocks = append(blocks, append(dat, ecc...))
	}
	out := make([]byte, 0, raw)
	for i := range blocks[0] {
		for j, blk := range blocks {
			if i != shortLen-eccLen || j >= numShort {
				out = append(out, blk[i])
			}
		}
	}
	return out
}

func alignmentPositions(ver int) []int {
	if ver == 1 {
		return nil
	}
	count := ver/7 + 2
	step := 26
	if ver != 32 {
		step = int(math.Ceil(float64(ver*4+4)/float64(count*2-2))) * 2
	}
	result := []int{6}
	for pos := ver*4 + 10; len(result) < count; pos -= step {
		result = append(result[:1], append([]int{pos}, result[1:]...)...)
	}
	return result
}

var masks = [8]func(x, y int) bool{
	func(x, y int) bool { return (x+y)%2 == 0 },
	func(x, y int) bool { return y%2 == 0 },
	func(x, y int) bool { return x%3 == 0 },
	func(x, y int) bool { return (x+y)%3 == 0 },
	func(x, y int) bool { return (x/3+y/2)%2 == 0 },
	func(x, y int) bool { return (x*y)%2+(x*y)%3 == 0 },
	func(x, y int) bool { return ((x*y)%2+(x*y)%3)%2 == 0 },
	func(x, y int) bool { return ((x+y)%2+(x*y)%3)%2 == 0 },
}

func build(ver int, codewords []byte, mask int) *Code {
	size := ver*4 + 17
	dark := make([]bool, size*size)
	fixed := make([]bool, size*size)
	set := func(x, y int, d bool) { dark[y*size+x] = d; fixed[y*size+x] = true }

	for i := 0; i < size; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	for _, c := range [3][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := c[0]+dx, c[1]+dy
				dist := max(abs(dx), abs(dy))
				if x >= 0 && x < size && y >= 0 && y < size {
					set(x, y, dist != 2 && dist != 4)
				}
			}
		}
	}
	align := alignmentPositions(ver)
	last := len(align) - 1
	for i, ax := range align {
		for j, ay := range align {
			if (i == 0 && j == 0) || (i == 0 && j == last) || (i == last && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					set(ax+dx, ay+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}

	// Format information (level + mask), BCH-protected, in two copies.
	fmtData := formatECLM<<3 | mask
	rem := fmtData
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	format := (fmtData<<10 | rem) ^ 0x5412
	fbit := func(i int) bool { return (format>>uint(i))&1 == 1 }
	for i := 0; i <= 5; i++ {
		set(8, i, fbit(i))
	}
	set(8, 7, fbit(6))
	set(8, 8, fbit(7))
	set(7, 8, fbit(8))
	for i := 9; i < 15; i++ {
		set(14-i, 8, fbit(i))
	}
	for i := 0; i < 8; i++ {
		set(size-1-i, 8, fbit(i))
	}
	for i := 8; i < 15; i++ {
		set(8, size-15+i, fbit(i))
	}
	set(8, size-8, true)

	// Version information for version 7 and up.
	if ver >= 7 {
		r := ver
		for i := 0; i < 12; i++ {
			r = (r << 1) ^ ((r >> 11) * 0x1f25)
		}
		bits := ver<<12 | r
		for i := 0; i < 18; i++ {
			b := (bits>>uint(i))&1 == 1
			a, c := size-11+i%3, i/3
			set(a, c, b)
			set(c, a, b)
		}
	}

	// Data in two-module columns, zig-zagging up and down from the bottom right.
	i := 0
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < size; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				y := vert
				if (right+1)&2 == 0 {
					y = size - 1 - vert
				}
				if fixed[y*size+x] {
					continue
				}
				if i < len(codewords)*8 {
					dark[y*size+x] = (codewords[i>>3]>>uint(7-(i&7)))&1 == 1
				}
				i++
			}
		}
	}
	m := masks[mask]
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if !fixed[y*size+x] && m(x, y) {
				dark[y*size+x] = !dark[y*size+x]
			}
		}
	}
	return &Code{Size: size, Version: ver, Mask: mask, dark: dark}
}

// penalty is the standard score as qr.js computes it; the mask with the lowest
// score scans most reliably.
func penalty(c *Code) int {
	size := c.Size
	score := 0
	finderA := [11]bool{true, false, true, true, true, false, true, false, false, false, false}
	finderB := [11]bool{false, false, false, false, true, false, true, true, true, false, true}
	line := make([]bool, size)
	for pass := 0; pass < 2*size; pass++ {
		for i := 0; i < size; i++ {
			if pass < size {
				line[i] = c.dark[pass*size+i] // row
			} else {
				line[i] = c.dark[i*size+pass-size] // column
			}
		}
		run := 1
		for i := 0; i < size; i++ {
			if i+1 < size && line[i+1] == line[i] {
				run++
				continue
			}
			if run >= 5 {
				score += run - 2
			}
			run = 1
		}
		for i := 0; i+11 <= size; i++ {
			if [11]bool(line[i:i+11]) == finderA || [11]bool(line[i:i+11]) == finderB {
				score += 40
			}
		}
	}
	for y := 0; y+1 < size; y++ {
		for x := 0; x+1 < size; x++ {
			d := c.dark[y*size+x]
			if d == c.dark[y*size+x+1] && d == c.dark[(y+1)*size+x] && d == c.dark[(y+1)*size+x+1] {
				score += 3
			}
		}
	}
	darkCount := 0
	for _, d := range c.dark {
		if d {
			darkCount++
		}
	}
	score += abs(darkCount*20-size*size*10) / (size * size) * 10
	return score
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
