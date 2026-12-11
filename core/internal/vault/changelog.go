package vault

import "sort"

// changeLog lists the changes made since the vault opened, in order, so a
// device asking what changed since a recent number need not look at every
// note. An entry may be out of date (the note changed again later, or went);
// the vault's own numbers decide what is listed.
type changeLog struct {
	floor   uint64 // every change above floor is in entries
	entries []logEntry
}

type logEntry struct {
	rev uint64
	id  string
}

const changeLogMax = 1 << 16 // the older half is dropped beyond this

// note adds a change. Call with the lock held.
func (v *Vault) noteChange(id string, rev uint64) {
	l := &v.changeLog
	if n := len(l.entries); n > 0 && rev <= l.entries[n-1].rev || rev <= l.floor {
		// Numbers never go back; if they somehow do, start again from here.
		l.entries, l.floor = nil, max(v.seq, rev)
		return
	}
	if len(l.entries) >= changeLogMax {
		half := len(l.entries) / 2
		l.floor = l.entries[half-1].rev
		l.entries = append([]logEntry(nil), l.entries[half:]...)
	}
	l.entries = append(l.entries, logEntry{rev, id})
}

// recentChanges returns the entries of the changes above since, oldest
// first, as changeEntries does, and false if the log doesn't reach back that
// far. Call with the lock held.
func (v *Vault) recentChanges(since uint64) ([]changeEntry, bool) {
	l := &v.changeLog
	if since < l.floor {
		return nil, false
	}
	i := sort.Search(len(l.entries), func(i int) bool { return l.entries[i].rev > since })
	var es []changeEntry
	for _, e := range l.entries[i:] {
		if rev, live := v.revs[e.id]; live {
			if rev == e.rev {
				es = append(es, changeEntry{e.id, rev, false})
			}
		} else if rev, ok := v.dels[e.id]; ok && rev == e.rev {
			es = append(es, changeEntry{e.id, rev, true})
		}
	}
	return es, true
}
