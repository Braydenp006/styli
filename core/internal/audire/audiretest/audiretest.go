// Package audiretest makes sample recordings for tests: a small Ogg Opus file that says how long it plays. It holds
// no real sound (its packets are Opus's shortest, silence), which is all the core reads of a recording.
package audiretest

import (
	"encoding/binary"
	"time"
)

// Opus is an Ogg Opus file that plays for d: a header page, a tags page and one page of 20 ms silent packets whose
// granule position ends at d (end trimming, as a real file's last page does).
func Opus(d time.Duration) []byte {
	const preskip = 312
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[8], head[9] = 1, 1
	binary.LittleEndian.PutUint16(head[10:], preskip)
	binary.LittleEndian.PutUint32(head[12:], 16000)
	tags := append([]byte("OpusTags\x04\x00\x00\x00test"), 0, 0, 0, 0)

	samples := int64(d * 48000 / time.Second)
	packets := int((samples+959)/960) + 1
	if packets > 255 {
		packets = 255 // one page holds up to 255 packets of one segment each; enough for a test
	}
	silence := [][]byte{}
	for range packets {
		silence = append(silence, []byte{0xf8, 0xff, 0xfe}) // a 20 ms frame, decoded as near silence
	}
	var out []byte
	out = append(out, page(2, 0, 0, [][]byte{head})...)
	out = append(out, page(0, 0, 1, [][]byte{tags})...)
	out = append(out, page(4, preskip+samples, 2, silence)...)
	return out
}

// page is one Ogg page of whole packets, each under 255 bytes.
func page(flags byte, granule int64, seq uint32, packets [][]byte) []byte {
	h := make([]byte, 27, 27+len(packets))
	copy(h, "OggS")
	h[5] = flags
	binary.LittleEndian.PutUint64(h[6:], uint64(granule))
	binary.LittleEndian.PutUint32(h[14:], 0x5374796c)
	binary.LittleEndian.PutUint32(h[18:], seq)
	h[26] = byte(len(packets))
	var body []byte
	for _, p := range packets {
		h = append(h, byte(len(p)))
		body = append(body, p...)
	}
	pg := append(h, body...)
	binary.LittleEndian.PutUint32(pg[22:], crc(pg))
	return pg
}

var table = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

// crc is Ogg's page checksum (polynomial 0x04c11db7, not reflected, starting at 0), over the page with its own
// checksum field zero.
func crc(b []byte) uint32 {
	var c uint32
	for _, x := range b {
		c = c<<8 ^ table[byte(c>>24)^x]
	}
	return c
}
