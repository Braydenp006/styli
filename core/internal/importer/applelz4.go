package importer

import (
	"encoding/binary"
	"errors"
)

// Apple's LZ4 framing (libcompression's COMPRESSION_LZ4), which GoodNotes
// packs its strokes in: blocks of "bv41" (an LZ4 block: 4-byte magic, u32
// unpacked size, u32 packed size, the block) or "bv4-" (stored: magic, u32
// size, the bytes), ended by "bv4$". Every length is checked: the input is a
// file from elsewhere.

var errLZ4 = errors.New("damaged LZ4 data")

// maxUnpacked caps what one framed blob may unpack to.
const maxUnpacked = 64 << 20

// appleLZ4 unpacks a framed blob.
func appleLZ4(b []byte) ([]byte, error) {
	var out []byte
	for {
		if len(b) < 4 {
			return nil, errLZ4
		}
		switch string(b[:4]) {
		case "bv4$":
			return out, nil
		case "bv41":
			if len(b) < 12 {
				return nil, errLZ4
			}
			n, c := binary.LittleEndian.Uint32(b[4:]), binary.LittleEndian.Uint32(b[8:])
			if uint64(c) > uint64(len(b)-12) || uint64(len(out))+uint64(n) > maxUnpacked {
				return nil, errLZ4
			}
			blk, err := lz4Block(b[12:12+c], int(n))
			if err != nil {
				return nil, err
			}
			out = append(out, blk...)
			b = b[12+c:]
		case "bv4-":
			if len(b) < 8 {
				return nil, errLZ4
			}
			n := binary.LittleEndian.Uint32(b[4:])
			if uint64(n) > uint64(len(b)-8) || uint64(len(out))+uint64(n) > maxUnpacked {
				return nil, errLZ4
			}
			out = append(out, b[8:8+n]...)
			b = b[8+n:]
		default:
			return nil, errLZ4
		}
	}
}

// lz4Block unpacks one raw LZ4 block that must come to exactly n bytes.
func lz4Block(src []byte, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	i := 0
	length := func(l int) (int, bool) { // the 255-run extension of a 4-bit length
		if l != 15 {
			return l, true
		}
		for {
			if i >= len(src) {
				return 0, false
			}
			c := src[i]
			i++
			l += int(c)
			if l > n {
				return 0, false
			}
			if c != 255 {
				return l, true
			}
		}
	}
	for {
		if i >= len(src) {
			return nil, errLZ4
		}
		tok := src[i]
		i++
		lit, ok := length(int(tok >> 4))
		if !ok || lit > len(src)-i || len(out)+lit > n {
			return nil, errLZ4
		}
		out = append(out, src[i:i+lit]...)
		i += lit
		if i == len(src) { // the last sequence has literals only
			if len(out) != n {
				return nil, errLZ4
			}
			return out, nil
		}
		if len(src)-i < 2 {
			return nil, errLZ4
		}
		off := int(src[i]) | int(src[i+1])<<8
		i += 2
		m, ok := length(int(tok & 15))
		if !ok {
			return nil, errLZ4
		}
		m += 4
		if off == 0 || off > len(out) || len(out)+m > n {
			return nil, errLZ4
		}
		for k := 0; k < m; k++ { // byte by byte: a match may overlap what it copies
			out = append(out, out[len(out)-off])
		}
	}
}
