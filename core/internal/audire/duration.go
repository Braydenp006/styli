package audire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// A recording's audio is Ogg Opus (RFC 7845) on every device: an Ogg stream whose first page holds the OpusHead
// packet, then OpusTags, then the sound. Android writes it with MediaRecorder, the desktop app with styli-audio.

// IsOpus reports whether the start of a file (its first 64 bytes or more) is Ogg Opus: a first page that begins the
// stream and holds OpusHead.
func IsOpus(head []byte) bool {
	if len(head) < 28 || !bytes.Equal(head[:4], []byte("OggS")) || head[4] != 0 || head[5]&2 == 0 {
		return false
	}
	off := 27 + int(head[26])
	return len(head) >= off+19 && bytes.Equal(head[off:off+8], []byte("OpusHead"))
}

var errNotOpus = errors.New("audire: the audio isn't an Ogg Opus file")

// Duration reads how long an Ogg Opus file plays without decoding it: the granule position of its last page (the
// samples at 48 kHz to the end) less the pre-skip in its header. It reads the header and the file's last 64 KB.
func Duration(r io.ReadSeeker) (time.Duration, error) {
	head := make([]byte, 64)
	n, err := io.ReadFull(r, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return 0, err
	}
	head = head[:n]
	if !IsOpus(head) {
		return 0, errNotOpus
	}
	serial := binary.LittleEndian.Uint32(head[14:])
	off := 27 + int(head[26])
	preskip := int64(binary.LittleEndian.Uint16(head[off+10:]))

	end, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	start := max(end-64<<10, 0)
	if _, err := r.Seek(start, io.SeekStart); err != nil {
		return 0, err
	}
	tail := make([]byte, end-start)
	if _, err := io.ReadFull(r, tail); err != nil {
		return 0, err
	}
	// The last page of this stream with a granule position: a page header is "OggS", version 0, then the granule
	// position at 6 and the serial number at 14. A page where no packet ends has -1.
	for i := bytes.LastIndex(tail, []byte("OggS")); i >= 0; i = bytes.LastIndex(tail[:i], []byte("OggS")) {
		if len(tail)-i < 27 || tail[i+4] != 0 || binary.LittleEndian.Uint32(tail[i+14:]) != serial {
			continue
		}
		g := int64(binary.LittleEndian.Uint64(tail[i+6:]))
		if g < 0 {
			continue
		}
		if g < preskip {
			return 0, nil
		}
		return time.Duration(g-preskip) * time.Second / 48000, nil
	}
	return 0, errNotOpus
}
