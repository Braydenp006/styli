package syncdev

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"styli/core/internal/vault"
)

var (
	sOne    = strokeAt("one", 2000)
	sTwo    = strokeAt("two", 2010)
	sAtrium = blank + sOne
	sDevice = blank + sTwo
)

// clashed is a notebook whose first page all machines have as a conflict.
func clashed(w *world) {
	realNotebook(w)
	settle(w.t, w.a, w.devices()...)
	w.on(w.d1.v).add(p1, sOne)
	w.on(w.d2.v).add(p1, sTwo)
	settle(w.t, w.a, w.devices()...)
}

func (n nb) choose(choice vault.ClashChoice) {
	n.t.Helper()
	g := n.group("Maths/N.ink")
	cs := g.Clashes()
	if len(cs) != 1 {
		n.t.Fatalf("%+v", cs)
	}
	if _, err := n.v.SettleClash(g.ID, cs[0], choice); err != nil {
		n.t.Fatal(err)
	}
}

func kept() string { return "Maths/N.ink/page-0019-" + hash([]byte(sDevice))[:16] + ".stylog" }

var settleChoices = []vault.ClashChoice{vault.ClashAtrium, vault.ClashDevice, vault.ClashBoth, vault.ClashMerge}

// settleScenarios are every pair of choices made apart, and every choice while
// another device goes on drawing on the page.
func settleScenarios() (out []scenario) {
	for _, a := range settleChoices {
		for _, b := range settleChoices {
			out = append(out, scenario{
				name:  fmt.Sprintf("%s and %s", a, b),
				setup: clashed,
				act:   bothDo(func(n nb) { n.choose(a) }, func(n nb) { n.choose(b) }),
				want: func(t *testing.T, f map[string]string) {
					lacks(t, f, copyOf("page-001.stylog", sDevice))
					if a != b {
						return // which pages are left depends on both; that nothing is lost is checked below
					}
					switch a {
					case vault.ClashAtrium:
						has(t, f, p1, sAtrium)
						onlyFiles(t, f, 6)
					case vault.ClashDevice:
						lacks(t, f, p1)
						has(t, f, kept(), sDevice)
						onlyFiles(t, f, 6)
					case vault.ClashBoth:
						has(t, f, p1, sAtrium)
						has(t, f, kept(), sDevice)
						onlyFiles(t, f, 7)
					case vault.ClashMerge:
						has(t, f, p1, sAtrium+sTwo)
						onlyFiles(t, f, 6)
					}
				},
			})
		}
		out = append(out, scenario{
			name:  fmt.Sprintf("%s, drawn on meanwhile", a),
			setup: clashed,
			act:   bothDo(func(n nb) { n.choose(a) }, func(n nb) { n.add(p1, strokeAt("late", 9000)) }),
			want:  func(t *testing.T, f map[string]string) { contains(t, f, p1, sOne, strokeAt("late", 9000)) },
		})
	}
	return out
}

func TestSettledApartWithFaults(t *testing.T) {
	withNotebooks(t)
	for _, sc := range settleScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			for target := 0; target < 2; target++ {
				for _, kind := range []faultKind{dropRequest, dropReply, cutReply, crash} {
					n := sc.run(t, target, kind, 0)
					for _, k := range points(n) {
						t.Run(fmt.Sprintf("device %d, %s, %d of %d", target+1, kind, k, n), func(t *testing.T) { sc.run(t, target, kind, k) })
					}
				}
			}
		})
	}
}

// Whatever two devices chose apart, with a third drawing, no machine loses a stroke.
func TestSettledApartLosesNothing(t *testing.T) {
	withNotebooks(t)
	for _, sc := range settleScenarios() {
		t.Run(sc.name, func(t *testing.T) {
			w := newWorld(t)
			w.historyOff()
			clashed(w)
			d3 := w.a.deviceWith(t, nil)
			d3.sync(t)
			w.on(d3.v).add(p1, strokeAt("third", 5000))
			sc.act(w)
			settle(t, w.a, w.d1, w.d2, d3)
			for i, v := range append(w.vaults(), d3.v) {
				all := anywhere(t, v.Root())
				for _, s := range []string{sAtrium, sDevice, strokeAt("third", 5000)} {
					if !strings.Contains(all, s) && !(s == sDevice && strings.Contains(all, sAtrium+sTwo)) {
						t.Fatalf("machine %d lost something", i)
					}
				}
			}
		})
	}
}

// The notebook is open on the device that settles, then on the one told of it.
func TestSettleWhileOpen(t *testing.T) {
	w, a := withApp(t)
	w.on(w.d1.v).add(p1, sOne)
	w.on(w.d2.v).add(p1, sTwo)
	settle(t, w.a, w.devices()...)
	g := w.on(w.d1.v).group(inDir)
	a.opens(inDir)
	seen := a.shown()
	if _, err := w.d1.v.SettleClash(g.ID, g.Clashes()[0], vault.ClashDevice); !errors.Is(err, vault.ErrInUse) {
		t.Fatal(err)
	}
	w.on(w.d2.v).choose(vault.ClashDevice)
	w.d2.sync(t)
	waits(t, w.d1.sync(t))
	if a.shown() != seen {
		t.Fatal("changed while open")
	}
	a.closeAll()
	settle(t, w.a, w.devices()...)
	f := tree(t, w.d1.root)
	has(t, f, kept(), sDevice)
	lacks(t, f, p1)
	if len(a.held) > 0 {
		t.Fatal(a.held)
	}
}
