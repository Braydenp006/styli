package ink

import "bytes"

// Union is the "merge together" a person asks for after Merge said no: the
// atrium's log followed by the events only the device's has, byte for byte. It
// does not judge whether the result looks right (the person sees it first), so
// something moved on both sides is moved twice. It is refused when the two are
// not versions of one page, or cannot be read in full.
func Union(atrium, device []byte) ([]byte, Conflict) {
	valid, theirs, why := split(atrium)
	if why != "" {
		return nil, why
	}
	_, ours, why := split(device)
	if why != "" {
		return nil, why
	}
	n := 0
	for n < len(theirs) && n < len(ours) && bytes.Equal(theirs[n].raw, ours[n].raw) {
		n++
	}
	if n == 0 {
		return nil, NoBase
	}
	out := bytes.Clone(valid)
	all := events(theirs)
	have := map[identity][]byte{}
	for _, e := range theirs {
		have[e.identity()] = e.raw
	}
	for _, e := range ours[n:] {
		id := e.identity()
		switch raw := have[id]; {
		case id.device == "", raw != nil && !bytes.Equal(raw, e.raw):
			return nil, Reused
		case raw == nil:
			out, all = append(out, e.raw...), append(all, e.ev)
			have[id] = e.raw
		}
	}
	if _, ok := replay(all); !ok {
		return nil, Differs
	}
	return out, ""
}
