package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
)

// An atrium never hands out a number twice, even when all of it is rolled back
// (a snapshot put back, a backup restored): each time it starts, it jumps ahead
// by a random amount and notes where it was. So it can tell which numbers it
// gave out: a number in none of its ranges is one it no longer knows about, and
// a device that has seen it knows the atrium was rolled back.
//
//	<root>/.ids/sync/ranges   where it was at each start, and where it went on
const rangesFile = "ranges"

// maxJumps is how many starts are remembered. A number from before them counts
// as rolled back, which at worst asks a person about a note for nothing.
const maxJumps = 1000

// Range is a run of numbers this vault handed out, under one epoch.
type Range struct {
	From  uint64 `json:"from"`
	To    uint64 `json:"to"`
	Epoch string `json:"epoch"`
}

// jump ends a range at To; the next goes on from Next.
type jump struct {
	To    uint64 `json:"to"`
	Next  uint64 `json:"next"`
	Epoch string `json:"epoch"` // of the range it ends
}

type jumps struct {
	From  uint64 `json:"from"` // where the first range starts
	Jumps []jump `json:"jumps"`
}

func (v *Vault) rangesPath() string { return filepath.Join(v.root, idsDir, syncDir, rangesFile) }

// openRanges jumps ahead if this vault is an atrium's. Called from Open before
// anything takes a number (finishing a commit does).
func (v *Vault) openRanges() error {
	b, err := v.fsReadFile(v.rangesPath())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var js jumps
	if err := json.Unmarshal(b, &js); err != nil {
		return fmt.Errorf("vault: %s is damaged: %w", v.rangesPath(), err)
	}
	v.jumps = &js
	was := v.seq
	if err := v.jump(0); err != nil {
		return err
	}
	v.openedAt = &was
	return nil
}

// StartRanges makes this vault an atrium's, if it is not yet: from now on it
// jumps ahead at every Open. Call it before anything reads the numbers.
func (v *Vault) StartRanges() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.jumps != nil {
		return nil
	}
	v.jumps = &jumps{}
	was := v.seq
	if err := v.jump(0); err != nil {
		v.jumps = nil
		return err
	}
	v.openedAt = &was
	return nil
}

// jump ends the range here and goes on past above, a random way ahead. The list
// is written first: if the counter then is not, the next start drops the entry.
func (v *Vault) jump(above uint64) error {
	var r [4]byte
	if _, err := rand.Read(r[:]); err != nil {
		return err
	}
	// 32 bits: numbers stay exact in a browser for two million starts.
	next := max(v.seq, above) + 1 + uint64(binary.BigEndian.Uint32(r[:]))
	js := jumps{From: v.jumps.From}
	for _, j := range v.jumps.Jumps {
		if j.Next <= v.seq { // else it never happened, as far as this vault knows
			js.Jumps = append(js.Jumps, j)
		}
	}
	js.Jumps = append(js.Jumps, jump{v.seq, next, v.epoch})
	if n := len(js.Jumps) - maxJumps; n > 0 {
		js.From, js.Jumps = js.Jumps[n-1].Next, js.Jumps[n:]
	}
	b, err := json.Marshal(js)
	if err != nil {
		return err
	}
	if _, err := v.writeAtomic(v.rangesPath(), bytes.NewReader(b), true); err != nil {
		return err
	}
	if err := writeSeq(filepath.Join(v.root, idsDir, syncDir, seqFile), next); err != nil {
		return err
	}
	v.jumps, v.seq = &js, next
	if v.mirror != "" {
		return writeSeq(v.mirror, next)
	}
	return nil
}

// Ranges lists the numbers this vault has handed out, oldest first (nil if it
// is not an atrium's).
func (v *Vault) Ranges() []Range {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.jumps == nil {
		return nil
	}
	var out []Range
	from := v.jumps.From
	for _, j := range v.jumps.Jumps {
		out = append(out, Range{from, j.To, j.Epoch})
		from = j.Next
	}
	return append(out, Range{from, v.seq, v.epoch})
}

// Handed reports whether number n, seen while the epoch was epoch ("": not
// known), is one of those the ranges say were handed out.
func Handed(rs []Range, n uint64, epoch string) bool {
	last := -1
	for i, r := range rs {
		if r.Epoch == epoch || epoch == "" {
			last = i
		}
	}
	for i, r := range rs {
		if n >= r.From && n <= r.To {
			return i <= last // a later range's number was not seen in that epoch
		}
	}
	return false
}

