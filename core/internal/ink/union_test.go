package ink

import (
	"testing"

	"styli/core/internal/ink/inkpb"
)

func TestUnion(t *testing.T) {
	st := func() *inkpb.StrokeAdded { return &inkpb.StrokeAdded{Width: 30} }
	rec := func(evs ...*inkpb.Event) []byte { return logOf(nil, evs...) }
	w0, wa, wd := &pen{name: "w0"}, &pen{name: "a"}, &pen{name: "d"}
	start, a, d1, d2 := w0.ev("s", st()), wa.ev("x", st()), wd.ev("y", st()), wd.ev("x", &inkpb.StrokeErased{})
	other := (&pen{name: "d"}).ev("z", st()) // the same writer and number as d1
	old := (&pen{name: ""}).ev("q", st())
	for _, c := range []struct {
		name           string
		atrium, device []byte
		want           []byte
		why            Conflict
	}{
		{"apart", rec(start, a), rec(start, d1), rec(start, a, d1), ""},
		{"what Merge refuses", rec(start, a), rec(start, d1, d2), rec(start, a, d1, d2), ""},
		{"merged before", rec(start, d1, a), rec(start, d1, d2), rec(start, d1, a, d2), ""},
		{"in another order", rec(start, a, d1), rec(start, d1, a, d2), rec(start, a, d1, d2), ""},
		{"nothing new", rec(start, a), rec(start), rec(start, a), ""},
		{"a cut record", append(rec(start, a), 9, 1), append(rec(start, d1), 9, 1), rec(start, a, d1), ""},
		{"not the same page", rec(a), rec(d1), nil, NoBase},
		{"a writer used twice", rec(start, d1), rec(start, other), nil, Reused},
		{"no writer", rec(start, a), rec(start, old), nil, Reused},
		{"damaged", rec(start, a), []byte("\x03\xff\xff\xff"), nil, Unreadable},
		{"empty", rec(start, a), nil, nil, NoBase},
		{"one name, two kinds", rec(start, a), rec(start, wd.ev("x", &inkpb.TextBoxSet{})), nil, Differs},
	} {
		got, why := Union(c.atrium, c.device)
		if why != c.why || string(got) != string(c.want) {
			t.Errorf("%s: %q, want %q; %q, want %q", c.name, why, c.why, got, c.want)
		}
	}
}
