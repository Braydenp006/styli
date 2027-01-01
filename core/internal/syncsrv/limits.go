package syncsrv

import (
	"errors"
	"net/http"
	"sync"

	"styli/core/internal/vault"
)

// Limits on what devices can leave on the atrium's disk. A device over one is
// told to try again later (503), which every version of the sync engine does:
// it keeps its copy and sends it on a later pass.
var (
	// DeviceStaged is how many bytes of uploads one device may have staged
	// and not yet committed. Commits and the hourly clean-up free them.
	DeviceStaged int64 = 2*MaxBlob + 1<<30
	// FreeFloor is how much free disk an upload must leave.
	FreeFloor int64 = 512 << 20
	// UnknownCandidates is how many recovery copies one device may have
	// waiting for notes the atrium has neither live nor in its trash (one
	// emptied from the trash, or an ID it never had).
	UnknownCandidates = 20
	// NoteCandidates is how many recovery copies of one note one device may have waiting. There is no limit on how many
	// notes: a rollback can hand over every one.
	NoteCandidates = 20
)

// errBusy is a limit above: answered 503, try again later.
var errBusy = errors.New("sync: the atrium can't take more from this device right now")

// staged remembers, per device, the uploads it has staged and their sizes.
// It is only memory: after a restart a device starts from nothing, and the
// clean-up removes what is left over.
type staged struct {
	mu  sync.Mutex
	dev map[string]map[string]int64 // device -> hash -> bytes
}

// reserve checks that device may have hash staged at size bytes, and counts it.
func (s *server) reserve(device, hash string, size int64) error {
	if free, ok := s.Vault.FreeSpace(); ok {
		have, _, _ := s.Vault.BlobStaged(hash)
		if part, err := s.Vault.BlobPartSize(hash); err == nil && part > have {
			have = part
		}
		if free-(size-have) < FreeFloor {
			return errBusy
		}
	}
	st := s.staged
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.dev == nil {
		st.dev = map[string]map[string]int64{}
	}
	m := st.dev[device]
	if m == nil {
		m = map[string]int64{}
		st.dev[device] = m
	}
	total := func() (n int64) {
		for h, b := range m {
			if h != hash {
				n += b
			}
		}
		return n + size
	}
	if total() > DeviceStaged {
		// Drop what was committed or cleaned up since, then look again.
		for h := range m {
			if h == hash {
				continue
			}
			n, whole, err := s.Vault.BlobStaged(h)
			if err == nil && !whole {
				n, err = s.Vault.BlobPartSize(h)
			}
			if err != nil || n == 0 {
				delete(m, h)
			} else {
				m[h] = n
			}
		}
		if total() > DeviceStaged {
			return errBusy
		}
	}
	m[hash] = size
	return nil
}

// tooManyUnknown says whether device already has UnknownCandidates recovery
// copies waiting for notes the atrium has neither live nor in its trash.
func (s *server) tooManyUnknown(device string) (bool, error) {
	cs, err := s.Vault.ListCandidates()
	if err != nil {
		return false, err
	}
	n := 0
	for _, c := range cs {
		if n >= UnknownCandidates {
			break
		}
		if c.Device == device && s.unknown(c.Group.ID) {
			n++
		}
	}
	return n >= UnknownCandidates, nil
}

// tooManyOfOne says whether device already has NoteCandidates recovery copies of the note id waiting.
func (s *server) tooManyOfOne(device, id string) (bool, error) {
	cs, err := s.Vault.ListCandidates()
	if err != nil {
		return false, err
	}
	n := 0
	for _, c := range cs {
		if c.Device == device && c.Group.ID == id {
			n++
		}
	}
	return n >= NoteCandidates, nil
}

// paired says whether id is a device that may sync: anyone on the network can connect, and only a paired device's
// visits are written down.
func (s *server) paired(id string) bool {
	return id != "" && (s.Devices == nil || s.Devices.Trusted(id))
}

// unknown says whether id is neither live nor in the trash here.
func (s *server) unknown(id string) bool {
	if _, err := s.Vault.Get(id); !errors.Is(err, vault.ErrNotFound) {
		return false
	}
	_, err := s.Vault.Trashed(id)
	return errors.Is(err, vault.ErrNotFound)
}

func busy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "300")
	fail(w, http.StatusServiceUnavailable, "busy", "the atrium can't take more from this device right now; it is sent again later")
}