// rollbackFile is what devices have found to differ since a rollback.
const rollbackFile = "rollback"

// Differs counts the notes a device found to differ because the atrium was
// rolled back. They wait there until a person says which to keep.
type Differs struct {
	Newer int `json:"newer"` // another version there than here
	Only  int `json:"only"`  // only there
	Back  int `json:"back"`  // deleted there, and here again

	// After is the newest choice when this was reported: a later one is about it.
	After string `json:"after,omitempty"`
}

// Any reports whether there is anything to decide.
func (d Differs) Any() bool { return d.Newer+d.Only+d.Back > 0 }

// ReportRollback records what a device found (nothing: it is settled there).
func (v *Vault) ReportRollback(device string, d Differs) error {
	if d.Newer < 0 || d.Only < 0 || d.Back < 0 || max(d.Newer, d.Only, d.Back) > math.MaxInt32 {
		return ErrBadGroup
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	all, err := v.rollbacks()
	if err != nil {
		return err
	}
	cs, err := v.choices()
	if err != nil {
		return err
	}
	d.After = ""
	if len(cs) > 0 {
		d.After = cs[len(cs)-1].ID
	}
	if all[device] == d || len(all) == 0 && !d.Any() {
		return nil
	}
	first := len(all) == 0
	if d.Any() {
		all[device] = d
	} else {
		delete(all, device)
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if _, err := v.writeAtomic(filepath.Join(v.root, idsDir, syncDir, rollbackFile), bytes.NewReader(b), true); err != nil {
		return err
	}
	if first {
		v.notify("rollback", "Rollback detected: a device has versions of notes that this atrium no longer knows. They wait, and nothing is overwritten.")
	}
	return nil
}

// Rollbacks lists what each device last reported, by its ID.
func (v *Vault) Rollbacks() (map[string]Differs, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.rollbacks()
}

func (v *Vault) rollbacks() (map[string]Differs, error) {
	out := map[string]Differs{}
	b, err := v.fsReadFile(filepath.Join(v.root, idsDir, syncDir, rollbackFile))
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err == nil && json.Unmarshal(b, &out) != nil {
		return map[string]Differs{}, nil // only a notice: devices report again
	}
	return out, err
}

// choicesFile is what a person chose to do about each rollback, oldest first.
// It is rolled back with the rest, so a choice never outlives what it was about.
const choicesFile = "choices"

// What to keep after a rollback.
const (
	KeepDevices = "devices" // the devices' versions
	KeepAtrium  = "atrium"  // the atrium's: the devices are rolled back too
)

// Choice is one such decision.
type Choice struct {
	ID   string `json:"id"`
	Keep string `json:"keep"`
}

// Choices lists them.
func (v *Vault) Choices() ([]Choice, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.choices()
}

func (v *Vault) choices() ([]Choice, error) {
	var out []Choice
	p := filepath.Join(v.root, idsDir, syncDir, choicesFile)
	b, err := v.fsReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		return nil, fmt.Errorf("vault: %s: %w", p, err)
	}
	return out, nil
}

// Choose records a person's decision about the rollback devices have reported.
// Each device carries it out when it next connects.
func (v *Vault) Choose(keep string) error {
	if keep != KeepDevices && keep != KeepAtrium {
		return ErrBadGroup
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	cs, err := v.choices()
	if err != nil {
		return err
	}
	b, err := json.Marshal(append(cs, Choice{newID(), keep}))
	if err != nil {
		return err
	}
	if _, err := v.writeAtomic(filepath.Join(v.root, idsDir, syncDir, choicesFile), bytes.NewReader(b), true); err != nil {
		return err
	}
	what := "the devices' versions are kept"
	if keep == KeepAtrium {
		what = "the devices are rolled back too"
		back := 0
		all, _ := v.rollbacks()
		for _, d := range all {
			back = max(back, d.Back)
		}
		if back == 1 {
			v.notify("zombie", "Zombie file: a note deleted since the rollback's version came back.")
		} else if back > 1 {
			v.notify("zombie", fmt.Sprintf("Zombie files: %d notes deleted since the rollback's version came back.", back))
		}
	}
	v.notify("rollback", "Rollback: "+what+". Each device follows when it connects.")
	return nil
}
