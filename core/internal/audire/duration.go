package audire

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// Duration reads how long an .m4a (MP4) file plays from its movie header, without decoding it. It reads only the
// boxes' headers and the header itself, so it is quick on a long recording.
func Duration(r io.ReadSeeker) (time.Duration, error) {
	end, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	return findMvhd(r, 0, end, 0)
}

var errNoHeader = errors.New("audire: no movie header in the audio file")

func findMvhd(r io.ReadSeeker, start, end int64, depth int) (time.Duration, error) {
	if depth > 4 {
		return 0, errNoHeader
	}
	for off := start; off+8 <= end; {
		if _, err := r.Seek(off, io.SeekStart); err != nil {
			return 0, err
		}
		var h [8]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return 0, err
		}
		size := int64(binary.BigEndian.Uint32(h[:4]))
		kind := string(h[4:8])
		head := int64(8)
		switch size {
		case 1:
			var big [8]byte
			if _, err := io.ReadFull(r, big[:]); err != nil {
				return 0, err
			}
			size = int64(binary.BigEndian.Uint64(big[:]))
			head = 16
		case 0:
			size = end - off
		}
		if size < head || off+size > end {
			return 0, errNoHeader
		}
		switch kind {
		case "moov":
			return findMvhd(r, off+head, off+size, depth+1)
		case "mvhd":
			return readMvhd(r, size-head)
		}
		off += size
	}
	return 0, errNoHeader
}

func readMvhd(r io.Reader, n int64) (time.Duration, error) {
	if n < 20 || n > 512 {
		return 0, errNoHeader
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, err
	}
	var scale, dur uint64
	if b[0] == 1 {
		if n < 32 {
			return 0, errNoHeader
		}
		scale = uint64(binary.BigEndian.Uint32(b[20:24]))
		dur = binary.BigEndian.Uint64(b[24:32])
	} else {
		scale = uint64(binary.BigEndian.Uint32(b[12:16]))
		dur = uint64(binary.BigEndian.Uint32(b[16:20]))
	}
	if scale == 0 {
		return 0, errNoHeader
	}
	return time.Duration(dur * uint64(time.Second) / scale), nil
}
