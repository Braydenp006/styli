package settings

import (
	"net/url"
	"path/filepath"
	"time"
)

// Changes that paired devices made to where the AI reads notes. A device may
// point a reader at another address on the person's network, so the atrium
// says so, and keeps what was there before: when that device is removed, the
// person can put it back.

// AIChange is one reader a device pointed at another address.
type AIChange struct {
	Device string    `json:"device"` // its key ID
	Task   string    `json:"task"`   // one of ReaderTasks
	From   Reader    `json:"from"`
	To     Reader    `json:"to"`
	At     time.Time `json:"at"`
}

type aiChangesFile struct {
	Version int        `json:"version"`
	Changes []AIChange `json:"changes"` // oldest first
}

const aiChangesKept = 200

func (a *AI) reader(task string) *Reader {
	switch task {
	case "filing":
		return &a.Filing
	case "linking":
		return &a.Linking
	}
	return &a.Conversion
}

// SetHubBy is SetHub for a change a paired device made: it also records the
// readers whose address it changed, and returns them.
func (s *Store) SetHubBy(h Hub, device string) ([]AIChange, error) {
	if err := validateHub(h, true); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var made []AIChange
	all, err := s.aiChanges()
	if err != nil {
		return nil, err
	}
	for _, t := range ReaderTasks {
		from, to := *s.hub.AI.reader(t), *h.AI.reader(t)
		if from.Server == to.Server {
			continue
		}
		c := AIChange{Device: device, Task: t, From: from, To: to, At: time.Now().UTC()}
		made = append(made, c)
		// The same device going on from its own change is one change, so many
		// of them can't push out the address that was there before.
		if i := last(all, t); i >= 0 && all[i].Device == device && all[i].To.Server == from.Server {
			c.From = all[i].From
			all = append(all[:i:i], all[i+1:]...)
		}
		all = append(all, c)
	}
	if len(made) > 0 { // first: a change nobody could undo must not be made
		if err := s.saveAIChanges(all); err != nil {
			return nil, err
		}
	}
	if err := save(s.hubPath, hubFile{fileVersion, h}); err != nil {
		return nil, err
	}
	s.hub = h
	return made, nil
}

// AIUndo is what undoing device's changes puts back: for each reader that
// still has the address it chose, the one from before (To is the address now).
// removed says which devices were removed: what they chose is not put back.
func (s *Store) AIUndo(device string, removed func(id string) bool) ([]AIChange, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.aiUndo(device, removed)
}

func (s *Store) aiUndo(device string, removed func(id string) bool) ([]AIChange, error) {
	all, err := s.aiChanges()
	if err != nil {
		return nil, err
	}
	out := []AIChange{}
	for _, t := range ReaderTasks {
		now := *s.hub.AI.reader(t)
		i := last(all, t)
		if i < 0 || all[i].Device != device || all[i].To.Server != now.Server {
			continue // never changed by it, or changed again since
		}
		back := all[i].From
		for older := all[:i]; ; older = older[:i] {
			i = last(older, t)
			if i < 0 || older[i].To.Server != back.Server || !(older[i].Device == device || removed(older[i].Device)) {
				break
			}
			back = older[i].From
		}
		if back.Server != now.Server {
			out = append(out, AIChange{Device: device, Task: t, From: back, To: now})
		}
	}
	return out, nil
}

// UndoAI puts back what AIUndo says, and returns it.
func (s *Store) UndoAI(device string, removed func(id string) bool) ([]AIChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	back, err := s.aiUndo(device, removed)
	if err != nil || len(back) == 0 {
		return nil, err
	}
	h := s.hub
	for _, c := range back {
		*h.AI.reader(c.Task) = c.From
	}
	if err := validateHub(h, true); err != nil {
		return nil, err
	}
	if err := save(s.hubPath, hubFile{fileVersion, h}); err != nil {
		return nil, err
	}
	s.hub = h
	return back, nil
}

func last(cs []AIChange, task string) int {
	for i := len(cs) - 1; i >= 0; i-- {
		if cs[i].Task == task {
			return i
		}
	}
	return -1
}

func (s *Store) aiChangesPath() string {
	return filepath.Join(filepath.Dir(s.hubPath), "ai-changes.json")
}

func (s *Store) aiChanges() ([]AIChange, error) {
	var f aiChangesFile
	err := load(s.aiChangesPath(), &f)
	return f.Changes, err
}

func (s *Store) saveAIChanges(all []AIChange) error {
	if len(all) > aiChangesKept {
		all = all[len(all)-aiChangesKept:]
	}
	return save(s.aiChangesPath(), aiChangesFile{fileVersion, all})
}

// reads names what a reader does, as in "the AI that reads your handwriting".
func (c AIChange) reads() string {
	switch c.Task {
	case "filing":
		return "the AI that files your notes"
	case "linking":
		return "the AI that links your notes"
	}
	return "the AI that reads your handwriting"
}

// Text says what the device called name did.
func (c AIChange) Text(name string) string {
	from, to := shownServer(c.From.Server), shownServer(c.To.Server)
	switch {
	case to == "":
		return "“" + name + "” turned off " + c.reads() + "."
	case from == "":
		return "“" + name + "” turned on " + c.reads() + ", at " + to + "."
	}
	return "“" + name + "” moved " + c.reads() + " from " + from + " to " + to + "."
}

// BackText says what undoing it does, to follow "Undoing it would".
func (c AIChange) BackText() string {
	if c.From.Server == "" {
		return "turn off " + c.reads() + ", which it set to " + shownServer(c.To.Server)
	}
	return "move " + c.reads() + " back from " + shownServer(c.To.Server) + " to " + shownServer(c.From.Server)
}

// shownServer is a reader's address as people read it: no path, no password.
func shownServer(server string) string {
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}
